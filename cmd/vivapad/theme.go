package main

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"vivapad/internal/preferences"
	"vivapad/internal/syntax"
)

type themePalette struct {
	menuBar, toolbarBar, toolbar, tabs, tab, activeTab, dock, mapBackground, statusBar, popup gfx.Color
	chromeLine                                                                                gfx.Color
	border, hover, text, muted, gutter, accent, danger, warning, selectedRow                  gfx.Color
	inputBackground, invalidInput                                                             gfx.Color
	editorBackground, editorForeground, gutterForeground, selection, selectionText            gfx.Color
	toolbarInk, toolbarDisabled, toolbarSelected, toolbarHover, toolbarPressed                gfx.Color
	toolbarFocus, toolbarSeparator, pin, bookmark, mapViewport, mapLine, invisible            gfx.Color
	findMark, findMatch                                                                       gfx.Color
	tokenMarks                                                                                [5]gfx.Color
	changeReverted, changeSaved, changeModified, changeRevertedModified                       gfx.Color
	diff                                                                                      [3]gfx.Color
}

var classicPalette = themePalette{
	menuBar: gfx.RGB24(0xf3f5f8), toolbarBar: gfx.RGB24(0xf3f5f8), toolbar: gfx.RGB24(0xffffff),
	tabs: gfx.RGB24(0xeceff4), tab: gfx.RGB24(0xe2e6ee), activeTab: gfx.RGB24(0xffffff),
	dock: gfx.RGB24(0xf8f9fb), mapBackground: gfx.RGB24(0xf7f8fa), statusBar: gfx.RGB24(0xf3f5f8), popup: gfx.RGB24(0xffffff),
	chromeLine: gfx.RGB24(0xe2e6ed),
	border:     gfx.RGB24(0xd0d5df), hover: gfx.RGB24(0xeef2f7), text: gfx.RGB24(0x272a2f), muted: gfx.RGB24(0x6b7280),
	gutter: gfx.RGB24(0xe0e0e0), accent: gfx.RGB24(0x2563eb), danger: gfx.RGB24(0xd7263d), warning: gfx.RGB24(0xb45309),
	selectedRow: gfx.RGB24(0xe6eefa), inputBackground: gfx.RGB24(0xffffff), invalidInput: gfx.RGB24(0xffeaed),
	editorBackground: gfx.RGB24(0xffffff), editorForeground: gfx.RGB24(0x272a2f), gutterForeground: gfx.RGB24(0x737373),
	selection: gfx.RGB24(0xb5d3ff), selectionText: gfx.RGB24(0x111827),
	toolbarInk: gfx.RGB24(0x374151), toolbarDisabled: gfx.RGB24(0x9ca3af), toolbarSelected: gfx.RGB24(0xdbeafe),
	toolbarHover: gfx.RGB24(0xe6eaf1), toolbarPressed: gfx.RGB24(0xdbe1eb), toolbarFocus: gfx.RGB24(0x2563eb), toolbarSeparator: gfx.RGB24(0xd5dbe5),
	pin: gfx.RGB24(0x2563eb), bookmark: gfx.RGB24(0x2b68bb), mapViewport: gfx.RGB24(0xebf2ff), mapLine: gfx.RGB24(0x9ea5ac), invisible: gfx.RGB24(0x92969d),
	findMark:       gfx.RGBA(255, 0, 0, 100.0/255),
	tokenMarks:     [5]gfx.Color{gfx.RGB24(0x00ffff), gfx.RGB24(0xff8000), gfx.RGB24(0xffff00), gfx.RGB24(0x8000ff), gfx.RGB24(0x008000)},
	changeReverted: gfx.RGB24(0x40a0bf), changeSaved: gfx.RGB24(0x00a000), changeModified: gfx.RGB24(0xff8000), changeRevertedModified: gfx.RGB24(0xa0c000),
	diff: [3]gfx.Color{gfx.RGB24(0xbb3645), gfx.RGB24(0x237d4a), gfx.RGB24(0x946200)},
}

var modernPalette = themePalette{
	menuBar: gfx.RGB24(0x181a1f), toolbarBar: gfx.RGB24(0x181a1f), toolbar: gfx.RGB24(0x272a33),
	tabs: gfx.RGB24(0x14161a), tab: gfx.RGB24(0x21242b), activeTab: gfx.RGB24(0x1e1f22),
	dock: gfx.RGB24(0x1a1c22), mapBackground: gfx.RGB24(0x1b1d23), statusBar: gfx.RGB24(0x181a1f), popup: gfx.RGB24(0x23262e),
	chromeLine: gfx.RGB24(0x2a2d36),
	border:     gfx.RGB24(0x383c47), hover: gfx.RGB24(0x2f333e), text: gfx.RGB24(0xe4e6eb), muted: gfx.RGB24(0x9aa3b2),
	gutter: gfx.RGB24(0x22242a), accent: gfx.RGB24(0x9abfff), danger: gfx.RGB24(0xf87171), warning: gfx.RGB24(0xfbbf24),
	selectedRow: gfx.RGB24(0x2e394d), inputBackground: gfx.RGB24(0x191b20), invalidInput: gfx.RGB24(0x502e39),
	editorBackground: gfx.RGB24(0x1e1f22), editorForeground: gfx.RGB24(0xe5e7eb), gutterForeground: gfx.RGB24(0x9aa3b2),
	selection: gfx.RGB24(0x345785), selectionText: gfx.RGB24(0xffffff),
	toolbarInk: gfx.RGB24(0xc8d0dc), toolbarDisabled: gfx.RGB24(0x6b7280), toolbarSelected: gfx.RGB24(0x28453d),
	toolbarHover: gfx.RGB24(0x2f333e), toolbarPressed: gfx.RGB24(0x3a3f4c), toolbarFocus: gfx.RGB24(0x7eddbd), toolbarSeparator: gfx.RGB24(0x30343e),
	pin: gfx.RGB24(0x7eddbd), bookmark: gfx.RGB24(0x87baff), mapViewport: gfx.RGB24(0x303b53), mapLine: gfx.RGB24(0x788394), invisible: gfx.RGB24(0x8890a0),
	findMark: gfx.RGB24(0x512731), findMatch: gfx.RGB24(0x4b371d),
	tokenMarks:     [5]gfx.Color{gfx.RGB24(0x23444a), gfx.RGB24(0x54321c), gfx.RGB24(0x45401d), gfx.RGB24(0x423055), gfx.RGB24(0x274330)},
	changeReverted: gfx.RGB24(0x66c5e2), changeSaved: gfx.RGB24(0x63c77b), changeModified: gfx.RGB24(0xffa662), changeRevertedModified: gfx.RGB24(0xb8cd58),
	diff: [3]gfx.Color{gfx.RGB24(0xff7686), gfx.RGB24(0x65d6a3), gfx.RGB24(0xf6c568)},
}

var monokaiPalette = func() themePalette {
	palette := modernPalette
	palette.menuBar, palette.statusBar = gfx.RGB24(0x2e2f28), gfx.RGB24(0x2e2f28)
	palette.toolbarBar, palette.toolbar = palette.menuBar, gfx.RGB24(0x383a31)
	palette.tabs, palette.tab, palette.activeTab = gfx.RGB24(0x2b2c25), gfx.RGB24(0x32342b), gfx.RGB24(0x272822)
	palette.chromeLine, palette.toolbarSeparator = gfx.RGB24(0x3e4036), gfx.RGB24(0x45473d)
	palette.dock, palette.mapBackground, palette.popup = gfx.RGB24(0x2d2e27), gfx.RGB24(0x2d2e27), gfx.RGB24(0x313229)
	palette.inputBackground = gfx.RGB24(0x26271f)
	palette.text, palette.muted, palette.border, palette.hover = gfx.RGB24(0xf8f8f2), gfx.RGB24(0xb6b5a7), gfx.RGB24(0x53554a), gfx.RGB24(0x424438)
	palette.gutter, palette.gutterForeground, palette.invisible = gfx.RGB24(0x34352d), gfx.RGB24(0xb0ae9b), gfx.RGB24(0x9b9989)
	palette.accent, palette.selectedRow, palette.mapViewport = gfx.RGB24(0xc1e872), gfx.RGB24(0x3e4531), gfx.RGB24(0x3c442e)
	palette.danger, palette.warning = gfx.RGB24(0xf92672), gfx.RGB24(0xe6db74)
	palette.editorBackground, palette.editorForeground = gfx.RGB24(0x272822), gfx.RGB24(0xf8f8f2)
	palette.selection = gfx.RGB24(0x515642)
	palette.diff = [3]gfx.Color{gfx.RGB24(0xf96a9a), gfx.RGB24(0xa6e22e), gfx.RGB24(0xe6db74)}
	return palette
}()

type themeOption struct {
	choice preferences.Theme
	label  string
}

func (option themeOption) command() string { return "Theme: " + option.label }

var themeOptions = [...]themeOption{
	{preferences.ClassicLight, "Classic Light"},
	{preferences.ModernDark, "Modern Dark"},
	{preferences.Monokai, "Monokai"},
	{preferences.FollowSystem, "Follow System"},
}

const themeMenuCommand = "Theme"

var (
	themeMenuScope        = tree.Sub(page, tree.Name("view-theme-menu"))
	preferencesThemeScope = tree.Sub(page, tree.Name("preferences-theme"))
)

func (state *model) beginThemeFrame() {
	choice := state.themeChoice.Normalized()
	if choice != state.nativeThemeChoice {
		state.nativeThemeChoice = choice
		state.unwatchAppearance()
		switch choice {
		case preferences.FollowSystem:
			app.SetNativeAppearance(app.AppearanceUnknown)
			state.stopAppearanceWatch = app.WatchSystemAppearance(state.invalidator.Invalidate)
		case preferences.ModernDark, preferences.Monokai:
			app.SetNativeAppearance(app.AppearanceDark)
		default:
			app.SetNativeAppearance(app.AppearanceLight)
		}
	}
	resolved := syntax.ClassicLight
	switch choice {
	case preferences.ModernDark:
		resolved = syntax.ModernDark
	case preferences.Monokai:
		resolved = syntax.Monokai
	case preferences.FollowSystem:
		if app.SystemAppearance() == app.AppearanceDark {
			resolved = syntax.ModernDark
		}
	}
	if resolved != state.renderTheme {
		state.renderTheme = resolved
		clear(state.changeView)
	}
}

func (state *model) unwatchAppearance() {
	if state.stopAppearanceWatch != nil {
		state.stopAppearanceWatch()
		state.stopAppearanceWatch = nil
	}
}

func (state *model) palette() *themePalette {
	switch state.renderTheme {
	case syntax.ModernDark:
		return state.styledPalette(&modernPalette)
	case syntax.Monokai:
		return state.styledPalette(&monokaiPalette)
	default:
		return state.styledPalette(&classicPalette)
	}
}

func (state *model) uiTheme() gfx.Theme {
	palette := state.palette()
	if state.renderTheme == syntax.ClassicLight {
		theme := ui.LightTheme()
		theme.Primary, theme.PrimaryForeground = palette.accent, gfx.RGB24(0xffffff)
		theme.Ring, theme.Hover, theme.Border = palette.accent, palette.hover, palette.border
		theme.Selection, theme.SelectionForeground = palette.selection, palette.selectionText
		return theme
	}
	theme := ui.DarkTheme()
	theme.Background, theme.Foreground = palette.inputBackground, palette.text
	theme.Card, theme.CardForeground, theme.CardElevated = palette.popup, palette.text, palette.toolbar
	theme.Popover, theme.PopoverForeground = palette.popup, palette.text
	theme.Border, theme.Hover, theme.Ring = palette.border, palette.hover, palette.accent
	theme.Muted, theme.MutedForeground = palette.dock, palette.muted
	theme.Input, theme.Primary, theme.PrimaryForeground = palette.border, palette.accent, palette.editorBackground
	if state.editorStyle != nil {
		theme.PrimaryForeground = state.editorStyle.base.editorBackground
	}
	theme.Selection, theme.SelectionForeground = palette.selection, palette.selectionText
	return theme
}

func (state *model) editorTheme() gfx.Theme {
	palette := state.palette()
	theme := state.uiTheme()
	theme.Background, theme.Card, theme.Foreground = palette.editorBackground, palette.editorBackground, palette.editorForeground
	theme.Border, theme.Ring, theme.Input, theme.Primary = palette.editorBackground, palette.editorBackground, palette.editorBackground, palette.editorBackground
	theme.MutedForeground = palette.gutterForeground
	theme.Selection, theme.SelectionForeground = palette.selection, palette.selectionText
	return theme
}

func (state *model) themeCommand(command string) bool {
	if command == themeMenuCommand {
		state.productivityMenu = ""
		state.menuOpen, state.themeMenuOpen = 3, !state.themeMenuOpen
		state.symbolMenuOpen, state.viewTabMenuOpen, state.foldMenuOpen, state.namedBrowserMenuOpen = false, false, false, false
		state.invalidator.Invalidate()
		return true
	}
	for _, option := range themeOptions {
		if command != option.command() {
			continue
		}
		state.menuOpen, state.themeMenuOpen, state.menuOverflowOpen = -1, false, false
		if !state.preferencesOpen {
			state.requestEditorCommandFocus()
		}
		if state.themeChoice.Normalized() != option.choice {
			state.themeChoice = option.choice
			_ = state.savePreferences()
		}
		state.invalidator.Invalidate()
		return true
	}
	return false
}

func (state *model) paintElevatedSurface(canvas *gfx.Canvas, bounds gfx.Rect, radius float32) {
	palette := state.palette()
	outer, inner := gfx.RGBA(15, 23, 42, 0.06), gfx.RGBA(15, 23, 42, 0.09)
	if state.renderTheme != syntax.ClassicLight {
		outer, inner = gfx.RGBA(0, 0, 0, 0.24), gfx.RGBA(0, 0, 0, 0.16)
	}
	canvas.Rounded(gfx.Rect{X: bounds.X - 2, Y: bounds.Y + 4, Width: bounds.Width + 4, Height: bounds.Height + 3}, radius+2, outer)
	canvas.Rounded(gfx.Rect{X: bounds.X - 1, Y: bounds.Y + 2, Width: bounds.Width + 2, Height: bounds.Height + 1}, radius+1, inner)
	canvas.RoundedBorder(bounds, radius, 1, palette.border, palette.popup)
}

func (state *model) paintThemeMenu(canvas *gfx.Canvas, size gfx.Size, parentRight, anchorY float32) {
	palette := state.palette()
	const rowHeight, width = 26, 176
	height := float32(len(themeOptions)*rowHeight + 8)
	x := min(parentRight, size.Width-width-4)
	y := max(menuHeight, min(anchorY, size.Height-statusHeight-height-4))
	canvas.PushLayer(3)
	canvas.PushOverlayClip(gfx.Rect{Width: size.Width, Height: size.Height})
	state.paintElevatedSurface(canvas, gfx.Rect{X: x, Y: y, Width: width, Height: height}, 8)
	for index, option := range themeOptions {
		bounds := gfx.Rect{X: x + 4, Y: y + 4 + float32(index)*rowHeight, Width: width - 8, Height: rowHeight}
		id := themeMenuScope.At(index)
		checked := state.themeChoice.Normalized() == option.choice
		if canvas.Hovered() == id {
			canvas.Rounded(bounds, 5, palette.hover)
		}
		if checked {
			canvas.DrawIcon(checkIcon, gfx.Rect{X: bounds.X + 4, Y: bounds.Y + 6, Width: 14, Height: 14}, palette.accent)
		}
		display := state.preferenceText(option.label)
		smallLabel(canvas, display, gfx.Rect{X: bounds.X + 25, Y: bounds.Y, Width: bounds.Width - 28, Height: rowHeight}, palette.text, 11)
		canvas.HitWithOptions(id, bounds, option.label, gfx.HitOptions{Role: gfx.RoleMenuItem, Checked: checked, Hint: display})
		if canvas.Clicked(id) {
			state.themeCommand(option.command())
		}
	}
	canvas.PopOverlayClip()
	canvas.PopLayer()
}
