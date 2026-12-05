package main

import "github.com/vivaui/viva/gfx"

// paintDialogSurface renders the unified elevated rounded surface used by all
// desktop modal dialogs so legacy and new panels share one visual language.
func (state *model) paintDialogSurface(canvas *gfx.Canvas, bounds gfx.Rect) {
	surface := state.settingsColors()
	canvas.Elevate(bounds, 12, gfx.ShadowLG)
	canvas.RoundedBorder(bounds, 12, 1, surface.border, surface.canvas)
}

// paintDialogHeaderClose renders the unified 28x28 rounded close button in the
// top-right corner of modal dialogs.
func (state *model) paintDialogHeaderClose(canvas *gfx.Canvas, id gfx.ID, bounds gfx.Rect, label string) bool {
	palette := state.palette()
	surface := state.settingsColors()
	bg := surface.tile
	if canvas.Hovered() == id {
		bg = surface.tileHover
	}
	canvas.RoundedBorder(bounds, 8, 1, surface.border, bg)
	if canvas.FocusVisible() == id {
		canvas.RoundedBorder(bounds, 8, 1.5, surface.accent, gfx.Color{})
	}
	canvas.DrawIcon(closeIcon, centeredIconBounds(bounds, 13), palette.muted)
	return hitButton(canvas, id, bounds, label)
}

// paintDialogButton renders a rounded action button with hover, focus, and
// optional primary accent styling consistent with Preferences and Update UI.
func (state *model) paintDialogButton(canvas *gfx.Canvas, id gfx.ID, bounds gfx.Rect, label string, primary, disabled bool) bool {
	palette := state.palette()
	surface := state.settingsColors()
	fill, ink, border := surface.btnBg, surface.btnText, surface.btnBorder
	weight := gfx.WeightMedium
	if disabled {
		ink = palette.muted
	} else if primary {
		fill, ink, border, weight = surface.primaryBg, surface.primaryText, surface.primaryBg, gfx.WeightMedium
		if canvas.Hovered() == id {
			fill = surface.primaryHoverBg
			border = surface.primaryHoverBg
		}
	} else if canvas.Hovered() == id {
		fill = surface.btnHoverBg
		border = surface.accentBorder
	}
	if canvas.FocusVisible() == id {
		border = surface.accent
	}
	canvas.RoundedBorder(bounds, 8, 1, border, fill)
	canvas.LabelCenter(canvas.FitLine(label, state.interfaceSize(12), weight, max(0, bounds.Width-10)), bounds, gfx.TextStyle{
		Size: state.interfaceSize(12), Weight: weight, Color: ink,
	})
	canvas.HitWithOptions(id, bounds, label, gfx.HitOptions{Role: gfx.RoleButton, Disabled: disabled})
	return !disabled && canvas.Clicked(id)
}
