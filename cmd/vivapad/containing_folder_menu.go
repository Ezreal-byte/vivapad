package main

import "github.com/vivaui/viva/gfx"

var containingFolderCommands = [...]string{"Explorer", "cmd", "PowerShell", "Folder as Workspace"}

const (
	openCommandPromptCommand = "Open Command Prompt in Containing Folder"
	openPowerShellCommand    = "Open PowerShell in Containing Folder"
)

func (state *model) paintContainingFolderMenu(canvas *gfx.Canvas, size gfx.Size, parentRight float32) {
	selected := state.paintSubmenu(canvas, size, parentRight, submenuSpec{
		Scope: containingFolderScope, Commands: containingFolderCommands[:], MaxWidth: 220, AnchorY: menuHeight + 4 + 18*fileMenuRowHeight,
		Disabled: func(index int, _ string) bool { return state.openConsole == nil && (index == 1 || index == 2) },
	})
	switch selected {
	case 0:
		state.command("Explorer")
	case 1:
		state.command(openCommandPromptCommand)
	case 2:
		state.command(openPowerShellCommand)
	case 3:
		state.command("Folder of Current Document as Workspace")
	}
}
