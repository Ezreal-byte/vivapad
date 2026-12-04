package document

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDocumentOverlaySaveAsUpdatesPathAndRebases(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "source.log")
	if err := os.WriteFile(srcPath, []byte("line1\nline2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := OpenLarge(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()

	for !doc.LargeProgress().Done {
	}
	if err := doc.EnableOverlayEdit(); err != nil {
		t.Fatal(err)
	}
	if err := doc.Overlay().Insert(0, []byte("line0\n")); err != nil {
		t.Fatal(err)
	}

	destPath := filepath.Join(dir, "saved-as.log")
	job, err := doc.BeginOverlaySaveAs(destPath)
	if err != nil {
		t.Fatal(err)
	}
	job.Run(context.Background())
	if err := doc.FinishOverlaySave(job); err != nil {
		t.Fatal(err)
	}
	if doc.Path != destPath || doc.Name != "saved-as.log" || doc.Dirty() {
		t.Fatalf("doc after SaveAs = path:%q name:%q dirty:%v", doc.Path, doc.Name, doc.Dirty())
	}
	got, err := os.ReadFile(destPath)
	if err != nil || string(got) != "line0\nline1\nline2\n" {
		t.Fatalf("dest content = %q err=%v", got, err)
	}
	orig, err := os.ReadFile(srcPath)
	if err != nil || string(orig) != "line1\nline2\n" {
		t.Fatalf("source modified: %q err=%v", orig, err)
	}
}
