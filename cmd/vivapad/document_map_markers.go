package main

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
)

func (state *model) paintDocumentMapMarkers(canvas *gfx.Canvas, content gfx.Rect, doc *document.Document, value string) {
	if content.Height <= 0 || len(value) == 0 || doc == nil || doc.Editor == nil {
		return
	}
	palette := state.palette()

	var bookmarks []int
	if state.provisional.doc == doc {
		if stored := state.bookmarks[doc]; stored != nil {
			bookmarks = stored.lines
		}
	} else {
		bookmarks = state.bookmarkLines(doc)
	}

	var matchSpans []text.Span
	switch {
	case state.incrementOpen && state.incrementHighlight && doc == state.space.Current():
		matchSpans = state.incrementMatches
	case state.searchOpen && doc == state.space.Current():
		matchSpans = state.searchMarks()
	case state.markedDocument == doc:
		matchSpans = state.markedSpans
	}

	multiline := strings.IndexByte(value, '\n') >= 0
	if !multiline && len(bookmarks) == 0 && len(matchSpans) == 0 {
		return
	}

	totalLines := max(1, doc.LineCount())
	yForLine := func(line int) float32 {
		if totalLines <= 1 {
			return content.Y + 2
		}
		clamped := min(max(0, line), totalLines-1)
		ratio := float32(clamped) / float32(totalLines-1)
		return content.Y + 2 + ratio*max(0, content.Height-6)
	}

	if multiline {
		caretByte := min(len(value), max(0, doc.Editor.ByteOffset(doc.Editor.Caret())))
		caretLine := strings.Count(value[:caretByte], "\n")
		caretColor := palette.accent
		caretColor.Alpha = 0.65
		canvas.Fill(gfx.Rect{
			X:      content.X + 1,
			Y:      yForLine(caretLine),
			Width:  max(4, content.Width-2),
			Height: 1.5,
		}, caretColor)
	}

	if len(matchSpans) > 0 {
		matchColor := palette.warning
		if matchColor == (gfx.Color{}) {
			matchColor = palette.accent
		}
		matchColor.Alpha = 0.95
		step := max(1, len(matchSpans)/400)
		curOffset, curLine := 0, 0
		lastLine := -1
		markX := content.X + max(6, content.Width-7)
		for i := 0; i < len(matchSpans); i += step {
			pos := min(max(0, matchSpans[i].Start), len(value))
			if pos < curOffset {
				curLine = strings.Count(value[:pos], "\n")
			} else if pos > curOffset {
				curLine += strings.Count(value[curOffset:pos], "\n")
			}
			curOffset = pos
			if curLine == lastLine {
				continue
			}
			lastLine = curLine
			canvas.Fill(gfx.Rect{
				X:      markX,
				Y:      yForLine(curLine),
				Width:  6,
				Height: 2.5,
			}, matchColor)
		}
	}

	for _, line := range bookmarks {
		canvas.Fill(gfx.Rect{
			X:      content.X + 1,
			Y:      yForLine(line),
			Width:  5,
			Height: 3,
		}, palette.bookmark)
	}
}
