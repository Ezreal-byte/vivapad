package main

import "github.com/vivaui/viva/gfx"

var closeMultipleCommands = [...]string{
	"Close All but Active Document", "Close All but Pinned Documents", "Close All to the Left", "Close All to the Right", "Close All Unchanged",
}

func (state *model) paintCloseMultipleMenu(canvas *gfx.Canvas, size gfx.Size, parentRight float32) {
	state.paintCommandSubmenu(canvas, size, parentRight, submenuSpec{
		Scope: closeMultipleScope, Commands: closeMultipleCommands[:], MaxWidth: 290, AnchorY: menuHeight + 4 + 15*fileMenuRowHeight,
	})
}
