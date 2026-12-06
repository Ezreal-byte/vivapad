package main

import "github.com/vivaui/viva/gfx"

var sessionCommands = [...]string{"Load Session...", "Save Session..."}

func (state *model) paintSessionMenu(canvas *gfx.Canvas, size gfx.Size, parentRight float32) {
	state.paintCommandSubmenu(canvas, size, parentRight, submenuSpec{
		Scope: sessionScope, Commands: sessionCommands[:], MaxWidth: 220, AnchorY: menuHeight + 4 + 13*fileMenuRowHeight,
	})
}
