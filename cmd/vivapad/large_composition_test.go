package main

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
	"vivapad/internal/largefile"
	"vivapad/internal/overlaylog"
)

func largeIMEEvent(t *testing.T, state *model, driver *app.Driver, event app.TextEvent) app.TextState {
	t.Helper()
	input := newConfig(state).TextInput(app.TextInputContext{ID: editorID})
	if input == nil || input.DisableIME || !input.State.TentativeComposition || input.Editor != nil {
		t.Fatalf("IME provider: %+v", input)
	}
	next, err := input.OnEvent(event)
	if err != nil {
		t.Fatal(err)
	}
	pumpInput(t, state, driver)
	inputEmptyEditor(t, state.space.Current())
	return next
}

func largeIMEPhase(t *testing.T, state *model, driver *app.Driver, phase text.CompositionPhase, value string) app.TextState {
	t.Helper()
	kind := app.TextSetMarked
	if phase == text.CompositionResult || phase == text.CompositionEmptyCommit {
		kind = app.TextInsert
	}
	if phase == text.CompositionCommit {
		kind = app.TextUnmark
	}
	if phase == text.CompositionCancel {
		kind = app.TextCancelComposition
	}
	return largeIMEEvent(t, state, driver, app.TextEvent{Kind: kind, CompositionPhase: phase, Text: value})
}

func largeIMERecords(t *testing.T, state *model, doc *document.Document) int {
	t.Helper()
	if err := state.overlayJournals[doc].flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	fp, err := overlaylog.ComputeFingerprint(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	path := overlaylog.LogPath(filepath.Join(filepath.Dir(state.sessionPath), "large-recovery"), doc.Path)
	recovered, err := overlaylog.Replay(path, fp)
	if os.IsNotExist(err) {
		return 0
	} // journal is lazily created by the first commit
	if err != nil {
		t.Fatal(err)
	}
	return len(recovered.Records)
}

func assertLargeIMEUnchanged(t *testing.T, state *model, doc *document.Document, value string, edits, records int, dirty bool) {
	t.Helper()
	if doc.Overlay().Len() != int64(len(value)) || doc.Overlay().EditCount() != edits ||
		doc.Dirty() != dirty || string(overlayBytes(t, doc)) != value || largeIMERecords(t, state, doc) != records {
		t.Fatalf("preedit changed document/history/journal: bytes=%q edits=%d dirty=%v", overlayBytes(t, doc), doc.Overlay().EditCount(), doc.Dirty())
	}
	inputEmptyEditor(t, doc)
}

func TestLargeIMECommitDriver(t *testing.T) {
	state, driver, doc := largeInputFixture(t, "base\r\n", true)
	for _, value := range []string{"z", "zhong", "中国"} {
		if err := driver.Compose(value); err != nil {
			t.Fatal(err)
		}
		if state.largeView(doc, 0).preedit == nil {
			t.Fatal("Driver did not establish preedit")
		}
		assertLargeIMEUnchanged(t, state, doc, "base\r\n", 0, 0, false)
	}
	if err := driver.Type("中国"); err != nil {
		t.Fatal(err)
	}
	assertLargeIMEUnchanged(t, state, doc, "中国base\r\n", 1, 1, true)
	state.historyLarge(doc, false)
	assertLargeIMEUnchanged(t, state, doc, "base\r\n", 0, 2, false)
	inputEmptyEditor(t, doc)
}

func TestLargeIMECancelDriver(t *testing.T) {
	for _, action := range []string{"Esc", "click", "query", "tab", "deactivate", "save", "selectAll", "undo", "redo", "cut", "shortcutUndo", "shortcutSave", "cancel", "emptyUpdate", "emptyCommit", "emptyResult"} {
		t.Run(action, func(t *testing.T) {
			state, driver, doc := largeInputFixture(t, "base\n", true)
			// Existing committed history must not be undone by the canceling Undo.
			if err := driver.Type("中"); err != nil {
				t.Fatal(err)
			}
			before := "中base\n"
			for _, value := range []string{"p", "pin", "拼"} {
				largeIMEPhase(t, state, driver, text.CompositionUpdate, value)
				assertLargeIMEUnchanged(t, state, doc, before, 1, 1, true)
			}
			old := newConfig(state).TextInput(app.TextInputContext{ID: editorID})
			identity := old.State.CompositionIdentity
			switch action {
			case "Esc":
				if err := driver.Key(gfx.KeyEscape, 0); err != nil {
					t.Fatal(err)
				}
			case "click":
				clickID(t, driver, editorID)
			case "query":
				newConfig(state).TextInput(app.TextInputContext{ID: queryID})
			case "tab":
				state.showInActivePane(state.space.NewDocument())
			case "deactivate":
				if err := driver.DeactivateWindow(); err != nil {
					t.Fatal(err)
				}
			case "save":
				// Real save initiation cancels synchronously, before the worker starts.
				state.startOverlaySave(doc)
				if state.largeView(doc, 0).preedit != nil {
					t.Fatal("save left preedit")
				}
				awaitOverlaySave(t, state, driver)
				if got, err := os.ReadFile(doc.Path); err != nil || string(got) != before {
					t.Fatalf("saved %q: %v", got, err)
				}
				inputEmptyEditor(t, doc)
				return
			case "selectAll":
				state.selectAllLarge(doc)
			case "undo":
				state.command("Undo")
			case "redo":
				state.command("Redo")
			case "cut":
				state.command("Cut")
			case "shortcutUndo":
				if _, err := driver.ShortcutChord(primary(), 'z'); err != nil {
					t.Fatal(err)
				}
			case "shortcutSave":
				if _, err := driver.ShortcutChord(primary(), 's'); err != nil {
					t.Fatal(err)
				}
			case "cancel":
				largeIMEPhase(t, state, driver, text.CompositionCancel, "")
			case "emptyUpdate":
				largeIMEPhase(t, state, driver, text.CompositionUpdate, "")
			case "emptyCommit":
				largeIMEPhase(t, state, driver, text.CompositionEmptyCommit, "")
			case "emptyResult":
				largeIMEPhase(t, state, driver, text.CompositionResult, "")
			}
			if state.largeView(doc, 0).preedit != nil {
				t.Fatal("cancellation retained preedit")
			}
			assertLargeIMEUnchanged(t, state, doc, before, 1, 1, true)
			if action == "tab" {
				state.showInActivePane(doc)
			}
			fresh := newConfig(state).TextInput(app.TextInputContext{ID: editorID})
			if fresh.State.CompositionIdentity == identity {
				t.Fatal("canceled owner identity reused")
			}
			for _, phase := range []text.CompositionPhase{text.CompositionUpdate, text.CompositionResult, text.CompositionCommit} {
				if _, err := old.OnEvent(app.TextEvent{Kind: app.TextInsert, CompositionPhase: phase, Text: "旧"}); err != nil {
					t.Fatal(err)
				}
				assertLargeIMEUnchanged(t, state, doc, before, 1, 1, true)
			}
			inputEmptyEditor(t, doc)
		})
	}
}

func TestLargeIMESelectionAndTerminals(t *testing.T) {
	for _, tc := range []struct {
		name, base, want string
		a, b             int
		phase            text.CompositionPhase
		result           string
		whole            bool
	}{
		{"file start", "a\nb", "中a\nb", 0, 0, text.CompositionResult, "中", false},
		{"line end", "a\nb", "a中\nb", 1, 1, text.CompositionResult, "中", false},
		{"line start", "a\nb", "a\n中b", 2, 2, text.CompositionResult, "中", false},
		{"file end", "a\nb", "a\nb中", 3, 3, text.CompositionResult, "中", false},
		{"selection", "abc", "a中c", 2, 1, text.CompositionResult, "中", false},
		{"selectAll", "abc\ndef", "中", 0, 0, text.CompositionResult, "中", true},
		{"unmark", "abc", "拼abc", 0, 0, text.CompositionCommit, "ignored", false},
		{"CRLF", "a\r\nb", "a中\r\n国\r\nb", 1, 1, text.CompositionResult, "中\n国", false},
		{"CRLF normalize", "a\r\nb", "中\r\n国\r\na\r\nb", 0, 0, text.CompositionResult, "中\r国\r\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, driver, doc := largeInputFixture(t, tc.base, true)
			if tc.whole {
				state.selectAllLarge(doc)
			} else if err := driver.SelectText(tc.a, tc.b); err != nil {
				t.Fatal(err)
			}
			largeIMEPhase(t, state, driver, text.CompositionUpdate, "pin")
			assertLargeIMEUnchanged(t, state, doc, tc.base, 0, 0, false)
			largeIMEPhase(t, state, driver, text.CompositionUpdate, "拼")
			assertLargeIMEUnchanged(t, state, doc, tc.base, 0, 0, false)
			largeIMEPhase(t, state, driver, tc.phase, tc.result)
			assertLargeIMEUnchanged(t, state, doc, tc.want, 1, 1, true)
			state.historyLarge(doc, false)
			assertLargeIMEUnchanged(t, state, doc, tc.base, 0, 2, false)
			inputEmptyEditor(t, doc)
		})
	}
	// Esc consumes preedit first, keeping whole-document selection for a second Esc.
	state, driver, doc := largeInputFixture(t, "abc", true)
	state.selectAllLarge(doc)
	largeIMEPhase(t, state, driver, text.CompositionUpdate, "pin")
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if !state.largeView(doc, 0).selectAll {
		t.Fatal("first Esc also collapsed selectAll")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if state.largeView(doc, 0).selectAll {
		t.Fatal("second Esc retained selectAll")
	}
	assertLargeIMEUnchanged(t, state, doc, "abc", 0, 0, false)
	inputEmptyEditor(t, doc)
}

func TestLargeIMEReplacementContract(t *testing.T) {
	for _, tc := range []struct {
		name  string
		event app.TextEvent
		want  string
	}{
		{"runes", app.TextEvent{Replacement: app.TextRange{Start: 2, End: 3}, HasReplacement: true}, "A🙂中C"},
		{"UTF16 precedence", app.TextEvent{Replacement: app.TextRange{Start: 0, End: 4}, HasReplacement: true, ReplacementUTF16: text.UTF16Range{Start: 3, Length: 1}, HasReplacementUTF16: true}, "A🙂中C"},
		{"split surrogate", app.TextEvent{ReplacementUTF16: text.UTF16Range{Start: 2, Length: 1}, HasReplacementUTF16: true}, "A🙂BC中"},
		{"oversized length", app.TextEvent{ReplacementUTF16: text.UTF16Range{Start: 3, Length: math.MaxInt}, HasReplacementUTF16: true}, "A🙂中"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, driver, doc := largeInputFixture(t, "A🙂BC", true)
			largeIMEPhase(t, state, driver, text.CompositionUpdate, "pin")
			assertLargeIMEUnchanged(t, state, doc, "A🙂BC", 0, 0, false)
			e := tc.event
			e.Kind, e.CompositionPhase, e.Text = app.TextInsert, text.CompositionResult, "中"
			largeIMEEvent(t, state, driver, e)
			assertLargeIMEUnchanged(t, state, doc, tc.want, 1, 1, true)
			state.historyLarge(doc, false)
			assertLargeIMEUnchanged(t, state, doc, "A🙂BC", 0, 2, false)
			inputEmptyEditor(t, doc)
		})
	}
}

func TestLargeIMEKeysAndRejectedResult(t *testing.T) {
	state, driver, doc := largeInputFixture(t, "base\n", true)
	largeIMEPhase(t, state, driver, text.CompositionUpdate, "pin")
	for _, key := range []gfx.Key{gfx.KeyLeft, gfx.KeyRight, gfx.KeyUp, gfx.KeyDown, gfx.KeyBackspace, gfx.KeyDelete, gfx.KeyTab} {
		if err := driver.Key(key, 0); err != nil {
			t.Fatal(err)
		}
		assertLargeIMEUnchanged(t, state, doc, "base\n", 0, 0, false)
	}
	for _, e := range []app.TextEvent{
		{Kind: app.TextPaste, Text: "paste"},
		{Kind: app.TextCommandEvent, Command: app.TextInsertNewline},
		{Kind: app.TextSetSelection, Selection: app.TextRange{Start: 0, End: 2}},
		{Kind: app.TextInsert, CompositionPhase: text.CompositionResult, Text: string([]byte{0xff})},
		{Kind: app.TextInsert, CompositionPhase: text.CompositionResult, Text: "中", HasReplacementUTF16: true, ReplacementUTF16: text.UTF16Range{Start: -1}},
		{Kind: app.TextSetMarked, CompositionPhase: text.CompositionUpdate, Text: "other", HasReplacement: true, Replacement: app.TextRange{Start: 0, End: 1}},
	} {
		largeIMEEvent(t, state, driver, e)
		if state.largeView(doc, 0).preedit == nil {
			t.Fatal("rejected event destroyed preedit")
		}
		assertLargeIMEUnchanged(t, state, doc, "base\n", 0, 0, false)
	}
	largeIMEPhase(t, state, driver, text.CompositionResult, "拼")
	assertLargeIMEUnchanged(t, state, doc, "拼base\n", 1, 1, true)
	state.historyLarge(doc, false)
	largeIMEPhase(t, state, driver, text.CompositionUpdate, "拼")
	// Driver models AppKit Return as Unmark while composing. It commits once;
	// the application must not additionally insert a newline.
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	assertLargeIMEUnchanged(t, state, doc, "拼base\n", 1, 3, true)
	inputEmptyEditor(t, doc)
}

func TestLargeIMEClippedAndGateTransition(t *testing.T) {
	state, driver, doc := largeInputFixture(t, strings.Repeat("a", 5000)+"\n", true)
	inputFocus(t, state, driver, doc, 5000)
	largeIMEPhase(t, state, driver, text.CompositionUpdate, "pin")
	assertLargeIMEUnchanged(t, state, doc, strings.Repeat("a", 5000)+"\n", 0, 0, false)
	state.notice = ""
	largeIMEPhase(t, state, driver, text.CompositionResult, "拼")
	if state.notice == "" {
		t.Fatal("clipped result lacked refusal")
	}
	assertLargeIMEUnchanged(t, state, doc, strings.Repeat("a", 5000)+"\n", 0, 0, false)
	for _, gate := range []string{"readonly", "import", "recovery"} {
		inputFocus(t, state, driver, doc, 0)
		largeIMEPhase(t, state, driver, text.CompositionUpdate, "pin")
		old := newConfig(state).TextInput(app.TextInputContext{ID: editorID})
		switch gate {
		case "readonly":
			state.readOnly[doc] = true
		case "import":
			state.nppImport = &nppImportDialog{}
		case "recovery":
			state.largeRecovery = []largeRecoveryCandidate{{}}
		}
		blocked := newConfig(state).TextInput(app.TextInputContext{ID: editorID})
		if !blocked.DisableIME || state.largeView(doc, 0).preedit != nil {
			t.Fatalf("%s did not cancel and disable", gate)
		}
		state.notice = ""
		if _, err := old.OnEvent(app.TextEvent{Kind: app.TextInsert, CompositionPhase: text.CompositionResult, Text: "拼"}); err != nil {
			t.Fatal(err)
		}
		if state.notice == "" {
			t.Fatal("late gated callback lacked notice")
		}
		delete(state.readOnly, doc)
		state.nppImport, state.largeRecovery = nil, nil
		assertLargeIMEUnchanged(t, state, doc, strings.Repeat("a", 5000)+"\n", 0, 0, false)
	}
	inputEmptyEditor(t, doc)
}

func TestLargeIMECandidateBoundsDriver(t *testing.T) {
	base := "first\nsecond\na猫bc\t🙂tail\n" + strings.Repeat("line\n", 80)
	state, driver, doc := largeInputFixture(t, base, false, true)
	if err := driver.Resize(4096, 800); err != nil {
		t.Fatal(err)
	}
	inputFocus(t, state, driver, doc, int64(len("first\nsecond\na猫b")))
	view := state.largeView(doc, 0)
	input := newConfig(state).TextInput(app.TextInputContext{ID: editorID})
	wantX, wantY := view.textArea.X+4*view.cellWidth, view.textArea.Y+2*view.rowHeight
	color := state.palette().editorForeground
	color.Alpha = 0 // canvas paints glyphs; native single-line texture stays hidden
	if math.Abs(float64(input.Bounds.X-wantX)) > float64(view.cellWidth) || math.Abs(float64(input.Bounds.Y-wantY)) > 1 || input.FontSize != view.fontSize || input.Bounds.Height <= 0 || input.Color != color {
		t.Fatalf("candidate bounds %+v expected (%v,%v)", input.Bounds, wantX, wantY)
	}
	largeIMEPhase(t, state, driver, text.CompositionUpdate, strings.Repeat("拼", 200))
	if native := driver.Snapshot().Editor; native == nil || native.Bounds != input.Bounds {
		t.Fatalf("native Bounds did not use pane geometry: %+v", native)
	}
	if caret, ok := view.CaretBounds(); !ok || caret != input.Bounds {
		t.Fatalf("placed caret differs from input Bounds: %+v", caret)
	}
	shown := 0
	for _, label := range driver.Snapshot().Labels {
		if label.Value == "拼" {
			shown++
		}
	}
	if shown != 120 {
		t.Fatalf("displayed preedit characters = %d, want bounded 120", shown)
	}
	value := view.value
	state.scrollLarge(0, doc, gfx.ScrollEvent{DeltaY: view.rowHeight / 2, Precise: true})
	pumpInput(t, state, driver)
	moved := newConfig(state).TextInput(app.TextInputContext{ID: editorID}).Bounds
	if moved.Y >= input.Bounds.Y || math.Abs(float64(moved.Y-(input.Bounds.Y-view.rowHeight/2))) > 1 {
		t.Fatalf("candidate did not follow fractional scroll: %+v -> %+v", input.Bounds, moved)
	}
	if view.value != value {
		t.Fatal("preedit polluted view.value")
	}
	// Reload the viewport away from the logical anchor; bounds clamp to its edge.
	view.move(20)
	pumpInput(t, state, driver)
	clamped := newConfig(state).TextInput(app.TextInputContext{ID: editorID}).Bounds
	if clamped.Y != view.textArea.Y {
		t.Fatalf("offscreen candidate not clamped: %+v", clamped)
	}
	largeIMEPhase(t, state, driver, text.CompositionResult, "中")
	want := "first\nsecond\na猫b中c\t🙂tail\n" + strings.Repeat("line\n", 80)
	if string(overlayBytes(t, doc)) != want {
		t.Fatal("scroll changed logical composition anchor")
	}
	inputEmptyEditor(t, doc)
}

func TestLargeIMEInactiveTerminals(t *testing.T) {
	for _, tc := range []struct {
		name  string
		event app.TextEvent
		want  string
		edits int
	}{
		{"inactive cancel", app.TextEvent{Kind: app.TextCancelComposition, CompositionPhase: text.CompositionCancel}, "abc", 0},
		{"inactive commit", app.TextEvent{Kind: app.TextUnmark, CompositionPhase: text.CompositionCommit}, "abc", 0},
		{"inactive empty commit", app.TextEvent{Kind: app.TextInsert, CompositionPhase: text.CompositionEmptyCommit}, "abc", 0},
		{"empty result preserves selection", app.TextEvent{Kind: app.TextInsert, CompositionPhase: text.CompositionResult}, "abc", 0},
		{"direct selected result", app.TextEvent{Kind: app.TextInsert, CompositionPhase: text.CompositionResult, Text: "中"}, "a中c", 1},
		{"explicit empty result", app.TextEvent{Kind: app.TextInsert, CompositionPhase: text.CompositionResult, HasReplacement: true, Replacement: app.TextRange{Start: 1, End: 2}}, "ac", 1},
		{"explicit empty commit", app.TextEvent{Kind: app.TextInsert, CompositionPhase: text.CompositionEmptyCommit, Text: "ignored", HasReplacementUTF16: true, ReplacementUTF16: text.UTF16Range{Start: 1, Length: 1}}, "ac", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, driver, doc := largeInputFixture(t, "abc", true)
			if err := driver.SelectText(1, 2); err != nil {
				t.Fatal(err)
			}
			largeIMEEvent(t, state, driver, tc.event)
			assertLargeIMEUnchanged(t, state, doc, tc.want, tc.edits, tc.edits, tc.edits > 0)
			inputEmptyEditor(t, doc)
		})
	}
	state, driver, doc := largeInputFixture(t, "abc", true)
	state.selectAllLarge(doc)
	for _, phase := range []text.CompositionPhase{text.CompositionResult, text.CompositionEmptyCommit} {
		largeIMEEvent(t, state, driver, app.TextEvent{Kind: app.TextInsert, CompositionPhase: phase, HasReplacement: true, Replacement: app.TextRange{Start: 1, End: 1}})
		if !state.largeView(doc, 0).selectAll {
			t.Fatal("empty explicit terminal collapsed selectAll")
		}
		assertLargeIMEUnchanged(t, state, doc, "abc", 0, 0, false)
	}
	inputEmptyEditor(t, doc)
}

func TestLargeIMEExplicitUpdate(t *testing.T) {
	state, driver, doc := largeInputFixture(t, "A🙂BC", true)
	if err := driver.SelectText(0, 1); err != nil {
		t.Fatal(err)
	}
	next := largeIMEEvent(t, state, driver, app.TextEvent{Kind: app.TextSetMarked, Text: "pin", CompositionPhase: text.CompositionUpdate,
		HasReplacement: true, Replacement: app.TextRange{Start: 0, End: 1}, HasReplacementUTF16: true, ReplacementUTF16: text.UTF16Range{Start: 3, Length: 1},
		MarkedSelection: app.TextRange{Start: 1, End: 3}})
	if !next.Composing || next.Selection.Start != 3 || next.Selection.End != 5 || next.Value != "A🙂pinBC" {
		t.Fatalf("native marked/selected snapshot: %+v", next)
	}
	assertLargeIMEUnchanged(t, state, doc, "A🙂BC", 0, 0, false)
	largeIMEPhase(t, state, driver, text.CompositionUpdate, "拼")
	assertLargeIMEUnchanged(t, state, doc, "A🙂BC", 0, 0, false)
	largeIMEPhase(t, state, driver, text.CompositionCommit, "")
	assertLargeIMEUnchanged(t, state, doc, "A🙂拼C", 1, 1, true)
	state.historyLarge(doc, false)
	assertLargeIMEUnchanged(t, state, doc, "A🙂BC", 0, 2, false)
	inputEmptyEditor(t, doc)
}

func TestLargeIMECloneHandoff(t *testing.T) {
	state, driver, doc := largeInputFixture(t, "abc", true)
	state.splitEnabled = true
	state.paneDocs = [2]*document.Document{doc, doc}
	pumpInput(t, state, driver)
	largeIMEPhase(t, state, driver, text.CompositionUpdate, "pin")
	old := newConfig(state).TextInput(app.TextInputContext{ID: editorID})
	newConfig(state).TextInput(app.TextInputContext{ID: rightEditorID})
	if state.largeView(doc, 0).preedit != nil {
		t.Fatal("clone handoff retained preedit")
	}
	newConfig(state).TextInput(app.TextInputContext{ID: editorID})
	if _, err := old.OnEvent(app.TextEvent{Kind: app.TextInsert, CompositionPhase: text.CompositionResult, Text: "旧"}); err != nil {
		t.Fatal(err)
	}
	assertLargeIMEUnchanged(t, state, doc, "abc", 0, 0, false)
	inputEmptyEditor(t, doc)
}

func TestLargeIMEBudgetAtomicity(t *testing.T) {
	state, driver, doc := largeInputFixture(t, "base\n", false)
	block := bytes.Repeat([]byte(strings.Repeat("a", 127)+"\n"), largeInputLimit/128)
	for range 4 {
		if err := doc.Overlay().Insert(0, block); err != nil {
			t.Fatal(err)
		}
		if err := doc.Overlay().Delete(0, int64(len(block))); err != nil {
			t.Fatal(err)
		}
	}
	inputFocus(t, state, driver, doc, 0)
	edits := doc.Overlay().EditCount()
	if doc.Overlay().AddedBytes() != largefile.MaxAddedBytes {
		t.Fatal("budget fixture did not fill budget")
	}
	largeIMEPhase(t, state, driver, text.CompositionUpdate, "pin")
	if string(overlayBytes(t, doc)) != "base\n" || doc.Overlay().EditCount() != edits || !doc.Dirty() {
		t.Fatal("budget preedit mutated document")
	}
	state.notice = ""
	largeIMEPhase(t, state, driver, text.CompositionResult, "拼")
	if state.notice == "" {
		t.Fatal("budget refusal lacked notice")
	}
	if string(overlayBytes(t, doc)) != "base\n" || doc.Overlay().EditCount() != edits || !doc.Dirty() {
		t.Fatal("budget result was not atomic")
	}
	inputEmptyEditor(t, doc)
}

func TestLargeIMEHexGate(t *testing.T) {
	state, driver := startDriver(t)
	openHexFixture(t, state, driver, hexFixture(t, []byte("abc")))
	defer state.discardHexView()
	clickID(t, driver, hexEditID)
	input := state.hexTextInput(hexGridID)
	if input == nil || !input.DisableIME {
		t.Fatal("Hex enabled IME")
	}
	for _, event := range []app.TextEvent{
		{Kind: app.TextSetMarked, Text: "pin"},
		{Kind: app.TextInsert, Text: "A", CompositionPhase: text.CompositionResult},
		{Kind: app.TextUnmark, CompositionPhase: text.CompositionCommit},
	} {
		state.hexView.message = ""
		if _, err := input.OnEvent(event); err != nil {
			t.Fatal(err)
		}
		if state.hexView.message == "" || !bytes.Equal(state.hexView.buffer.Bytes(), []byte("abc")) {
			t.Fatal("Hex composition was not refused")
		}
	}
	inputEmptyEditor(t, state.space.Current())
}

func TestLargeIMERandomDriverModel(t *testing.T) {
	for _, eol := range []string{"\n", "\r\n"} {
		for _, seed := range []int64{7, 142857, 8675309} {
			t.Run(fmt.Sprintf("%q/%d", eol, seed), func(t *testing.T) {
				initial := "a猫🙂" + eol + "tail" + eol
				state, driver, doc := largeInputFixture(t, initial, false, true)
				m := &inputModel{value: initial, eol: eol}
				rng := rand.New(rand.NewSource(seed))
				config := newConfig(state)
				// An IME may send several candidate updates before the next frame.
				// Exercise that route without rendering every intermediate spelling.
				send := func(phase text.CompositionPhase, value string) {
					t.Helper()
					kind := app.TextSetMarked
					if phase == text.CompositionResult {
						kind = app.TextInsert
					}
					if phase == text.CompositionCancel {
						kind = app.TextCancelComposition
					}
					input := config.TextInput(app.TextInputContext{ID: editorID})
					if input == nil || input.DisableIME {
						t.Fatal("random IME provider unavailable")
					}
					if _, err := input.OnEvent(app.TextEvent{Kind: kind, CompositionPhase: phase, Text: value}); err != nil {
						t.Fatal(err)
					}
					inputEmptyEditor(t, doc)
				}
				for step := 0; step < 2000; step++ {
					if step%7 == 0 {
						// Use the existing independent physical/window reference model.
						view := state.largeView(doc, 0)
						_, offsets := referenceWindow(m.value, view.loadedTop, view.loadedRows)
						a, b := rng.Intn(len(offsets)), rng.Intn(len(offsets))
						if err := driver.SelectText(a, b); err != nil {
							t.Fatal(err)
						}
						m.anchor, m.caret = offsets[a], offsets[b]
					}
					switch rng.Intn(6) {
					case 0:
						if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
							t.Fatal(err)
						}
						m.delete(true)
					case 1:
						state.historyLarge(doc, false)
						m.undo(false)
						pumpInput(t, state, driver)
					case 2:
						state.historyLarge(doc, true)
						m.undo(true)
						pumpInput(t, state, driver)
					default:
						before, edits, dirty := m.value, doc.Overlay().EditCount(), doc.Dirty()
						for n := 0; n < 1+rng.Intn(4); n++ {
							send(text.CompositionUpdate, []string{"p", "pin", "拼音", "🙂"}[n])
							if string(overlayBytes(t, doc)) != before || doc.Overlay().EditCount() != edits || doc.Dirty() != dirty {
								t.Fatalf("step %d update mutated document", step)
							}
						}
						if rng.Intn(3) == 0 {
							send(text.CompositionCancel, "")
						} else {
							value := []string{"中", "拼🙂", "猫\n字"}[rng.Intn(3)]
							send(text.CompositionResult, value)
							m.insert(strings.ReplaceAll(value, "\n", eol))
						}
						pumpInput(t, state, driver)
					}
					assertInputModel(t, state, doc, m, step)
				}
				inputEmptyEditor(t, doc)
			})
		}
	}
}

func TestLargeIMEJournalCrashDriver(t *testing.T) {
	if root := os.Getenv("VIVAPAD_IME_CRASH_ROOT"); root != "" {
		document.LargeFileThreshold = 1
		state := newStartupModel([]string{filepath.Join(root, "base.txt")}, filepath.Join(root, "config", "session.json"))
		doc := state.space.Current()
		if err := doc.LargeFile().WaitInitialIndex(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := state.enableOverlayJournal(doc); err != nil {
			t.Fatal(err)
		}
		driver, err := app.NewDriver(newConfig(state), nil)
		if err != nil {
			t.Fatal(err)
		}
		clickID(t, driver, editorID)
		state.largeView(doc, 0).anchor, state.largeView(doc, 0).caret = 0, 0
		for _, value := range []string{"中", "国", "拼音"} {
			largeIMEPhase(t, state, driver, text.CompositionUpdate, "pin")
			largeIMEPhase(t, state, driver, text.CompositionResult, value)
		}
		if os.Getenv("VIVAPAD_IME_CRASH_PREEDIT") == "1" {
			largeIMEPhase(t, state, driver, text.CompositionUpdate, "尚未提交")
		}
		if largeIMERecords(t, state, doc) != 3 {
			t.Fatal("crash journal contains preedit")
		}
		inputEmptyEditor(t, doc)
		os.Exit(0) // intentionally skip closing the journal, Driver and document
	}
	for _, preedit := range []string{"0", "1"} {
		t.Run("preedit="+preedit, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "base.txt"), []byte("base\n"), 0600); err != nil {
				t.Fatal(err)
			}
			child := exec.Command(os.Args[0], "-test.run=^TestLargeIMEJournalCrashDriver$")
			child.Env = append(os.Environ(), "VIVAPAD_IME_CRASH_ROOT="+root, "VIVAPAD_IME_CRASH_PREEDIT="+preedit)
			if output, err := child.CombinedOutput(); err != nil {
				t.Fatalf("crash child: %v\n%s", err, output)
			}
			state := newStartupModel(nil, filepath.Join(root, "config", "session.json"))
			defer state.shutdownOverlayJournals()
			if len(state.largeRecovery) != 1 {
				t.Fatalf("candidates %d: %s", len(state.largeRecovery), state.notice)
			}
			state.acceptLargeRecovery()
			doc := state.space.Current()
			defer doc.Close()
			if !bytes.Equal(overlayBytes(t, doc), []byte("中国拼音base\n")) {
				t.Fatalf("recovered %q", overlayBytes(t, doc))
			}
			state.historyLarge(doc, false)
			if string(overlayBytes(t, doc)) != "中国base\n" {
				t.Fatal("recovered undo not one committed result")
			}
			inputEmptyEditor(t, doc)
		})
	}
}
