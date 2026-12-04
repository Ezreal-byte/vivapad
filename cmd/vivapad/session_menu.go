package main

import "github.com/vivaui/viva/gfx"

var sessionCommands = [...]string{"Load Session...", "Save Session..."}

func (state *model) paintSessionMenu(canvas *gfx.Canvas, size gfx.Size, parentRight float32) {
	palette := state.palette()
	width := min(float32(220), size.Width-parentRight-4)
	height := float32(len(sessionCommands))*27 + 8
	x := parentRight
	y := min(menuHeight+4+13*fileMenuRowHeight, max(menuHeight, size.Height-statusHeight-height-4))
	canvas.PushLayer(3)
	state.paintElevatedSurface(canvas, gfx.Rect{X: x, Y: y, Width: width, Height: height}, 8)
	selected := -1
	for index, command := range sessionCommands {
		item := gfx.Rect{X: x + 4, Y: y + 4 + float32(index)*27, Width: width - 8, Height: 27}
		id := sessionScope.At(index)
		if canvas.Hovered() == id {
			canvas.Rounded(item, 5, palette.hover)
		}
		display := state.preferenceText(command)
		smallLabel(canvas, canvas.FitLine(display, 11, gfx.WeightRegular, item.Width-18), gfx.Rect{X: item.X + 9, Y: item.Y, Width: item.Width - 18, Height: item.Height}, palette.text, 11)
		canvas.HitWithOptions(id, item, command, gfx.HitOptions{Role: gfx.RoleMenuItem, Hint: display})
		if canvas.Clicked(id) {
			selected = index
		}
	}
	canvas.PopLayer()
	if selected >= 0 {
		state.command(sessionCommands[selected])
	}
}
