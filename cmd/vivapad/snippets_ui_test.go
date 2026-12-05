package main

import (
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
)

func TestSnippetsCreateFilterInsertAndUndo(t *testing.T) {
	dir := t.TempDir()
	sessionPath := filepath.Join(dir, "session.json")
	state := newStartupModel(nil, sessionPath)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	state.chineseUI = true

	doc := state.space.Current()
	doc.Name = "handler.go"

	state.command(snippetsCommand)
	if state.snippetsUI == nil || !state.snippetsUI.open {
		t.Fatal("snippets dialog did not open")
	}
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) != 0 {
		t.Fatalf("snippets dialog layout problems: %+v", problems)
	}

	// Create custom snippet using ${FILENAME} and $0.
	clickID(t, driver, snippetsNewBtnID)
	state.snippetsUI.newName = text.NewEditor("File Tag")
	state.snippetsUI.newPrefix = text.NewEditor("ftag")
	state.snippetsUI.newBody = text.NewEditor("// file=${FILENAME}: $0ok")
	clickID(t, driver, snippetsSaveNewID)

	// Filter to custom snippet and insert.
	state.snippetsUI.filter = text.NewEditor("ftag")
	clickID(t, driver, snippetsInsertID)

	if state.snippetsUI.open {
		t.Fatal("Insert Snippet should close dialog")
	}
	got := doc.Editor.String()
	if got != "// file=handler.go: ok" {
		t.Fatalf("inserted snippet = %q", got)
	}
	// Caret should be right before "ok".
	caretOff := doc.Editor.ByteOffset(doc.Editor.Caret())
	if got[caretOff:] != "ok" {
		t.Fatalf("caret tail = %q, want ok", got[caretOff:])
	}

	// Single-step Undo removes the snippet cleanly.
	doc.Editor.Undo()
	if doc.Editor.String() != "" {
		t.Fatalf("Undo did not clear snippet: %q", doc.Editor.String())
	}
}
