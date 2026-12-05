package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"vivapad/internal/shortcuts"
)

func snapshotHasHit(snap app.Snapshot, id gfx.ID) bool {
	for _, hit := range snap.Hits {
		if hit.ID == id {
			return true
		}
	}
	return false
}

func TestEmptyLaunchpadOpensActionsRecentFileAndHidesOnTyping(t *testing.T) {
	state, driver := startDriver(t)
	recentFile := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(recentFile, []byte("# Recent\n"), 0600); err != nil {
		t.Fatal(err)
	}
	state.recentPath = filepath.Join(t.TempDir(), "recent.json")
	state.space.Open(recentFile)
	state.rememberRecent(state.space.Current())
	state.closeTab(0)
	state.invalidator.Invalidate()

	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	snap := driver.Snapshot()
	if !snapshotHasHit(snap, emptyLaunchPrefsID) || !snapshotHasHit(snap, emptyLaunchPaletteID) || !snapshotHasHit(snap, emptyLaunchRecentScope.At(0)) {
		t.Fatalf("expected empty launchpad actions and recent file hits (docs=%d soleBlank=%t recent=%d focused=%v)",
			len(state.space.Documents), state.space.IsSoleBlankUntitled(), len(state.recentEntries), snap.Focused)
	}
	if err := headless.CheckLayout(snap); len(err) > 0 {
		t.Fatalf("empty launchpad layout issues at 1280x800: %v", err)
	}

	if err := driver.Resize(640, 400); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if err := headless.CheckLayout(driver.Snapshot()); len(err) > 0 {
		t.Fatalf("empty launchpad layout issues at 640x400: %v", err)
	}

	// Clicking Preferences opens the Settings modal.
	clickID(t, driver, emptyLaunchPrefsID)
	if !state.preferencesOpen {
		t.Fatal("clicking Preferences on empty launchpad did not open Preferences")
	}
	clickID(t, driver, preferencesCloseID)

	// Clicking Command Palette opens the palette.
	clickID(t, driver, emptyLaunchPaletteID)
	if state.commandPalette == nil || state.commandPalette.mode != shortcuts.CommandPalette {
		t.Fatalf("clicking Command Palette on empty launchpad failed: %+v", state.commandPalette)
	}
	state.closeCommandPalette()
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	// Clicking recent file opens it in the workspace and hides launchpad.
	wantRecent := recentFile
	if resolved, err := filepath.EvalSymlinks(recentFile); err == nil {
		wantRecent = resolved
	}
	clickID(t, driver, emptyLaunchRecentScope.At(0))
	if state.space.Current().Path != recentFile && state.space.Current().Path != wantRecent {
		t.Fatalf("expected recent file %s, got %s", wantRecent, state.space.Current().Path)
	}
	if snapshotHasHit(driver.Snapshot(), emptyLaunchPrefsID) {
		t.Fatal("launchpad remained visible after opening a file")
	}

	// Back to empty sole tab: clicking editorID directly focuses the editor without hitting launchpad tiles,
	// and typing directly inserts text and hides the launchpad.
	state.closeTab(0)
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	clickID(t, driver, editorID)
	if state.preferencesOpen || state.commandPalette != nil || len(state.space.Documents) != 1 {
		t.Fatalf("clicking center of editorID unexpectedly triggered a launchpad action")
	}
	if err := driver.Type("hello"); err != nil {
		t.Fatal(err)
	}
	if state.space.Current().Editor.String() != "hello" {
		t.Fatalf("expected typed text %q, got %q", "hello", state.space.Current().Editor.String())
	}
	if snapshotHasHit(driver.Snapshot(), emptyLaunchPrefsID) {
		t.Fatal("launchpad stayed visible after typing into empty document")
	}
}
