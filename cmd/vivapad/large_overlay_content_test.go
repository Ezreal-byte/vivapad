package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
	"vivapad/internal/largefile"
)

func TestLargeOverlayContentDriver(t *testing.T) {
	old := document.LargeFileThreshold
	document.LargeFileThreshold = 128
	t.Cleanup(func() { document.LargeFileThreshold = old })
	state, driver := startDriver(t)
	path := filepath.Join(t.TempDir(), "content.txt")
	var initial strings.Builder
	for i := 1; i <= 150; i++ {
		fmt.Fprintf(&initial, "original %03d\r\n", i)
	}
	if err := os.WriteFile(path, []byte(initial.String()), 0600); err != nil {
		t.Fatal(err)
	}
	if !state.openDocumentPaths([]string{path}) {
		t.Fatal(state.notice)
	}
	doc := state.space.Current()
	t.Cleanup(func() { _ = doc.Close() })
	// This fixture fits the synchronous first index page; no polling or clocks.
	if err := doc.EnableOverlayEdit(); err != nil {
		t.Fatal(err)
	}
	paint := func() {
		t.Helper()
		state.invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	hasText := func(want string) bool {
		for _, label := range driver.Snapshot().Texts {
			if strings.Contains(label.Value, want) {
				return true
			}
		}
		return false
	}
	paint()
	assertEditorHitReadOnly(t, driver, editorID, false)
	if err := doc.Overlay().Insert(0, []byte("NEW FIRST\nNEW SECOND\r\n")); err != nil {
		t.Fatal(err)
	}
	state.largeView(doc, 0).move(1)
	paint()
	if !hasText("NEW FIRST") || !hasText("NEW SECOND") || !hasText("153 / 153") || !doc.Dirty() {
		t.Fatalf("insert not painted: %s", state.largeStatus(doc))
	}
	view := state.largeView(doc, 0)
	if view.lines[0].Number != 1 || view.lines[1].Number != 2 || !hasText("2") {
		t.Fatal("gutter numbering")
	}
	view.move(55)
	paint()
	before := view.lines[0].Text
	if err := doc.Overlay().Insert(0, []byte("above one\nabove two\nabove three\n")); err != nil {
		t.Fatal(err)
	}
	paint()
	if view.top != 58 || view.lines[0].Text != before {
		t.Fatalf("anchor jumped: top %d content %q want %q", view.top, view.lines[0].Text, before)
	}
	if !doc.Overlay().Undo() {
		t.Fatal("undo")
	}
	paint()
	if view.top != 55 || view.lines[0].Text != before {
		t.Fatal("undo anchor")
	}
	if !doc.Overlay().Redo() {
		t.Fatal("redo")
	}
	paint()
	if view.top != 58 || view.lines[0].Text != before {
		t.Fatal("redo anchor")
	}
	// Same-byte-count edits outside the window still change the reload version.
	version := view.loadedRevision
	if err := doc.Overlay().Replace(0, 5, []byte("OTHER")); err != nil {
		t.Fatal(err)
	}
	paint()
	if view.loadedRevision == version {
		t.Fatal("edit outside viewport did not reload")
	}
	if err := doc.Overlay().Insert(doc.LargeContentLen(), []byte("LAST NEW\nEND NEW")); err != nil {
		t.Fatal(err)
	}
	paint()
	state.goToField = text.NewEditor("end")
	state.goToLine()
	paint()
	if view.top != view.bottom(doc.LineCount()) || !hasText("END NEW") {
		t.Fatal("go to end")
	}
	state.goToField = text.NewEditor("3")
	state.goToLine()
	paint()
	line, column, off := view.position()
	if line != 3 || column != 1 || off != int64(len("OTHER one\nabove two\n")) {
		t.Fatalf("position %d:%d @%d", line, column, off)
	}
	if !strings.Contains(state.largeStatus(doc), "Ln: 3  Col: 1") || !hasText("157 / 157") {
		t.Fatal(state.largeStatus(doc))
	}
	// Scroll and primary-End continue to use logical lines without adding input.
	state.scrollLarge(0, doc, gfx.ScrollEvent{DeltaY: 100000, Precise: true})
	paint()
	if view.top != view.bottom(doc.LineCount()) {
		t.Fatal("scroll end")
	}
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyHome, Modifiers: primary()})
	paint()
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyEnd, Modifiers: primary()})
	paint()
	if !hasText("END NEW") {
		t.Fatal("primary end")
	}
	if err := doc.Overlay().Delete(0, doc.LargeContentLen()); err != nil {
		t.Fatal(err)
	}
	paint()
	if doc.LineCount() != 1 || view.top != 1 || view.value != "" {
		t.Fatal("delete all")
	}
	if err := doc.Overlay().Insert(0, []byte("reborn")); err != nil {
		t.Fatal(err)
	}
	paint()
	if !hasText("reborn") {
		t.Fatal("reinsert")
	}
	if err := doc.Overlay().Replace(0, doc.LargeContentLen(), []byte("猫🙂x")); err != nil {
		t.Fatal(err)
	}
	paint()
	view.caret = len("猫🙂")
	view.anchor = view.caret
	if line, col, off := view.position(); line != 1 || col != 3 || off != int64(len("猫🙂")) {
		t.Fatalf("UTF-8 position %d:%d @%d", line, col, off)
	}
	if err := doc.Overlay().Replace(0, doc.LargeContentLen(), []byte(strings.Repeat("z", 5000))); err != nil {
		t.Fatal(err)
	}
	paint()
	if !view.lines[0].Clipped || len(view.lines[0].Text) != largefile.MaxLineBytes {
		t.Fatal("hard clip")
	}
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyEnd})
	paint()
	if view.lines[0].DisplayOffset != 0 || len(view.lines[0].Text) != largefile.MaxLineBytes || state.largeEnd != nil {
		t.Fatal("overlay expanded clipped line")
	}
}

func TestLargeOverlayIncompleteIndexDriver(t *testing.T) {
	state, driver := startDriver(t)
	doc := openOverlayTab(t, state)
	// Feed the exact unfinished-index snapshot into the real transitions. The
	// tiny base otherwise indexes synchronously. This deterministically exercises
	// both gates without depending on when a background goroutine gets CPU.
	progress := largefile.Progress{Size: 200 << 20, IndexedBytes: 128 << 10, Lines: 100, Done: false}
	for _, chinese := range []bool{false, true} {
		state.chineseUI = chinese
		want := state.tr("Index not complete; please try again later", "索引尚未完成，请稍候再试")
		state.requestOverlayEditIndexed(doc, progress)
		if state.overlayEnableDoc != nil || doc.OverlayEditing() || state.notice != want {
			t.Fatalf("request: %s", state.notice)
		}
		state.overlayEnableDoc = doc
		state.confirmOverlayEditIndexed(progress)
		if state.overlayEnableDoc != nil || doc.OverlayEditing() || state.notice != want {
			t.Fatalf("confirmation: %s", state.notice)
		}
		state.invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		seen := false
		for _, label := range driver.Snapshot().Texts {
			seen = seen || strings.Contains(label.Value, want)
		}
		if !seen {
			t.Fatal("index notice not painted")
		}
	}
}
