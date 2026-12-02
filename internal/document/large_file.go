package document

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/vivaui/viva/text"
	"vivapad/internal/largefile"
)

var (
	LightweightThreshold     int64 = 16 << 20
	LargeFileThreshold       int64 = 64 << 20
	ErrLargeFileReadOnly           = errors.New("Large File (Read-Only): editing and saving are unavailable")
	ErrOverlaySaveInProgress       = errors.New("large-file save is already in progress")
)

// OpenLarge opens a recovery base in large-file mode regardless of its size.
func OpenLarge(path string) (*Document, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	return openLarge(absolute, nil)
}

func openLarge(path string, selected *Encoding) (*Document, error) {
	if selected != nil {
		return nil, fmt.Errorf("Large File (Read-Only): open without an explicit legacy encoding to use the UTF-8 viewer")
	}
	file, err := largefile.Open(path)
	if err != nil {
		return nil, err
	}
	return &Document{
		Path: path, Name: filepath.Base(path), Editor: text.NewEditor(""), large: file,
		newline: "\n", savedNewline: "\n",
	}, nil
}

func (doc *Document) Lightweight() bool { return doc.lightweight }

func (doc *Document) LargeFile() *largefile.File { return doc.large }

// EnableOverlayEdit is the sole opt-in switch. It never changes the viewer's
// sparse line index or text.Editor. The application must first stop monitoring
// and obtain confirmation; viewport editing is a separate integration step.
func (doc *Document) EnableOverlayEdit() error {
	return doc.EnableOverlayEditObserved(nil)
}

// EnableOverlayEditObserved publishes the editing facade only after setup has
// secured recovery. A setup failure leaves the document in read-only mode.
func (doc *Document) EnableOverlayEditObserved(setup func(*largefile.ObservedOverlay) error) error {
	if doc.OverlaySaving() {
		return ErrOverlaySaveInProgress
	}
	if doc.large == nil {
		return ErrLargeFileReadOnly
	}
	if doc.overlay == nil {
		observed := largefile.Observe(largefile.NewOverlay(doc.large))
		if setup != nil {
			if err := setup(observed); err != nil {
				return err
			}
		}
		doc.overlay = observed
	}
	return nil
}

func (doc *Document) Overlay() *largefile.ObservedOverlay { return doc.overlay }
func (doc *Document) OverlayEditing() bool                { return doc.overlay != nil }
func (doc *Document) OverlaySaving() bool                 { return doc.overlaySave != nil }

func (doc *Document) LargeContentLen() int64 {
	if doc.overlaySave != nil {
		return doc.overlaySave.length
	}
	if doc.overlay != nil {
		return doc.overlay.Len()
	}
	if doc.large != nil {
		return doc.large.Progress().Size
	}
	return 0
}

// OverlaySave separates background I/O from the UI-owned Document handle swap.
// Begin/Finish, like other Document mutations, belong to the owning/UI thread.
// Call Run exactly once in a worker, then Finish after receiving its completion.
// While pending, Dirty/length use snapshots so painting never waits on Save's
// exclusive overlay lock. Callers must not edit the overlay until Finish.
type OverlaySave struct {
	doc     *Document
	overlay *largefile.ObservedOverlay
	base    *largefile.File
	next    *largefile.File
	path    string
	dirty   bool
	length  int64
	written bool
	done    bool
	err     error
}

func (doc *Document) BeginOverlaySave() (*OverlaySave, error) {
	if doc.OverlaySaving() {
		return nil, ErrOverlaySaveInProgress
	}
	if doc.large == nil || doc.overlay == nil {
		return nil, ErrLargeFileReadOnly
	}
	job := &OverlaySave{doc: doc, overlay: doc.overlay, base: doc.large, path: doc.Path,
		dirty: doc.Dirty(), length: doc.overlay.Len(), written: doc.overlayRebasePending}
	doc.overlaySave = job
	return job, nil
}

func (job *OverlaySave) Run(ctx context.Context) {
	defer func() { job.done = true }()
	if !job.written {
		if job.err = job.overlay.Overlay.Save(ctx); job.err != nil {
			return
		}
		job.written = true
	}
	// Once committed, finish adoption even if cancellation arrived after the
	// atomic replacement. A committed save must never be reported as canceled.
	job.next, job.err = largefile.Open(job.path)
	if job.err == nil {
		job.err = job.overlay.Rebase(job.next)
	}
	if job.err != nil && job.next != nil {
		_ = job.next.Close()
		job.next = nil
	}
}

func (doc *Document) FinishOverlaySave(job *OverlaySave) error {
	if job == nil || doc.overlaySave != job || job.doc != doc || !job.done {
		return errors.New("large-file save has not completed")
	}
	doc.overlaySave = nil
	doc.overlayRebasePending = job.written && job.err != nil
	if job.err != nil {
		return job.err
	}
	doc.large = job.next
	doc.recovered = false
	// Rebase verified the new handle's size, identity and digest and refreshed
	// its info. Close the old base only after adoption, using the existing
	// Windows commitReplacement implementation for open-handle replacement.
	_ = job.base.Close()
	return nil
}

func (doc *Document) saveOverlay(path string) error {
	if doc.overlay == nil {
		return ErrLargeFileReadOnly
	}
	if path != "" {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		if absolute != doc.Path {
			return ErrLargeFileReadOnly
		}
	}
	job, err := doc.BeginOverlaySave()
	if err != nil {
		return err
	}
	job.Run(context.Background())
	return doc.FinishOverlaySave(job)
}

func (doc *Document) Close() error {
	if doc.OverlaySaving() {
		return ErrOverlaySaveInProgress
	}
	if doc.large != nil {
		return doc.large.Close()
	}
	return nil
}
