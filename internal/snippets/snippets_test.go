package snippets

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExpandPlaceholdersAndCaretMarker(t *testing.T) {
	now := time.Date(2026, 12, 5, 8, 30, 45, 0, time.Local)
	out, caret := Expand("file=${FILENAME} date=${DATE} time=${TIME} sel=${SELECTION}|$0|clip=${CLIPBOARD}", Vars{
		Now:       now,
		Filename:  "main.go",
		Selection: "alpha",
		Clipboard: "beta",
	})
	want := "file=main.go date=2026-12-05 time=08:30:45 sel=alpha||clip=beta"
	if out != want {
		t.Fatalf("Expand = %q, want %q", out, want)
	}
	if out[caret:] != "|clip=beta" {
		t.Fatalf("caret offset %d points to %q, want %q", caret, out[caret:], "|clip=beta")
	}
}

func TestLoadAndSaveSnippetsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snippets.json")
	initial, err := Load(path)
	if err != nil || len(initial) < 6 {
		t.Fatalf("Load initial = %d, err=%v", len(initial), err)
	}
	custom := append(initial, Snippet{
		ID:     "custom-todo",
		Name:   "TODO Comment",
		Prefix: "todo",
		Body:   "// TODO(${DATE}): $0",
	})
	if err := Save(path, custom); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(path)
	if err != nil || len(reloaded) != len(custom) {
		t.Fatalf("reloaded len=%d want %d, err=%v", len(reloaded), len(custom), err)
	}
	last := reloaded[len(reloaded)-1]
	if last.ID != "custom-todo" || !strings.Contains(last.Body, "TODO") {
		t.Fatalf("custom snippet mismatch: %+v", last)
	}
}
