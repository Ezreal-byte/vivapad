package main

import (
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
)

func (state *model) paintColumnDialog(canvas *gfx.Canvas, size gfx.Size) {
	palette := state.palette()
	canvas.SetEscapeTarget(columnCancelID)
	canvas.PushLayer(3)
	canvas.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, gfx.RGBA(0, 0, 0, 0.25))
	canvas.HitWithOptions(dialogBackdropID, gfx.Rect{Width: size.Width, Height: size.Height}, state.tr("Column Editor dialog", "列块编辑器对话框"), gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	canvas.PushLayer(4)
	width, height := min(float32(520), size.Width-32), min(float32(340), size.Height-32)
	x, y := (size.Width-width)/2, (size.Height-height)/2
	canvas.RoundedBorder(gfx.Rect{X: x, Y: y, Width: width, Height: height}, 4, 1, palette.border, palette.popup)
	smallLabel(canvas, state.tr("Column / Multi-Selection Editor", "列块 / 多选区编辑器"), gfx.Rect{X: x + 20, Y: y + 13, Width: width - 40, Height: 27}, palette.text, 15)
	for _, mode := range []struct {
		id     gfx.ID
		label  string
		number bool
		offset float32
	}{
		{columnTextModeID, state.tr("Text", "文本"), false, 20},
		{columnNumberModeID, state.tr("Number", "数字"), true, 126},
	} {
		if state.columnSegment(canvas, mode.id, gfx.Rect{X: x + mode.offset, Y: y + 51, Width: 98, Height: 28}, mode.label, state.columnNumber == mode.number) {
			state.columnNumber, state.columnError, state.columnFocus = mode.number, "", true
		}
	}
	canvas.Fill(gfx.Rect{X: x + 1, Y: y + 89, Width: width - 2, Height: 1}, palette.border)
	theme := state.uiTheme()
	theme.Metrics.ControlHeight, theme.Metrics.FontSizeM, theme.Metrics.RadiusControl = 29, 12, 2
	theme.Border, theme.Ring = palette.border, palette.accent
	if state.columnNumber {
		state.paintColumnNumbers(canvas, theme, x, y, width)
	} else {
		insertLabel := state.tr("Text to insert", "要插入的文本")
		smallLabel(canvas, insertLabel, gfx.Rect{X: x + 20, Y: y + 103, Width: width - 40, Height: 21}, palette.muted, 11)
		components.PaintInput(canvas, theme, gfx.Rect{X: x + 20, Y: y + 126, Width: width - 40, Height: 29}, components.InputSnapshot{
			ID: columnTextID, Label: insertLabel, Value: state.columnText.String(), PlatformEditing: canvas.Focused() == columnTextID,
		})
	}
	if state.columnFocus {
		focus := columnTextID
		if state.columnNumber {
			focus = columnInitialID
		}
		canvas.RequestFocus(focus)
		state.columnFocus = false
	}
	if state.columnError != "" {
		available := width - 40
		if state.columnNumber && state.columnBase == 16 {
			available -= 155
		}
		message := canvas.FitLine(state.statusMessage(state.columnError), 11, gfx.WeightRegular, available)
		smallLabel(canvas, message, gfx.Rect{X: x + 20, Y: y + height - 68, Width: available, Height: 20}, palette.accent, 11)
	}
	canvas.Fill(gfx.Rect{X: x + 1, Y: y + height - 49, Width: width - 2, Height: 1}, palette.border)
	for _, button := range []struct {
		id     gfx.ID
		label  string
		offset float32
	}{{columnApplyID, state.tr("Insert", "插入"), 190}, {columnCancelID, state.tr("Cancel", "取消"), 98}} {
		bounds := gfx.Rect{X: x + width - button.offset, Y: y + height - 39, Width: 80, Height: 28}
		canvas.Border(bounds, 1, palette.border, palette.toolbar)
		canvas.LabelCenter(button.label, bounds, gfx.TextStyle{Size: 12, Color: palette.text})
		if hitButton(canvas, button.id, bounds, button.label) {
			if button.id == columnCancelID {
				state.columnDialogOpen = false
			} else {
				state.applyColumnDialog()
			}
		}
	}
	canvas.PopLayer()
	canvas.PopLayer()
}

func (state *model) paintColumnNumbers(canvas *gfx.Canvas, theme gfx.Theme, x, y, width float32) {
	palette := state.palette()
	fieldWidth := (width - 56) / 3
	for index, field := range []struct {
		id    gfx.ID
		label string
		value string
	}{
		{columnInitialID, state.tr("Initial number", "初始值"), state.columnInitial.String()},
		{columnIncrementID, state.tr("Increase by", "增量"), state.columnIncrement.String()},
		{columnRepeatID, state.tr("Repeat", "重复次数"), state.columnRepeat.String()},
	} {
		fieldX := x + 20 + float32(index)*(fieldWidth+8)
		smallLabel(canvas, field.label, gfx.Rect{X: fieldX, Y: y + 101, Width: fieldWidth, Height: 20}, palette.muted, 11)
		components.PaintInput(canvas, theme, gfx.Rect{X: fieldX, Y: y + 123, Width: fieldWidth, Height: 29}, components.InputSnapshot{
			ID: field.id, Label: field.label, Value: field.value, PlatformEditing: canvas.Focused() == field.id,
		})
	}
	smallLabel(canvas, state.tr("Format", "格式"), gfx.Rect{X: x + 20, Y: y + 165, Width: width - 40, Height: 19}, palette.muted, 11)
	for index, option := range []struct {
		label string
		base  int
	}{{state.tr("Dec", "十进制"), 10}, {state.tr("Hex", "十六进制"), 16}, {state.tr("Oct", "八进制"), 8}, {state.tr("Bin", "二进制"), 2}} {
		bounds := gfx.Rect{X: x + 20 + float32(index)*(width-34)/4, Y: y + 186, Width: (width - 50) / 4, Height: 27}
		if state.columnSegment(canvas, columnBaseScope.At(index), bounds, option.label, state.columnBase == option.base) {
			state.changeColumnBase(option.base)
		}
	}
	smallLabel(canvas, state.tr("Leading", "前导填充"), gfx.Rect{X: x + 20, Y: y + 223, Width: width - 40, Height: 19}, palette.muted, 11)
	for index, label := range []string{state.tr("None", "无"), state.tr("Zeros", "补零"), state.tr("Spaces", "空格")} {
		bounds := gfx.Rect{X: x + 20 + float32(index)*(width-32)/3, Y: y + 244, Width: (width - 48) / 3, Height: 27}
		if state.columnSegment(canvas, columnLeadingScope.At(index), bounds, label, state.columnLeading == document.ColumnLeading(index)) {
			state.columnLeading = document.ColumnLeading(index)
		}
	}
	if state.columnBase == 16 {
		bounds := gfx.Rect{X: x + width - 171, Y: y + 270, Width: 151, Height: 22}
		box := gfx.Rect{X: bounds.X, Y: bounds.Y + 3, Width: 16, Height: 16}
		canvas.Border(box, 1, palette.border, palette.popup)
		if state.columnUppercase {
			canvas.DrawIcon(checkIcon, box.Inset(gfx.All(2)), palette.accent)
		}
		upperLabel := state.tr("Uppercase A-F", "大写字母 A-F")
		smallLabel(canvas, upperLabel, gfx.Rect{X: bounds.X + 24, Y: bounds.Y, Width: 127, Height: 22}, palette.text, 11)
		canvas.HitWithOptions(columnUppercaseID, bounds, upperLabel, gfx.HitOptions{Role: gfx.RoleCheckbox, Checked: state.columnUppercase})
		if canvas.Clicked(columnUppercaseID) {
			state.columnUppercase = !state.columnUppercase
		}
	}
}

func (state *model) columnSegment(canvas *gfx.Canvas, id gfx.ID, bounds gfx.Rect, label string, checked bool) bool {
	palette := state.palette()
	background := palette.popup
	if checked || canvas.Hovered() == id {
		background = palette.hover
	}
	canvas.Border(bounds, 1, palette.border, background)
	color := palette.text
	if checked {
		color = palette.accent
	}
	canvas.LabelCenter(label, bounds, gfx.TextStyle{Size: 11, Color: color})
	canvas.HitWithOptions(id, bounds, label, gfx.HitOptions{Role: gfx.RoleRadio, Checked: checked})
	return canvas.Clicked(id) && !checked
}
