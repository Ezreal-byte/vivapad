package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
	"vivapad/internal/largefile"
)

func pumpInput(t *testing.T, state *model, driver *app.Driver) {
	t.Helper()
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
}
func inputFocus(t *testing.T, state *model, driver *app.Driver, doc *document.Document, off int64) {
	t.Helper()
	state.focusLargeOffset(doc, off)
	pumpInput(t, state, driver)
}
func inputEmptyEditor(t *testing.T, doc *document.Document) {
	t.Helper()
	if doc.Editor.String() != "" || doc.Editor.CanUndo() || doc.Editor.CompositionActive() {
		t.Fatal("large-file text.Editor was mutated")
	}
}

func TestLargeInputBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, base string
		off        int64
		key        gfx.Key
		want       string
		caret      int64
	}{
		{"start", "猫🙂\n", 0, gfx.KeyBackspace, "猫🙂\n", 0},
		{"end", "猫🙂", 7, gfx.KeyDelete, "猫🙂", 7},
		{"unicode backward", "猫🙂", 7, gfx.KeyBackspace, "猫", 3},
		{"unicode forward", "猫🙂", 0, gfx.KeyDelete, "🙂", 0},
		{"LF join backward", "a\nb", 2, gfx.KeyBackspace, "ab", 1},
		{"LF join forward", "a\nb", 1, gfx.KeyDelete, "ab", 1},
		{"CRLF join backward", "a\r\nb", 3, gfx.KeyBackspace, "ab", 1},
		{"CRLF join forward", "a\r\nb", 1, gfx.KeyDelete, "ab", 1},
		{"empty line", "a\r\n\r\nb", 3, gfx.KeyDelete, "a\r\nb", 3},
		{"empty file", "", 0, gfx.KeyBackspace, "", 0},
		{"empty enter", "", 0, gfx.KeyEnter, "\n", 1},
		{"tab", "a", 0, gfx.KeyTab, "\ta", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, driver, doc := largeInputFixture(t, tc.base, false)
			inputFocus(t, state, driver, doc, tc.off)
			if err := driver.Key(tc.key, 0); err != nil {
				t.Fatal(err)
			}
			if got := string(overlayBytes(t, doc)); got != tc.want {
				t.Fatalf("%q want %q; %s", got, tc.want, state.notice)
			}
			_, _, off := state.largeView(doc, 0).position()
			if off != tc.caret {
				t.Fatalf("caret %d want %d", off, tc.caret)
			}
			inputEmptyEditor(t, doc)
		})
	}
}

func TestLargeInputPasteValidationAndSelection(t *testing.T) {
	for _, eol := range []string{"\n", "\r\n"} {
		t.Run(fmt.Sprintf("%q", eol), func(t *testing.T) {
			state, driver, doc := largeInputFixture(t, "first"+eol+"second"+eol+"last", false)
			clip := "A\r\nB\rC\n猫🙂"
			read, write := largeClipboardRead, largeClipboardWrite
			largeClipboardRead = func() (string, error) { return clip, nil }
			largeClipboardWrite = func(s string) error { clip = s; return nil }
			defer func() { largeClipboardRead, largeClipboardWrite = read, write }()
			// Cross-line range: replace first two lines, preserving the third.
			if err := driver.SelectText(0, len("first\nsecond\n")); err != nil {
				t.Fatal(err)
			}
			state.command("Paste")
			pumpInput(t, state, driver)
			want := "A" + eol + "B" + eol + "C" + eol + "猫🙂last"
			if got := string(overlayBytes(t, doc)); got != want {
				t.Fatalf("paste %q want %q", got, want)
			}
			if doc.Overlay().EditCount() != 1 {
				t.Fatal("paste was not one Replace")
			}
			state.command("Undo")
			pumpInput(t, state, driver)
			state.command("Redo")
			pumpInput(t, state, driver)
			if err := driver.SelectText(0, 3); err != nil {
				t.Fatal(err)
			}
			state.command("Cut")
			pumpInput(t, state, driver)
			if clip != "A\nB" {
				t.Fatalf("cut clipboard %q", clip)
			}
			state.command("Undo")
			pumpInput(t, state, driver)
			for _, bad := range []string{string([]byte{0xff, 'a'}), strings.Repeat("x", largeInputLimit+1)} {
				clip = bad
				before := overlayBytes(t, doc)
				steps := doc.Overlay().EditCount()
				state.notice = ""
				state.command("Paste")
				pumpInput(t, state, driver)
				if !bytes.Equal(before, overlayBytes(t, doc)) || steps != doc.Overlay().EditCount() || state.notice == "" {
					t.Fatal("invalid paste changed state or lacked notice")
				}
			}
			inputFocus(t, state, driver, doc, 0)
			if err := driver.Type("\x00\x01A\t\x7f\u0085猫"); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(string(overlayBytes(t, doc)), "A\t猫") {
				t.Fatal("control filtering")
			}
			inputEmptyEditor(t, doc)
		})
	}
}

func TestLargeInputClippedGuards(t *testing.T) {
	state, driver, doc := largeInputFixture(t, strings.Repeat("x", 5000)+"\r\nnext", false)
	inputFocus(t, state, driver, doc, 10)
	if err := driver.Type("猫"); err != nil {
		t.Fatal(err)
	}
	inputFocus(t, state, driver, doc, 13)
	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	if got := string(overlayBytes(t, doc)); got != strings.Repeat("x", 5000)+"\r\nnext" {
		t.Fatal("prefix editing")
	}
	for _, tc := range []struct {
		off int64
		key gfx.Key
	}{{4096, gfx.KeyDelete}, {5002, gfx.KeyBackspace}, {4096, gfx.KeyRight}} {
		inputFocus(t, state, driver, doc, tc.off)
		state.notice = ""
		before := overlayBytes(t, doc)
		if err := driver.Key(tc.key, 0); err != nil {
			t.Fatal(err)
		}
		if state.notice == "" || !bytes.Equal(before, overlayBytes(t, doc)) {
			t.Fatalf("clipped guard @%d: %s", tc.off, state.notice)
		}
	}
	view := state.largeView(doc, 0)
	view.anchor, view.caret = 0, len(view.value)
	before := overlayBytes(t, doc)
	state.notice = ""
	state.command("Delete")
	if state.notice == "" || !bytes.Equal(before, overlayBytes(t, doc)) {
		t.Fatal("selection crossed hidden suffix")
	}
	inputEmptyEditor(t, doc)
}

func TestLargeInputGatesAndIME(t *testing.T) {
	state, driver, doc := largeInputFixture(t, "base\r\n", false)
	config := newConfig(state)
	input := config.TextInput(app.TextInputContext{ID: editorID})
	if input == nil || input.DisableIME || input.Editor != nil {
		t.Fatal("editable large input must enable experimental IME and detach Editor")
	}
	before := overlayBytes(t, doc)
	for _, chinese := range []bool{false, true} {
		state.chineseUI = chinese
		for _, gate := range []string{"readonly", "saving", "import", "recovery", "disabled"} {
			var restore func()
			switch gate {
			case "readonly":
				state.readOnly[doc] = true
				restore = func() { delete(state.readOnly, doc) }
			case "saving":
				job, err := doc.BeginOverlaySave()
				if err != nil {
					t.Fatal(err)
				}
				restore = func() {
					ctx, cancel := context.WithCancel(context.Background())
					cancel()
					job.Run(ctx)
					_ = doc.FinishOverlaySave(job)
				}
			case "import":
				state.nppImport = &nppImportDialog{}
				restore = func() { state.nppImport = nil }
			case "recovery":
				state.largeRecovery = []largeRecoveryCandidate{{}}
				restore = func() { state.largeRecovery = nil }
			case "disabled":
				other := openOverlayTab(t, state)
				disabled := config.TextInput(app.TextInputContext{ID: editorID})
				if disabled == nil || !disabled.DisableIME {
					t.Fatal("disabled overlay enabled IME")
				}
				for _, event := range []app.TextEvent{{Kind: app.TextSetMarked, Text: "pin"}, {Kind: app.TextInsert, Text: "拼", CompositionPhase: text.CompositionResult}} {
					state.notice = ""
					if _, err := disabled.OnEvent(event); err != nil {
						t.Fatal(err)
					}
					if state.notice == "" || other.Dirty() || other.OverlayEditing() {
						t.Fatal("disabled overlay accepted composition")
					}
				}
				state.notice = ""
				state.largeKey(other, gfx.KeyEvent{Text: "X"})
				if state.notice == "" || other.Editor.String() != "" || other.OverlayEditing() {
					t.Fatal("disabled gate")
				}
				state.space.Select(state.documentIndex(doc))
				continue
			}
			blocked := config.TextInput(app.TextInputContext{ID: editorID})
			if blocked == nil || !blocked.DisableIME {
				t.Fatalf("%s enabled IME", gate)
			}
			for _, event := range []app.TextEvent{
				{Kind: app.TextSetMarked, Text: "输入"}, {Kind: app.TextUnmark}, {Kind: app.TextCancelComposition},
				{Kind: app.TextInsert, Text: "commit", CompositionPhase: text.CompositionUpdate},
				{Kind: app.TextInsert, Text: "commit", CompositionPhase: text.CompositionCommit},
			} {
				state.notice = ""
				if _, err := blocked.OnEvent(event); err != nil {
					t.Fatal(err)
				}
				if state.notice == "" || !bytes.Equal(before, overlayBytes(t, doc)) {
					t.Fatal("gated composition accepted or lacked notice")
				}
			}
			for _, event := range []app.TextEvent{{Kind: app.TextInsert, Text: "X"}, {Kind: app.TextPaste, Text: "Y"}, {Kind: app.TextCommandEvent, Command: app.TextDeleteForward}, {Kind: app.TextCommandEvent, Command: app.TextUndo}} {
				state.notice = ""
				_, err := input.OnEvent(event)
				if err != nil || state.notice == "" || !bytes.Equal(before, overlayBytes(t, doc)) {
					t.Fatalf("%s gate: %s, %v", gate, state.notice, err)
				}
			}
			restore()
		}
	}
	// Other mutation commands remain forbidden with an enabled overlay.
	for _, command := range []string{"Indent Lines", "Unindent Lines", "Duplicate Line", "Sort Lines Ascending", "Unix (LF)", "UTF-16 LE", "Rename...", "Save As..."} {
		state.command(command)
		if !bytes.Equal(before, overlayBytes(t, doc)) || doc.Editor.String() != "" {
			t.Fatalf("command escaped gate: %s", command)
		}
	}
	pumpInput(t, state, driver)
	inputEmptyEditor(t, doc)
}

func TestLargeInputBudgetAtomicity(t *testing.T) {
	state, driver, doc := largeInputFixture(t, "base\n", false)
	// Fill the real 64 MiB engine budget with deleted history, keeping the view tiny.
	block := []byte(strings.Repeat(strings.Repeat("a", 127)+"\n", largeInputLimit/128))
	for range 4 {
		if err := doc.Overlay().Insert(0, block); err != nil {
			t.Fatal(err)
		}
		if err := doc.Overlay().Delete(0, int64(len(block))); err != nil {
			t.Fatal(err)
		}
	}
	pumpInput(t, state, driver)
	inputFocus(t, state, driver, doc, 0)
	before := overlayBytes(t, doc)
	steps := doc.Overlay().EditCount()
	state.notice = ""
	if err := driver.Type("X"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, overlayBytes(t, doc)) || doc.Overlay().EditCount() != steps || doc.Overlay().AddedBytes() != largefile.MaxAddedBytes || state.notice == "" {
		t.Fatal("budget rejection was not atomic")
	}
	inputEmptyEditor(t, doc)
}

func TestLargeInputSaveDriver(t *testing.T) {
	state, driver, doc := largeInputFixture(t, "base\r\n", true)
	reference := "base\r\n"
	for _, value := range []string{"猫🙂", "again"} {
		if err := driver.Type(value); err != nil {
			t.Fatal(err)
		}
		reference = value + reference // P1 save reloads the view at its first position.
		want := []byte(reference)
		if !bytes.Equal(overlayBytes(t, doc), want) {
			t.Fatal("typing diverged before save")
		}
		if !doc.Dirty() {
			t.Fatal("typing did not dirty document")
		}
		if _, err := driver.ShortcutChord(primary(), 's'); err != nil {
			t.Fatal(err)
		}
		awaitOverlaySave(t, state, driver)
		got, err := os.ReadFile(doc.Path)
		if err != nil || !bytes.Equal(got, want) || doc.Dirty() {
			t.Fatalf("saved %q want %q dirty %v: %v", got, want, doc.Dirty(), err)
		}
	}
	inputEmptyEditor(t, doc)
}

func TestLargeInputSparseMemory200MiB(t *testing.T) {
	root := t.TempDir()
	path := root + string(os.PathSeparator) + "sparse.txt"
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	// A sparse suffix plus a short first line: insertion must never read its body.
	if _, err = f.WriteString("head\n"); err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate(200 << 20); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	doc, err := document.OpenLarge(path)
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	if err = doc.LargeFile().WaitInitialIndex(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err = doc.EnableOverlayEdit(); err != nil {
		t.Fatal(err)
	}
	state := newModel()
	if err = state.space.AddOpened(doc); err != nil {
		t.Fatal(err)
	}
	state.activateOpenedDocument(doc)
	state.refreshLargeWindow(doc, 0)
	// Warm up one input/reload and GC before measuring deterministic allocation.
	state.largeKey(doc, gfx.KeyEvent{Text: "x"})
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	started := time.Now()
	for range 1000 {
		state.largeKey(doc, gfx.KeyEvent{Text: "x"})
	}
	runtime.ReadMemStats(&after)
	allocated := after.TotalAlloc - before.TotalAlloc
	t.Logf("200 MiB sparse / 1000 keys: TotalAlloc=%d bytes (%.2f MiB), elapsed=%s", allocated, float64(allocated)/(1<<20), time.Since(started))
	// Measured macOS/arm64 baseline: 343,789,680 TotalAlloc bytes for this
	// exact workload (1000 raw keys, including synchronous window reloads).
	// Allow twice that fixed baseline on all platforms; elapsed time is log-only.
	const baseline = 343789680
	if allocated > 2*baseline {
		t.Fatalf("input allocated %d > twice baseline %d", allocated, baseline)
	}
	if doc.Overlay().Len() != (200<<20)+1001 {
		t.Fatal("typing did not apply")
	}
	inputEmptyEditor(t, doc)
}

func TestLargeInputCRLFMiddleAndReconnection(t *testing.T) {
	for _, back := range []bool{false, true} {
		state, driver, doc := largeInputFixture(t, "a\r\nb", false)
		a, b, err := largeRuneDeletion(doc.Overlay(), 2, back)
		if err != nil || a != 1 || b != 3 {
			t.Fatalf("between CR/LF: %d..%d %v", a, b, err)
		}
		state.replaceLarge(doc, a, b, "")
		if got := string(overlayBytes(t, doc)); got != "ab" {
			t.Fatalf("CRLF middle delete %q", got)
		}
		state.historyLarge(doc, false)
		if err = doc.Overlay().Insert(2, []byte("X")); err != nil {
			t.Fatal(err)
		}
		pumpInput(t, state, driver)
		// CR and LF are now separate line endings. Delete X to reconnect them.
		inputFocus(t, state, driver, doc, 2)
		if err = driver.Key(gfx.KeyDelete, 0); err != nil {
			t.Fatal(err)
		}
		if got := string(overlayBytes(t, doc)); got != "a\r\nb" {
			t.Fatalf("CRLF rejoin %q", got)
		}
		inputEmptyEditor(t, doc)
	}
}

func TestLargeInputRuneAlignmentAndRapidKeys(t *testing.T) {
	state, driver, doc := largeInputFixture(t, "猫🙂\n", false)
	view := state.largeView(doc, 0)
	view.anchor, view.caret = 1, 1
	state.largeKey(doc, gfx.KeyEvent{Text: "x"})
	if got := string(overlayBytes(t, doc)); got != "x猫🙂\n" {
		t.Fatalf("rune alignment %q", got)
	}
	// No paint, event pump, or sleep between keys. Every key sees the latest window.
	for range 1000 {
		state.largeKey(doc, gfx.KeyEvent{Text: "a"})
	}
	_, _, off := view.position()
	if off != 1001 || !strings.HasPrefix(string(overlayBytes(t, doc)), "x"+strings.Repeat("a", 1000)) {
		t.Fatalf("rapid typing caret %d", off)
	}
	if doc.Overlay().EditCount() != 1001 {
		t.Fatal("typing was coalesced")
	}
	for range 1000 {
		state.historyLarge(doc, false)
	}
	if got := string(overlayBytes(t, doc)); got != "x猫🙂\n" {
		t.Fatalf("per-key undo %q", got)
	}
	pumpInput(t, state, driver)
	inputEmptyEditor(t, doc)
}

func TestLargeInputScrolledWindowAndClipboardFailure(t *testing.T) {
	initial := strings.Repeat("row 猫🙂\r\n", 300)
	state, driver, doc := largeInputFixture(t, initial, false)
	offset := int64(len("row 猫🙂\r\n")*180 + len("row "))
	inputFocus(t, state, driver, doc, offset)
	view := state.largeView(doc, 0)
	if view.loadedTop < 100 {
		t.Fatal("fixture did not load a distant window")
	}
	if err := driver.Type("HERE"); err != nil {
		t.Fatal(err)
	}
	want := initial[:offset] + "HERE" + initial[offset:]
	if got := string(overlayBytes(t, doc)); got != want {
		t.Fatal("window-relative index used as file offset")
	}
	// Select two visible lines. A failed clipboard write must leave all bytes.
	view.anchor, view.caret = view.starts[1], view.starts[3]
	write := largeClipboardWrite
	largeClipboardWrite = func(string) error { return fmt.Errorf("clipboard unavailable") }
	defer func() { largeClipboardWrite = write }()
	state.notice = ""
	state.command("Cut")
	if string(overlayBytes(t, doc)) != want || state.notice != "clipboard unavailable" {
		t.Fatal("failed cut changed content")
	}
	// Toolbar/context history is backed by the overlay, never Document's editor.
	state.editorContext.doc = doc
	if !state.editorContextEnabled("Undo", false, true, false, false, "") {
		t.Fatal("overlay undo disabled in context menu")
	}
	inputEmptyEditor(t, doc)
}

func TestLargeInputClippedCaretAtomicity(t *testing.T) {
	state, driver, doc := largeInputFixture(t, strings.Repeat("x", 5000)+"\n", false)
	inputFocus(t, state, driver, doc, 4095)
	if err := driver.Type("a"); err != nil {
		t.Fatal(err)
	}
	_, _, off := state.largeView(doc, 0).position()
	if off != 4096 {
		t.Fatalf("visible edge caret %d", off)
	}
	before := overlayBytes(t, doc)
	steps := doc.Overlay().EditCount()
	for _, value := range []string{"b", "猫", "🙂"} {
		state.notice = ""
		if err := driver.Type(value); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before, overlayBytes(t, doc)) || steps != doc.Overlay().EditCount() || state.notice == "" {
			t.Fatal("typing created an invisible caret")
		}
	}
	// Backspace at the prefix boundary still removes the visible preceding rune.
	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	_, _, off = state.largeView(doc, 0).position()
	if off != 4095 {
		t.Fatalf("prefix backspace caret %d", off)
	}
	inputFocus(t, state, driver, doc, 0)
	input := newConfig(state).TextInput(app.TextInputContext{ID: editorID})
	before = overlayBytes(t, doc)
	state.notice = ""
	if _, err := input.OnEvent(app.TextEvent{Kind: app.TextPaste, Text: strings.Repeat("z", 4097)}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, overlayBytes(t, doc)) || state.notice == "" {
		t.Fatal("paste put caret in invisible tail")
	}
	inputEmptyEditor(t, doc)
}
