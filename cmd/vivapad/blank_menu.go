package main

import (
	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
)

var blankCommands = [...]string{
	"Trim Trailing Space", "Trim Leading Space", "Trim Leading and Trailing Space",
	"EOL to Space", "Trim both and EOL to Space", "TAB to Space",
	"Space to TAB (All)", "Space to TAB (Leading)",
}

func blankOperationForCommand(command string) (document.BlankOperation, bool) {
	for index, label := range blankCommands {
		if command == label {
			return document.BlankOperation(index + 1), true
		}
	}
	return 0, false
}

func (state *model) applyBlankOperation(doc *document.Document, operation document.BlankOperation) bool {
	if selection := state.rectangles[state.activePane]; selection.active && selection.doc == doc && selection.value == doc.Editor.String() {
		return false
	}
	changed := false
	state.editWithBookmarkAnchor(doc, func() { changed = doc.ApplyBlankOperation(operation) })
	return changed
}

func (state *model) paintBlankMenu(canvas *gfx.Canvas, size gfx.Size, parentRight float32) {
	state.paintCommandSubmenu(canvas, size, parentRight, submenuSpec{
		Scope: blankScope, Commands: blankCommands[:], MaxWidth: 315, AnchorY: menuHeight + 4 + 12*27,
	})
}
