package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
)

func TestScratchDiffCreatesCleanDualEditableCompare(t *testing.T) {
	state, driver := startDriver(t)
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	state.chineseUI = true
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	// Click the Scratch Diff pill directly on the empty launchpad!
	clickID(t, driver, emptyLaunchScratchDiffID)
	if !state.splitEnabled || state.comparison == nil {
		t.Fatalf("expected split compare active after Scratch Diff, split=%t comp=%v", state.splitEnabled, state.comparison)
	}
	left := state.paneDocument(0)
	right := state.paneDocument(1)
	if left == nil || right == nil || left == right {
		t.Fatalf("expected two distinct scratch docs, got left=%v right=%v", left, right)
	}
	if left.Dirty() || right.Dirty() {
		t.Fatalf("fresh scratch diff tabs must start clean, got left.Dirty=%t right.Dirty=%t", left.Dirty(), right.Dirty())
	}

	left.Editor.Insert("{\n  \"env\": \"staging\",\n  \"replicas\": 2\n}\n")
	right.Editor.Insert("{\n  \"env\": \"prod\",\n  \"replicas\": 5\n}\n")
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if state.comparison == nil || len(state.comparison.result.Hunks) == 0 {
		t.Fatal("expected live diff hunks after editing Scratch A and Scratch B")
	}
}

func TestTabTearOffCleanDiskAndDirtyDraftHandoff(t *testing.T) {
	state, driver := startDriver(t)
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}

	var launched [][]string
	state.launchWindow = func(args ...string) error {
		launched = append(launched, slices.Clone(args))
		return nil
	}

	diskPath := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(diskPath, []byte("# Hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state.openDocumentPaths([]string{diskPath})
	scratch := state.space.NewDocument()
	scratch.Name = "unsaved.json"
	scratch.Editor.Insert("{\"draft\": true}\n")
	state.languages[scratch] = ".json"
	state.showInActivePane(scratch)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	// 1. Drag dirty scratch tab outside top window edge (Y = -48) to tear off!
	var scratchTabBounds gfx.Rect
	foundTab := false
	idx := state.tabHitIndex(scratch)
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID == tabScope.At(idx) {
			scratchTabBounds = hit.Bounds
			foundTab = true
			break
		}
	}
	if !foundTab {
		t.Fatal("could not find scratch tab hit target")
	}
	tx := scratchTabBounds.X + scratchTabBounds.Width/2
	ty := scratchTabBounds.Y + scratchTabBounds.Height/2
	if err := driver.Press(tx, ty, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(tx, -48); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(tx, -48, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}

	if len(launched) != 1 {
		t.Fatalf("expected 1 tear-off launch, got %d", len(launched))
	}
	args := launched[0]
	if len(args) != 3 || args[0] != newWindowFlag || args[1] != tearoffDraftFlag {
		t.Fatalf("unexpected tearoff draft args: %q", args)
	}
	if state.documentIndex(scratch) >= 0 {
		t.Fatal("expected torn-off scratch tab removed from source window")
	}
	if state.pendingClose >= 0 {
		t.Fatal("tear-off must not trigger discard confirmation dialog")
	}

	// Verify destination independent window restores the unsaved draft losslessly and deletes temp file.
	draftFile := args[2]
	if _, err := os.Stat(draftFile); err != nil {
		t.Fatalf("expected tearoff handoff file to exist before child startup: %v", err)
	}
	childState, childDriver := startDriver(t)
	plan := parseLaunchPlan(args[1:], fileExistsOnDisk)
	childState.applyLaunchPlan(plan, "", false)
	if err := childDriver.Pump(); err != nil {
		t.Fatal(err)
	}
	restored := childState.space.Current()
	if restored.Name != "unsaved.json" || restored.Editor.String() != "{\"draft\": true}\n" || !restored.Dirty() || childState.languages[restored] != ".json" {
		t.Fatalf("restored draft mismatch: name=%q text=%q dirty=%t lang=%q", restored.Name, restored.Editor.String(), restored.Dirty(), childState.languages[restored])
	}
	if _, err := os.Stat(draftFile); !os.IsNotExist(err) {
		t.Fatalf("expected tearoff temp file removed after applyLaunchPlan, stat err=%v", err)
	}

	// 2. Clean disk tab tear-off via command when >= 2 tabs exist.
	extra := state.space.NewDocument()
	extra.Editor.Insert("keep\n")
	var openedDiskPath string
	for i, d := range state.space.Documents {
		if filepath.Base(d.Path) == "notes.md" {
			openedDiskPath = d.Path
			state.space.Select(i)
			state.showInActivePane(d)
			break
		}
	}
	if openedDiskPath == "" {
		t.Fatal("notes.md tab not found")
	}
	state.command(moveTabNewWindowCommand)
	if len(launched) != 2 || !slices.Equal(launched[1], []string{newWindowFlag, "--", openedDiskPath}) {
		t.Fatalf("expected clean disk tearoff args [--new-window -- %s], got %v", openedDiskPath, launched)
	}
}

func TestTabTearOffPreservesEncodingBOMAndLineEnding(t *testing.T) {
	state, driver := startDriver(t)
	var launched [][]string
	state.launchWindow = func(args ...string) error {
		launched = append(launched, slices.Clone(args))
		return nil
	}

	// 1. Untitled draft with GB18030 + CRLF.
	keep := state.space.Current()
	keep.Editor.Insert("stay\n")

	draft := state.space.NewDocument()
	draft.Name = "legacy.txt"
	draft.Editor.Insert("中文草稿\n第二行\n")
	draft.SetEncoding(document.GB18030)
	draft.SetLineEnding(document.CRLF)
	state.space.Select(1)
	state.showInActivePane(draft)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	state.command(moveTabNewWindowCommand)
	if len(launched) != 1 || len(launched[0]) != 3 || launched[0][1] != tearoffDraftFlag {
		t.Fatalf("unexpected tearoff args for dirty draft: %v", launched)
	}
	child1, driver1 := startDriver(t)
	child1.applyLaunchPlan(parseLaunchPlan(launched[0][1:], fileExistsOnDisk), "", false)
	if err := driver1.Pump(); err != nil {
		t.Fatal(err)
	}
	restored1 := child1.space.Current()
	if restored1.Encoding() != document.GB18030 || restored1.LineEnding() != document.CRLF || !restored1.Dirty() {
		t.Fatalf("untitled draft format lost: enc=%v eol=%v dirty=%t", restored1.Encoding(), restored1.LineEnding(), restored1.Dirty())
	}

	// 2. Dirty disk file with UTF-8 BOM + CR (format-only change without text change).
	diskPath := filepath.Join(t.TempDir(), "bom.txt")
	if err := os.WriteFile(diskPath, []byte("hello\nworld\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state.openDocumentPaths([]string{diskPath})
	diskDoc := state.space.Current()
	diskDoc.SetUTF8BOM(true)
	diskDoc.SetLineEnding(document.CR)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	state.command(moveTabNewWindowCommand)
	if len(launched) != 2 || len(launched[1]) != 3 || launched[1][1] != tearoffDraftFlag {
		t.Fatalf("unexpected tearoff args for dirty disk file: %v", launched)
	}
	child2, driver2 := startDriver(t)
	child2.applyLaunchPlan(parseLaunchPlan(launched[1][1:], fileExistsOnDisk), "", false)
	if err := driver2.Pump(); err != nil {
		t.Fatal(err)
	}
	restored2 := child2.space.Current()
	if !restored2.UTF8BOM() || restored2.LineEnding() != document.CR || !restored2.Dirty() {
		t.Fatalf("disk draft format lost: bom=%t eol=%v dirty=%t", restored2.UTF8BOM(), restored2.LineEnding(), restored2.Dirty())
	}
}
