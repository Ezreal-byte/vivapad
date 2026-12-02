package document

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"vivapad/internal/largefile"
)

func overlayDocument(t *testing.T) *Document {
	t.Helper()
	path := filepath.Join(t.TempDir(), "overlay.txt")
	if err := os.WriteFile(path, []byte("base\n"), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := openLarge(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = doc.Close() })
	return doc
}

func TestOverlayDocumentDirtyAndSave(t *testing.T) {
	doc := overlayDocument(t)
	if doc.Overlay() != nil || doc.OverlayEditing() || doc.Dirty() || doc.LargeContentLen() != 5 {
		t.Fatal("read-only document acquired editing state")
	}
	if err := doc.Save(""); !errors.Is(err, ErrLargeFileReadOnly) {
		t.Fatal(err)
	}
	if err := doc.EnableOverlayEdit(); err != nil {
		t.Fatal(err)
	}
	overlay, old := doc.Overlay(), doc.LargeFile()
	if err := overlay.Insert(0, []byte("edit ")); err != nil {
		t.Fatal(err)
	}
	if !doc.Dirty() || doc.LargeContentLen() != 10 || doc.Editor.String() != "" {
		t.Fatal("overlay edit did not become dirty independently of text.Editor")
	}
	if !overlay.Undo() || doc.Dirty() || !overlay.Redo() || !doc.Dirty() {
		t.Fatal("undo/redo lost the saved state")
	}
	if err := doc.Save(""); err != nil {
		t.Fatal(err)
	}
	if doc.Dirty() || overlay.Undo() || overlay.Redo() || overlay.AddedBytes() != 0 || doc.LargeFile() == old {
		t.Fatal("successful save did not rebase and clear history")
	}
	if _, err := old.Window(1, 1, 0, 0); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("old base leaked: %v", err)
	}
	assertOverlayDisk(t, doc.Path, "edit base\n")
	if err := overlay.Insert(0, []byte("again ")); err != nil {
		t.Fatal(err)
	}
	if !doc.Dirty() || !overlay.Undo() || doc.Dirty() {
		t.Fatal("undo to rebased save point is not clean")
	}
	if !overlay.Redo() {
		t.Fatal("redo")
	}
	if err := doc.SaveWithPermission("", func(string, []byte, []byte) error { t.Fatal("privileged save invoked"); return nil }); err != nil {
		t.Fatal(err)
	}
	assertOverlayDisk(t, doc.Path, "again edit base\n")
}

func assertOverlayDisk(t *testing.T, path, want string) {
	t.Helper()
	file, err := largefile.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	buf := make([]byte, len(want))
	overlay := largefile.NewOverlay(file)
	if n, err := overlay.ReadAt(buf, 0); err != nil || n != len(want) || string(buf) != want || overlay.Len() != int64(len(want)) {
		t.Fatalf("saved content = %q (%d), %v; want %q", buf, n, err, want)
	}
}

func TestOverlayDocumentGuards(t *testing.T) {
	doc := overlayDocument(t)
	if err := doc.EnableOverlayEdit(); err != nil {
		t.Fatal(err)
	}
	if err := doc.EnableOverlayEdit(); err != nil {
		t.Fatal(err)
	}
	if err := doc.Overlay().Insert(0, []byte("draft ")); err != nil {
		t.Fatal(err)
	}
	for name, action := range map[string]func() error{
		"save as":         func() error { return doc.Save(filepath.Join(filepath.Dir(doc.Path), "other.txt")) },
		"copy":            func() error { return doc.SaveCopy(doc.Path + ".copy") },
		"rename":          func() error { _, err := doc.PrepareRename(doc.Path + ".rename"); return err },
		"convert":         func() error { return doc.ValidateFormatConversion(UTF8BOM, nil) },
		"replace":         func() error { _, err := doc.ReplaceAllWith("base", "lost", SearchOptions{}); return err },
		"replace current": func() error { _, err := doc.ReplaceCurrentWith("base", "lost", SearchOptions{}); return err },
	} {
		t.Run(name, func(t *testing.T) {
			if err := action(); !errors.Is(err, ErrLargeFileReadOnly) {
				t.Fatalf("guard: %v", err)
			}
		})
	}
	if !doc.Dirty() {
		t.Fatal("guard discarded edits")
	}
	assertOverlayDisk(t, doc.Path, "base\n")
	if err := New("small").EnableOverlayEdit(); err == nil {
		t.Fatal("enabled a regular document")
	}
}

func TestOverlayDocumentCanceledSave(t *testing.T) {
	doc := overlayDocument(t)
	if err := doc.EnableOverlayEdit(); err != nil {
		t.Fatal(err)
	}
	if err := doc.Overlay().Insert(0, []byte("draft ")); err != nil {
		t.Fatal(err)
	}
	job, err := doc.BeginOverlaySave()
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Dirty() || !doc.OverlaySaving() {
		t.Fatal("pending save hid dirty state")
	}
	if _, err := doc.BeginOverlaySave(); !errors.Is(err, ErrOverlaySaveInProgress) {
		t.Fatal(err)
	}
	if err := doc.EnableOverlayEdit(); !errors.Is(err, ErrOverlaySaveInProgress) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	job.Run(ctx)
	if err := doc.FinishOverlaySave(job); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if !doc.Dirty() || doc.OverlaySaving() {
		t.Fatal("cancel lost draft or left saving set")
	}
	assertOverlayDisk(t, doc.Path, "base\n")
}

func TestOverlayDocumentChangedSource(t *testing.T) {
	doc := overlayDocument(t)
	if err := doc.EnableOverlayEdit(); err != nil {
		t.Fatal(err)
	}
	if err := doc.Overlay().Insert(0, []byte("draft ")); err != nil {
		t.Fatal(err)
	}
	// Append through another handle; never rename/remove an open Windows file.
	f, err := os.OpenFile(doc.Path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := f.WriteString("external\n")
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatalf("append: %v, %v", writeErr, closeErr)
	}
	if err := doc.Save(""); !errors.Is(err, largefile.ErrChanged) {
		t.Fatal(err)
	}
	if !doc.Dirty() {
		t.Fatal("refusal cleared dirty state")
	}
	assertOverlayDisk(t, doc.Path, "base\nexternal\n")
}

func TestOverlayDocumentReopenFailureRetainsDraft(t *testing.T) {
	doc := overlayDocument(t)
	if err := doc.EnableOverlayEdit(); err != nil {
		t.Fatal(err)
	}
	if err := doc.Overlay().Insert(0, []byte("draft ")); err != nil {
		t.Fatal(err)
	}
	job, err := doc.BeginOverlaySave()
	if err != nil {
		t.Fatal(err)
	}
	// Simulate reopening failing after the commit, without touching an open
	// file's directory entry (which would be invalid on Windows).
	job.path = filepath.Join(t.TempDir(), "missing.txt")
	job.Run(context.Background())
	if err := doc.FinishOverlaySave(job); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if !doc.Dirty() || doc.Overlay().AddedBytes() == 0 {
		t.Fatal("reopen failure lost draft")
	}
	assertOverlayDisk(t, doc.Path, "draft base\n")
	// A retry adopts the committed file, rather than resaving the retired base.
	if err := doc.Save(""); err != nil {
		t.Fatal(err)
	}
	if doc.Dirty() || doc.Overlay().Undo() {
		t.Fatal("rebase retry did not clean save point")
	}
}
