package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
	"vivapad/internal/largefile"
)

func TestLargeLineEndDoesNotCountOnKeyPathAndIgnoresCanceledJump(t *testing.T) {
	threshold := document.LargeFileThreshold
	document.LargeFileThreshold = 128
	t.Cleanup(func() { document.LargeFileThreshold = threshold })
	path := filepath.Join(t.TempDir(), "long.txt")
	line := strings.Repeat("界", largefile.MaxLineBytes*4)
	if err := os.WriteFile(path, []byte(line+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	state, driver := startDriver(t)
	if !state.openDocumentPaths([]string{path}) {
		t.Fatal(state.notice)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	view := state.largeView(doc, 0)
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyEnd})
	if state.notice != "Calculating large-file line end..." || view.jump {
		t.Fatalf("End did not queue background count: notice=%q jump=%t", state.notice, view.jump)
	}
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyHome})
	if state.notice != "" {
		t.Fatalf("Home did not cancel pending End: notice=%q", state.notice)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	_, column, offset := view.position()
	if offset != 0 || column != 1 {
		t.Fatalf("canceled End moved caret to %d:%d", offset, column)
	}
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyEnd})
	waitMonitorState(t, driver, func() bool { return !view.jump && view.windowFocus.Offset == int64(len(line)) })
	_, column, offset = view.position()
	if offset != int64(len(line)) || column != len([]rune(line))+1 {
		t.Fatalf("background End moved to %d:%d, want %d:%d", offset, column, len(line), len([]rune(line))+1)
	}
}

func TestLargeEndCanceledBySearchJumpAndTabActivation(t *testing.T) {
	state, _ := largeReplaceFixture(t)
	doc := state.space.Current()
	view := state.largeView(doc, 0)
	job := func() (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(context.Background())
		state.largeEnd = &largeEndJob{doc: doc, view: view, pane: 0, cancel: cancel, reply: make(chan largeEndReply, 1)}
		return ctx, cancel
	}
	ctx, cancel := job()
	defer cancel()
	state.jumpLarge(doc, 2, largefile.Match{Line: 2})
	if state.largeEnd != nil || ctx.Err() != context.Canceled || !view.jump || view.targetLine != 2 {
		t.Fatalf("search jump was overwritten by pending End: job=%v canceled=%v target=%d", state.largeEnd, ctx.Err(), view.targetLine)
	}
	ctx, cancel = job()
	defer cancel()
	other := state.space.NewDocument()
	state.activateOpenedDocument(other)
	if state.largeEnd != nil || ctx.Err() != context.Canceled {
		t.Fatalf("tab activation kept pending End: job=%v canceled=%v", state.largeEnd, ctx.Err())
	}
}

func TestLargeEndIsNotCanceledByPointerHover(t *testing.T) {
	state, _ := largeReplaceFixture(t)
	doc := state.space.Current()
	view := state.largeView(doc, 0)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	job := &largeEndJob{doc: doc, view: view, pane: 0, cancel: cancel, reply: make(chan largeEndReply, 1)}
	state.largeEnd = job
	state.largePointer(gfx.PointerEvent{Kind: gfx.PointerMove, Target: editorID})
	if state.largeEnd != job || ctx.Err() != nil {
		t.Fatalf("hover canceled pending End: job=%v err=%v", state.largeEnd, ctx.Err())
	}
}

func TestLargeEndIgnoresNonNavigationKeys(t *testing.T) {
	state, _ := largeReplaceFixture(t)
	doc := state.space.Current()
	view := state.largeView(doc, 0)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	job := &largeEndJob{doc: doc, view: view, pane: 0, cancel: cancel, reply: make(chan largeEndReply, 1)}
	state.largeEnd = job
	for _, event := range []gfx.KeyEvent{
		{Key: gfx.KeyShiftLeft},
		{Key: gfx.KeyRight, Modifiers: gfx.ModifierAlt},
		{Key: gfx.KeyF9},
		{Key: gfx.KeyEnd, Release: true},
	} {
		if result := state.largeKey(doc, event); result.Handled || state.largeEnd != job || ctx.Err() != nil {
			t.Fatalf("non-navigation key %+v canceled or handled End: result=%+v job=%v err=%v", event, result, state.largeEnd, ctx.Err())
		}
	}
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyHome})
	if state.largeEnd != nil || ctx.Err() != context.Canceled {
		t.Fatalf("navigation failed to cancel End: job=%v err=%v", state.largeEnd, ctx.Err())
	}
}

func TestLargeClippedShiftHomeEndKeepsWindowSelection(t *testing.T) {
	threshold := document.LargeFileThreshold
	document.LargeFileThreshold = 128
	t.Cleanup(func() { document.LargeFileThreshold = threshold })
	path := filepath.Join(t.TempDir(), "clipped.txt")
	line := strings.Repeat("x", largefile.MaxLineBytes*4)
	if err := os.WriteFile(path, []byte(line+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	state, driver := startDriver(t)
	if !state.openDocumentPaths([]string{path}) {
		t.Fatal(state.notice)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	view := state.largeView(doc, 0)
	if len(view.lines) == 0 || !view.lines[0].Clipped {
		t.Fatal("fixture did not display a clipped line")
	}
	view.anchor, view.caret = 8, 8
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyEnd, Modifiers: gfx.ModifierShift})
	if state.largeEnd != nil || view.anchor != 8 || view.caret != view.starts[0]+len(view.lines[0].Text) ||
		state.notice != "Selection stopped at loaded large-file segment" {
		t.Fatalf("Shift+End lost bounded selection: anchor=%d caret=%d job=%v notice=%q", view.anchor, view.caret, state.largeEnd, state.notice)
	}
	state.focusLargePosition(doc, 0, 1, int64(largefile.MaxLineBytes*2), largefile.MaxLineBytes*2+1)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if view.lines[0].DisplayOffset == view.lines[0].Offset {
		t.Fatal("fixture did not display a later line segment")
	}
	view.anchor, view.caret = view.starts[0]+16, view.starts[0]+16
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyHome, Modifiers: gfx.ModifierShift})
	if view.anchor != view.starts[0]+16 || view.caret != view.starts[0] ||
		state.notice != "Selection stopped at loaded large-file segment" {
		t.Fatalf("Shift+Home lost bounded selection: anchor=%d caret=%d notice=%q", view.anchor, view.caret, state.notice)
	}
	state.largeKey(doc, gfx.KeyEvent{Key: gfx.KeyHome})
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	_, _, offset := view.position()
	if offset != 0 {
		t.Fatalf("plain Home did not navigate to physical line start: %d", offset)
	}
}
