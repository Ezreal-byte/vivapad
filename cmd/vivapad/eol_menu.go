package main

import "github.com/vivaui/viva/gfx"

var eolCommands = [...]string{"Windows (CR LF)", "Unix (LF)", "Macintosh (CR)"}

func (state *model) paintEOLMenu(canvas *gfx.Canvas, size gfx.Size, parentRight float32) {
	state.paintCommandSubmenu(canvas, size, parentRight, submenuSpec{
		Scope: eolScope, Commands: eolCommands[:], MaxWidth: 230, AnchorY: menuHeight + 4 + 20*16, Checkable: true,
	})
}
