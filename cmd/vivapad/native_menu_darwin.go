//go:build darwin

package main

import (
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"vivapad/internal/shortcuts"
)

func toKeymapChord(b shortcuts.Chord) keymap.Chord {
	if b.Empty() {
		return keymap.Chord{}
	}
	var mods gfx.Modifiers
	if b.Modifiers&shortcuts.Primary != 0 {
		mods |= primary()
	}
	if b.Modifiers&shortcuts.Control != 0 {
		mods |= gfx.ModifierControl
	}
	if b.Modifiers&shortcuts.Alt != 0 {
		mods |= gfx.ModifierAlt
	}
	if b.Modifiers&shortcuts.Shift != 0 {
		mods |= gfx.ModifierShift
	}
	if chord, ok := keymap.Parse(mods, b.Key); ok {
		return chord
	}
	if chord, ok := keymap.Parse(mods, strings.ToLower(b.Key)); ok {
		return chord
	}
	return keymap.Chord{}
}

func (state *model) syncNativeMenuBar() {
	if state == nil || state.application == nil {
		return
	}
	chord := func(id string) keymap.Chord {
		if state.shortcuts == nil {
			return keymap.Chord{}
		}
		return toKeymapChord(state.shortcuts.Binding(id))
	}
	action := func(cmd string, label string, checked bool) app.MenuBarItem {
		return app.MenuBarItem{
			Title:    label,
			Checked:  checked,
			Shortcut: chord(cmd),
			OnSelect: func() gfx.EventResult {
				state.command(cmd)
				state.invalidator.Invalidate()
				return gfx.EventResult{Handled: true, Repaint: true}
			},
		}
	}
	prefItem := func(cmd string, checked bool) app.MenuBarItem {
		return action(cmd, state.preferenceText(cmd), checked)
	}
	sep := func() app.MenuBarItem { return app.MenuBarItem{Separator: true} }

	menus := []app.Menu{
		{
			Title: state.preferenceText("File"),
			Items: []app.MenuBarItem{
				prefItem("New", false),
				prefItem("Open...", false),
				prefItem("Open Folder as Workspace...", false),
				sep(),
				prefItem("Save", false),
				prefItem("Save As...", false),
				prefItem("Save All", false),
				sep(),
				prefItem("Reload from Disk", false),
				prefItem("Close", false),
				prefItem("Close Other Tabs", false),
				prefItem("Close All", false),
			},
		},
		{
			Title: state.preferenceText("Edit"),
			Items: []app.MenuBarItem{
				prefItem("Undo", false),
				prefItem("Redo", false),
				sep(),
				prefItem("Cut", false),
				prefItem("Copy", false),
				prefItem("Paste", false),
				prefItem("Select All", false),
				sep(),
				prefItem("Duplicate Line", false),
				prefItem("Delete Line", false),
				prefItem("Indent Lines", false),
				prefItem("Unindent Lines", false),
			},
		},
		{
			Title: state.preferenceText("Search"),
			Items: []app.MenuBarItem{
				prefItem("Find...", false),
				prefItem("Replace...", false),
				prefItem("Find in Files...", false),
				prefItem(filterLinesCommand, false),
				sep(),
				prefItem("Find Next", false),
				prefItem("Find Previous", false),
				prefItem("Go to Line...", false),
				sep(),
				prefItem(shortcuts.CommandPalette, false),
				prefItem(shortcuts.QuickSwitcher, false),
			},
		},
		{
			Title: state.preferenceText("View"),
			Items: []app.MenuBarItem{
				prefItem("Split View", state.splitEnabled),
				prefItem("Word Wrap", state.wrap),
				prefItem("Show Line Numbers", state.showLineNumbers),
				sep(),
				prefItem("Folder as Workspace", state.folderVisible),
				prefItem("Document List", state.documentListVisible),
				prefItem("Function List", state.functionListVisible),
				prefItem(outlinePanelCommand, state.outlineVisible),
				prefItem("Document Map", state.documentMapVisible),
				prefItem(markdownPreviewCommand, state.markdownPreviewOpen),
				sep(),
				prefItem("Zoom In", false),
				prefItem("Zoom Out", false),
				prefItem("Restore Default Zoom", false),
			},
		},
		{
			Title: state.preferenceText("Tools"),
			Items: []app.MenuBarItem{
				prefItem(formatDocumentCommand, false),
				prefItem("Align CSV Columns", false),
				prefItem("Deduplicate CSV Rows", false),
				sep(),
				prefItem(compareSplitCommand, false),
				prefItem(compareSavedCommand, false),
				prefItem(compareClipboardCommand, false),
				prefItem(clearCompareCommand, false),
				sep(),
				prefItem(extensionsCommand, false),
				prefItem(enableLargeEditCommand, false),
			},
		},
		{
			Title: state.preferenceText("Settings"),
			Items: []app.MenuBarItem{
				prefItem("Preferences...", false),
				prefItem(shortcutMapperCommand, false),
				prefItem(styleConfiguratorCommand, false),
				prefItem(udlManagerCommand, false),
			},
		},
		{
			Title: state.preferenceText("?"),
			Items: []app.MenuBarItem{
				prefItem(checkUpdatesCommand, false),
				prefItem(debugHelpCommand, false),
				prefItem(aboutHelpCommand, false),
			},
		},
	}
	_ = state.application.SetMenuBar(menus)
}
