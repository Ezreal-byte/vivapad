package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
)

func largeReplaceFixture(t *testing.T) (*model, string) {
	t.Helper()
	threshold := document.LargeFileThreshold
	document.LargeFileThreshold = 128
	t.Cleanup(func() { document.LargeFileThreshold = threshold })
	path := filepath.Join(t.TempDir(), "server.log")
	if err := os.WriteFile(path, []byte(strings.Repeat("alpha beta\r\n", 24)), 0600); err != nil {
		t.Fatal(err)
	}
	state := newModelWithFiles([]string{path})
	if state.space.Current().LargeFile() == nil {
		t.Fatal("test file did not enter large-file mode")
	}
	return state, path
}

func TestLargeReplaceAllConfirmsDirectDiskWriteAndReloadsViewer(t *testing.T) {
	state, path := largeReplaceFixture(t)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	old := state.space.Current()
	state.query.Insert("alpha")
	state.replacement.Insert("omega")
	clickID(t, driver, searchID)
	clickID(t, driver, replaceAllID)
	if !state.largeReplaceConfirmOpen {
		t.Fatal("Replace All wrote without a confirmation")
	}
	var hasScope bool
	for _, label := range driver.Snapshot().Texts {
		if strings.Contains(label.Value, "alpha -> omega") {
			hasScope = true
		}
	}
	if !hasScope {
		t.Fatal("confirmation did not show the replacement expression")
	}
	before, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(before), "omega") {
		t.Fatalf("confirmation already changed disk: %v", err)
	}
	clickID(t, driver, largeReplaceConfirmID)
	waitMonitorState(t, driver, func() bool { return !state.largeReplaceConfirmOpen && state.largeReplace == nil })
	after, err := os.ReadFile(path)
	if err != nil || string(after) != strings.Repeat("omega beta\r\n", 24) {
		t.Fatalf("large replacement lost source bytes: %q, %v", after, err)
	}
	if state.space.Current() == old || state.space.Current().LargeFile() == nil {
		t.Fatal("successful replacement kept the old file window")
	}
}

func TestLargeReplaceCancelAndExplicitReadOnlyLeaveFileIntact(t *testing.T) {
	state, path := largeReplaceFixture(t)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	state.query.Insert("alpha")
	state.replacement.Insert("omega")
	clickID(t, driver, searchID)
	clickID(t, driver, replaceAllID)
	clickID(t, driver, largeReplaceCancelID)
	if state.largeReplaceConfirmOpen {
		t.Fatal("cancel left the confirmation open")
	}
	state.readOnly[state.space.Current()] = true
	clickID(t, driver, replaceAllID)
	if state.largeReplaceConfirmOpen {
		t.Fatal("explicit read-only setting allowed disk replacement")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != strings.Repeat("alpha beta\r\n", 24) {
		t.Fatalf("cancel or read-only changed disk: %q, %v", data, err)
	}
}

func TestLargeReplaceFilesystemReadOnlyDoesNotOpenConfirmation(t *testing.T) {
	state, path := largeReplaceFixture(t)
	if err := os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	state.query.Insert("alpha")
	state.replacement.Insert("omega")
	state.prepareLargeReplace(false)
	if state.largeReplaceConfirmOpen || !strings.Contains(state.notice, "read-only") {
		t.Fatalf("read-only source opened replacement confirmation: open=%v notice=%q", state.largeReplaceConfirmOpen, state.notice)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != strings.Repeat("alpha beta\r\n", 24) {
		t.Fatalf("read-only source changed: %q, %v", data, err)
	}
}

func TestLargeReplaceOneCommitsOnlyCurrentMatch(t *testing.T) {
	state, path := largeReplaceFixture(t)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	state.query.Insert("alpha")
	state.replacement.Insert("omega")
	clickID(t, driver, searchID)
	clickID(t, driver, findNextID)
	doc := state.space.Current()
	waitMonitorState(t, driver, func() bool { return state.largeView(doc, 0).selectedText() == "alpha" })
	clickID(t, driver, replaceID)
	if !state.largeReplaceConfirmOpen {
		t.Fatal("single large replacement skipped confirmation")
	}
	clickID(t, driver, largeReplaceConfirmID)
	waitMonitorState(t, driver, func() bool { return !state.largeReplaceConfirmOpen && state.largeReplace == nil })
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "omega beta\r\n"+strings.Repeat("alpha beta\r\n", 23) {
		t.Fatalf("single replacement changed the wrong matches: %q, %v", data, err)
	}
}

func TestReplaceOpenDoesNotSkipLargeFiles(t *testing.T) {
	state, path := largeReplaceFixture(t)
	state.query.Insert("alpha")
	state.replacement.Insert("omega")
	state.replaceAllOpenDocuments()
	if !strings.Contains(state.notice, "large file") {
		t.Fatalf("Replace Open silently skipped large file: %q", state.notice)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != strings.Repeat("alpha beta\r\n", 24) {
		t.Fatalf("Replace Open modified a large file without confirmation: %q, %v", data, err)
	}
}

func TestLargeReplaceConfirmationBlocksUnderlyingSearchInput(t *testing.T) {
	state, path := largeReplaceFixture(t)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	state.query.Insert("alpha")
	state.replacement.Insert("omega")
	clickID(t, driver, searchID)
	clickID(t, driver, queryID)
	clickID(t, driver, replaceAllID)
	if err := driver.Type("unsafe"); err != nil && !strings.Contains(err.Error(), "no focused text field") {
		t.Fatal(err)
	}
	if state.query.String() != "alpha" || state.largeReplace == nil || state.largeReplace.query != "alpha" {
		t.Fatalf("confirmation allowed its search to change: %q", state.query.String())
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if state.largeReplaceConfirmOpen {
		t.Fatal("Escape did not cancel the disk-write confirmation")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != strings.Repeat("alpha beta\r\n", 24) {
		t.Fatalf("confirmation cancel changed disk: %q, %v", data, err)
	}
}

func TestLargeReplaceRejectsOpenHardlinkAlias(t *testing.T) {
	state, path := largeReplaceFixture(t)
	alias := filepath.Join(filepath.Dir(path), "same-file.log")
	if err := os.Link(path, alias); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	if !state.openDocumentPaths([]string{alias}) {
		t.Fatal(state.notice)
	}
	state.space.Select(0)
	state.query.Insert("alpha")
	state.replacement.Insert("omega")
	state.prepareLargeReplace(false)
	if state.largeReplaceConfirmOpen || !strings.Contains(state.notice, "other paths") {
		t.Fatalf("same source was opened by an alias: confirm=%t notice=%q", state.largeReplaceConfirmOpen, state.notice)
	}
}

func TestLargeReplaceAfterMonitoredAppendExplainsReload(t *testing.T) {
	state, path := largeReplaceFixture(t)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	state.query.Insert("alpha")
	state.replacement.Insert("omega")
	state.prepareLargeReplace(false)
	if !state.largeReplaceConfirmOpen {
		t.Fatal("replace confirmation did not open")
	}
	output, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := output.WriteString("external\n")
	if err := errors.Join(writeErr, output.Close()); err != nil {
		t.Fatal(err)
	}
	if _, err := state.space.Current().LargeFile().Refresh(); err != nil {
		t.Fatal(err)
	}
	state.startLargeReplaceApply()
	waitMonitorState(t, driver, func() bool { return state.largeReplace == nil })
	if state.notice != "Large file changed on disk; reload from disk and try again" {
		t.Fatalf("failure did not explain reload: %q", state.notice)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != strings.Repeat("alpha beta\r\n", 24)+"external\n" {
		t.Fatalf("external append was lost: %v", err)
	}
}
