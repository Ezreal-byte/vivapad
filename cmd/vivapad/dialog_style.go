package main

import "github.com/vivaui/viva/gfx"

// paintDialogSurface renders the unified elevated rounded surface used by all
// desktop modal dialogs so legacy and new panels share one visual language.
func (state *model) paintDialogSurface(canvas *gfx.Canvas, bounds gfx.Rect) {
	palette := state.palette()
	canvas.Elevate(bounds, 10, gfx.ShadowLG)
	canvas.RoundedBorder(bounds, 10, 1, palette.border, palette.popup)
}

// paintDialogButton renders a rounded action button with hover, focus, and
// optional primary accent styling consistent with Preferences and Update UI.
func (state *model) paintDialogButton(canvas *gfx.Canvas, id gfx.ID, bounds gfx.Rect, label string, primary, disabled bool) bool {
	palette := state.palette()
	fill, ink, border := palette.toolbar, palette.text, palette.border
	weight := gfx.WeightRegular
	if disabled {
		ink = palette.muted
	} else if primary {
		fill, ink, border, weight = palette.accent, gfx.RGB24(0xffffff), palette.accent, gfx.WeightSemibold
		if canvas.Hovered() == id {
			fill.Alpha = 0.88
		}
	} else if canvas.Hovered() == id {
		fill = palette.hover
	}
	if canvas.FocusVisible() == id {
		border = palette.accent
	}
	canvas.RoundedBorder(bounds, 6, 1, border, fill)
	canvas.LabelCenter(canvas.FitLine(label, state.interfaceSize(12), weight, max(0, bounds.Width-10)), bounds, gfx.TextStyle{
		Size: state.interfaceSize(12), Weight: weight, Color: ink,
	})
	canvas.HitWithOptions(id, bounds, label, gfx.HitOptions{Role: gfx.RoleButton, Disabled: disabled})
	return !disabled && canvas.Clicked(id)
}
