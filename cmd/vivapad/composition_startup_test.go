package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
)

func TestNativeOptInCompositionMatrix(t *testing.T) {
	verifyNativeTentativeCompositionMatrix(t, func(state *model) app.Config {
		state.requestLinuxComposition = true
		return newConfig(state)
	})
}

func verifyNativeTentativeCompositionMatrix(t *testing.T, buildConfig func(*model) app.Config) {
	t.Helper()
	for _, size := range []struct {
		name          string
		width, height int
	}{
		{name: "desktop", width: 1280, height: 800},
		{name: "compact", width: 640, height: 400},
	} {
		t.Run(size.name, func(t *testing.T) {
			verifyNativeCompositionEditingAndSave(t, buildConfig, size.width, size.height)
			verifyNativeCompositionSplitAndFocus(t, buildConfig, size.width, size.height)
			verifyNativeCompositionPostChooserFocus(t, buildConfig, size.width, size.height)
			verifyNativeCompositionEnableFallback(t, buildConfig)
		})
	}
}

func verifyNativeCompositionEditingAndSave(t *testing.T, buildConfig func(*model) app.Config, width, height int) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "doc.txt")
	sessionPath := filepath.Join(root, "state", "session.json")
	const initialDisk = "alpha\r\nbeta\ngamma"
	if err := os.WriteFile(path, []byte(initialDisk), 0o600); err != nil {
		t.Fatal(err)
	}
	state := newStartupModel([]string{path}, sessionPath)
	driver, err := app.NewDriver(buildConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if err := driver.Resize(width, height); err != nil {
		t.Fatal(err)
	}
	clickID(t, driver, editorID)

	doc := state.space.Current()
	input := documentCompositionInput(t, state, 0)
	if !input.State.TentativeComposition || !doc.Editor.TentativeCompositionEnabled() {
		t.Fatalf("document did not enable tentative composition: %+v", input.State)
	}
	if state.query.TentativeCompositionEnabled() {
		t.Fatal("document opt-in leaked to search query editor")
	}

	doc.Editor.MoveTo(doc.Editor.RuneCount(), false)
	if err := driver.Type("!"); err != nil {
		t.Fatal(err)
	}
	if !state.save(state.space.Active, false) {
		t.Fatalf("initial Save failed: %s", state.notice)
	}
	const savedBeforeCompose = initialDisk + "!"
	if raw, err := os.ReadFile(path); err != nil || string(raw) != savedBeforeCompose {
		t.Fatalf("saved bytes before compose = %q, err=%v", raw, err)
	}

	// Preedit, explicit Cancel, and empty Update leave committed text and disk untouched.
	sendComposition(t, input, text.CompositionUpdate, "ni")
	assertLiveComposition(t, doc)
	if doc.Editor.CommittedString() != "alpha\nbeta\ngamma!" {
		t.Fatalf("preedit changed committed text: committed=%q", doc.Editor.CommittedString())
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != savedBeforeCompose {
		t.Fatalf("preedit changed disk bytes: %q, err=%v", raw, err)
	}
	sendComposition(t, input, text.CompositionCancel, "")
	if doc.Editor.CompositionActive() || doc.Dirty() || doc.Editor.CanRedo() || doc.Editor.String() != "alpha\nbeta\ngamma!" {
		t.Fatalf("cancel left ghost state: text=%q active=%v dirty=%v", doc.Editor.String(), doc.Editor.CompositionActive(), doc.Dirty())
	}
	sendComposition(t, input, text.CompositionUpdate, "pin")
	sendComposition(t, input, text.CompositionUpdate, "")
	if doc.Editor.CompositionActive() || doc.Dirty() || doc.Editor.String() != "alpha\nbeta\ngamma!" {
		t.Fatalf("empty update committed or left ghost text: text=%q active=%v dirty=%v", doc.Editor.String(), doc.Editor.CompositionActive(), doc.Dirty())
	}

	// Selection replacement via Result commits once as a single Undo unit.
	doc.Editor.SetSelection(text.Range{Start: 10, End: 6})
	doc.Editor.ClearHistory()
	doc.Editor.SetSavePoint()
	next := sendComposition(t, input, text.CompositionResult, "你")
	if next.Value != "alpha\n你\ngamma!" || doc.Editor.String() != "alpha\n你\ngamma!" || !doc.Dirty() {
		t.Fatalf("result = %+v text=%q dirty=%v", next, doc.Editor.String(), doc.Dirty())
	}
	if !doc.Editor.Undo() || doc.Editor.String() != "alpha\nbeta\ngamma!" || doc.Dirty() {
		t.Fatalf("single Undo failed: text=%q dirty=%v", doc.Editor.String(), doc.Dirty())
	}
	if doc.Editor.CanUndo() {
		t.Fatal("result created more than one Undo unit")
	}
	if !doc.Editor.Redo() || doc.Editor.String() != "alpha\n你\ngamma!" || !doc.Dirty() {
		t.Fatalf("Redo failed: text=%q dirty=%v", doc.Editor.String(), doc.Dirty())
	}

	// Live preedit active during Save must cancel before writing disk bytes.
	doc.Editor.MoveTo(doc.Editor.RuneCount(), false)
	sendComposition(t, input, text.CompositionUpdate, "ghost")
	assertLiveComposition(t, doc)
	state.command("Save")
	const wantSaved = "alpha\r\n你\ngamma!"
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != wantSaved {
		t.Fatalf("saved bytes = %q, want %q, err=%v", raw, wantSaved, err)
	}
	if doc.Editor.CompositionActive() || doc.Editor.String() != "alpha\n你\ngamma!" || doc.Dirty() {
		t.Fatalf("Save left provisional state: text=%q active=%v dirty=%v", doc.Editor.String(), doc.Editor.CompositionActive(), doc.Dirty())
	}

	reopened := newStartupModel([]string{path}, filepath.Join(root, "state", "reopen.json")).space.Current()
	if reopened.Editor.String() != "alpha\n你\ngamma!" || reopened.EOLSequence() != "WL" {
		t.Fatalf("reopened document = %q EOL=%q", reopened.Editor.String(), reopened.EOLSequence())
	}
}

func verifyNativeCompositionSplitAndFocus(t *testing.T, buildConfig func(*model) app.Config, width, height int) {
	t.Helper()
	root := t.TempDir()
	leftPath := filepath.Join(root, "left.txt")
	rightPath := filepath.Join(root, "right.txt")
	if err := os.WriteFile(leftPath, []byte("left"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rightPath, []byte("right"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Independent split panes: active right pane preedit cancels on non-editor focus and preserves first key back.
	state := newStartupModel([]string{leftPath, rightPath}, filepath.Join(root, "session1.json"))
	left, right := state.space.Documents[0], state.space.Documents[1]
	state.splitEnabled, state.activePane = true, 1
	state.paneDocs = [2]*document.Document{left, right}
	state.paneOwner[right] = 1
	state.space.Select(1)

	driver, err := app.NewDriver(buildConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if err := driver.Resize(width, height); err != nil {
		t.Fatal(err)
	}
	clickID(t, driver, rightEditorID)

	right.Editor.MoveTo(right.Editor.RuneCount(), false)
	rightInput := documentCompositionInput(t, state, 1)
	if !rightInput.State.TentativeComposition {
		t.Fatalf("right split pane lacked tentative capability: %+v", rightInput.State)
	}
	sendComposition(t, rightInput, text.CompositionUpdate, "右")
	assertLiveComposition(t, right)

	// Focus away to query target cancels right preedit without touching left document.
	state.pointerCompositionAway(queryID)
	state.reconcileTextOwner(queryID, &app.TextInput{Editor: state.query})
	if right.Editor.CompositionActive() || right.Editor.String() != "right" || right.Dirty() {
		t.Fatalf("focus transition left right preedit: %q active=%v dirty=%v", right.Editor.String(), right.Editor.CompositionActive(), right.Dirty())
	}
	if left.Editor.String() != "left" || left.Dirty() {
		t.Fatalf("right focus transition touched left pane: %q dirty=%v", left.Editor.String(), left.Dirty())
	}

	// Refocus right pane and verify first key arrives without loss.
	clickID(t, driver, rightEditorID)
	right.Editor.MoveTo(right.Editor.RuneCount(), false)
	if err := driver.Type("k"); err != nil {
		t.Fatal(err)
	}
	if right.Editor.String() != "rightk" {
		t.Fatalf("first key after focus transition = %q, want %q", right.Editor.String(), "rightk")
	}

	// Shared document across both panes: preedit in right pane cancels on switch to left pane, then first key hits left.
	sharedState := newStartupModel([]string{leftPath}, filepath.Join(root, "session2.json"))
	shared := sharedState.space.Current()
	sharedState.splitEnabled, sharedState.activePane = true, 1
	sharedState.paneDocs = [2]*document.Document{shared, shared}

	sharedDriver, err := app.NewDriver(buildConfig(sharedState), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer sharedDriver.Close()
	if err := sharedDriver.Resize(width, height); err != nil {
		t.Fatal(err)
	}
	clickID(t, sharedDriver, rightEditorID)
	shared.Editor.MoveTo(shared.Editor.RuneCount(), false)
	sharedInput := documentCompositionInput(t, sharedState, 1)
	sendComposition(t, sharedInput, text.CompositionUpdate, "共")
	assertLiveComposition(t, shared)

	clickID(t, sharedDriver, editorID)
	if shared.Editor.CompositionActive() || shared.Editor.String() != "left" || shared.Dirty() {
		t.Fatalf("shared split handoff retained preedit: %q active=%v dirty=%v", shared.Editor.String(), shared.Editor.CompositionActive(), shared.Dirty())
	}
	shared.Editor.MoveTo(shared.Editor.RuneCount(), false)
	if err := sharedDriver.Type("L"); err != nil {
		t.Fatal(err)
	}
	if shared.Editor.String() != "leftL" {
		t.Fatalf("first key in shared left pane = %q, want %q", shared.Editor.String(), "leftL")
	}
}

func verifyNativeCompositionPostChooserFocus(t *testing.T, buildConfig func(*model) app.Config, width, height int) {
	t.Helper()
	for _, action := range []string{"open-cancel", "save-as-cancel"} {
		t.Run(action, func(t *testing.T) {
			root := t.TempDir()
			leftPath := filepath.Join(root, "left.txt")
			rightPath := filepath.Join(root, "right.txt")
			if err := os.WriteFile(leftPath, []byte("left"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(rightPath, []byte("base"), 0o600); err != nil {
				t.Fatal(err)
			}
			state := newStartupModel([]string{leftPath, rightPath}, filepath.Join(root, "session.json"))
			left, right := state.space.Documents[0], state.space.Documents[1]
			state.splitEnabled, state.activePane = true, 1
			state.paneDocs = [2]*document.Document{left, right}
			state.paneOwner[right] = 1
			state.space.Select(1)

			driver, err := app.NewDriver(buildConfig(state), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer driver.Close()
			if err := driver.Resize(width, height); err != nil {
				t.Fatal(err)
			}
			clickID(t, driver, rightEditorID)
			right.Editor.MoveTo(right.Editor.RuneCount(), false)
			rightInput := documentCompositionInput(t, state, 1)
			sendComposition(t, rightInput, text.CompositionUpdate, "待")
			assertLiveComposition(t, right)

			if action == "open-cancel" {
				if err := driver.QueueOpenFiles(nil, app.ErrCanceled); err != nil {
					t.Fatal(err)
				}
				state.command("Open...")
			} else {
				if err := driver.QueueSaveFile("", app.ErrCanceled); err != nil {
					t.Fatal(err)
				}
				state.command("Save As...")
			}
			requireEditorCommandFocus(t, driver, rightEditorID)
			if right.Editor.CompositionActive() || right.Editor.String() != "base" || right.Dirty() {
				t.Fatalf("chooser left provisional state: %q active=%v dirty=%v", right.Editor.String(), right.Editor.CompositionActive(), right.Dirty())
			}
			if err := driver.Type("z"); err != nil {
				t.Fatal(err)
			}
			if right.Editor.String() != "basez" {
				t.Fatalf("first key after chooser = %q, want %q", right.Editor.String(), "basez")
			}
			if raw, err := os.ReadFile(rightPath); err != nil || string(raw) != "base" {
				t.Fatalf("chooser changed disk bytes: %q, err=%v", raw, err)
			}
		})
	}
}

func verifyNativeCompositionEnableFallback(t *testing.T, buildConfig func(*model) app.Config) {
	t.Helper()
	state := newModel()
	buildConfig(state)
	doc := state.space.Current()
	doc.Editor.Restrict(func(rune) bool { return true }, 1)
	input := documentCompositionInput(t, state, 0)
	if doc.Editor.TentativeCompositionEnabled() || input.State.TentativeComposition {
		t.Fatal("restricted editor advertised tentative composition")
	}
	if !state.compositionFallback[doc.Editor] {
		t.Fatal("enable failure was not recorded as an explicit legacy fallback")
	}
	if state.notice == "" {
		t.Fatal("enable failure did not record an explicit fallback notice")
	}
}
