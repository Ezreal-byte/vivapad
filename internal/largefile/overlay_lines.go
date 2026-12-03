package largefile

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sort"
	"unicode/utf8"
)

var (
	ErrIndexIncomplete = errors.New("index not complete; please try again later")
	ErrLineScanLimit   = errors.New("overlay line scan exceeds 8 MiB; request a closer indexed line")
)

const overlayScanLimit int64 = 8 << 20
const overlayScanBlock = 32 << 10

type overlayLines struct {
	points  []checkpoint
	count   int
	version uint64
	anchors map[*LineAnchor]struct{}
}

// LineAnchor belongs to one viewport. Its right-gravity byte offset follows
// edits, including undo/redo; deleted anchors collapse to the replacement start.
// Keep it with the viewport until the document is discarded.
type LineAnchor struct {
	owner  *overlayLines
	offset int64
	line   int
}

// EnableLineIndex is opt-in: existing byte-engine clients never pay for it.
// A complete immutable base index is required. Copying checkpoints does not
// read or allocate the base content. Call before publishing the overlay.
func (o *Overlay) EnableLineIndex() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.lines != nil {
		return nil
	}
	if o.base == nil {
		return ErrIndexIncomplete
	}
	o.base.mu.RLock()
	defer o.base.mu.RUnlock()
	if !o.base.progress.Done {
		return ErrIndexIncomplete
	}
	if o.base.progress.Err != nil {
		return o.base.progress.Err
	}
	if o.serial != 0 {
		return errors.New("line index requires a fresh overlay")
	}
	o.lines = &overlayLines{points: append([]checkpoint(nil), o.base.checkpoints...), count: o.base.progress.Lines, version: o.base.progress.Revision + 1, anchors: make(map[*LineAnchor]struct{})}
	return nil
}

func (o *Overlay) LineCount() int {
	o.mu.RLock()
	defer o.mu.RUnlock()
	if o.lines == nil {
		return 0
	}
	return o.lines.count
}

// ViewProgress resolves the old top through edits unless the caller explicitly
// moved to a different line. Version increases for replace, undo, redo and rebase.
func (o *Overlay) ViewProgress(ctx context.Context, top *int, anchor *LineAnchor) (Progress, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.lines == nil {
		return Progress{}, ErrIndexIncomplete
	}
	idx := o.lines
	if anchor != nil {
		if anchor.owner == idx && *top == anchor.line {
			p, err := o.offsetLine(ctx, anchor.offset)
			if err != nil {
				return Progress{}, err
			}
			*top = p.line
		}
		p, err := o.linePoint(ctx, max(1, min(*top, idx.count)))
		if err != nil {
			return Progress{}, err
		}
		anchor.owner, anchor.offset, anchor.line = idx, p.offset, p.line
		idx.anchors[anchor] = struct{}{}
	}
	return Progress{Size: o.length(), IndexedBytes: o.length(), Lines: idx.count, Revision: idx.version, Done: true}, nil
}

// scanner holds one block; scan work is bounded per request, not per line.
// Known adjacent checkpoints (and EOF for the last line) skip arbitrarily long
// lines without reading their bodies. Cancellation is checked before each block.
type overlayScanner struct {
	o       *Overlay
	ctx     context.Context
	buf     [overlayScanBlock]byte
	start   int64
	n       int
	scanned int64
}

func (s *overlayScanner) page(off int64) ([]byte, error) {
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	if off >= s.start && off < s.start+int64(s.n) {
		return s.buf[off-s.start : s.n], nil
	}
	if s.scanned >= overlayScanLimit {
		return nil, ErrLineScanLimit
	}
	length := min(int64(len(s.buf)), s.o.length()-off, overlayScanLimit-s.scanned)
	if length <= 0 {
		return nil, io.ErrUnexpectedEOF
	}
	n, err := s.o.readAt(s.buf[:length], off)
	if err != nil {
		return nil, err
	}
	s.start, s.n = off, n
	s.scanned += int64(n)
	return s.buf[:n], nil
}
func (o *Overlay) remember(p checkpoint) {
	points := o.lines.points
	i := sort.Search(len(points), func(i int) bool { return points[i].line >= p.line })
	if i < len(points) && points[i].line == p.line {
		return
	}
	points = append(points, checkpoint{})
	copy(points[i+1:], points[i:])
	points[i] = p
	o.lines.points = points
}
func (o *Overlay) bounds(s *overlayScanner, p checkpoint) (end, next int64, err error) {
	if p.line == o.lines.count {
		return o.length(), o.length(), nil
	}
	points := o.lines.points
	i := sort.Search(len(points), func(i int) bool { return points[i].line > p.line })
	if i < len(points) && points[i].line == p.line+1 {
		next = points[i].offset
		end = next - 1
		var b [2]byte
		start := max(p.offset, end-1)
		if _, err = o.readAt(b[:next-start], start); err != nil {
			return
		}
		if next-start == 2 && b[0] == '\r' && b[1] == '\n' {
			end--
		}
		return
	}
	return lineBounds(s.page, p.offset, o.length())
}
func (o *Overlay) linePointWith(s *overlayScanner, line int) (checkpoint, error) {
	points := o.lines.points
	i := sort.Search(len(points), func(i int) bool { return points[i].line > line }) - 1
	p := points[max(0, i)]
	lastRemember := p
	for p.line < line {
		_, next, err := o.bounds(s, p)
		if err != nil {
			return checkpoint{}, err
		}
		p = checkpoint{p.line + 1, next}
		if p.line-lastRemember.line >= lineStride || p.offset-lastRemember.offset >= pageSize {
			o.remember(p)
			lastRemember = p
		}
	}
	return p, nil
}
func (o *Overlay) linePoint(ctx context.Context, line int) (checkpoint, error) {
	return o.linePointWith(&overlayScanner{o: o, ctx: ctx}, line)
}
func (o *Overlay) offsetLine(ctx context.Context, off int64) (checkpoint, error) {
	points := o.lines.points
	i := sort.Search(len(points), func(i int) bool { return points[i].offset > off }) - 1
	p := points[max(0, i)]
	s := &overlayScanner{o: o, ctx: ctx}
	for p.line < o.lines.count {
		_, next, err := o.bounds(s, p)
		if err != nil {
			return checkpoint{}, err
		}
		if next > off {
			break
		}
		p = checkpoint{p.line + 1, next}
	}
	return p, nil
}

// Window uses File's physical CR/LF/CRLF semantics and UTF-8-safe hard clipping.
// Focus arguments intentionally do not expand clipped lines in overlay P1.
func (o *Overlay) Window(ctx context.Context, first, count, focusLine int, focusOffset int64, focusEnd ...int64) ([]Line, error) {
	return o.WindowAnchored(ctx, nil, first, count)
}

// WindowAnchored binds the anchor to the window actually loaded, after any
// end/jump/clamping decisions made by the viewport.
func (o *Overlay) WindowAnchored(ctx context.Context, anchor *LineAnchor, first, count int) ([]Line, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.lines == nil {
		return nil, ErrIndexIncomplete
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if count <= 0 || first > o.lines.count {
		return nil, nil
	}
	first = max(1, first)
	count = min(count, maxWindow, o.lines.count-first+1)
	s := &overlayScanner{o: o, ctx: ctx}
	p, err := o.linePointWith(s, first)
	if err != nil {
		return nil, err
	}
	result := make([]Line, 0, count)
	o.remember(p)
	if anchor != nil {
		anchor.owner, anchor.offset, anchor.line = o.lines, p.offset, p.line
		o.lines.anchors[anchor] = struct{}{}
	}
	lastRemember := p
	for range count {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end, next, err := o.bounds(s, p)
		if err != nil {
			return nil, err
		}
		data := make([]byte, min(int64(MaxLineBytes), end-p.offset))
		if _, err := o.readAt(data, p.offset); err != nil {
			return nil, err
		}
		if p.offset+int64(len(data)) < end {
			for tail := max(0, len(data)-utf8.UTFMax+1); tail < len(data); {
				if !utf8.FullRune(data[tail:]) {
					data = data[:tail]
					break
				}
				_, width := utf8.DecodeRune(data[tail:])
				tail += width
			}
		}
		result = append(result, Line{Number: p.line, Offset: p.offset, EndOffset: end, DisplayOffset: p.offset, Text: string(data), Clipped: p.offset+int64(len(data)) < end})
		if end-p.offset >= pageSize {
			o.remember(p)
		}
		long := end-p.offset >= pageSize
		p = checkpoint{p.line + 1, next}
		if p.line <= o.lines.count && (long || p.line-lastRemember.line >= lineStride || p.offset-lastRemember.offset >= pageSize) {
			o.remember(p)
			lastRemember = p
		}
	}
	return result, nil
}

type lineEdit struct {
	start, end int64
	point      checkpoint
	oldBreaks  int
}

func lineBreaks(data []byte) int {
	return bytes.Count(data, []byte{'\r'}) + bytes.Count(data, []byte{'\n'}) - bytes.Count(data, []byte{'\r', '\n'})
}

// Read the deleted range in fixed blocks. Include boundary bytes so joining or
// splitting CRLF is accounted for, even across a piece or block boundary.
func (o *Overlay) prepareLines(start, end int64) (*lineEdit, error) {
	if o.lines == nil {
		return nil, nil
	}
	lo, hi := max(int64(0), start-1), min(o.length(), end+2)
	p, err := o.offsetLine(context.Background(), lo)
	if err != nil {
		return nil, err
	}
	e := &lineEdit{start: lo, end: hi, point: p}
	var buf [overlayScanBlock]byte
	prev := byte(0)
	for off := lo; off < hi; {
		chunk := buf[:min(int64(len(buf)), hi-off)]
		if _, err = o.readAt(chunk, off); err != nil {
			return nil, err
		}
		e.oldBreaks += lineBreaks(chunk)
		if prev == '\r' && chunk[0] == '\n' {
			e.oldBreaks--
		}
		prev = chunk[len(chunk)-1]
		off += int64(len(chunk))
	}
	return e, nil
}

// Apply under the same lock as the piece splice. Invalidating boundary points
// also handles CRLF joins; surviving suffix points shift by both deltas. Undo
// and redo use this exact path with the inverse/replayed bytes.
func (o *Overlay) applyLines(e *lineEdit, start, end, newLen int64) error {
	if e == nil {
		return nil
	}
	idx := o.lines
	delta := newLen - (end - start)
	var buffer [overlayScanBlock]byte
	newBreaks := 0
	prev := byte(0)
	line := e.point.line
	var local []checkpoint
	last := e.point
	boundary := e.point
	pending := false
	emit := func(p checkpoint) {
		boundary = p
		if len(local) == 0 || p.line-last.line >= lineStride || p.offset-last.offset >= pageSize {
			local = append(local, p)
			last = p
		}
	}
	for off := e.start; off < e.end+delta; {
		chunk := buffer[:min(int64(len(buffer)), e.end+delta-off)]
		if _, err := o.readAt(chunk, off); err != nil {
			return err
		}
		newBreaks += lineBreaks(chunk)
		if prev == '\r' && chunk[0] == '\n' {
			newBreaks--
		}
		prev = chunk[len(chunk)-1]
		for i, b := range chunk {
			pos := off + int64(i)
			if pending {
				pending = false
				if b == '\n' {
					emit(checkpoint{line, pos + 1})
					continue
				}
				emit(checkpoint{line, pos})
			}
			switch b {
			case '\r':
				line++
				pending = true
			case '\n':
				line++
				emit(checkpoint{line, pos + 1})
			}
		}
		off += int64(len(chunk))
	}
	if pending {
		stop := e.end + delta
		if stop == o.length() {
			emit(checkpoint{line, stop})
		} else {
			var next [1]byte
			if _, err := o.readAt(next[:], stop); err != nil {
				return err
			}
			if next[0] == '\n' {
				emit(checkpoint{line, stop + 1})
			} else {
				emit(checkpoint{line, stop})
			}
		}
	}
	if boundary != e.point && boundary != last {
		local = append(local, boundary)
	}
	linesDelta := newBreaks - e.oldBreaks
	points := idx.points[:0]
	for _, p := range idx.points {
		if p.offset == 0 || p.offset < e.start {
			points = append(points, p)
		} else if p.offset > e.end {
			p.offset += delta
			p.line += linesDelta
			points = append(points, p)
		}
	}
	idx.points = points
	idx.count += linesDelta
	idx.version++
	o.remember(e.point)
	for _, p := range local {
		o.remember(p)
	}
	for a := range idx.anchors {
		if a.offset >= start {
			if a.offset >= end {
				a.offset += delta
			} else {
				a.offset = start
			}
		}
	}
	return nil
}

// LineAtOffset resolves a logical byte offset through the sparse checkpoints.
// Like Window it has a bounded scan budget and requires EnableLineIndex.
func (o *Overlay) LineAtOffset(off int64) (line int, lineStart int64, err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.lines == nil {
		return 0, 0, ErrIndexIncomplete
	}
	if off < 0 || off > o.length() {
		return 0, 0, io.ErrUnexpectedEOF
	}
	p, err := o.offsetLine(context.Background(), off)
	if err != nil {
		return 0, 0, err
	}
	o.remember(p)
	return p.line, p.offset, nil
}
