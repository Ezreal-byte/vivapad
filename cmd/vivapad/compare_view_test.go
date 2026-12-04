package main

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
)

func TestCompareOptionsHunkApplyAndClipboard(t *testing.T) {
	state, driver := startDriver(t)
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	leftDoc := state.space.Current()
	leftDoc.Editor.Insert("line1\n  ALPHA\nline3\n")
	rightDoc := state.space.NewDocument()
	state.showInActivePane(rightDoc)
	rightDoc.Editor.Insert("line1\nalpha\nmodified\n")

	// Start comparison via tab right-click "Compare with Active Tab".
	leftHitID := tabScope.At(state.tabHitIndex(leftDoc))
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	snap := driver.Snapshot()
	var leftTabRect gfx.Rect
	found := false
	for _, h := range snap.Hits {
		if h.ID == leftHitID {
			leftTabRect = h.Bounds
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing hit for left tab %v", leftHitID)
	}
	if err := driver.ClickButton(leftTabRect.X+20, leftTabRect.Y+leftTabRect.Height/2, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if !state.tabContext.state.IsOpen() {
		t.Fatal("expected tab context menu to open on secondary click")
	}
	clickID(t, driver, tabContextItems.At(0))
	if state.comparison == nil || !state.splitEnabled {
		t.Fatalf("expected active comparison after tab context compare, notice=%q", state.notice)
	}
	if got := len(state.comparison.result.Hunks); got != 1 {
		t.Fatalf("initial hunks = %d, want 1", got)
	}

	// Step to hunk and apply Left -> Right, then Undo.
	clickID(t, driver, compareNextID)
	if state.comparison.current != 0 {
		t.Fatalf("current hunk = %d, want 0", state.comparison.current)
	}
	clickID(t, driver, compareApplyRightID)
	if got := rightDoc.Editor.String(); got != "line1\n  ALPHA\nline3\n" {
		t.Fatalf("after Apply Right = %q", got)
	}
	if !rightDoc.Editor.Undo() {
		t.Fatal("expected single-step Undo after Apply Right")
	}
	if got := rightDoc.Editor.String(); got != "line1\nalpha\nmodified\n" {
		t.Fatalf("after Undo = %q", got)
	}
	state.comparison.forceRefresh = true
	state.comparison.refresh()

	// Test Ignore Whitespace & Ignore Case options isolate only line3 vs modified.
	rightDoc.Editor.SetSelection(text.Range{Start: 0, End: rightDoc.Editor.RuneCount()})
	rightDoc.Editor.Insert("line1\nalpha\nline3\n")
	state.comparison.refresh()
	if len(state.comparison.result.Hunks) != 1 {
		t.Fatalf("expected 1 diff before ignore toggles, got %d", len(state.comparison.result.Hunks))
	}
	clickID(t, driver, compareSpaceID)
	clickID(t, driver, compareCaseID)
	if len(state.comparison.result.Hunks) != 0 {
		t.Fatalf("expected 0 diffs with Space+Case ignored, got %v", state.comparison.result.Hunks)
	}

	// Layout check in zh-CN while compare bar is visible.
	state.chineseUI = true
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) != 0 {
		t.Fatalf("compare zh-CN layout problems: %+v", problems)
	}

	clickID(t, driver, compareCloseID)
	if state.comparison != nil {
		t.Fatal("expected compareCloseID to exit comparison")
	}

	// Compare with Clipboard.
	origClip := readCompareClipboard
	readCompareClipboard = func() (string, error) {
		return "line1\r\nalpha\r\nclipboard\r\n", nil
	}
	defer func() { readCompareClipboard = origClip }()
	state.command(compareClipboardCommand)
	if state.comparison == nil || !state.comparison.clipboard {
		t.Fatalf("expected active clipboard comparison, notice=%q", state.notice)
	}
	if len(state.comparison.result.Hunks) != 1 {
		t.Fatalf("clipboard compare hunks = %d, want 1", len(state.comparison.result.Hunks))
	}
}
