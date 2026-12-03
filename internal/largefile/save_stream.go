package largefile

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

var (
	ErrInsufficientSpace = errors.New("insufficient space to save large file")
	errDiskSpaceUnknown  = errors.New("free disk space is unavailable on this platform")
	// Test seams are changed only by serial tests, never while a Save is running.
	saveFreeBytes         = freeBytes
	createSaveTemp        = os.CreateTemp
	commitSaveReplacement = commitReplacement
)

const saveSpaceMargin = 1 << 20

// Save streams a stable overlay to a sibling temporary file and uses the same
// source verification and atomic commit as ReplaceAll. It holds the overlay
// lock throughout; concurrent readers/edits wait rather than observe a partial
// save. Cancellation is checked per 128 KiB block and just before commit.
//
// Success marks this undo state clean but retains the caller-owned old handle
// and history. The caller must Open the saved path and Rebase before another
// Save. Failures (including commit errors) remove the draft, retain all edits,
// and leave the target untouched, matching ReplaceAll's cleanup policy.
func (o *Overlay) Save(ctx context.Context) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	file := o.base
	if file == nil || o.info == nil {
		return ErrChanged
	}
	if !file.begin() {
		return os.ErrClosed
	}
	defer file.work.Done()
	if err := file.replaceCanceled(ctx); err != nil {
		return err
	}
	file.mu.RLock()
	stamp, stampErr := file.openedStamp, file.stampErr
	file.mu.RUnlock()
	if stampErr != nil {
		return fmt.Errorf("%w: source change tracking unavailable: %v", ErrChanged, stampErr)
	}
	resolved, err := filepath.EvalSymlinks(file.path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrChanged, err)
	}
	verify := func() error {
		if err := file.verifyReplaceSource(ctx, o.info, o.revision, resolved, stamp); err != nil {
			return err
		}
		// Timestamps can be equal after an external rewrite on coarse-timestamp
		// file systems, so also compare the sampled content with the baseline.
		return o.verifyBaseContentLocked()
	}
	if err := verify(); err != nil {
		return err
	}
	size := o.length()
	available, err := saveFreeBytes(filepath.Dir(file.path))
	if err != nil && !errors.Is(err, errDiskSpaceUnknown) {
		return err
	}
	needed := uint64(size) + saveSpaceMargin
	if err == nil && available < needed {
		return fmt.Errorf("%w: need %d bytes, available %d bytes", ErrInsufficientSpace, needed, available)
	}
	originalDigest, err := file.hashReplaceSource(ctx, o.info.Size())
	if err != nil {
		return err
	}
	if err := verify(); err != nil {
		return err
	}
	temp, err := createSaveTemp(filepath.Dir(file.path), ".vivapad-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	digest := sha256.New()
	output := io.MultiWriter(temp, digest)
	for _, p := range o.pieces {
		if !p.added {
			if err := file.copyReplaceRange(ctx, output, p.off, p.off+p.length); err != nil {
				return err
			}
			continue
		}
		for off, end := p.off, p.off+p.length; off < end; {
			if err := file.replaceCanceled(ctx); err != nil {
				return err
			}
			next := off + min(int64(128<<10), end-off)
			chunk := o.added[off:next]
			if n, err := output.Write(chunk); err != nil {
				return err
			} else if n != len(chunk) {
				return io.ErrShortWrite
			}
			off = next
		}
	}
	if err := temp.Chmod(o.info.Mode().Perm()); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	info, err := temp.Stat()
	if err != nil {
		return err
	}
	if info.Size() != size {
		return io.ErrShortWrite
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := verify(); err != nil {
		return err
	}
	currentDigest, err := file.hashReplaceSource(ctx, o.info.Size())
	if err != nil {
		return err
	}
	if !bytes.Equal(originalDigest, currentDigest) {
		return ErrChanged
	}
	if err := verify(); err != nil {
		return err
	}
	if err := commitSaveReplacement(temp.Name(), file.path); err != nil {
		return err
	}
	o.savedState, o.savedLen, o.savedDigest = o.state, size, digest.Sum(nil)
	return nil
}

// Rebase adopts a newly opened saved file, clearing the append buffer and undo
// history. It does not close either handle: ownership remains with the caller.
// Besides the saved length, the saved hash must match; reopening an unrelated
// equal-length file must not silently discard edits. Edits made after Save
// must be undone to its save point before Rebase can succeed.
func (o *Overlay) Rebase(newBase *File) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if newBase == nil || o.savedDigest == nil || o.state != o.savedState {
		return ErrChanged
	}
	if !newBase.begin() {
		return os.ErrClosed
	}
	defer newBase.work.Done()
	next := NewOverlay(newBase)
	if next.info.Size() != o.savedLen {
		return ErrChanged
	}
	resolved, err := filepath.EvalSymlinks(newBase.path)
	if err != nil {
		return ErrChanged
	}
	newBase.mu.RLock()
	stamp, stampErr := newBase.openedStamp, newBase.stampErr
	newBase.mu.RUnlock()
	if stampErr != nil {
		return ErrChanged
	}
	ctx := context.Background()
	if err := newBase.verifyReplaceSource(ctx, next.info, next.revision, resolved, stamp); err != nil {
		return err
	}
	digest, err := newBase.hashReplaceSource(ctx, o.savedLen)
	if err != nil {
		return err
	}
	if !bytes.Equal(digest, o.savedDigest) {
		return ErrChanged
	}
	if err := newBase.verifyReplaceSource(ctx, next.info, next.revision, resolved, stamp); err != nil {
		return err
	}
	// The committed bytes equal the logical content, so retain the complete
	// overlay index while the newly opened base builds its own index.
	if o.lines != nil {
		o.lines.version++
		clear(o.lines.anchors)
	}
	o.base, o.info, o.revision = next.base, next.info, next.revision
	o.baseline, o.baselineErr = next.baseline, next.baselineErr
	o.pieces, o.ends = next.pieces, next.ends
	o.added, o.history, o.cursor = nil, nil, 0
	o.state, o.serial, o.savedState = 0, 0, 0
	o.version++
	o.savedLen, o.savedDigest = 0, nil
	return nil
}
