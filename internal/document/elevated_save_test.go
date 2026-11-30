package document

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveWithPermissionFallbackPreservesDocumentState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "protected.txt")
	if err := os.WriteFile(path, []byte("before"), 0644); err != nil {
		t.Fatal(err)
	}
	doc, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	doc.Editor.Insert("after ")
	called := 0
	writer := func(string, []byte) error { return os.ErrPermission }
	fallback := func(target string, original, updated []byte) error {
		called++
		if target != doc.Path || string(original) != "before" || string(updated) != "after before" {
			t.Fatalf("unexpected privileged request: %q, %q, %q", target, original, updated)
		}
		return errors.New("authorization canceled")
	}
	if err := doc.saveWithPermission("", writer, fallback); err == nil || !doc.Dirty() || called != 1 {
		t.Fatalf("canceled save: %v, dirty=%v, calls=%d", err, doc.Dirty(), called)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "before" {
		t.Fatalf("disk changed: %q %v", data, err)
	}
	if err := doc.saveWithPermission("", writer, func(target string, original, updated []byte) error {
		return os.WriteFile(target, updated, 0644)
	}); err != nil || doc.Dirty() || doc.Editor.String() != "after before" {
		t.Fatalf("authorized save: %v, dirty=%v", err, doc.Dirty())
	}
}

func TestSaveWithPermissionRejectsReadOnlyAndStaleFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "protected.txt")
	if err := os.WriteFile(path, []byte("before"), 0644); err != nil {
		t.Fatal(err)
	}
	doc, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	doc.Editor.Insert("draft ")
	called := 0
	fallback := func(string, []byte, []byte) error { called++; return nil }
	writer := func(string, []byte) error { return os.ErrPermission }
	if err := os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	if err := doc.saveWithPermission("", writer, fallback); !errors.Is(err, os.ErrPermission) || called != 0 {
		t.Fatalf("read-only save: %v, calls=%d", err, called)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("external"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := doc.saveWithPermission("", writer, fallback); err == nil || called != 0 || !doc.Dirty() {
		t.Fatalf("stale save: %v, calls=%d", err, called)
	}
}
