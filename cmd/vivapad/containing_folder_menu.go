package main

import "github.com/vivaui/viva/gfx"

var containingFolderCommands = [...]string{"Explorer", "cmd", "PowerShell", "Folder as Workspace"}

const (
	openCommandPromptCommand = "Open Command Prompt in Containing Folder"
	openPowerShellCommand    = "Open PowerShell in Containing Folder"
)

func (state *model) paintContainingFolderMenu(canvas *gfx.Canvas, size gfx.Size, parentRight float32) {
	palette := state.palette()
	width := min(float32(220), size.Width-parentRight-4)
	height := float32(len(containingFolderCommands))*27 + 8
	x := parentRight
	y := min(menuHeight+4+18*fileMenuRowHeight, max(menuHeight, size.Height-statusHeight-height-4))
	canvas.PushLayer(3)
	state.paintElevatedSurface(canvas, gfx.Rect{X: x, Y: y, Width: width, Height: height}, 8)
	selected := -1
	for index, command := range containingFolderCommands {
		item := gfx.Rect{X: x + 4, Y: y + 4 + float32(index)*27, Width: width - 8, Height: 27}
		id := containingFolderScope.At(index)
		disabled := state.openConsole == nil && (index == 1 || index == 2)
		if !disabled && canvas.Hovered() == id {
			canvas.Rounded(item, 5, palette.hover)
		}
		color := palette.text
		if disabled {
			color = palette.muted
		}
		display := state.preferenceText(command)
		smallLabel(canvas, canvas.FitLine(display, 11, gfx.WeightRegular, item.Width-18), gfx.Rect{X: item.X + 9, Y: item.Y, Width: item.Width - 18, Height: item.Height}, color, 11)
		canvas.HitWithOptions(id, item, command, gfx.HitOptions{Role: gfx.RoleMenuItem, Disabled: disabled, Hint: display})
		if !disabled && canvas.Clicked(id) {
			selected = index
		}
	}
	canvas.PopLayer()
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
