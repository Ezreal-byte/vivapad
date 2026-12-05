package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func TestMarkdownSyncScrollAndToggle(t *testing.T) {
	state, driver := startDriver(t)
	if err := driver.Resize(1100, 620); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	doc.Name = "guide.md"
	state.languages[doc] = ".md"

	var sb strings.Builder
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&sb, "## Section %d\n\nDetailed documentation paragraph %d with **markdown** formatting.\n\n", i, i)
	}
	doc.Editor.Insert(sb.String())
	doc.Editor.MoveTo(0, false)

	state.command(markdownPreviewCommand)
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) > 0 {
		t.Fatalf("markdown preview controls layout issues: %+v", problems)
	}
	if state.markdownMaxScroll <= 0 || state.codeEditor().MaxScrollY() <= 0 {
		t.Fatalf("expected scrollable editor and preview: edMax=%v prevMax=%v", state.codeEditor().MaxScrollY(), state.markdownMaxScroll)
	}

	// Editor scroll -> Preview scroll
	ed := state.codeEditor()
	ed.SetScrollY(ed.MaxScrollY() * 0.6)
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if state.markdownScrollY <= 0 {
		t.Fatalf("preview did not sync scroll from editor: markdownScrollY=%v", state.markdownScrollY)
	}

	// Preview scroll -> Editor scroll
	prevScrollBefore := state.markdownScrollY
	edScrollBefore := ed.ScrollY()
	var previewBounds gfx.Rect
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID == markdownPreviewID {
			previewBounds = hit.Bounds
			break
		}
	}
	if err := driver.Scroll(gfx.ScrollEvent{X: previewBounds.X + 20, Y: previewBounds.Y + 40, DeltaY: -240}); err != nil {
		t.Fatal(err)
	}
	if state.markdownScrollY == prevScrollBefore {
		if err := driver.Scroll(gfx.ScrollEvent{X: previewBounds.X + 20, Y: previewBounds.Y + 40, DeltaY: 240}); err != nil {
			t.Fatal(err)
		}
	}
	if state.markdownScrollY == prevScrollBefore || ed.ScrollY() == edScrollBefore {
		t.Fatalf("preview->editor sync did not move: prev=%v->%v ed=%v->%v", prevScrollBefore, state.markdownScrollY, edScrollBefore, ed.ScrollY())
	}

	// Turn Sync OFF via button -> scrolling editor stops changing markdownScrollY
	clickID(t, driver, markdownSyncBtnID)
	if state.markdownSyncEnabled() {
		t.Fatal("Sync button did not disable sync scrolling")
	}
	frozenPreviewY := state.markdownScrollY
	ed.SetScrollY(0)
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if state.markdownScrollY != frozenPreviewY {
		t.Fatalf("preview synced while sync was disabled: got %v, want %v", state.markdownScrollY, frozenPreviewY)
	}
}

func TestMarkdownExportHTMLAndPrivatePathRefusal(t *testing.T) {
	dir := t.TempDir()
	state, driver := startDriver(t)
	if err := driver.Resize(1100, 620); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	doc.Name = "release-notes.md"
	state.languages[doc] = ".md"
	doc.Editor.Insert("# Title\n\nHello **HTML** export with `code`.\n")
	state.command(markdownPreviewCommand)
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(dir, "release-notes.html")
	state.saveHTMLPicker = func(opts app.SaveFileOptions) (string, error) {
		if opts.SuggestedName != "release-notes.html" {
			t.Fatalf("SuggestedName = %q, want release-notes.html", opts.SuggestedName)
		}
		return outPath, nil
	}
	clickID(t, driver, markdownExportHTMLID)
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("exported HTML missing: %v", err)
	}
	htmlStr := string(raw)
	if !strings.Contains(htmlStr, "<h1>Title</h1>") || !strings.Contains(htmlStr, "<strong>HTML</strong>") {
		t.Fatalf("unexpected exported HTML content: %s", htmlStr)
	}

	// Refuse overwriting internal preferences file path
	privPath := filepath.Join(dir, "prefs.json")
	state.preferencesPath = privPath
	if err := os.WriteFile(privPath, []byte(`{"keep":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	state.saveHTMLPicker = func(app.SaveFileOptions) (string, error) {
		return privPath, nil
	}
	state.command(exportMarkdownHTMLCommand)
	after, err := os.ReadFile(privPath)
	if err != nil || string(after) != `{"keep":true}` {
		t.Fatalf("private file was overwritten: %q, %v", string(after), err)
	}
}
