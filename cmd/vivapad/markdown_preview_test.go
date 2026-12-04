package main

import (
	"testing"

	"github.com/vivaui/viva/headless"
)

func TestMarkdownPreviewSplitAndClose(t *testing.T) {
	state, driver := startDriver(t)
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	doc.Editor.Insert("# Heading\n\nSome **bold** text.\n\n- bullet one\n\n> quote note\n\n```go\nreturn\n```\n\n| A | B |\n| - | - |\n| 1 | 2 |\n")
	state.languages[doc] = ".md"

	state.command(markdownPreviewCommand)
	if !state.markdownPreviewOpen || !state.shouldShowMarkdownPreview(doc) {
		t.Fatal("expected Markdown preview active")
	}
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) != 0 {
		t.Fatalf("markdown preview layout problems: %+v", problems)
	}

	snap := driver.Snapshot()
	found := false
	for _, h := range snap.Hits {
		if h.ID == markdownPreviewID {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("missing markdownPreviewID hit region")
	}

	state.chineseUI = true
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) != 0 {
		t.Fatalf("markdown preview zh-CN layout problems: %+v", problems)
	}

	clickID(t, driver, markdownPreviewCloseID)
	if state.markdownPreviewOpen {
		t.Fatal("markdownPreviewCloseID did not close preview")
	}
}
