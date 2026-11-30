package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestAdministratorMenuIsWindowsOnly(t *testing.T) {
	if got, want := slices.Contains(menuCommands[0], administratorWindowCommand), runtime.GOOS == "windows"; got != want {
		t.Fatalf("administrator menu visible = %v, want %v", got, want)
	}
}

func TestAdministratorWindowKeepsUnsavedDraftAndCurrentWindow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(path, []byte("before"), 0644); err != nil {
		t.Fatal(err)
	}
	state := newModelWithFiles([]string{path})
	doc := state.space.Current()
	doc.Editor.Insert("draft ")
	launched := 0
	state.launchAdministrator = func(string) error { launched++; return nil }
	state.openAsAdministrator()
	if launched != 0 || !doc.Dirty() || !strings.Contains(state.notice, "unsaved") {
		t.Fatalf("dirty restart: launches=%d notice=%q dirty=%v", launched, state.notice, doc.Dirty())
	}
	if err := doc.Save(""); err != nil {
		t.Fatal(err)
	}
	state.openAsAdministrator()
	if launched != 1 || state.space.Current() != doc || doc.Path == "" {
		t.Fatalf("administrator window: launches=%d notice=%q", launched, state.notice)
	}
}
