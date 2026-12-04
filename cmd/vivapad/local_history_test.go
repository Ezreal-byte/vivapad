package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
)

func TestLocalHistorySaveAndRestoreUndoable(t *testing.T) {
	dir := t.TempDir()
	sessionPath := filepath.Join(dir, "session.json")
	state := newStartupModel(nil, sessionPath)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	state.chineseUI = true

	targetPath := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(targetPath, []byte("initial"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := state.space.Open(targetPath); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	state.showInActivePane(doc)

	// Record first snapshot on save
	if err := replaceDocumentText(doc, "version one content"); err != nil {
		t.Fatal(err)
	}
	if !state.save(state.documentIndex(doc), false) {
		t.Fatalf("save 1 failed: %s", state.notice)
	}
	// Record second snapshot on save
	if err := replaceDocumentText(doc, "version two content"); err != nil {
		t.Fatal(err)
	}
	if !state.save(state.documentIndex(doc), false) {
		t.Fatalf("save 2 failed: %s", state.notice)
	}

	state.command(localHistoryCommand)
	if state.localHistoryUI == nil || !state.localHistoryUI.open || len(state.localHistoryUI.entries) < 2 {
		t.Fatalf("localHistoryUI = %+v", state.localHistoryUI)
	}
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	// Select older snapshot (version one content) and click Restore Version
	clickID(t, driver, localHistoryRowScope.At(1))
	clickID(t, driver, localHistoryRestoreID)
	if doc.Editor.String() != "version one content" {
		t.Fatalf("restored content = %q, want %q", doc.Editor.String(), "version one content")
	}
	if state.localHistoryUI.open {
		t.Fatal("Restore Version did not close Local History dialog")
	}
	// Verify single-step Undo restores version two content
	doc.Editor.Undo()
	if !strings.Contains(doc.Editor.String(), "version two content") {
		t.Fatalf("Undo after restore = %q", doc.Editor.String())
	}
}
