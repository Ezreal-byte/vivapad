package largefile

import (
	"context"
	"fmt"
	"os"
	"sync"

	"vivapad/internal/overlaylog"
)

// Fingerprint and Record are aliases owned by overlaylog. Dependencies go only
// largefile -> overlaylog, never the reverse. No log I/O happens in largefile.
type Fingerprint = overlaylog.Fingerprint
type Record = overlaylog.Record
type Edit = overlaylog.Record

// ObservedOverlay adds opt-in subscriptions without modifying the existing
// Overlay implementation or behavior. Use this facade for ALL edits/saves;
// direct calls through its embedded Overlay deliberately bypass subscriptions.
// Serialize editing at the caller (normally the UI thread); concurrent edits
// are safe for the underlying Overlay, but callback order is not guaranteed.
type ObservedOverlay struct {
	*Overlay
	observerMu sync.RWMutex
	observer   func(Edit)
	saved      func()
}

func Observe(o *Overlay) *ObservedOverlay { return &ObservedOverlay{Overlay: o} }

// SetObserver runs synchronously on the editing thread AFTER the Overlay lock
// is released. Data is an independent copy. Callbacks may read Overlay state,
// but MUST NOT edit it, and should only enqueue work (never perform log I/O).
func (o *ObservedOverlay) SetObserver(observer func(Edit)) {
	o.observerMu.Lock()
	defer o.observerMu.Unlock()
	o.observer = observer
}
func (o *ObservedOverlay) SetSavedObserver(saved func()) {
	o.observerMu.Lock()
	defer o.observerMu.Unlock()
	o.saved = saved
}
func (o *ObservedOverlay) notify(edit Edit) {
	o.observerMu.RLock()
	observer := o.observer
	o.observerMu.RUnlock()
	if observer != nil {
		edit.Data = append([]byte(nil), edit.Data...)
		observer(edit)
	}
}
func (o *ObservedOverlay) Replace(start, end int64, data []byte) error {
	if err := o.Overlay.Replace(start, end, data); err != nil {
		return err
	}
	if start != end || len(data) != 0 {
		o.notify(Edit{Op: overlaylog.Replace, Start: start, End: end, Data: data})
	}
	return nil
}
func (o *ObservedOverlay) Insert(off int64, data []byte) error { return o.Replace(off, off, data) }
func (o *ObservedOverlay) Delete(start, end int64) error       { return o.Replace(start, end, nil) }
func (o *ObservedOverlay) Undo() bool {
	if !o.Overlay.Undo() {
		return false
	}
	o.notify(Edit{Op: overlaylog.Undo})
	return true
}
func (o *ObservedOverlay) Redo() bool {
	if !o.Overlay.Redo() {
		return false
	}
	o.notify(Edit{Op: overlaylog.Redo})
	return true
}

// Save signals only successful commits, after all Overlay and base work locks
// have been released. The caller enqueues Writer.Remove; this facade does no I/O.
func (o *ObservedOverlay) Save(ctx context.Context) error {
	if err := o.Overlay.Save(ctx); err != nil {
		return err
	}
	o.notifySaved()
	return nil
}

// Rebase notifies only after the new committed base has been verified and all
// engine locks are released. Document saves bypass facade Save and use this
// boundary, avoiding premature journal retirement before base adoption.
func (o *ObservedOverlay) Rebase(base *File) error {
	if err := o.Overlay.Rebase(base); err != nil {
		return err
	}
	o.notifySaved()
	return nil
}

func (o *ObservedOverlay) notifySaved() {
	o.observerMu.RLock()
	saved := o.saved
	o.observerMu.RUnlock()
	if saved != nil {
		saved()
	}
}

// Fingerprint samples the actual caller-owned base handle, not edited bytes or
// a freshly opened path that may already refer to an external replacement.
func (o *Overlay) Fingerprint() (Fingerprint, error) {
	o.mu.RLock()
	defer o.mu.RUnlock()
	if o.base == nil || o.info == nil {
		return Fingerprint{}, ErrChanged
	}
	if !o.base.begin() {
		return Fingerprint{}, os.ErrClosed
	}
	defer o.base.work.Done()
	fp, err := overlaylog.FingerprintFile(o.base.path, o.base.handle)
	if err != nil {
		return Fingerprint{}, err
	}
	current, err := os.Stat(o.base.path)
	if err != nil {
		return Fingerprint{}, err
	}
	if !os.SameFile(o.info, current) || fp.Size != o.info.Size() || fp.ModTime != o.info.ModTime().UnixNano() {
		return Fingerprint{}, ErrChanged
	}
	return fp, nil
}

// Restore is for a fresh Overlay before it is published to other threads.
// It uses the original edit operations and their budgets; on failure the valid
// prefix stays applied, including undo/redo state. It never emits subscriptions,
// even when called through ObservedOverlay. An undone prefix may remain clean.
func (o *Overlay) Restore(recs []Record) error {
	o.mu.RLock()
	fresh := o.serial == 0 && o.cursor == 0 && o.savedDigest == nil
	o.mu.RUnlock()
	if !fresh {
		return fmt.Errorf("restore requires a fresh overlay")
	}
	for i, rec := range recs {
		if i >= overlaylog.MaxRecords {
			return ErrTooManyEdits
		}
		switch rec.Op {
		case overlaylog.Replace:
			if err := o.Replace(rec.Start, rec.End, rec.Data); err != nil {
				return err
			}
		case overlaylog.Undo:
			if rec.Start != 0 || rec.End != 0 || len(rec.Data) != 0 {
				return overlaylog.ErrInvalidRecord
			}
			if !o.Undo() {
				return overlaylog.ErrInvalidRecord
			}
		case overlaylog.Redo:
			if rec.Start != 0 || rec.End != 0 || len(rec.Data) != 0 {
				return overlaylog.ErrInvalidRecord
			}
			if !o.Redo() {
				return overlaylog.ErrInvalidRecord
			}
		default:
			return overlaylog.ErrInvalidRecord
		}
	}
	return nil
}
