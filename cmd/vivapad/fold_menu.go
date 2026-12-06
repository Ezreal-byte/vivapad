package main

import (
	"strconv"

	"github.com/vivaui/viva/gfx"
)

func (state *model) paintFoldLevelMenu(canvas *gfx.Canvas, size gfx.Size, parentRight float32) {
	width := min(float32(220), size.Width-8)
	x := min(parentRight, size.Width-width-4)
	var commands [8]string
	prefix := "Fold Level "
	if state.foldMenuUnfold {
		prefix = "Unfold Level "
	}
	for index := range commands {
		commands[index] = prefix + strconv.Itoa(index+1)
	}
	state.paintCommandSubmenu(canvas, size, parentRight, submenuSpec{
		Scope: foldLevelScope, Commands: commands[:], Width: width, X: x, AnchorY: max(menuHeight, menuHeight+4+15*20),
	})
}
