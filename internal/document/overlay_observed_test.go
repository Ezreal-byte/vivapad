package document

import (
	"context"
	"testing"

	"vivapad/internal/largefile"
	"vivapad/internal/overlaylog"
)

func TestOverlayDocumentObserverFollowsRebase(t *testing.T) {
	doc := overlayDocument(t)
	var edits []overlaylog.Record
	var saved []overlaylog.Fingerprint
	if err := doc.EnableOverlayEditObserved(func(o *largefile.ObservedOverlay) error {
		o.SetObserver(func(rec overlaylog.Record) { edits = append(edits, rec) })
		o.SetSavedObserver(func() {
			fp, err := o.Fingerprint()
			if err != nil {
				t.Fatal("save observer saw stale base", err)
			}
			if o.AddedBytes() != 0 {
				t.Fatal("save observer preceded Rebase")
			}
			saved = append(saved, fp)
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	old, err := doc.Overlay().Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Overlay().Insert(0, []byte("draft")); err != nil {
		t.Fatal(err)
	}
	doc.Overlay().Undo()
	doc.Overlay().Redo()
	if len(edits) != 3 {
		t.Fatalf("unobserved mutations: %+v", edits)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	job, _ := doc.BeginOverlaySave()
	job.Run(ctx)
	if doc.FinishOverlaySave(job) == nil || len(saved) != 0 {
		t.Fatal("failed save retired recovery")
	}
	job, _ = doc.BeginOverlaySave()
	job.Run(context.Background())
	if err := doc.FinishOverlaySave(job); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0] == old || saved[0].Size != 10 {
		t.Fatalf("wrong saved boundary: %+v", saved)
	}
}
