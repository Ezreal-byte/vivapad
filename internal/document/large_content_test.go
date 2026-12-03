package document

import (
	"reflect"
	"testing"

	"vivapad/internal/largefile"
)

func TestOverlayDocumentContentSeam(t *testing.T) {
	doc := overlayDocument(t)
	base := doc.LargeFile()
	want, err := base.Window(1, 10, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, err := doc.LargeWindow(1, 10, 0, 0)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("read-only delegation", err)
	}
	if doc.LargeLineCount() != base.Progress().Lines || doc.LineCount() != base.Progress().Lines || doc.LargeProgress() != base.Progress() {
		t.Fatal("read-only progress changed")
	}
	if err := doc.EnableOverlayEdit(); err != nil {
		t.Fatal(err)
	}
	if err := doc.Overlay().Insert(0, []byte("a\r\nb\n")); err != nil {
		t.Fatal(err)
	}
	if doc.LineCount() != 4 || doc.LargeLineCount() != 4 || doc.LargeContentLen() != 10 || !doc.Dirty() {
		t.Fatalf("count/length/dirty: %d %d %v", doc.LineCount(), doc.LargeContentLen(), doc.Dirty())
	}
	got, err = doc.LargeWindow(1, 10, 0, 0)
	if err != nil || len(got) != 4 || got[2].Text != "base" || got[2].Offset != 5 {
		t.Fatalf("edited window %+v %v", got, err)
	}
	top := 3
	anchor := &largefile.LineAnchor{}
	before := doc.LargeViewProgress(&top, anchor)
	if !doc.Overlay().Undo() {
		t.Fatal("undo")
	}
	after := doc.LargeViewProgress(&top, anchor)
	if after.Revision == before.Revision || top != 1 || doc.Dirty() {
		t.Fatal("undo view")
	}
	if !doc.Overlay().Redo() {
		t.Fatal("redo")
	}
	// Snapshot reads must not take the save worker's exclusive overlay lock.
	job, err := doc.BeginOverlaySave()
	if err != nil {
		t.Fatal(err)
	}
	if doc.LineCount() != 4 || doc.LargeProgress().Lines != 4 || doc.LargeContentLen() != 10 {
		t.Fatal("save snapshot")
	}
	doc.overlaySave = nil // no worker ran, reservation only; fixture cleanup is safe
	_ = job
}
