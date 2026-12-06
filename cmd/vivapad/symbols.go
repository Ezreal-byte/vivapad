package main

import "github.com/vivaui/viva/gfx"

var symbolCommands = [...]string{
	"Show Space and Tab", "Show End of Line", "Show Non-Printing Characters",
	"Show Control Characters & Unicode EOL", "Show All Characters", "Show Indent Guide", "Show Wrap Symbol",
}

func (state *model) paintSymbolMenu(canvas *gfx.Canvas, size gfx.Size, parentRight float32) {
	state.paintCommandSubmenu(canvas, size, parentRight, submenuSpec{
		Scope: symbolScope, Commands: symbolCommands[:], MaxWidth: 230, AnchorY: menuHeight + 4 + 9*27, Checkable: true,
	})
}
