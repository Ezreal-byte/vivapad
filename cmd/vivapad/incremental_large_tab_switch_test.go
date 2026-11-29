package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vivapad/internal/document"
)

func TestSwitchToLargeFileClosesIncrementalSearch(t *testing.T) {
	threshold := document.LargeFileThreshold
	document.LargeFileThreshold = 128
	t.Cleanup(func() { document.LargeFileThreshold = threshold })
	path := filepath.Join(t.TempDir(), "large.log")
	if err := os.WriteFile(path, []byte(strings.Repeat("omega\n", 300)), 0600); err != nil {
		t.Fatal(err)
	}
	state, driver := startDriver(t)
	state.chineseUI = true
	state.space.Current().Editor.Insert("omega")
	state.openIncrementalSearch(false)
	state.incrementQuery.Insert("omega")
	state.incrementCount = true
	state.findIncremental(false, false)
	if !state.incrementOpen {
		t.Fatal("incremental fixture was not open")
	}
	if !state.openDocumentPaths([]string{path}) {
		t.Fatal(state.notice)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if state.incrementOpen || state.incrementStatus != "" || state.incrementDocument != nil {
		t.Fatalf("large tab retained incremental UI: open=%t status=%q doc=%v", state.incrementOpen, state.incrementStatus, state.incrementDocument)
	}
	if got := state.statusMessage(state.notice); !strings.Contains(got, "大文件") || !strings.Contains(got, "普通查找") {
		t.Fatalf("large tab did not explain unavailable search: %q", got)
	}
}
