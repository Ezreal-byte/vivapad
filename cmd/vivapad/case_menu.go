package main

import (
	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
)

var caseCommands = [...]string{
	"UPPERCASE", "lowercase", "Proper Case", "Proper Case (blend)",
	"Sentence case", "Sentence case (blend)", "Invert Case", "Random Case",
}

func (state *model) convertSelectedCase(doc *document.Document, mode document.CaseMode, notice string) {
	selection := doc.Editor.Selection()
	if selection.Start == selection.End {
		state.notice = "Select text to convert"
	} else if doc.ConvertCase(mode) {
		state.notice = notice
	} else {
		state.notice = "Selection unchanged"
	}
}

func (state *model) paintCaseMenu(canvas *gfx.Canvas, size gfx.Size, parentRight float32) {
	state.paintCommandSubmenu(canvas, size, parentRight, submenuSpec{
		Scope: caseScope, Commands: caseCommands[:], MaxWidth: 220, AnchorY: menuHeight + 4 + 11*27,
	})
}
