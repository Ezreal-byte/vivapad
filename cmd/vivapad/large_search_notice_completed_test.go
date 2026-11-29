package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
)

func TestCompletedLargeSearchNoticeBelongsToSourceTab(t *testing.T) {
	state, _ := largeReplaceFixture(t)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	first := state.space.Current()
	state.query.Insert("missing")
	clickID(t, driver, searchID)
	clickID(t, driver, findNextID)
	waitMonitorState(t, driver, func() bool { return state.largeSearch == nil && state.notice == "Text not found" })
	secondPath := filepath.Join(t.TempDir(), "second.txt")
	if err := os.WriteFile(secondPath, []byte("different document\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if !state.openDocumentPaths([]string{secondPath}) {
		t.Fatal(state.notice)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	for _, label := range driver.Snapshot().Labels {
		if strings.Contains(label.Value, "Text not found") {
			t.Fatal("previous tab's completed search notice leaked into the new tab")
		}
	}
	state.space.Select(state.documentIndex(first))
	state.showInActivePane(first)
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, label := range driver.Snapshot().Labels {
		found = found || strings.Contains(label.Value, "Text not found")
	}
	if !found {
		t.Fatal("source tab lost its completed search notice")
	}
	state.space.Select(state.documentIndex(state.space.Documents[len(state.space.Documents)-1]))
	state.showInActivePane(state.space.Current())
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	clickID(t, driver, findNextID)
	if state.notice != "Text not found" {
		t.Fatalf("new tab did not report its own search failure: %q", state.notice)
	}
	found = false
	for _, label := range driver.Snapshot().Labels {
		found = found || strings.Contains(label.Value, "Text not found")
	}
	if !found {
		t.Fatal("old source marker suppressed the new tab's own search notice")
	}
}
