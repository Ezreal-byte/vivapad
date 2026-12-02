package hexview

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
)

const (
	MaxEditSize  = 64 << 20
	HistoryLimit = 10000
)

var (
	ErrTooLargeToEdit = errors.New("hexview: files larger than 64 MiB are read-only")
	ErrChangedOnDisk  = errors.New("hexview: file changed on disk; reload or save as another path")
	ErrInvalidNibble  = errors.New("hexview: nibble must be between 0 and 15")
)

type edit struct {
	off                     int64
	before, after           byte
	beforeState, afterState uint64
	nibble                  bool
}

// Buffer holds an independent, fixed-length, concurrent-safe byte editor.
// Bytes returns a copy. Undo/Redo report whether a step was applied. Dirty tracks
// the undo savepoint (ordinary byte edits are separate steps, even if they happen
// to restore identical content). No file handle is retained between operations.
type Buffer struct {
	mu                           sync.Mutex
	path                         string
	info                         os.FileInfo
	data                         []byte
	undo, redo                   []edit
	state, savedState, nextState uint64
	merge                        bool
}

func NewBuffer(path string) (*Buffer, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// Edit the target of an existing symlink; do not replace the symlink itself.
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	f, err := openShared(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, ErrNotRegular
	}
	if info.Size() > MaxEditSize {
		return nil, ErrTooLargeToEdit
	}
	data := make([]byte, int(info.Size()))
	if _, err := io.ReadFull(f, data); err != nil {
		return nil, errors.Join(ErrChangedOnDisk, err)
	}
	after, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !sameVersion(info, after) {
		return nil, ErrChangedOnDisk
	}
	if err := verifyVersion(path, info); err != nil {
		return nil, err
	}
	return &Buffer{path: path, info: info, data: data}, nil
}

func (b *Buffer) Overwrite(off int64, value byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.overwrite(off, value, false)
}

func (b *Buffer) OverwriteNibble(off int64, high bool, value byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if off < 0 || off >= int64(len(b.data)) {
		return ErrInvalidOffset
	}
	if value > 15 {
		return ErrInvalidNibble
	}
	old := b.data[off]
	if high {
		value = old&0x0f | value<<4
	} else {
		value = old&0xf0 | value
	}
	return b.overwrite(off, value, true)
}

func (b *Buffer) overwrite(off int64, value byte, nibble bool) error {
	if off < 0 || off >= int64(len(b.data)) {
		return ErrInvalidOffset
	}
	old := b.data[off]
	if old == value {
		return nil
	}
	b.nextState++
	step := edit{off: off, before: old, after: value, beforeState: b.state, afterState: b.nextState, nibble: nibble}
	if nibble && b.merge && len(b.undo) > 0 && len(b.redo) == 0 {
		last := &b.undo[len(b.undo)-1]
		if last.nibble && last.off == off {
			last.after, last.afterState = value, b.nextState
			b.data[off], b.state = value, b.nextState
			if last.before == value {
				b.state = last.beforeState
				b.undo = b.undo[:len(b.undo)-1]
				b.merge = false
			}
			return nil
		}
	}
	b.undo = append(b.undo, step)
	if len(b.undo) > HistoryLimit {
		copy(b.undo, b.undo[1:])
		b.undo = b.undo[:HistoryLimit]
	}
	b.redo = b.redo[:0]
	b.data[off], b.state, b.merge = value, b.nextState, nibble
	return nil
}

func (b *Buffer) Undo() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.merge = false
	if len(b.undo) == 0 {
		return false
	}
	step := b.undo[len(b.undo)-1]
	b.undo = b.undo[:len(b.undo)-1]
	b.data[step.off], b.state = step.before, step.beforeState
	b.redo = append(b.redo, step)
	return true
}

func (b *Buffer) Redo() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.merge = false
	if len(b.redo) == 0 {
		return false
	}
	step := b.redo[len(b.redo)-1]
	b.redo = b.redo[:len(b.redo)-1]
	b.data[step.off], b.state = step.after, step.afterState
	b.undo = append(b.undo, step)
	return true
}

func (b *Buffer) Dirty() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state != b.savedState
}

func (b *Buffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	result := make([]byte, len(b.data))
	copy(result, b.data)
	return result
}

func (b *Buffer) Save() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.save(b.path, b.info, b.info.Mode())
}

// SaveAs changes the buffer's future Save destination only after success. It
// permits recovery from a changed original file. Existing destination symlinks
// are resolved, and existing destination permissions are preserved.
func (b *Buffer) SaveAs(path string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	full, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(full)
	if err == nil {
		full = resolved
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if full == b.path {
		return b.save(b.path, b.info, b.info.Mode())
	}
	info, err := statShared(full)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	mode := b.info.Mode()
	if info != nil {
		if !info.Mode().IsRegular() {
			return ErrNotRegular
		}
		if os.SameFile(info, b.info) && !sameVersion(info, b.info) {
			return ErrChangedOnDisk
		}
		mode = info.Mode()
	}
	return b.save(full, info, mode)
}

func verifyVersion(path string, expected os.FileInfo) error {
	info, err := statShared(path)
	if expected == nil && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errors.Join(ErrChangedOnDisk, err)
	}
	if expected == nil || !sameVersion(expected, info) {
		return ErrChangedOnDisk
	}
	return nil
}

// File.Stat pins file identity while its handle is open. On Windows os.Stat
// may defer the identity lookup until os.SameFile, possibly after replacement
// or while an incompatible sharing handle is open. Use the shared opener for
// a consistent identity snapshot on every platform.
func statShared(path string) (os.FileInfo, error) {
	f, err := openShared(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Stat()
}

// save checks metadata both before writing and immediately before replacement.
// The final check/rename is not a filesystem compare-and-swap: callers must
// coordinate with simultaneous writers for stronger guarantees. Identity,
// size and mtime are checked; in-place writes preserving all three are invisible.
func (b *Buffer) save(path string, expected os.FileInfo, mode os.FileMode) error {
	if err := verifyVersion(path, expected); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".hexview-*")
	if err != nil {
		return err
	}
	defer func() { _ = tmp.Close(); _ = os.Remove(tmp.Name()) }()
	if n, err := tmp.Write(b.data); err != nil {
		return err
	} else if n != len(b.data) {
		return io.ErrShortWrite
	}
	if err := tmp.Chmod(mode & (os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky)); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// In particular on Windows, final mtime is settled when the writing handle
	// closes. Capture the new baseline afterwards, before the atomic rename.
	info, err := statShared(tmp.Name())
	if err != nil {
		return err
	}
	if err := verifyVersion(path, expected); err != nil {
		return err
	}
	// Never delete the destination first. On Windows a plain os.Rename fails with
	// "Access is denied" while any handle (the hex view's own Source) keeps the
	// destination open, so replaceFile uses POSIX rename semantics there.
	if err := replaceFile(tmp.Name(), path); err != nil {
		return err
	}
	b.path, b.info, b.savedState, b.merge = path, info, b.state, false
	return nil
}

// ReadAt copies only the requested bytes; it never exposes the backing storage.
func (b *Buffer) ReadAt(p []byte, off int64) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if off < 0 {
		return 0, ErrInvalidOffset
	}
	if len(p) == 0 {
		return 0, nil
	}
	if off >= int64(len(b.data)) {
		return 0, io.EOF
	}
	n := copy(p, b.data[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

// Search streams the current edited bytes using the same bounded search as
// Source. Concurrent edits are not a snapshot; callers should cancel on edits.
func (b *Buffer) Search(ctx context.Context, pattern []byte, start int64, backward bool) (int64, bool, error) {
	b.mu.Lock()
	size := int64(len(b.data))
	b.mu.Unlock()
	return searchBytes(ctx, b, size, pattern, start, backward)
}

// Size returns the fixed byte length of this buffer.
func (b *Buffer) Size() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return int64(len(b.data))
}
