package largefile

import (
	"bytes"
	"errors"
	"io"
	"math"
	"os"
	"sort"
	"sync"
	"unicode/utf8"
)

const (
	MaxAddedBytes = 64 << 20
	MaxPieces     = 1_000_000
)

var ErrTooManyEdits = errors.New("too many large-file edits; use streaming replacement instead")

type piece struct {
	off, length int64
	added       bool
}

type overlayEdit struct {
	start, oldLen, newLen int64
	removed, inserted     []piece
	before, after         uint64
}

// Overlay is a byte-level piece table. The base remains caller-owned and must
// stay open until Rebase or the overlay is discarded. Neither edits nor reads
// depend on its asynchronous line index. The optional line view requires a
// complete base index before editing. Pieces and their exclusive end offsets
// are ordered slices; locating a logical offset uses binary search.
//
// Each nonempty Insert/Delete/Replace call is exactly one undo step. There is
// deliberately no typing coalescing (including adjacent inserts or deletes).
// Contiguous source pieces coalesce for storage only, never for undo grouping.
type Overlay struct {
	mu                        sync.RWMutex
	base                      *File
	info                      os.FileInfo
	revision                  uint64
	pieces                    []piece
	ends                      []int64
	added                     []byte
	history                   []overlayEdit
	cursor                    int
	state, serial, savedState uint64
	version                   uint64
	savedLen                  int64
	savedDigest               []byte
	lines                     *overlayLines
	// baseline samples the base content (size plus head and tail hashes) when
	// the overlay is created or rebased. Timestamps alone cannot prove a file is
	// unchanged on file systems with coarse granularity, so Save also compares
	// the path's current content sample with it. baselineErr set means no
	// baseline exists and Save must refuse rather than skip the check.
	baseline    baselineSample
	baselineErr error
}

func NewOverlay(base *File) *Overlay {
	o := &Overlay{base: base}
	if base != nil {
		base.mu.RLock()
		o.info, o.revision = base.info, base.progress.Revision
		base.mu.RUnlock()
		o.baseline, o.baselineErr = sampleBaseHandle(base)
		if o.info.Size() > 0 {
			o.pieces = []piece{{length: o.info.Size()}}
			o.ends = []int64{o.info.Size()}
		}
	}
	return o
}

func (o *Overlay) length() int64 {
	if len(o.ends) == 0 {
		return 0
	}
	return o.ends[len(o.ends)-1]
}

func (o *Overlay) Len() int64 {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.length()
}

// Version changes on every successful edit, undo, redo and rebase. Unlike an
// undo state ID it never returns to an earlier value, so background readers
// can reject a result even when an intervening edit was undone.
func (o *Overlay) Version() uint64 {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.version
}

// EditCount counts applied undo steps. AddedBytes counts all bytes appended
// since construction/Rebase, including bytes retained for undo or abandoned
// redo branches. Undo does not reclaim the append buffer or its budget.
func (o *Overlay) EditCount() int {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.cursor
}

func (o *Overlay) AddedBytes() int64 {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return int64(len(o.added))
}

func (o *Overlay) Dirty() bool {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.state != o.savedState
}

func (o *Overlay) ReadAt(p []byte, off int64) (int, error) {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.readAt(p, off)
}

func (o *Overlay) readAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("negative overlay offset")
	}
	if len(p) == 0 {
		return 0, nil
	}
	if off >= o.length() {
		return 0, io.EOF
	}
	index := sort.Search(len(o.ends), func(i int) bool { return o.ends[i] > off })
	read := 0
	for index < len(o.pieces) && read < len(p) {
		part := o.pieces[index]
		start := o.ends[index] - part.length
		skip := off - start
		chunk := p[read : read+int(min(int64(len(p)-read), part.length-skip))]
		if part.added {
			copy(chunk, o.added[part.off+skip:part.off+skip+int64(len(chunk))])
		} else {
			if !o.base.begin() {
				return read, os.ErrClosed
			}
			o.base.cacheMu.Lock()
			copied, err := o.readBase(chunk, part.off+skip)
			o.base.cacheMu.Unlock()
			o.base.work.Done()
			if err != nil {
				return read + copied, err
			}
		}
		read += len(chunk)
		off += int64(len(chunk))
		index++
	}
	if read < len(p) {
		return read, io.EOF
	}
	return read, nil
}

// The caller holds the base cache lock and a File work reference. Count bytes
// explicitly so ReaderAt still reports partial progress after an I/O failure.
func (o *Overlay) readBase(p []byte, off int64) (int, error) {
	read := 0
	for read < len(p) {
		page, err := o.base.page(off + int64(read))
		if err != nil {
			return read, err
		}
		n := copy(p[read:], page)
		if n == 0 {
			return read, io.EOF
		}
		read += n
	}
	return read, nil
}

func (o *Overlay) Insert(off int64, data []byte) error { return o.Replace(off, off, data) }
func (o *Overlay) Delete(start, end int64) error       { return o.Replace(start, end, nil) }

func (o *Overlay) Replace(start, end int64, data []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if start < 0 || end < start || end > o.length() {
		return io.ErrUnexpectedEOF
	}
	if start == end && len(data) == 0 {
		return nil
	}
	if len(data) > MaxAddedBytes-len(o.added) || int64(len(data)) > math.MaxInt64-(o.length()-(end-start)) {
		return ErrTooManyEdits
	}
	var inserted []piece
	if len(data) > 0 {
		inserted = []piece{{off: int64(len(o.added)), length: int64(len(data)), added: true}}
	}
	pieces, ends, err := o.splice(start, end, inserted)
	if err != nil {
		return err
	}
	lineChange, err := o.prepareLines(start, end)
	if err != nil {
		return err
	}
	edit := overlayEdit{start: start, oldLen: end - start, newLen: int64(len(data)),
		removed: o.rangePieces(start, end), inserted: inserted, before: o.state, after: o.serial + 1}
	// All validation precedes mutations, including discarding redo history.
	if len(data) > cap(o.added)-len(o.added) {
		// Cap capacity as well as length: Go's automatic growth can otherwise
		// reserve more than the advertised 64 MiB append-buffer budget.
		capacity := min(MaxAddedBytes, max(len(o.added)+len(data), 2*cap(o.added)))
		added := make([]byte, len(o.added), capacity)
		copy(added, o.added)
		o.added = added
	}
	oldAdded := len(o.added)
	o.added = append(o.added, data...)
	oldPieces, oldEnds := o.pieces, o.ends
	o.pieces, o.ends = pieces, ends
	if err := o.applyLines(lineChange, start, end, int64(len(data))); err != nil {
		o.pieces, o.ends = oldPieces, oldEnds
		o.added = o.added[:oldAdded]
		return err
	}
	clear(o.history[o.cursor:])
	o.history = append(o.history[:o.cursor], edit)
	o.cursor++
	o.serial++
	o.version++
	o.state = edit.after
	o.pieces, o.ends = pieces, ends
	return nil
}

func (o *Overlay) rangePieces(start, end int64) []piece {
	var result []piece
	i := sort.Search(len(o.ends), func(i int) bool { return o.ends[i] > start })
	for ; i < len(o.pieces) && o.ends[i]-o.pieces[i].length < end; i++ {
		p := o.pieces[i]
		lo := o.ends[i] - p.length
		a, b := max(start, lo), min(end, o.ends[i])
		if a < b {
			result = append(result, piece{off: p.off + a - lo, length: b - a, added: p.added})
		}
	}
	return result
}

// splice builds a candidate without changing live state. Undo uses the same
// canonical coalescing as edits, restoring even split/merged piece boundaries.
func (o *Overlay) splice(start, end int64, inserted []piece) ([]piece, []int64, error) {
	result := make([]piece, 0, min(MaxPieces, len(o.pieces)+len(inserted)+2))
	add := func(p piece) {
		if p.length == 0 {
			return
		}
		if n := len(result); n > 0 && result[n-1].added == p.added && result[n-1].off+result[n-1].length == p.off {
			result[n-1].length += p.length
		} else {
			result = append(result, p)
		}
	}
	// Walk the unchanged prefix/suffix directly, without copying the base bytes.
	for i, p := range o.pieces {
		lo := o.ends[i] - p.length
		if lo >= start {
			break
		}
		p.length = min(o.ends[i], start) - lo
		add(p)
	}
	for _, p := range inserted {
		add(p)
	}
	i := sort.Search(len(o.ends), func(i int) bool { return o.ends[i] > end })
	for ; i < len(o.pieces); i++ {
		p := o.pieces[i]
		lo := o.ends[i] - p.length
		skip := max(int64(0), end-lo)
		p.off, p.length = p.off+skip, p.length-skip
		add(p)
	}
	if len(result) > MaxPieces {
		return nil, nil, ErrTooManyEdits
	}
	ends := make([]int64, len(result))
	var total int64
	for i, p := range result {
		total += p.length
		ends[i] = total
	}
	return result, ends, nil
}

func (o *Overlay) Undo() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.cursor == 0 {
		return false
	}
	e := o.history[o.cursor-1]
	pieces, ends, err := o.splice(e.start, e.start+e.newLen, e.removed)
	if err != nil {
		return false
	}
	change, err := o.prepareLines(e.start, e.start+e.newLen)
	if err != nil {
		return false
	}
	oldPieces, oldEnds := o.pieces, o.ends
	o.pieces, o.ends = pieces, ends
	if err := o.applyLines(change, e.start, e.start+e.newLen, e.oldLen); err != nil {
		o.pieces, o.ends = oldPieces, oldEnds
		return false
	}
	o.state = e.before
	o.version++
	o.cursor--
	return true
}

func (o *Overlay) Redo() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.cursor == len(o.history) {
		return false
	}
	e := o.history[o.cursor]
	pieces, ends, err := o.splice(e.start, e.start+e.oldLen, e.inserted)
	if err != nil {
		return false
	}
	change, err := o.prepareLines(e.start, e.start+e.oldLen)
	if err != nil {
		return false
	}
	oldPieces, oldEnds := o.pieces, o.ends
	o.pieces, o.ends = pieces, ends
	if err := o.applyLines(change, e.start, e.start+e.oldLen, e.newLen); err != nil {
		o.pieces, o.ends = oldPieces, oldEnds
		return false
	}
	o.state = e.after
	o.version++
	o.cursor++
	return true
}

// AlignToRune moves backward to the UTF-8 leading byte containing off.
// EOF stays EOF. Unrecognized UTF-8 prefixes leave the offset unchanged; this
// helper aligns byte positions and does not validate the entire document.
// At most four bytes are read, including off, even across piece boundaries.
func (o *Overlay) AlignToRune(off int64) (int64, error) {
	o.mu.RLock()
	defer o.mu.RUnlock()
	if off < 0 || off > o.length() {
		return 0, io.ErrUnexpectedEOF
	}
	if off == o.length() {
		return off, nil
	}
	start := max(int64(0), off-3)
	var buf [utf8.UTFMax]byte
	bufLen := off - start + 1
	if _, err := o.readAt(buf[:bufLen], start); err != nil {
		return 0, err
	}
	i := int(bufLen) - 1
	if utf8.RuneStart(buf[i]) {
		return off, nil
	}
	for i > 0 && !utf8.RuneStart(buf[i]) {
		i--
	}
	// A prefix may end inside the rune; FullRune is intentionally unnecessary.
	lead := buf[i]
	width := 0
	switch {
	case lead >= 0xc2 && lead <= 0xdf:
		width = 2
	case lead >= 0xe0 && lead <= 0xef:
		width = 3
	case lead >= 0xf0 && lead <= 0xf4:
		width = 4
	}
	if width > int(bufLen)-1-i {
		// Reject overlong, surrogate and out-of-range prefixes when visible.
		if i+1 < int(bufLen) && (lead == 0xe0 && buf[i+1] < 0xa0 || lead == 0xed && buf[i+1] >= 0xa0 || lead == 0xf0 && buf[i+1] < 0x90 || lead == 0xf4 && buf[i+1] >= 0x90) {
			return off, nil
		}
		return start + int64(i), nil
	}
	return off, nil
}

// NextLineStart scans [off, off+limit) for LF and returns the following byte.
// PrevLineStart scans [off-limit, off) backward and returns the byte after LF;
// at an existing line start this returns off. Offset zero is always a line
// start. Reaching EOF forward without LF is not a new line. A false result
// returns the supplied off; callers can distinguish a scan limit from a hit.
// CR is ordinary content, including the CR in CRLF.
func (o *Overlay) NextLineStart(off, limit int64) (int64, bool, error) {
	return o.lineStart(off, limit, false)
}

func (o *Overlay) PrevLineStart(off, limit int64) (int64, bool, error) {
	return o.lineStart(off, limit, true)
}

func (o *Overlay) lineStart(off, limit int64, backward bool) (int64, bool, error) {
	o.mu.RLock()
	defer o.mu.RUnlock()
	if off < 0 || off > o.length() || limit < 0 {
		return off, false, io.ErrUnexpectedEOF
	}
	var buffer [32 << 10]byte
	if backward {
		end, stop := off, off-min(off, limit)
		for end > stop {
			start := max(stop, end-int64(len(buffer)))
			chunk := buffer[:end-start]
			if _, err := o.readAt(chunk, start); err != nil {
				return off, false, err
			}
			if i := bytes.LastIndexByte(chunk, '\n'); i >= 0 {
				return start + int64(i) + 1, true, nil
			}
			end = start
		}
		if stop == 0 {
			return 0, true, nil
		}
	} else {
		end := off + min(limit, o.length()-off)
		for start := off; start < end; {
			chunk := buffer[:min(int64(len(buffer)), end-start)]
			if _, err := o.readAt(chunk, start); err != nil {
				return off, false, err
			}
			if i := bytes.IndexByte(chunk, '\n'); i >= 0 {
				return start + int64(i) + 1, true, nil
			}
			start += int64(len(chunk))
		}
	}
	return off, false, nil
}

// HistoryStart reports the start of the next undo/redo operation without changing
// history. The UI still performs the operation through ObservedOverlay.
func (o *Overlay) HistoryStart(redo bool) (int64, bool) {
	o.mu.RLock()
	defer o.mu.RUnlock()
	i := o.cursor - 1
	if redo {
		i = o.cursor
	}
	if i < 0 || i >= len(o.history) {
		return 0, false
	}
	return o.history[i].start, true
}
