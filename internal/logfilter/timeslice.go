package logfilter

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"time"
)

const (
	DefaultSliceMaxLines = 20000
	HardSliceMaxLines    = 50000
	DefaultSliceMaxBytes = 8 << 20
	timeProbeBytes       = 128 << 10
)

// TimeBounds describes the earliest and latest recognizable log timestamps in a source.
type TimeBounds struct {
	First   time.Time
	Last    time.Time
	HasDate bool
}

// FormatEndpoint formats a timestamp concisely for UI input fields.
func (b TimeBounds) FormatEndpoint(ts time.Time) string {
	if ts.IsZero() {
		return ""
	}
	if !b.HasDate && ts.Year() == 0 {
		return ts.Format("15:04:05")
	}
	return ts.Format("2006-01-02 15:04:05")
}

// TimeSliceOptions configures streaming time-window extraction.
type TimeSliceOptions struct {
	From      time.Time
	To        time.Time
	Reference time.Time
	MaxLines  int
	MaxBytes  int
}

// TimeSliceResult contains extracted lines within a [From, To] window.
type TimeSliceResult struct {
	Text           string
	KeptLines      int
	MatchedEntries int
	ScannedLines   int
	Truncated      bool
}

// NormalizeTimestamp aligns time-only or naive timestamps against ref when needed.
func NormalizeTimestamp(ts, ref time.Time) time.Time {
	if ref.IsZero() {
		return ts
	}
	loc := ref.Location()
	if ts.Year() == 0 && ref.Year() != 0 {
		return time.Date(ref.Year(), ref.Month(), ref.Day(), ts.Hour(), ts.Minute(), ts.Second(), ts.Nanosecond(), loc)
	}
	if ts.Year() != 0 && ref.Year() == 0 {
		return time.Date(0, 1, 1, ts.Hour(), ts.Minute(), ts.Second(), ts.Nanosecond(), time.UTC)
	}
	// time.Parse without zone uses a fixed "" or UTC location; if ref carries a non-UTC offset,
	// interpret naive timestamps in ref's location so user inputs without +08:00 match seamlessly.
	if tsName, tsOff := ts.Zone(); tsName == "UTC" && tsOff == 0 && ts.Location() == time.UTC && loc != time.UTC {
		return time.Date(ts.Year(), ts.Month(), ts.Day(), ts.Hour(), ts.Minute(), ts.Second(), ts.Nanosecond(), loc)
	}
	return ts
}

// ParseUserTimestamp parses flexible user start/end inputs (full timestamp, minute precision, or HH:MM[:SS]).
func ParseUserTimestamp(input string, ref time.Time) (time.Time, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return time.Time{}, errors.New("enter start and end timestamps")
	}
	norm := strings.ReplaceAll(trimmed, ",", ".")
	if ts, ok := ExtractTimestamp(norm); ok {
		return NormalizeTimestamp(ts, ref), nil
	}
	for _, layout := range []string{
		"2006-01-02 15:04",
		"2006-01-02T15:04",
		"2006/01/02 15:04",
	} {
		if ts, err := time.Parse(layout, norm); err == nil {
			return NormalizeTimestamp(ts, ref), nil
		}
	}
	if ts, err := time.Parse("15:04", norm); err == nil {
		return NormalizeTimestamp(ts, ref), nil
	}
	return time.Time{}, errors.New("unrecognized timestamp format (use YYYY-MM-DD HH:MM:SS or HH:MM:SS)")
}

// DetectTimeRange samples head and tail chunks of an io.ReaderAt in O(1) time.
func DetectTimeRange(r io.ReaderAt, size int64) (TimeBounds, bool) {
	if r == nil || size <= 0 {
		return TimeBounds{}, false
	}
	headLen := min(size, int64(timeProbeBytes))
	headBuf := make([]byte, headLen)
	n, _ := r.ReadAt(headBuf, 0)
	headBuf = headBuf[:n]

	var first, last time.Time
	foundFirst, foundLast := false, false
	for _, line := range bytes.Split(headBuf, []byte{'\n'}) {
		if ts, ok := ExtractTimestamp(string(line)); ok {
			if !foundFirst {
				first, foundFirst = ts, true
			}
			last, foundLast = ts, true
		}
	}

	if size > headLen {
		tailStart := size - int64(timeProbeBytes)
		tailBuf := make([]byte, size-tailStart)
		tn, _ := r.ReadAt(tailBuf, tailStart)
		tailBuf = tailBuf[:tn]
		if nl := bytes.IndexByte(tailBuf, '\n'); nl >= 0 && nl+1 < len(tailBuf) {
			tailBuf = tailBuf[nl+1:]
		}
		for _, line := range bytes.Split(tailBuf, []byte{'\n'}) {
			if ts, ok := ExtractTimestamp(string(line)); ok {
				norm := ts
				if foundFirst {
					norm = NormalizeTimestamp(ts, first)
				} else {
					first, foundFirst = ts, true
				}
				last, foundLast = norm, true
			}
		}
	}
	if !foundFirst || !foundLast {
		return TimeBounds{}, false
	}
	if last.Before(first) {
		first, last = last, first
	}
	return TimeBounds{
		First:   first,
		Last:    last,
		HasDate: first.Year() != 0 || last.Year() != 0,
	}, true
}

// DetectTimeRangeString detects earliest/latest timestamps in an in-memory string.
func DetectTimeRangeString(text string) (TimeBounds, bool) {
	sr := strings.NewReader(text)
	return DetectTimeRange(sr, int64(len(text)))
}

// DetectTimeRangeFile detects earliest/latest timestamps in a file on disk.
func DetectTimeRangeFile(path string) (TimeBounds, bool) {
	f, err := os.Open(path)
	if err != nil {
		return TimeBounds{}, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return TimeBounds{}, false
	}
	return DetectTimeRange(f, info.Size())
}

// SliceTimeWindow streams r and extracts entries whose timestamps fall in [From, To],
// keeping multi-line stack traces / continuation lines attached to matched entries.
func SliceTimeWindow(ctx context.Context, r io.Reader, opts TimeSliceOptions) (TimeSliceResult, error) {
	ref := opts.Reference
	if ref.IsZero() {
		ref = opts.From
	}
	from := NormalizeTimestamp(opts.From, ref)
	to := NormalizeTimestamp(opts.To, ref)
	if to.Before(from) {
		return TimeSliceResult{}, errors.New("end time must not be earlier than start time")
	}
	maxLines := opts.MaxLines
	if maxLines <= 0 {
		maxLines = DefaultSliceMaxLines
	} else if maxLines > HardSliceMaxLines {
		maxLines = HardSliceMaxLines
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultSliceMaxBytes
	}

	reader := bufio.NewReaderSize(r, 128<<10)
	var (
		res      TimeSliceResult
		out      strings.Builder
		inWindow bool
		lineNo   int
	)
	for {
		if lineNo&511 == 0 {
			if err := ctx.Err(); err != nil {
				return res, err
			}
		}
		chunk, err := reader.ReadBytes('\n')
		if len(chunk) > 0 {
			lineNo++
			raw := strings.TrimSuffix(string(chunk), "\n")
			raw = strings.TrimSuffix(raw, "\r")
			if ts, ok := ExtractTimestamp(raw); ok {
				nts := NormalizeTimestamp(ts, ref)
				inWindow = !nts.Before(from) && !nts.After(to)
				if inWindow {
					res.MatchedEntries++
				}
			}
			if inWindow {
				needBytes := len(raw)
				if res.KeptLines > 0 {
					needBytes++
				}
				if res.KeptLines >= maxLines || out.Len()+needBytes > maxBytes {
					res.Truncated = true
					res.ScannedLines = lineNo
					res.Text = out.String()
					return res, nil
				}
				if res.KeptLines > 0 {
					out.WriteByte('\n')
				}
				out.WriteString(raw)
				res.KeptLines++
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return res, err
		}
	}
	res.ScannedLines = lineNo
	res.Text = out.String()
	return res, nil
}

// SliceTimeWindowFile streams a file on disk for time-window slicing.
func SliceTimeWindowFile(ctx context.Context, path string, opts TimeSliceOptions) (TimeSliceResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return TimeSliceResult{}, err
	}
	defer f.Close()
	return SliceTimeWindow(ctx, f, opts)
}

// SliceTimeWindowReadAt streams an io.ReaderAt (e.g. LargeFile Overlay) for time-window slicing.
func SliceTimeWindowReadAt(ctx context.Context, r io.ReaderAt, size int64, opts TimeSliceOptions) (TimeSliceResult, error) {
	return SliceTimeWindow(ctx, io.NewSectionReader(r, 0, size), opts)
}
