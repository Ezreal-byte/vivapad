package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"vivapad/internal/document"
)

func TestLargeSelectAllAndCopyWholeDocument(t *testing.T) {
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
	clip := selectionClipboard(t, "unchanged")
	state.command("Select All")
	if !view.selectAll || state.notice != state.largeSelectionNotice(state.space.Current()) {
		t.Fatalf("Select All did not select whole document: selection=%d/%d notice=%q", len(view.selectedText()), len(view.value), state.notice)
	}
	state.command("Copy")
	finishSelectionCopy(t, state, driver)
	if !strings.Contains(state.notice, state.tr("Copied entire document", "已复制整个文档")) {
		t.Fatalf("Copy did not disclose whole document: %q", state.notice)
	}
	if got := *clip; got != contents {
		t.Fatalf("copied %d bytes, want whole document %d", len(got), len(contents))
	}
	inputEmptyEditor(t, state.space.Current())
}

func TestLargeSelectAllAndCopyUseActiveSplitPane(t *testing.T) {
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
	clip := selectionClipboard(t, "unchanged")
	state.command("Select All")
	state.command("Copy")
	finishSelectionCopy(t, state, driver)
	if !right.selectAll || left.selectAll || left.selectedText() != "" ||
		!strings.Contains(state.notice, state.tr("Copied entire document", "已复制整个文档")) || *clip != strings.Repeat("omega beta gamma\n", 800) {
		t.Fatalf("split copy used wrong pane: right=%d/%d left=%d notice=%q", len(right.selectedText()), len(right.value), len(left.selectedText()), state.notice)
	}
	inputEmptyEditor(t, state.space.Current())
}
