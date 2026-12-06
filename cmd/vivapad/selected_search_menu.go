package main

import "github.com/vivaui/viva/gfx"

var selectedSearchCommands = [...]string{
	"Select and Find Next", "Select and Find Previous",
	"Find (Volatile) Next", "Find (Volatile) Previous",
}

func (state *model) paintSelectedSearchMenu(canvas *gfx.Canvas, size gfx.Size, parentRight, parentY float32) {
	state.paintCommandSubmenu(canvas, size, parentRight, submenuSpec{
		Scope: selectedSearchScope, Commands: selectedSearchCommands[:], MaxWidth: 254, AnchorY: parentY,
	})
}
