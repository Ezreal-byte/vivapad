package main

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
	"vivapad/internal/syntax"
)

var tabColorCommands = [...]string{"Apply Color 1", "Apply Color 2", "Apply Color 3", "Apply Color 4", "Apply Color 5", "Remove Color"}

// Classic light colors from Notepad++ v8.9.8.1, in tabColourId order.
// Store the Windows HLS results so the same defaults paint on every platform.
var tabColorPastels = [...]gfx.Color{
	gfx.RGB24(0xf3f0cb), gfx.RGB24(0xd6f3cb), gfx.RGB24(0xcbdbf3),
	gfx.RGB24(0xf3dacb), gfx.RGB24(0xeecbf3),
}

var tabColorAccents = [...]gfx.Color{
	gfx.RGB24(0xe4d945), gfx.RGB24(0x6de445), gfx.RGB24(0x4585e4),
	gfx.RGB24(0xe48145), gfx.RGB24(0xd045e4),
}

func tabColorCommand(command string) uint8 {
	for index, name := range tabColorCommands {
		if name == command {
			if index == 5 {
				return 0
			}
			return uint8(index + 1)
		}
	}
	return 0
}

func (state *model) setTabColor(command string) {
	doc := state.paneDocument(state.activePane)
	if state.documentIndex(doc) < 0 {
		return
	}
	color := tabColorCommand(command)
	if color == 0 {
		delete(state.tabColors, doc)
	} else {
		state.tabColors[doc] = color
	}
	state.invalidator.Invalidate()
}

func (state *model) restoreTabColors(colors map[string]uint8) {
	for _, doc := range state.space.Documents {
		if color := colors[doc.Path]; color >= 1 && color <= 5 {
			state.tabColors[doc] = color
		}
	}
}

func (state *model) tabColorPaint(doc *document.Document, selected bool) (background, accent gfx.Color) {
	palette := state.palette()
	background, accent = palette.tab, palette.accent
	if selected {
		background = palette.activeTab
	}
	if color := state.tabColors[doc]; color >= 1 && color <= 5 {
		accent = tabColorAccents[color-1]
		if !selected {
			background = state.tabColorSwatch(color)
		}
	}
	return background, accent
}

func (state *model) paintTabFace(canvas *gfx.Canvas, doc *document.Document, bounds gfx.Rect, tab, pin, close gfx.ID, label string, selected, showPin, showRightControl, showSeparator bool) {
	palette := state.palette()
	background, accent := state.tabColorPaint(doc, selected)
	if selected {
		rounded := bounds
		rounded.Height += 6
		clipH := bounds.Height + 1
		selectedFill := palette.editorBackground
		if state.tabsInTitlebar() {
			clipH = bounds.Height
			selectedFill = palette.toolbarBar
		}
		canvas.Clip(gfx.Rect{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: clipH})
		canvas.RoundedBorder(rounded, 7, 1, palette.chromeLine, selectedFill)
		canvas.Clip(gfx.Rect{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: 2})
		canvas.Rounded(rounded, 7, accent)
		canvas.Unclip()
		canvas.Unclip()
	} else if hover := canvas.Hovered(); hover == tab || hover == pin || hover == close {
		canvas.Rounded(bounds.Inset(gfx.Insets{Bottom: 2}), 6, palette.toolbarHover)
	} else if state.tabColors[doc] != 0 {
		canvas.Rounded(bounds.Inset(gfx.Insets{Bottom: 2}), 6, background)
	}
	if !selected && showSeparator {
		canvas.Fill(gfx.Rect{X: bounds.X + bounds.Width + 1.5, Y: bounds.Y + 6, Width: 1, Height: max(0, bounds.Height-14)}, palette.chromeLine)
	}
	rightReserve := float32(14)
	if showPin {
		rightReserve = 50
	} else if showRightControl {
		rightReserve = 28
	}
	textBounds := gfx.Rect{X: bounds.X + 10, Y: bounds.Y, Width: max(12, bounds.Width-10-rightReserve), Height: bounds.Height - 1}
	state.interfaceLabel(canvas, label, textBounds, palette.text, 11)
}

func (state *model) tabColorSwatch(color uint8) gfx.Color {
	if state.renderTheme == syntax.ClassicLight {
		return tabColorPastels[color-1]
	}
	tint := tabColorAccents[color-1]
	tint.Alpha = 0.22
	return tint.Over(state.palette().tab)
}

func (state *model) tabColorHint(doc *document.Document) string {
	if color := state.tabColors[doc]; color >= 1 && color <= 5 {
		return tabColorCommands[color-1]
	}
	return ""
}

func (state *model) tabColorMenuRow(canvas *gfx.Canvas, item gfx.Rect, command string, checked bool) {
	palette := state.palette()
	if command == "Remove Color" {
		canvas.DrawIcon(closeIcon, gfx.Rect{X: item.X + 8, Y: item.Y + 5, Width: 12, Height: 12}, palette.muted)
		return
	}
	color := tabColorCommand(command)
	if color > 0 {
		canvas.Border(gfx.Rect{X: item.X + 8, Y: item.Y + 4, Width: 14, Height: 14}, 1, palette.border, state.tabColorSwatch(color))
		if checked {
			canvas.Fill(gfx.Rect{X: item.X + 9, Y: item.Y + 17, Width: 12, Height: 2}, tabColorAccents[color-1])
		}
	}
}

func isTabColorCommand(command string) bool {
	return strings.HasPrefix(command, "Apply Color ") && tabColorCommand(command) != 0 || command == "Remove Color"
}
