package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func TestTabOverflowPickerFilterSelectCloseAndEscape(t *testing.T) {
	dir := t.TempDir()
	apiDir := filepath.Join(dir, "services", "billing")
	if err := os.MkdirAll(apiDir, 0755); err != nil {
		t.Fatal(err)
	}
	targetFile := filepath.Join(apiDir, "invoice.go")
	if err := os.WriteFile(targetFile, []byte("package billing\n"), 0600); err != nil {
		t.Fatal(err)
	}

	state, driver := startDriver(t)
	if err := driver.Resize(900, 560); err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		doc := state.space.NewDocument()
		doc.Editor.Insert(fmt.Sprintf("tab %d", i))
	}
	if err := state.space.Open(targetFile); err != nil {
		t.Fatal(err)
	}
	targetDoc := state.space.Current()
	state.space.Select(0)
	state.showInActivePane(state.space.Current())
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	clickID(t, driver, tabPickerBtnID)
	if !state.tabPicker.open {
		t.Fatal("tabPicker did not open on tabPickerBtnID click")
	}
	if got := driver.Snapshot().Focused; got != tabPickerInputID {
		t.Fatalf("tabPicker focus = %v, want tabPickerInputID", got)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) > 0 {
		t.Fatalf("tabPicker layout issues: %+v", problems)
	}

	// Filter by parent directory name ("billing") -> isolates invoice.go
	if err := driver.Type("billing"); err != nil {
		t.Fatal(err)
	}
	entries := state.filteredTabPickerEntries()
	if len(entries) != 1 || entries[0].doc != targetDoc {
		t.Fatalf("filtered entries = %+v, want [invoice.go]", entries)
	}

	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if state.tabPicker.open {
		t.Fatal("Enter did not close tabPicker")
	}
	if state.space.Current() != targetDoc {
		t.Fatalf("active doc = %q, want %q", state.space.Current().Name, targetDoc.Name)
	}
	if got := driver.Snapshot().Focused; got != editorID {
		t.Fatalf("focus after Enter = %v, want editorID", got)
	}

	// Reopen via command palette / command name, test Down + inline close + Escape.
	state.command(tabOverflowPickerCommand)
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if !state.tabPicker.open {
		t.Fatal("command did not reopen tabPicker")
	}
	if err := driver.Key(gfx.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	if state.tabPicker.selected != 0 {
		t.Fatalf("selected after KeyDown wrap = %d, want 0", state.tabPicker.selected)
	}
	if err := driver.Key(gfx.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	if state.tabPicker.selected != 1 {
		t.Fatalf("selected after second KeyDown = %d, want 1", state.tabPicker.selected)
	}
	beforeCount := len(state.space.Documents)
	clickID(t, driver, tabPickerCloseScope.At(0))
	if !state.tabPicker.open {
		t.Fatal("closing one non-last tab dismissed tabPicker")
	}
	if len(state.space.Documents) != beforeCount-1 {
		t.Fatalf("tab count = %d, want %d", len(state.space.Documents), beforeCount-1)
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if state.tabPicker.open {
		t.Fatal("Escape did not close tabPicker")
	}
}
