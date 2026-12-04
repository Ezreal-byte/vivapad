package largefile

import (
	"context"
	"errors"
	"io"
	"unicode/utf8"
)

// ErrOverlayStaleSearch indicates an edit mutated the overlay while a background search ran.
var ErrOverlayStaleSearch = errors.New("document edited during search")

type overlaySnapshotReader struct {
	overlay *Overlay
	version uint64
}

func (r overlaySnapshotReader) ReadAt(p []byte, off int64) (int, error) {
	if r.overlay.Version() != r.version {
		return 0, ErrOverlayStaleSearch
	}
	return r.overlay.ReadAt(p, off)
}

func (o *Overlay) checkVersion(ctx context.Context, expected uint64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.base != nil {
		if err := o.base.ctx.Err(); err != nil {
			return err
		}
	}
	if o.Version() != expected {
		return ErrOverlayStaleSearch
	}
	return nil
}

// Search scans the edited piece-table overlay view from offset 0 up to limit matches.
func (o *Overlay) Search(ctx context.Context, query string, options SearchOptions, limit int) (SearchResult, error) {
	if limit <= 0 || limit > MaxMatches {
		limit = MaxMatches
	}
	version := o.Version()
	size := o.Len()
	reader := overlaySnapshotReader{overlay: o, version: version}
	var result SearchResult
	err := scanMatchesWithGroupsSource(
		func() error { return o.checkVersion(ctx, version) },
		reader,
		size,
		query,
		options,
		true,
		func(hit Match, _ []int, _ int64) bool {
			if hit.Offset == hit.End {
				return true
			}
			if len(result.Matches) == limit {
				result.Truncated = true
				return false
			}
			result.Matches = append(result.Matches, hit)
			return true
		},
	)
	return result, err
}

// Find finds the next or previous match relative to boundary across the live edited overlay.
func (o *Overlay) Find(ctx context.Context, query string, options SearchOptions, boundary int64, backward bool) (hit Match, found bool, err error) {
	version := o.Version()
	size := o.Len()
	reader := overlaySnapshotReader{overlay: o, version: version}
	check := func() error { return o.checkVersion(ctx, version) }
	return findInScan(
		query,
		options,
		boundary,
		backward,
		func(visit func(Match, []int, int64) bool) error {
			return scanMatchesWithGroupsSource(check, reader, size, query, options, false, visit)
		},
		func(start, end int64) (int, error) {
			return countRunesFromReader(check, reader, start, end)
		},
	)
}

func countRunesFromReader(check func() error, source io.ReaderAt, start, end int64) (int, error) {
	if start < 0 || end < start {
		return 0, io.ErrUnexpectedEOF
	}
	var buffer [pageSize + utf8.UTFMax]byte
	count, carry := 0, 0
	for offset := start; offset < end; {
		if err := check(); err != nil {
			return 0, err
		}
		length := int(min(int64(pageSize), end-offset))
		read, err := source.ReadAt(buffer[carry:carry+length], offset)
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}
		if read == 0 {
			return 0, io.ErrUnexpectedEOF
		}
		offset += int64(read)
		usable := carry + read
		if offset < end {
			for tail := max(0, usable-utf8.UTFMax+1); tail < usable; tail++ {
				if utf8.RuneStart(buffer[tail]) && !utf8.FullRune(buffer[tail:usable]) {
					usable = tail
					break
				}
			}
		}
		count += utf8.RuneCount(buffer[:usable])
		carry = copy(buffer[:], buffer[usable:carry+read])
	}
	return count, nil
}
