package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestDocumentMapDrawsBookmarkAndSearchHighlightMarkers(t *testing.T) {
	state := newModel()
	doc := state.space.Current()
	var sb strings.Builder
	for i := 1; i <= 60; i++ {
		if i == 15 || i == 45 {
			fmt.Fprintf(&sb, "line %02d needle target\n", i)
		} else {
			fmt.Fprintf(&sb, "line %02d regular code\n", i)
		}
	}
	doc.Editor.Insert(sb.String())
	doc.Editor.ClearHistory()
	doc.GoToLine(10)
	state.command("Toggle Bookmark")
	doc.GoToLine(50)
	state.command("Toggle Bookmark")

	state.documentMapVisible = true
	state.searchOpen = true
	state.query.Insert("needle")

	var canvas gfx.Canvas
	state.paint(&canvas, gfx.Size{Width: 960, Height: 600})

	palette := state.palette()
	wantMatch := palette.warning
	wantMatch.Alpha = 0.95
	bookmarkMarks, searchMarks := 0, 0
	for _, rect := range canvas.Rectangles() {
		if rect.Color == palette.bookmark && rect.Bounds.X >= state.documentMapContent.X {
			bookmarkMarks++
		}
		if rect.Color == wantMatch && rect.Bounds.X >= state.documentMapContent.X {
			searchMarks++
		}
	}
	if bookmarkMarks != 2 {
		t.Fatalf("bookmark marker count = %d, want 2", bookmarkMarks)
	}
	if searchMarks != 2 {
		t.Fatalf("search highlight marker count = %d, want 2", searchMarks)
	}

	// Incremental search markers should also appear when incremental search is active.
	state.searchOpen = false
	state.incrementOpen = true
	state.incrementHighlight = true
	state.incrementQuery.Insert("needle")
	state.refreshIncrementMatches()
	canvas.Reset()
	state.paint(&canvas, gfx.Size{Width: 960, Height: 600})
	incMarks := 0
	for _, rect := range canvas.Rectangles() {
		if rect.Color == wantMatch && rect.Bounds.X >= state.documentMapContent.X {
			incMarks++
		}
	}
	if incMarks != 2 {
		t.Fatalf("incremental marker count = %d, want 2", incMarks)
	}
}
