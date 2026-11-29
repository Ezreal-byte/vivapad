package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
	"vivapad/internal/largefile"
)

func TestLargeLineKeyboardCrossesSegmentsAndReachesPhysicalEnd(t *testing.T) {
	previous := document.LargeFileThreshold
	document.LargeFileThreshold = 128
	t.Cleanup(func() { document.LargeFileThreshold = previous })
	value := "A" + strings.Repeat("界", 8192) + "END\n"
	path := filepath.Join(t.TempDir(), "long.txt")
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
	state, driver := startDriver(t)
	if !state.openDocumentPaths([]string{path}) {
		t.Fatal(state.notice)
	}
	doc := state.space.Current()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	view := state.largeView(doc, 0)
	if len(view.lines) == 0 {
		t.Fatal("long line not painted")
	}
	view.caret = view.starts[0] + len(view.lines[0].Text)
	view.anchor = view.caret
	_, beforeColumn, beforeOffset := view.position()
	if beforeOffset >= int64(len(value)-1) {
		t.Fatal("fixture does not cross a display segment")
	}
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyRight})
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	_, column, offset := view.position()
	if offset != beforeOffset+3 || column != beforeColumn+1 {
		t.Fatalf("right over segment: %d:%d, want %d:%d; jump=%v focus=%+v line=%d..%d shown=%d len=%d caret=%d",
			offset, column, beforeOffset+3, beforeColumn+1, view.jump, view.windowFocus,
			view.lines[0].Offset, view.lines[0].EndOffset, view.lines[0].DisplayOffset, len(view.lines[0].Text), view.caret)
	}
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyLeft})
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	_, column, offset = view.position()
	if offset != beforeOffset || column != beforeColumn {
		t.Fatalf("left back across segment: %d:%d, want %d:%d", offset, column, beforeOffset, beforeColumn)
	}
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyEnd})
	waitMonitorState(t, driver, func() bool { return !view.jump && view.windowFocus.Offset == int64(len(value)-1) })
	_, column, offset = view.position()
	if offset != int64(len(value)-1) || column != 8197 {
		t.Fatalf("End: %d:%d, want %d:8197", offset, column, len(value)-1)
	}
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyHome})
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	_, column, offset = view.position()
	if offset != 0 || column != 1 {
		t.Fatalf("Home: %d:%d, want 0:1", offset, column)
	}
}

func TestLargeLineSearchHitStaysInsideFocusedWindow(t *testing.T) {
	previous := document.LargeFileThreshold
	document.LargeFileThreshold = 128
	t.Cleanup(func() { document.LargeFileThreshold = previous })
	prefix := strings.Repeat("x", largefile.MaxLineBytes*3)
	marker := "TAIL_MARKER"
	path := filepath.Join(t.TempDir(), "hit.txt")
	if err := os.WriteFile(path, []byte(prefix+marker+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	state, driver := startDriver(t)
	if !state.openDocumentPaths([]string{path}) {
		t.Fatal(state.notice)
	}
	doc := state.space.Current()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	state.jumpLarge(doc, 1, largefile.Match{Line: 1, Column: len(prefix) + 1, Offset: int64(len(prefix)), End: int64(len(prefix) + len(marker))})
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	view := state.largeView(doc, 0)
	if selected := view.selectedText(); selected != marker {
		t.Fatalf("selected hit = %q", selected)
	}
	if at := strings.Index(view.lines[0].Text, marker); at > largefile.MaxLineBytes/2 {
		t.Fatalf("hit too close to clipped edge: %d/%d", at, len(view.lines[0].Text))
	}
	editor := state.codeEditorForPane(0)
	visibleEnd := false
	for x := float32(0); x < view.bar.X; x += 4 {
		if offset, ok := editor.OffsetAt(gfx.Point{X: x, Y: view.bar.Y + view.rowHeight/2}); ok && offset >= view.caret {
			visibleEnd = true
			break
		}
	}
	if !visibleEnd {
		t.Fatalf("selected hit ends outside viewport: caret=%d scrollX=%g", view.caret, editor.ScrollX())
	}
}

func TestLargeLineSearchKeepsBoundedLongMatchWhole(t *testing.T) {
	previous := document.LargeFileThreshold
	document.LargeFileThreshold = 128
	t.Cleanup(func() { document.LargeFileThreshold = previous })
	prefix := strings.Repeat("x", largefile.MaxLineBytes*3)
	marker := strings.Repeat("M", largefile.MaxLineBytes-64)
	path := filepath.Join(t.TempDir(), "long-hit.txt")
	if err := os.WriteFile(path, []byte(prefix+marker+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	state, driver := startDriver(t)
	if !state.openDocumentPaths([]string{path}) {
		t.Fatal(state.notice)
	}
	doc := state.space.Current()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	state.jumpLarge(doc, 1, largefile.Match{Line: 1, Column: len(prefix) + 1, Offset: int64(len(prefix)), End: int64(len(prefix) + len(marker))})
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if selected := state.largeView(doc, 0).selectedText(); selected != marker {
		t.Fatalf("long hit truncated: selected %d of %d bytes", len(selected), len(marker))
	}
}

func TestLargeLineHorizontalScrollAdvancesPastDisplaySegment(t *testing.T) {
	previous := document.LargeFileThreshold
	document.LargeFileThreshold = 128
	t.Cleanup(func() { document.LargeFileThreshold = previous })
	path := filepath.Join(t.TempDir(), "scroll.txt")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", largefile.MaxLineBytes*4)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	state, driver := startDriver(t)
	if !state.openDocumentPaths([]string{path}) {
		t.Fatal(state.notice)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	view := state.largeView(state.space.Current(), 0)
	editor := state.codeEditorForPane(0)
	editor.SetScrollX(editor.MaxScrollX())
	if err := driver.Scroll(gfx.ScrollEvent{X: view.bar.X - 40, Y: view.bar.Y + view.rowHeight/2, DeltaX: 120, Precise: true}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if view.lines[0].DisplayOffset == 0 {
		t.Fatalf("horizontal scroll stopped at first display segment: scrollX=%g", editor.ScrollX())
	}
	editor.SetScrollX(0)
	if err := driver.Scroll(gfx.ScrollEvent{X: view.bar.X - 40, Y: view.bar.Y + view.rowHeight/2, DeltaX: -120, Precise: true}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if view.lines[0].DisplayOffset != 0 {
		t.Fatalf("horizontal scroll did not return to first display segment: offset=%d", view.lines[0].DisplayOffset)
	}
}

func TestLargeLineSegmentAdvancePreservesVerticalScroll(t *testing.T) {
	previous := document.LargeFileThreshold
	document.LargeFileThreshold = 128
	t.Cleanup(func() { document.LargeFileThreshold = previous })
	const targetLine = 101
	value := strings.Repeat("before\n", targetLine-1) + strings.Repeat("x", largefile.MaxLineBytes*3) + "\n" + strings.Repeat("after\n", 100)
	path := filepath.Join(t.TempDir(), "scroll-position.txt")
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
	state, driver := startDriver(t)
	if !state.openDocumentPaths([]string{path}) {
		t.Fatal(state.notice)
	}
	doc := state.space.Current()
	state.jumpLarge(doc, targetLine, largefile.Match{})
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	view := state.largeView(doc, 0)
	view.move(view.top + 2)
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	index := targetLine - view.loadedTop
	if index < 0 || index >= len(view.lines) {
		t.Fatal("target long line scrolled outside viewport")
	}
	view.caret = view.starts[index] + len(view.lines[index].Text)
	view.anchor = view.caret
	top := view.top
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyRight})
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if view.top != top {
		t.Fatalf("horizontal segment advance moved viewport from top %d to %d", top, view.top)
	}
}
