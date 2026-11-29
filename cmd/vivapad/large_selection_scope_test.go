package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"vivapad/internal/document"
)

func TestLargeSelectAllAndCopyDiscloseLoadedWindow(t *testing.T) {
	threshold := document.LargeFileThreshold
	document.LargeFileThreshold = 128
	t.Cleanup(func() { document.LargeFileThreshold = threshold })
	path := filepath.Join(t.TempDir(), "many-lines.log")
	contents := strings.Repeat("omega beta gamma\n", 800)
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	state := newModelWithFiles([]string{path})
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	view := state.largeView(state.space.Current(), 0)
	if len(view.value) == 0 || len(view.value) >= len(contents) {
		t.Fatalf("fixture does not have a bounded window: %d/%d bytes", len(view.value), len(contents))
	}
	state.command("Select All")
	if view.selectedText() != view.value || state.notice != "Selected loaded large-file window only" {
		t.Fatalf("Select All hid its partial scope: selection=%d/%d notice=%q", len(view.selectedText()), len(view.value), state.notice)
	}
	state.command("Copy")
	if state.notice != "Copied loaded large-file window only" {
		t.Fatalf("Copy hid its partial scope: %q", state.notice)
	}
	if got := driver.Clipboard(); got != view.value {
		t.Fatalf("copied %d bytes, want loaded window %d", len(got), len(view.value))
	}
}

func TestLargeSelectAllAndCopyUseActiveSplitPaneWindow(t *testing.T) {
	threshold := document.LargeFileThreshold
	document.LargeFileThreshold = 128
	t.Cleanup(func() { document.LargeFileThreshold = threshold })
	path := filepath.Join(t.TempDir(), "split.log")
	if err := os.WriteFile(path, []byte(strings.Repeat("omega beta gamma\n", 800)), 0600); err != nil {
		t.Fatal(err)
	}
	state := newModelWithFiles([]string{path})
	doc := state.space.Current()
	state.command("Clone to Other View")
	state.activatePane(1)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	left, right := state.largeView(doc, 0), state.largeView(doc, 1)
	if !state.splitEnabled || state.activePane != 1 || left == right || right.value == "" {
		t.Fatal("split fixture did not load independent pane windows")
	}
	state.command("Select All")
	state.command("Copy")
	if right.selectedText() != right.value || left.selectedText() != "" ||
		state.notice != "Copied loaded large-file window only" || driver.Clipboard() != right.value {
		t.Fatalf("split copy used wrong pane: right=%d/%d left=%d notice=%q", len(right.selectedText()), len(right.value), len(left.selectedText()), state.notice)
	}
}
