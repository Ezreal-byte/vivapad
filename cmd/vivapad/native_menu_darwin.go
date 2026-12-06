//go:build darwin

package main

import (
	"path/filepath"
	"strconv"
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
	doc := state.space.Current()
	chord := func(id string) keymap.Chord {
		if state.shortcuts == nil {
			return keymap.Chord{}
		}
		return toKeymapChord(state.shortcuts.Binding(id))
	}
	action := func(cmd, label string, checked bool) app.MenuBarItem {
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
	prefItem := func(cmd string) app.MenuBarItem {
		return action(cmd, state.preferenceText(cmd), state.menuSelected(cmd))
	}
	prefDisabled := func(cmd string, disabled bool) app.MenuBarItem {
		item := prefItem(cmd)
		item.Disabled = disabled
		return item
	}
	sub := func(title string, items []app.MenuBarItem) app.MenuBarItem {
		return app.MenuBarItem{Title: title, Submenu: items}
	}
	listSub := func(parent string, cmds []string) app.MenuBarItem {
		items := make([]app.MenuBarItem, 0, len(cmds))
		for _, cmd := range cmds {
			items = append(items, prefItem(cmd))
		}
		return sub(state.preferenceText(parent), items)
	}
	sep := func() app.MenuBarItem { return app.MenuBarItem{Separator: true} }

	// Recent Files submenu
	recentItems := make([]app.MenuBarItem, 0, len(state.recentEntries)+4)
	for index, entry := range state.recentEntries {
		idx := index
		label := filepath.Base(entry.Path)
		if label == "" || label == "." {
			label = entry.Path
		}
		recentItems = append(recentItems, app.MenuBarItem{
			Title: label,
			OnSelect: func() gfx.EventResult {
				state.openRecent(idx)
				state.invalidator.Invalidate()
				return gfx.EventResult{Handled: true, Repaint: true}
			},
		})
	}
	if len(state.recentEntries) == 0 {
		recentItems = append(recentItems, app.MenuBarItem{
			Title:    state.tr("No recent files", "暂无最近文件"),
			Disabled: true,
		})
	}
	if len(state.closedHistory) > 0 {
		recentItems = append(recentItems, sep(), app.MenuBarItem{
			Title: state.tr("Restore Recent Closed File", "恢复最近关闭的文件"),
			OnSelect: func() gfx.EventResult {
				state.restoreClosed()
				state.invalidator.Invalidate()
				return gfx.EventResult{Handled: true, Repaint: true}
			},
		})
	}
	if state.draftTrashCount() > 0 {
		recentItems = append(recentItems, sep(), prefItem(closedDraftsCommand))
	}
	if len(state.recentEntries) > 0 || len(state.closedHistory) > 0 {
		recentItems = append(recentItems, sep(), app.MenuBarItem{
			Title: state.tr("Clear Recent Files", "清空最近打开列表"),
			OnSelect: func() gfx.EventResult {
				state.clearRecent()
				state.invalidator.Invalidate()
				return gfx.EventResult{Handled: true, Repaint: true}
			},
		})
	}

	// Fold Level submenu
	foldItems := []app.MenuBarItem{
		prefItem("Fold All"),
		prefItem("Unfold All"),
		prefItem("Fold Current Level"),
		prefItem("Unfold Current Level"),
		sep(),
	}
	for level := 1; level <= 4; level++ {
		foldItems = append(foldItems, prefItem("Fold Level "+strconv.Itoa(level)))
	}
	foldItems = append(foldItems, sep())
	for level := 1; level <= 4; level++ {
		foldItems = append(foldItems, prefItem("Unfold Level "+strconv.Itoa(level)))
	}

	// Theme submenu
	themeItems := make([]app.MenuBarItem, 0, len(themeOptions))
	for _, option := range themeOptions {
		themeItems = append(themeItems, action(option.command(), state.preferenceText(option.label), state.themeChoice.Normalized() == option.choice))
	}

	// Language submenu
	langs := state.availableLanguageCommands()
	langItems := make([]app.MenuBarItem, 0, len(langs)+2)
	langItems = append(langItems, prefItem(udlManagerCommand), sep())
	for _, lang := range langs {
		langItems = append(langItems, action(lang.Label, state.displayLanguageLabel(lang.Label), state.menuSelected(lang.Label)))
	}

	// Macros submenu
	macroItems := []app.MenuBarItem{
		prefItem("Record Macro"),
		prefItem("Stop Recording"),
		prefItem("Playback Macro"),
		prefItem("Playback 5 Times"),
		sep(),
		prefItem("Save Current Recorded Macro..."),
		prefItem("Run a Macro Multiple Times..."),
		prefItem("Clear Macro"),
	}

	menus := []app.Menu{
		{
			Title: state.preferenceText("File"),
			Items: []app.MenuBarItem{
				prefItem("New"),
				prefItem("Open..."),
				prefItem("Open Folder as Workspace..."),
				sub(state.preferenceText(recentFilesCommand), recentItems),
				sep(),
				prefItem("Save"),
				prefItem("Save As..."),
				prefItem("Save a Copy As..."),
				prefItem("Save All"),
				sep(),
				prefItem("Reload from Disk"),
				prefItem(localHistoryCommand),
				prefItem("Rename..."),
				prefItem("Move to Recycle Bin"),
				sep(),
				prefItem("Close"),
				prefItem("Close Other Tabs"),
				prefItem("Close All"),
				sep(),
				action("Explorer", state.preferenceText("Open Containing Folder"), false),
				prefItem("Open in Default Viewer"),
				prefItem(newWindowCommand),
				prefItem(moveTabNewWindowCommand),
				sep(),
				prefItem("Print..."),
				prefItem("Print Now"),
				sep(),
				sub(state.preferenceText("Encoding"), []app.MenuBarItem{
					prefItem("UTF-8"),
					prefItem("UTF-8 BOM"),
					prefItem("UTF-16 LE"),
					prefItem("UTF-16 BE"),
					prefItem("GB18030"),
					prefItem("Windows-1252"),
					sep(),
					prefItem(hexViewCommand),
					prefItem(batchConvertCommand),
				}),
				sep(),
				prefItem("Exit"),
			},
		},
		{
			Title: state.preferenceText("Edit"),
			Items: []app.MenuBarItem{
				prefItem("Undo"),
				prefItem("Redo"),
				sep(),
				prefItem("Cut"),
				prefItem("Copy"),
				prefItem("Paste"),
				prefItem(clipboardRingCommand),
				prefItem("Delete"),
				prefItem("Select All"),
				sep(),
				prefItem("Duplicate Line"),
				prefItem("Delete Line"),
				prefItem("Indent Lines"),
				prefItem("Unindent Lines"),
				sep(),
				listSub("Line Operations", lineCommands[:]),
				listSub("Convert Case", caseCommands[:]),
				listSub("Blank Operations", blankCommands[:]),
				listSub("Comment/Uncomment", commentCommands[:]),
				listSub("EOL Conversion", eolCommands[:]),
				sub(state.tr("Multi-Select", "多光标选择"), []app.MenuBarItem{
					prefItem("Multi-select All"),
					prefItem("Multi-select Next"),
					prefItem("Skip Current Multi-Select"),
					prefItem("Undo Latest Multi-Select"),
				}),
				sep(),
				prefItem("Column Editor..."),
				action("Read-Only on Current Document", state.preferenceText("Read-Only in Notepad++"), state.isReadOnly(doc)),
			},
		},
		{
			Title: state.preferenceText("Selection"),
			Items: []app.MenuBarItem{
				prefItem("Select All"),
				prefItem("Select All In-between {} [] or ()"),
				sep(),
				prefItem("Undo Latest Multi-Select"),
				prefItem("Skip Current Multi-Select"),
				sep(),
				prefItem("Column Editor..."),
				prefItem("Begin/End Select"),
				prefItem("Begin/End Select in Column Mode"),
			},
		},
		{
			Title: state.preferenceText("Search"),
			Items: []app.MenuBarItem{
				prefItem("Find..."),
				prefItem("Replace..."),
				prefItem("Find in Files..."),
				prefItem("Replace in Files..."),
				prefItem(filterLinesCommand),
				prefItem(timeSliceCommand),
				sep(),
				prefItem("Find Next"),
				prefItem("Find Previous"),
				prefItem("Incremental Search"),
				sep(),
				prefItem("Go to Line..."),
				prefItem("Go to Matching Brace"),
				prefItem("Select All In-between {} [] or ()"),
				sep(),
				prefItem("Mark..."),
				prefItem("Clear Marks"),
				listSub("Bookmark", bookmarkCommands[:]),
				sep(),
				prefItem(shortcuts.CommandPalette),
				prefItem(shortcuts.QuickSwitcher),
			},
		},
		{
			Title: state.preferenceText("View"),
			Items: []app.MenuBarItem{
				prefItem("Split View"),
				prefItem(splitHorizontallyCommand),
				prefItem("Move to Other View"),
				prefItem("Clone to Other View"),
				prefItem("Focus on Another View"),
				sep(),
				prefItem("Word Wrap"),
				prefItem("Show Line Numbers"),
				prefItem(stickyScrollCommand),
				listSub("Show Symbol", symbolCommands[:]),
				sub(state.tr("Fold", "代码折叠"), foldItems),
				sep(),
				prefItem("Folder as Workspace"),
				prefItem("Document List"),
				prefItem("Function List"),
				prefItem(outlinePanelCommand),
				prefItem(archiveExplorerCommand),
				prefItem("Document Map"),
				prefItem(markdownPreviewCommand),
				prefItem(projectPanelCommand),
				sep(),
				prefItem("Synchronize Vertical Scrolling"),
				prefItem("Synchronize Horizontal Scrolling"),
				prefItem("Synchronize Zoom Across Views"),
				sep(),
				sub(state.preferenceText(themeMenuCommand), themeItems),
				prefItem("Always on Top"),
				prefItem(distractionFreeCommand),
				prefItem("Toggle Full Screen Mode"),
				prefItem(postItCommand),
				sep(),
				prefItem("Zoom In"),
				prefItem("Zoom Out"),
				prefItem("Restore Default Zoom"),
				sep(),
				sub(state.preferenceText("Language"), langItems),
				sub(state.preferenceText("Window & Tabs"), []app.MenuBarItem{
					prefItem("Windows..."),
				}),
				sep(),
				prefItem("Summary..."),
			},
		},
		{
			Title: state.preferenceText("Tools"),
			Items: []app.MenuBarItem{
				prefItem(formatDocumentCommand),
				prefItem(textPipelineCommand),
				prefItem(csvTableCommand),
				prefItem(snippetsCommand),
				listSub(structuredToolsMenu, productivityCommands(structuredToolsMenu)),
				listSub(encodingToolsMenu, productivityCommands(encodingToolsMenu)),
				listSub(compareMenu, productivityCommands(compareMenu)),
				listSub(state.tr("Hash", "哈希计算"), []string{"MD5", "SHA-1", "SHA-256", "SHA-512"}),
				sep(),
				prefItem(extractRegexMatchesCommand),
				prefItem(extensionsCommand),
				prefDisabled(enableLargeEditCommand, !state.canEnableOverlay(doc)),
				sep(),
				sub(state.preferenceText("Macro"), macroItems),
				sub(state.preferenceText("Run"), []app.MenuBarItem{prefItem("Run...")}),
				sub(state.preferenceText("Settings"), []app.MenuBarItem{
					prefItem("Preferences..."),
					prefItem(shortcutMapperCommand),
					prefItem(styleConfiguratorCommand),
					prefItem(udlManagerCommand),
					prefItem(nppImportCommand),
					prefItem(installCLICommand),
					sep(),
					prefItem("Auto Indent"),
					prefItem("Pair Brackets"),
					prefItem(fontLigaturesCommand),
					prefItem(smoothWheelCommand),
					listSub(state.tr("Tab Width", "制表符宽度"), []string{"Tab Width: 2", "Tab Width: 4", "Tab Width: 8"}),
					listSub(state.tr("Indent Mode", "缩进模式"), []string{"Indent: Language Default", "Indent: Tabs", "Indent: Spaces"}),
				}),
			},
		},
		{
			Title: state.preferenceText("?"),
			Items: []app.MenuBarItem{
				prefItem(checkUpdatesCommand),
				sep(),
				prefItem(userGuideHelpCommand),
				prefItem(commandLineHelpCommand),
				prefItem(debugHelpCommand),
				prefItem(feedbackHelpCommand),
				prefItem(onboardingCommand),
				prefItem(projectPageHelpCommand),
				sep(),
				prefItem(aboutHelpCommand),
			},
		},
	}
	state.nativeMenuBar = state.application.SetMenuBar(menus) == nil
}
