package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
	"vivapad/internal/logfilter"
	"vivapad/internal/shortcuts"
	"vivapad/internal/syntax"
)

var menuLabels = [...]string{"File", "Edit", "Search", "View", "Encoding", "Language", "Settings", "Tools", "Macro", "Run", "Plugins", "Window", "?"}

var menuCommands = [...][]string{
	{"New", "Open...", "Save", "Save As...", "Save a Copy As...", "Save All", "Close", "Open as GB18030...", "Open as Windows-1252...", "Reload from Disk", "Recent Files", "Close All", "Close Other Tabs", "Sessions", "Rename...", "Close Multiple Documents", "Open Folder as Workspace...", "Open in Default Viewer", "Open Containing Folder", "Open as Encoding...", "Move to Recycle Bin", "Print...", "Print Now", localHistoryCommand, newWindowCommand, "Exit"},
	{"Undo", "Redo", "Cut", "Copy", "Paste", "Select All", "Duplicate Line", "Delete Line", "Indent Lines", "Unindent Lines", "Line Operations", "Convert Case", "Blank Operations", "Copy to Clipboard", "Delete", "Begin/End Select", "Read-Only in Notepad++", fileReadOnlyLabel(), "Auto-Completion", "Comment/Uncomment", "Insert", "EOL Conversion", "Column Editor...", "Begin/End Select in Column Mode", columnModeHelpCommand, "On Selection", "Multi-select All", "Multi-select Next", "Undo Latest Multi-Select", "Skip Current Multi-Select", pasteSpecialCommand, characterPanelCommand},
	{
		"Find...", "Find in Files...", "Find Next", "Find Previous", "Selected Text Search",
		"Replace...", "Incremental Search", "Search Results Window", "Next Search Result", "Previous Search Result",
		"Go to Line...", "Go to Matching Brace", "Select All In-between {} [] or ()", "Mark...", "Change History",
		"Style All Occurrences of Token", "Style One Token", "Clear Style", "Jump Up", "Jump Down", "Copy Styled Text",
		"Bookmark", "Find characters in range...",
		"Replace in Files...", "Find All in Current Document", "Find All in Open Documents", "Replace All in Open Documents",
		"Clear Marks", "Next Change", "Previous Change", "Clear Change History",
	},
	{"Show Line Numbers", "Word Wrap", "Zoom In", "Zoom Out", "Restore Default Zoom", "Split View", "Move to Other View", "Clone to Other View", "Folder as Workspace", "Show Symbol", "Tab", "Fold All", "Unfold All", "Fold Current Level", "Unfold Current Level", "Fold Level", "Unfold Level", "Document Map", "Function List", "Document List", "Synchronize Vertical Scrolling", "Synchronize Horizontal Scrolling", textDirectionRTL, textDirectionLTR, "Summary...", "Monitoring (tail -f)", "Focus on Another View", "Hide Lines", "Always on Top", "Toggle Full Screen Mode", "Synchronize Zoom Across Views", distractionFreeCommand, namedBrowserMenuCommand, postItCommand, compareMenu, projectPanelCommand, outlinePanelCommand, markdownPreviewCommand, hexViewCommand, stickyScrollCommand, themeMenuCommand},
	{"Unix (LF)", "Windows (CR LF)", "UTF-8", "UTF-8 BOM", "UTF-16 LE", "UTF-16 BE", "GB18030", "Windows-1252", "Character sets", batchConvertCommand},
	{"Normal Text", "Go", "JavaScript", "TypeScript", "Python", "JSON", "HTML", "CSS", "Markdown", "SQL"},
	{"Preferences...", "Tab Width: 2", "Tab Width: 4", "Tab Width: 8", "Indent: Language Default", "Indent: Tabs", "Indent: Spaces", "Auto Indent", "Pair Brackets", "Date Time Format...", "Change History: Margin", "Change History: Indicator", "Change History: Both", "Change History: Off", shortcutMapperCommand, styleConfiguratorCommand, nppImportCommand, installCLICommand},
	{"MD5", "SHA-1", "SHA-256", "SHA-512", structuredToolsMenu, encodingToolsMenu, compareMenu, formatDocumentCommand, filterLinesCommand, extractRegexMatchesCommand, extensionsCommand, enableLargeEditCommand, csvTableCommand, snippetsCommand},
	{"Record Macro", "Stop Recording", "Playback Macro", "Save Current Recorded Macro...", "Run a Macro Multiple Times...", "Playback 5 Times", "Clear Macro", "Saved Macros"},
	{"Run..."},
	{},
	{"Sort By", "Windows...", "Recent Window"},
	{aboutHelpCommand, debugHelpCommand, projectPageHelpCommand, userGuideHelpCommand, commandLineHelpCommand, checkUpdatesCommand},
}

func init() {
	if runtime.GOOS == "windows" {
		commands := menuCommands[0]
		menuCommands[0] = slices.Insert(commands, len(commands)-1, administratorWindowCommand)
	}
}

func fileMenuCount() int {
	for index, command := range menuCommands[0] {
		if command == "" {
			return index
		}
	}
	return len(menuCommands[0])
}

const (
	menuHeight        float32 = 26
	fileMenuRowHeight float32 = 24
	toolbarHeight     float32 = 38
	tabHeight         float32 = 32
	statusHeight      float32 = 26
	searchHeight      float32 = 94
	goToHeight        float32 = 42
)

func resultPaneHeight(windowHeight float32) float32 {
	return min(180, max(120, windowHeight*0.35))
}

func (state *model) activeResultPaneHeight(windowHeight float32) float32 {
	if state.resultCustomHeight <= 0 {
		return resultPaneHeight(windowHeight)
	}
	return min(max(110, state.resultCustomHeight), max(120, windowHeight*0.65))
}

func (state *model) usesNativeMenuBar() bool {
	return state != nil && state.nativeMenuBar
}

func (state *model) menuBarHeight() float32 {
	if state.usesNativeMenuBar() {
		return 0
	}
	return menuHeight
}

func (state *model) paint(canvas *gfx.Canvas, size gfx.Size) {
	palette := state.palette()
	state.consumeSystemDocuments()
	if job := state.largeEnd; job != nil && (state.space.Current() != job.doc || state.activePane != job.pane) {
		state.cancelLargeEnd()
	}
	state.syncExternalWatches()
	window := gfx.Rect{Width: size.Width, Height: size.Height}
	canvas.Fill(window, palette.editorBackground)
	postIt := state.postIt.active
	if !state.fullscreen && !postIt {
		if !state.usesNativeMenuBar() {
			state.paintMenuBar(canvas, size.Width)
		}
		state.paintToolbar(canvas, size.Width)
	}
	if !state.distractionFree && !postIt {
		state.paintTabs(canvas, size.Width)
	}
	if state.incrementOpen && state.space.Current().LargeFile() != nil {
		state.closeIncrementalSearch()
		state.incrementReturnFocusRequested, state.incrementReturnFocusArmed = true, false
		state.notice = "Incremental search is unavailable for large files; use Find"
	}
	if postIt {
		canvas.Fill(gfx.Rect{Width: size.Width, Height: tabHeight}, palette.tabs)
		bounds := gfx.Rect{X: max(0, size.Width-30), Width: min(30, size.Width), Height: tabHeight}
		canvas.Border(bounds, 1, palette.border, palette.tabs)
		canvas.DrawIcon(fullscreenRestoreIcon, bounds.Inset(gfx.All(6)), palette.text)
		hint := state.postIt.failure
		if hint == "" {
			hint = state.tr("Exit Post-It (F12)", "退出便签模式 (F12)")
		}
		canvas.HitWithOptions(postItRestoreID, bounds, state.tr("Exit Post-It", "退出便签模式"), gfx.HitOptions{Role: gfx.RoleButton, Hint: hint, Disabled: state.postIt.pending})
		if !state.postIt.pending && canvas.Clicked(postItRestoreID) {
			state.command(postItCommand)
		}
	} else if state.fullscreen {
		bounds := gfx.Rect{X: size.Width - 30, Width: 30, Height: tabHeight}
		canvas.Border(bounds, 1, palette.border, palette.tabs)
		canvas.DrawIcon(fullscreenRestoreIcon, bounds.Inset(gfx.All(6)), palette.text)
		label := state.tr("Exit full screen", "退出全屏")
		if state.distractionFree {
			label = state.tr("Exit Distraction Free Mode", "退出专注模式")
		}
		canvas.HitWithOptions(fullscreenRestoreID, bounds, label, gfx.HitOptions{Role: gfx.RoleButton, Hint: state.tr("Restore window", "恢复窗口")})
		if canvas.Clicked(fullscreenRestoreID) {
			state.command(state.fullscreenExitCommand())
		}
	}

	status := statusHeight
	if state.distractionFree || postIt {
		status = 0
	}
	bottom := size.Height - status
	showResults := state.fileResultsVisible()
	showLogFilter := state.logFilterVisible() && !showResults
	resultsH, filterH := float32(0), float32(0)
	if showResults {
		resultsH = state.activeResultPaneHeight(size.Height)
		bottom -= resultsH
	} else if showLogFilter {
		filterH = state.logFilterPanelHeight(size.Height)
		bottom -= filterH
	}
	if state.searchOpen {
		bottom -= state.searchPanelHeight()
	} else if state.goToOpen {
		bottom -= goToHeight
	} else if state.incrementOpen {
		bottom -= state.incrementalHeight(size.Width)
	}
	if state.incrementOpen {
		current := state.space.Current()
		if state.incrementDocument != current || state.incrementValue != current.Editor.String() {
			state.findIncremental(false, false)
		}
	}
	panelWidth := state.folderPanelWidth(size.Width)
	mapWidth := state.documentMapWidth(size.Width)
	top := state.menuBarHeight() + toolbarHeight + tabHeight
	if state.fullscreen || postIt {
		top = tabHeight
	}
	if state.distractionFree {
		panelWidth, mapWidth, top = 0, 0, 0
	}
	if doc := state.nextExternalChange(); doc != nil {
		state.paintExternalBar(canvas, gfx.Rect{Y: top, Width: size.Width, Height: externalBarHeight}, doc)
		top += externalBarHeight
	}
	if state.hexOffer != nil {
		state.paintHexOfferBar(canvas, gfx.Rect{Y: top, Width: size.Width, Height: externalBarHeight})
		top += externalBarHeight
	}
	editorBounds := gfx.Rect{X: panelWidth, Y: top, Width: size.Width - panelWidth - mapWidth, Height: max(64, bottom-top)}
	if panelWidth > 0 {
		leftBounds := gfx.Rect{Y: editorBounds.Y, Width: panelWidth, Height: editorBounds.Height}
		if count := state.leftDockCount(); count > 1 {
			state.paintLeftDockTabs(canvas, gfx.Rect{Y: leftBounds.Y, Width: leftBounds.Width, Height: 28})
			leftBounds.Y, leftBounds.Height = leftBounds.Y+28, leftBounds.Height-28
		}
		switch state.activeDock() {
		case "functions":
			state.paintFunctionPanel(canvas, leftBounds)
		case "documents":
			state.paintDocumentList(canvas, leftBounds)
		case "characters":
			state.paintCharacterPanel(canvas, leftBounds)
		case "projects":
			state.paintProjectPanel(canvas, leftBounds)
		case "outline":
			state.paintOutlinePanel(canvas, leftBounds)
		default:
			state.paintFolderPanel(canvas, leftBounds)
		}
	}
	if state.distractionFree {
		state.clearComparison()
		padding := editorBounds.Width / 4
		editorBounds.X, editorBounds.Width = padding, editorBounds.Width-2*padding
		state.paintPane(canvas, editorBounds, state.activePane, state.paneDocument(state.activePane))
	} else {
		state.paintEditor(canvas, editorBounds)
	}
	if panelWidth > 0 {
		dockSplitter := gfx.Rect{X: panelWidth - 3, Y: editorBounds.Y, Width: 6, Height: editorBounds.Height}
		if canvas.Hovered() == leftDockSplitterID || state.leftDockResizing {
			canvas.Fill(gfx.Rect{X: panelWidth - 1, Y: editorBounds.Y, Width: 2, Height: editorBounds.Height}, palette.accent)
		}
		canvas.HitWithOptions(leftDockSplitterID, dockSplitter, "Resize workspace panel", gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeHorizontal, SkipFocus: true})
	}
	if !state.distractionFree && state.documentMapVisible {
		state.paintDocumentMap(canvas, gfx.Rect{X: size.Width - mapWidth, Y: editorBounds.Y, Width: mapWidth, Height: editorBounds.Height}, editorBounds.Height)
	}
	if state.searchOpen {
		state.paintSearch(canvas, size.Width, bottom)
	} else if state.goToOpen {
		state.paintGoTo(canvas, size.Width, bottom)
	} else if state.incrementOpen {
		state.paintIncrementalSearch(canvas, size.Width, bottom)
	}
	if showResults {
		state.paintFileResults(canvas, size.Width, size.Height-status-resultsH, resultsH)
	} else if showLogFilter {
		state.paintLogFilterPanel(canvas, size.Width, size.Height-status-filterH, filterH)
	}
	if !state.distractionFree && !postIt {
		state.paintStatus(canvas, size.Width, size.Height-statusHeight)
	}
	state.paintStatusPopup(canvas, size)
	if state.usesNativeMenuBar() {
		state.menuOpen, state.menuOverflowOpen = -1, false
	} else {
		if !state.fullscreen && !postIt {
			state.paintOpenMenu(canvas, size)
		}
		if !postIt && state.menuOverflowOpen {
			state.paintOverflowMenu(canvas, size)
		}
	}
	if state.provisional.doc == nil || state.wordCompletion == nil || state.wordCompletion.doc != state.provisional.doc {
		state.paintWordCompletionPopup(canvas, size)
	}
	state.paintCalltip(canvas, size)
	state.checkMacroSource()
	if state.markDialogOpen {
		state.paintMarkDialog(canvas, size)
	}
	if state.filesDialogOpen {
		state.paintFilesDialog(canvas, size)
	}
	if state.replaceConfirmOpen {
		state.paintReplaceConfirm(canvas, size)
	}
	if state.largeReplaceConfirmOpen {
		state.paintLargeReplaceConfirm(canvas, size)
	}
	if state.pendingClose >= 0 {
		state.paintCloseDialog(canvas, size)
	}
	if state.pendingReload >= 0 {
		state.paintReloadDialog(canvas, size)
	}
	state.paintOverlayDialog(canvas, size)
	if state.renameDoc != nil || state.renamePlan != nil {
		state.paintRenameDialog(canvas, size)
	}
	if state.pendingTrash != nil {
		state.paintTrashDialog(canvas, size)
	}
	if state.dateTimeDialogOpen {
		state.paintDateTimeDialog(canvas, size)
	}
	if state.macroSaveOpen || state.macroRunOpen {
		state.paintMacroDialog(canvas, size)
	}
	if state.hashDialogOpen {
		state.paintHashDialog(canvas, size)
	}
	if state.windowsDialogOpen {
		state.paintWindowsDialog(canvas, size)
	}
	if state.summaryOpen {
		state.paintSummary(canvas, size)
	}
	if state.helpMode != noHelp {
		state.paintHelp(canvas, size)
	}
	if state.webSearchOpen {
		state.paintWebSearchSettings(canvas, size)
	}
	if state.runDialogOpen {
		state.paintRunDialog(canvas, size)
	}
	if state.preferencesOpen {
		state.paintPreferencesDialog(canvas, size)
	}
	if state.extensions != nil && state.extensions.open {
		state.paintExtensionsDialog(canvas, size)
	}
	if state.localHistoryUI != nil && state.localHistoryUI.open {
		state.paintLocalHistoryDialog(canvas, size)
	}
	if state.snippetsUI != nil && state.snippetsUI.open {
		state.paintSnippetsDialog(canvas, size)
	}
	if state.columnDialogOpen {
		state.paintColumnDialog(canvas, size)
	}
	if state.byteRangeOpen {
		state.paintByteRangeDialog(canvas, size)
	}
	if state.saveSessionOptionsOpen {
		state.paintSaveSessionOptions(canvas, size)
	}
	if state.mapper != nil {
		state.paintShortcutMapper(canvas, size)
	}
	if state.m5 != nil {
		state.paintM5Dialog(canvas, size)
	}
	if state.batchConvert != nil {
		state.paintBatchConvert(canvas, size)
	}
	if state.nppImport != nil {
		state.paintNPPImport(canvas, size)
	}
	if state.hexView != nil {
		state.paintHexView(canvas, size)
	}
	state.paintAutomaticUpdatePrompt(canvas, size)
	state.paintCommandPalette(canvas, size)
	state.paintToast(canvas, size, status)
	state.paintEditorContextMenu(canvas, size)
	state.paintTabContextMenu(canvas, size)
	if state.resultFocusRequested {
		if state.resultFocusArmed {
			focus := resultsPaneID
			if state.resultReturnToEditor {
				focus = editorID
				if state.splitEnabled && state.activePane == 1 {
					focus = rightEditorID
				}
			}
			canvas.RequestFocus(focus)
			state.resultFocusRequested, state.resultFocusArmed, state.resultReturnToEditor = false, false, false
		} else {
			state.resultFocusArmed = true
			state.invalidator.Invalidate()
		}
	}
	if state.incrementReturnFocusRequested {
		if state.incrementReturnFocusArmed {
			focus := editorID
			if state.splitEnabled && state.activePane == 1 {
				focus = rightEditorID
			}
			canvas.RequestFocus(focus)
			state.incrementReturnFocusRequested, state.incrementReturnFocusArmed = false, false
		} else {
			state.incrementReturnFocusArmed = true
			state.invalidator.Invalidate()
		}
	}
	state.paintEditorCommandFocus(canvas)
	state.snapshotRecovery()
}

func smallLabel(canvas *gfx.Canvas, value string, bounds gfx.Rect, color gfx.Color, size float32) {
	canvas.Label(value, bounds, gfx.TextStyle{Size: size, Color: color})
}

func hitButton(canvas *gfx.Canvas, id gfx.ID, bounds gfx.Rect, label string) bool {
	canvas.HitWithOptions(id, bounds, label, gfx.HitOptions{Role: gfx.RoleButton})
	return canvas.Clicked(id)
}

func (state *model) closeAllMenuSubmenus() {
	state.pasteSpecialOpen = false
	state.recentOpen, state.lineMenuOpen, state.caseMenuOpen, state.sessionMenuOpen, state.bookmarkMenuOpen, state.changeHistoryMenuOpen, state.closeMultipleMenuOpen, state.containingMenuOpen, state.autoMenuOpen, state.selectedSearchMenuOpen, state.blankMenuOpen, state.copyPathsMenuOpen, state.readOnlyMenuOpen, state.onSelectionMenuOpen, state.multiAllMenuOpen, state.multiNextMenuOpen = false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false
	state.markJumpMenuOpen = false
	state.styleMenuMode = ""
	state.insertDateOpen = false
	state.hashMenuOpen = false
	state.productivityMenu = ""
	state.symbolMenuOpen = false
	state.viewTabMenuOpen = false
	state.themeMenuOpen = false
	state.namedBrowserMenuOpen = false
	state.foldMenuOpen = false
	state.windowSortMenuOpen = false
	state.commentMenuOpen = false
	state.eolMenuOpen = false
	state.charsetMenuOpen = false
	state.savedMacroMenuOpen = false
}

func (state *model) selectTopMenu(index int) {
	if state.usesNativeMenuBar() {
		state.menuOpen, state.menuOverflowOpen = -1, false
		return
	}
	state.closeAllMenuSubmenus()
	state.menuOverflowOpen = false
	state.menuOpen = index
	switch index {
	case 0:
		state.fileMenuOffset = 0
	case 1:
		state.editMenuOffset = 0
	case 2:
		state.searchMenuOffset = 0
	case 3:
		state.viewMenuOffset = 0
	case 11:
		state.windowRecentOffset = 0
	}
}

func menuDividerBefore(menu, index int) bool {
	if index <= 0 || menu < 0 || menu >= len(menuCommands) || index >= len(menuCommands[menu]) {
		return false
	}
	cmd := menuCommands[menu][index]
	switch menu {
	case 0:
		return cmd == "Save" || cmd == "Reload from Disk" || cmd == "Close All" || cmd == "Open Folder as Workspace..." || cmd == "Print..." || cmd == "Exit"
	case 1:
		return cmd == "Cut" || cmd == "Duplicate Line" || cmd == "Line Operations" || cmd == "Comment/Uncomment" || cmd == "Multi-select All"
	case 2:
		return cmd == "Replace..." || cmd == "Go to Line..." || cmd == "Mark..." || cmd == "Bookmark"
	case 3:
		return cmd == "Zoom In" || cmd == "Split View" || cmd == "Folder as Workspace" || cmd == "Fold All" || cmd == "Document Map" || cmd == "Monitoring (tail -f)" || cmd == compareMenu
	case 4:
		return cmd == "UTF-8" || cmd == batchConvertCommand
	case 6:
		return cmd == "Tab Width: 2" || cmd == "Auto Indent" || cmd == nppImportCommand
	case 7:
		return cmd == structuredToolsMenu || cmd == formatDocumentCommand || cmd == enableLargeEditCommand
	}
	return false
}

func menuHidden(index int) bool {
	return index >= 0 && index < len(menuCommands) && len(menuCommands[index]) == 0
}

func (state *model) paintMenuBar(canvas *gfx.Canvas, width float32) {
	palette := state.palette()
	canvas.Fill(gfx.Rect{Width: width, Height: menuHeight}, palette.menuBar)
	canvas.Fill(gfx.Rect{Y: menuHeight - 1, Width: width, Height: 1}, palette.chromeLine)
	allWidth := float32(8)
	fontSize := state.interfaceSize(11)
	for index, label := range menuLabels {
		if menuHidden(index) {
			continue
		}
		allWidth += canvas.TextWidth(state.preferenceText(label), fontSize) + 19
	}
	reserve := float32(0)
	if allWidth > width-4 {
		reserve = 30
	}
	x := float32(8)
	state.menuFirstHidden = len(menuLabels)
	hovered := canvas.Hovered()
	for index, label := range menuLabels {
		if menuHidden(index) {
			continue
		}
		label = state.preferenceText(label)
		itemWidth := canvas.TextWidth(label, fontSize) + 19
		if x+itemWidth > width-reserve-4 {
			state.menuFirstHidden = index
			break
		}
		item := gfx.Rect{X: x, Y: 1, Width: itemWidth, Height: 24}
		id := menuScope.At(index)
		enabled := index < len(menuCommands) && len(menuCommands[index]) > 0 && menuCommands[index][0] != ""
		if state.menuOpen == index || hovered == id && enabled {
			canvas.Rounded(item.Inset(gfx.All(2)), 5, palette.toolbarHover)
		}
		color := palette.text
		if !enabled {
			color = palette.muted
		}
		smallLabel(canvas, label, gfx.Rect{X: x + 9, Y: 1, Width: itemWidth - 11, Height: 24}, color, fontSize)
		if enabled {
			canvas.HitWithOptions(id, item, label, gfx.HitOptions{Role: gfx.RoleButton})
			if canvas.Clicked(id) {
				if state.menuOpen == index {
					state.closeAllMenuSubmenus()
					state.menuOpen = -1
				} else {
					state.selectTopMenu(index)
				}
			} else if state.menuOpen >= 0 && !state.menuOverflowOpen && hovered == id && hovered != state.lastMenuHover && index != state.menuOpen {
				state.selectTopMenu(index)
			}
		}
		x += itemWidth
	}
	state.lastMenuHover = hovered
	if reserve != 0 {
		button := gfx.Rect{X: width - 28, Y: 1, Width: 25, Height: 24}
		if state.menuOverflowOpen || canvas.Hovered() == menuOverflowID {
			canvas.Rounded(button.Inset(gfx.All(2)), 4, palette.toolbarHover)
		}
		canvas.DrawIcon(rightIcon, button.Inset(gfx.All(5)), palette.text)
		canvas.HitWithOptions(menuOverflowID, button, state.tr("More menus", "更多菜单"), gfx.HitOptions{Role: gfx.RoleButton, Hint: state.tr("Show hidden menus", "显示隐藏菜单")})
		if canvas.Clicked(menuOverflowID) {
			state.menuOpen, state.menuOverflowOpen = -1, !state.menuOverflowOpen
			state.windowSortMenuOpen = false
		}
	} else {
		state.menuOverflowOpen = false
	}
}

func (palette *themePalette) toolbarButton(canvas *gfx.Canvas, id gfx.ID, bounds gfx.Rect, icon gfx.Icon, name string, tint gfx.Color, enabled, selected bool) bool {
	if selected {
		canvas.Rounded(bounds, 6, palette.toolbarSelected)
	}
	if enabled && canvas.Hovered() == id {
		canvas.Rounded(bounds, 6, palette.toolbarHover)
	}
	if enabled && canvas.Pressed() == id {
		canvas.Rounded(bounds, 6, palette.toolbarPressed)
	}
	if enabled && canvas.FocusVisible() == id {
		canvas.RoundedBorder(bounds, 6, 1, palette.toolbarFocus, gfx.Color{})
	}
	iconBounds := centeredIconBounds(bounds, 15)
	canvas.DrawIcon(icon, iconBounds, tint)
	canvas.HitWithOptions(id, bounds, name, gfx.HitOptions{Role: gfx.RoleButton, Disabled: !enabled, Selected: selected, Hint: name})
	return enabled && canvas.Clicked(id)
}

func (palette *themePalette) toolbarTint(enabled bool) gfx.Color {
	if !enabled {
		return palette.toolbarDisabled
	}
	return palette.toolbarInk
}

func (state *model) paintToolbar(canvas *gfx.Canvas, width float32) {
	palette := state.palette()
	y := state.menuBarHeight()
	canvas.Fill(gfx.Rect{Y: y, Width: width, Height: toolbarHeight}, palette.toolbarBar)
	canvas.Fill(gfx.Rect{Y: y + toolbarHeight - 1, Width: width, Height: 1}, palette.chromeLine)
	const edge, buttonWidth, stride = 10, 26, 30
	btnY := y + (toolbarHeight-buttonWidth)/2
	x, limit := float32(edge), width-edge
	quickX := limit - stride - buttonWidth
	extraRight := 0
	if quickX >= edge+340 {
		extraRight = 3
		limit = quickX - float32(extraRight)*stride - 10 - edge
	} else if quickX >= edge {
		limit = quickX - edge
	}
	button := func(id gfx.ID, icon gfx.Icon, label string, enabled bool) bool {
		bounds := gfx.Rect{X: x, Y: btnY, Width: buttonWidth, Height: buttonWidth}
		x += stride
		if bounds.X+bounds.Width > limit {
			return false
		}
		tint := palette.toolbarTint(enabled)
		selected := id == searchID && state.searchOpen
		if selected {
			tint = palette.pin
		}
		return palette.toolbarButton(canvas, id, bounds, icon, label, tint, enabled, selected)
	}
	if button(newID, newIcon, "New", true) {
		state.cancelMacroForCommand()
		state.showInActivePane(state.space.NewDocument())
	}
	if button(openID, openIcon, "Open", true) {
		state.cancelMacroForCommand()
		state.openFiles()
	}
	if button(saveID, saveIcon, "Save", true) {
		state.cancelMacroForCommand()
		state.save(state.space.Active, false)
	}
	separator := func() {
		if x+10+buttonWidth <= limit {
			canvas.Fill(gfx.Rect{X: x + 3, Y: y + (toolbarHeight-14)/2, Width: 1, Height: 14}, palette.toolbarSeparator)
		}
		x += 10
	}
	doc := state.space.Current()
	editable := !state.isReadOnly(doc)
	canUndo, canRedo := false, false
	if doc.OverlayEditing() && !doc.OverlaySaving() {
		_, canUndo = doc.Overlay().HistoryStart(false)
		_, canRedo = doc.Overlay().HistoryStart(true)
	} else if doc.LargeFile() == nil {
		canUndo, canRedo = doc.CanUndo(), doc.CanRedo()
	}
	separator()
	if button(undoID, undoIcon, "Undo", editable && canUndo) {
		state.command("Undo")
	}
	if button(redoID, redoIcon, "Redo", editable && canRedo) {
		state.command("Redo")
	}
	separator()
	if button(cutID, cutIcon, "Cut", editable) {
		state.command("Cut")
	}
	if button(copyID, copyIcon, "Copy", true) {
		state.command("Copy")
	}
	if button(pasteID, pasteIcon, "Paste", editable) {
		state.command("Paste")
	}
	separator()
	if button(searchID, searchIcon, "Find", true) {
		state.cancelMacroForCommand()
		state.closeIncrementalSearch()
		state.markDialogOpen = false
		state.searchOpen, state.goToOpen = !state.searchOpen, false
	}
	rightStart := quickX
	if extraRight > 0 {
		rightStart = quickX - float32(extraRight)*stride - 10
		canvas.Fill(gfx.Rect{X: quickX - 7, Y: y + (toolbarHeight-14)/2, Width: 1, Height: 14}, palette.toolbarSeparator)
		rightButtons := []struct {
			id       gfx.ID
			icon     gfx.Icon
			label    string
			command  string
			selected bool
		}{
			{toolbarSidebarID, sidebarIcon, state.tr("Toggle Workspace Panel", "切换工作区面板"), "Folder as Workspace", state.folderVisible},
			{toolbarSplitID, splitIcon, state.tr("Toggle Split View", "切换分屏视图"), "Split View", state.splitEnabled},
			{toolbarWrapID, wrapIcon, state.tr("Toggle Word Wrap", "切换自动换行"), "Word Wrap", state.wrap},
		}
		rx := rightStart
		for _, item := range rightButtons {
			b := gfx.Rect{X: rx, Y: btnY, Width: buttonWidth, Height: buttonWidth}
			tint := palette.toolbarInk
			if item.selected {
				tint = palette.accent
			}
			if palette.toolbarButton(canvas, item.id, b, item.icon, item.label, tint, true, item.selected) {
				state.command(item.command)
			}
			if canvas.Hovered() == item.id {
				state.paintToolbarTooltip(canvas, b, item.label)
			}
			rx += stride
		}
	}
	if avail := rightStart - x; avail >= 230 {
		pillW := min(float32(340), avail-24)
		pillX := x + (avail-pillW)/2
		pill := gfx.Rect{X: pillX, Y: y + (toolbarHeight-26)/2, Width: pillW, Height: 26}
		bg, border := palette.inputBackground, palette.chromeLine
		if canvas.Hovered() == toolbarCommandCenterID {
			bg, border = palette.toolbarHover, palette.border
		}
		canvas.RoundedBorder(pill, 8, 1, border, bg)
		canvas.DrawIcon(searchIcon, gfx.Rect{X: pill.X + 9, Y: pill.Y + 6, Width: 13, Height: 13}, palette.muted)
		badge := formatShortcut(state.shortcuts.Binding(shortcuts.QuickSwitcher))
		badgeW := float32(0)
		if badge != "" && pill.Width >= 200 {
			badgeW = canvas.TextWidth(badge, 10) + 10
			badgeRect := gfx.Rect{X: pill.X + pill.Width - badgeW - 5, Y: pill.Y + 4, Width: badgeW, Height: 18}
			canvas.RoundedBorder(badgeRect, 4, 1, palette.chromeLine, palette.popup)
			canvas.LabelCenter(badge, badgeRect, gfx.TextStyle{Size: 10, Color: palette.muted})
			badgeW += 10
		}
		prompt := state.tr("Search files, symbols, commands…", "搜索文件、符号或命令…")
		promptRect := gfx.Rect{X: pill.X + 27, Y: pill.Y, Width: max(20, pill.Width-34-badgeW), Height: pill.Height}
		state.interfaceLabel(canvas, canvas.FitLine(prompt, state.interfaceSize(11), gfx.WeightRegular, promptRect.Width), promptRect, palette.muted, 11)
		if hitButton(canvas, toolbarCommandCenterID, pill, prompt) {
			state.openCommandPalette(shortcuts.QuickSwitcher, state.commandEditorFocusID())
		}
	}
	if quickX >= edge {
		bounds := gfx.Rect{X: quickX, Y: btnY, Width: buttonWidth, Height: buttonWidth}
		icon, label, command := moonIcon, state.tr("Switch to Modern Dark", "切换至现代深色"), "Theme: Modern Dark"
		if state.renderTheme != syntax.ClassicLight {
			icon, label, command = sunIcon, state.tr("Switch to Classic Light", "切换至经典浅色"), "Theme: Classic Light"
		}
		if palette.toolbarButton(canvas, toolbarThemeID, bounds, icon, label, palette.toolbarInk, true, false) {
			state.command(command)
		}
		if canvas.Hovered() == toolbarThemeID {
			state.paintToolbarTooltip(canvas, bounds, label)
		}
		bounds.X += stride
		label = state.tr("Preferences", "偏好设置")
		if palette.toolbarButton(canvas, toolbarSettingsID, bounds, settingsIcon, label, palette.toolbarInk, true, false) {
			state.command("Preferences...")
		}
		if canvas.Hovered() == toolbarSettingsID {
			state.paintToolbarTooltip(canvas, bounds, label)
		}
	}
}

func (state *model) paintToolbarTooltip(canvas *gfx.Canvas, bounds gfx.Rect, label string) {
	if state.editorCommandFocusBlocked() || state.menuOverflowOpen || !state.statusPopup.kind.IsZero() || !canvas.Pressed().IsZero() {
		return
	}
	palette := state.palette()
	right := bounds.X + bounds.Width
	width := min(right-8, canvas.TextWidth(label, state.interfaceSize(11))+16)
	tooltip := gfx.Rect{X: right - width, Y: bounds.Y + bounds.Height + 5, Width: width, Height: 23}
	canvas.PushLayer(4)
	canvas.RoundedBorder(tooltip, 4, 1, palette.border, palette.popup)
	state.interfaceLabel(canvas, label, tooltip.Inset(gfx.Insets{Left: 8, Right: 8}), palette.text, 11)
	canvas.PopLayer()
}

func (state *model) paintTabs(canvas *gfx.Canvas, width float32) {
	palette := state.palette()
	if state.splitEnabled {
		origin := state.folderPanelWidth(width)
		state.paintSplitTabs(canvas, width-origin, origin)
		return
	}
	y := state.menuBarHeight() + toolbarHeight
	if state.fullscreen {
		y = 0
	}
	canvas.Fill(gfx.Rect{Y: y, Width: width, Height: tabHeight}, palette.tabs)
	canvas.Fill(gfx.Rect{Y: y + tabHeight - 1, Width: width, Height: 1}, palette.chromeLine)
	contentWidth := width
	if state.fullscreen {
		contentWidth -= 30
	}
	canvas.HitWithOptions(tabBarID, gfx.Rect{Y: y, Width: contentWidth, Height: tabHeight}, state.tr("Double-click to create new tab", "双击空白处新建标签页"), gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})
	visible := max(1, int((contentWidth-10)/161))
	overflow := len(state.space.Documents) > visible
	if overflow {
		visible = max(1, int((contentWidth-58)/161))
	}
	if state.tabActive != state.space.Active || state.tabVisible != visible {
		if state.space.Active < state.tabOffset {
			state.tabOffset = state.space.Active
		} else if state.space.Active >= state.tabOffset+visible {
			state.tabOffset = state.space.Active - visible + 1
		}
		state.tabActive = state.space.Active
		state.tabVisible = visible
	}
	state.tabOffset = min(max(0, state.tabOffset), max(0, len(state.space.Documents)-visible))
	start := state.tabOffset
	selected, closed, pinning := -1, -1, -1
	hovered, focused := canvas.Hovered(), canvas.FocusVisible()
	dragActive := state.tabDragging && !state.splitEnabled
	dragSlot := -1
	if dragActive {
		rel := state.tabDragX - 7
		slot := int((rel + 161.0/2) / 161.0)
		renderedCount := min(visible, len(state.space.Documents)-start)
		dragSlot = min(max(0, slot), renderedCount)
		state.tabDragTarget = start + min(dragSlot, max(0, renderedCount-1))
	}
	for index := start; index < len(state.space.Documents) && index-start < visible; index++ {
		doc := state.space.Documents[index]
		x := 7 + float32(index-start)*161
		rect := gfx.Rect{X: x, Y: y + 4, Width: 157, Height: tabHeight - 4}
		label := state.tabDisplayName(doc, index)
		hitIndex := state.tabHitIndex(doc)
		id, pinID, closeID := tabScope.At(hitIndex), tabPinScope.At(hitIndex), tabCloseScope.At(hitIndex)
		tabSelected := index == state.space.Active
		tabHovered := hovered == id || hovered == pinID || hovered == closeID
		pinned := state.isPinned(doc)
		soleBlank := state.space.IsSoleBlankUntitled() && !pinned
		showPin := pinned || tabHovered || focused == pinID
		showDirtyDot := doc.Dirty() && hovered != closeID && focused != closeID
		showCloseIcon := !showDirtyDot && (tabSelected || tabHovered || focused == closeID)
		showSeparator := !tabHovered && index+1 < len(state.space.Documents) && index-start+1 < visible && index+1 != state.space.Active
		state.paintTabFace(canvas, doc, rect, id, pinID, closeID, label, tabSelected, showPin, showDirtyDot || showCloseIcon, showSeparator)
		canvas.HitWithOptions(id, rect, label, gfx.HitOptions{Role: gfx.RoleTab, Selected: tabSelected})
		if canvas.Clicked(id) {
			selected = index
		}
		pinRect := gfx.Rect{X: x + 113, Y: y + 7, Width: 17, Height: 18}
		if showPin {
			if hovered == pinID {
				canvas.Rounded(pinRect, 4, palette.toolbarHover)
			}
			pinColor := palette.muted
			if pinned {
				pinColor = palette.pin
			}
			canvas.DrawIcon(pinIcon, controlIconBounds(pinRect), pinColor)
		}
		pinLabel := "Pin " + doc.Name
		if pinned {
			pinLabel = "Unpin " + doc.Name
		}
		if hitButton(canvas, pinID, pinRect, pinLabel) {
			pinning = index
		}
		closeRect := gfx.Rect{X: x + 135, Y: y + 7, Width: 17, Height: 18}
		if showDirtyDot {
			dot := gfx.Rect{X: closeRect.X + (closeRect.Width-7)/2, Y: closeRect.Y + (closeRect.Height-7)/2, Width: 7, Height: 7}
			canvas.Rounded(dot, 3.5, palette.accent)
		} else if showCloseIcon {
			if !soleBlank && hovered == closeID {
				canvas.Rounded(closeRect, 4, palette.toolbarHover)
			}
			closeColor := palette.muted
			if soleBlank {
				closeColor.Alpha = 0.35
			}
			canvas.DrawIcon(closeIcon, centeredIconBounds(closeRect, 13), closeColor)
		}
		if hitButton(canvas, closeID, closeRect, "Close "+doc.Name) {
			closed = index
		}
	}
	if dragActive && dragSlot >= 0 {
		indicatorX := 5 + float32(dragSlot)*161
		canvas.Rounded(gfx.Rect{X: indicatorX, Y: y + 6, Width: 2, Height: tabHeight - 10}, 1, palette.accent)
	}
	if selected >= 0 {
		state.space.Select(selected)
		state.showInActivePane(state.space.Current())
		state.focusEditorOnTabClick(canvas)
	}
	if closed >= 0 {
		state.closeTab(closed)
	}
	if pinning >= 0 {
		state.togglePinned(state.space.Documents[pinning], 0)
	}
	rendered := max(0, min(visible, len(state.space.Documents)-start))
	plusLimit := contentWidth - 6
	if overflow {
		plusLimit = contentWidth - 54
	}
	plusRect := gfx.Rect{X: 7 + float32(rendered)*161 + 2, Y: y + 6, Width: 22, Height: 22}
	if plusRect.X+plusRect.Width <= plusLimit {
		if canvas.Hovered() == tabNewID {
			canvas.Rounded(plusRect, 5, palette.toolbarHover)
		}
		canvas.DrawIcon(plusIcon, centeredIconBounds(plusRect, 14), palette.muted)
		newTabLabel := state.tr("New Tab (or double-click empty space)", "新建标签页（或双击右侧空白处）")
		if hitButton(canvas, tabNewID, plusRect, newTabLabel) {
			state.cancelMacroForCommand()
			state.showInActivePane(state.space.NewDocument())
			state.focusEditorOnTabClick(canvas)
		}
		if canvas.Hovered() == tabNewID {
			state.paintToolbarTooltip(canvas, plusRect, newTabLabel)
		}
	}
	if overflow {
		left := gfx.Rect{X: contentWidth - 49, Y: y + 5, Width: 22, Height: 22}
		right := gfx.Rect{X: contentWidth - 25, Y: y + 5, Width: 22, Height: 22}
		canvas.RoundedBorder(left, 5, 1, palette.border, palette.toolbar)
		canvas.RoundedBorder(right, 5, 1, palette.border, palette.toolbar)
		canvas.DrawIcon(leftIcon, controlIconBounds(left), palette.text)
		canvas.DrawIcon(rightIcon, controlIconBounds(right), palette.text)
		if hitButton(canvas, tabLeftID, left, "Previous tabs") {
			state.tabOffset = max(0, state.tabOffset-1)
		}
		if hitButton(canvas, tabRightID, right, "Next tabs") {
			state.tabOffset = min(len(state.space.Documents)-visible, state.tabOffset+1)
		}
	}
}

func (state *model) paintEditor(canvas *gfx.Canvas, bounds gfx.Rect) {
	palette := state.palette()
	state.splitWidth = bounds.Width
	if view := state.activeComparison(); view != nil {
		if view.refresh() {
			state.paintComparison(canvas, bounds, view)
			return
		}
		state.clearComparison()
		state.notice = "Compare is unavailable for large documents"
	}
	if !state.splitEnabled {
		if state.shouldShowMarkdownPreview(state.space.Current()) {
			state.paintMarkdownSplit(canvas, bounds, state.space.Current())
			return
		}
		state.paintPane(canvas, bounds, 0, state.space.Current())
		return
	}
	position := state.splitPosition(bounds.Width)
	left := gfx.Rect{X: bounds.X, Y: bounds.Y, Width: position, Height: bounds.Height}
	right := gfx.Rect{X: bounds.X + position + 8, Y: bounds.Y, Width: bounds.Width - position - 8, Height: bounds.Height}
	state.paintPane(canvas, left, 0, state.paneDocument(0))
	divider := gfx.Rect{X: bounds.X + position, Y: bounds.Y, Width: 8, Height: bounds.Height}
	canvas.Fill(divider, palette.tabs)
	canvas.Fill(gfx.Rect{X: divider.X + 3, Y: divider.Y, Width: 1, Height: divider.Height}, palette.border)
	canvas.HitWithOptions(splitterID, divider, "Resize editor views", gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeHorizontal})
	state.paintPane(canvas, right, 1, state.paneDocument(1))
	state.syncScrollAfterPaint()
}

func singleEditPlainASCII(editor *text.Editor, cursor, revision uint64, value string) (bool, bool) {
	edits, next, complete := editor.EditsSince(cursor, nil)
	if !complete || next != revision || len(edits) != 1 {
		return false, false
	}
	edit := edits[0]
	if edit.Start < 0 || edit.Inserted < 0 || edit.Start > len(value) || edit.Inserted > len(value)-edit.Start {
		return false, false
	}
	return lightweightPlainASCII(value[edit.Start : edit.Start+edit.Inserted]), true
}

func (state *model) cachedLightweightPlainASCII(doc *document.Document, value string) bool {
	revision := doc.Editor.TrackEdits()
	_, composing := doc.Editor.Composition()
	if composing || state.provisional.doc == doc {
		delete(state.lightweightPlainCache, doc)
		return lightweightPlainASCII(value)
	}
	cached, ok := state.lightweightPlainCache[doc]
	if ok && cached.editor == doc.Editor && cached.revision == revision {
		return cached.plain
	}
	plain, usable := false, false
	if ok && cached.editor == doc.Editor && cached.plain {
		plain, usable = singleEditPlainASCII(doc.Editor, cached.revision, revision, value)
	}
	if !usable {
		plain = lightweightPlainASCII(value)
	}
	if state.lightweightPlainCache == nil {
		state.lightweightPlainCache = make(map[*document.Document]lightweightPlainCacheEntry)
	}
	state.lightweightPlainCache[doc] = lightweightPlainCacheEntry{editor: doc.Editor, revision: revision, plain: plain}
	return plain
}

func (state *model) paintPane(canvas *gfx.Canvas, bounds gfx.Rect, pane int, doc *document.Document) {
	if state.isCSVTableActive(doc) {
		state.paintCSVTable(canvas, bounds, pane, doc)
		return
	}
	if doc.LargeFile() != nil {
		state.paintLargePane(canvas, bounds, pane, doc)
		return
	}
	palette := state.palette()
	if state.isReadOnly(doc) {
		state.cancelDocumentComposition(doc)
	}
	theme := state.editorTheme()
	fontSize := state.paneFontSize(pane)
	theme.Metrics.RadiusControl, theme.Metrics.FontSizeM = 0, float32(fontSize)
	value := doc.Editor.String()
	// A live preedit is not committed source. Painting must not settle the
	// edit-tracked indicator groups (fold regions, hidden lines, Find Mark
	// spans, user styles) from the transient final text; the terminal event
	// settles them exactly once on a later paint.
	provisional := state.provisional.doc == doc
	regions, hidden := state.foldCache[doc].regions, state.hiddenLines[doc]
	if !provisional {
		if !doc.Lightweight() {
			regions = state.foldRegions(doc)
		}
		hidden = state.hiddenRanges(doc)
		state.revealHiddenCaret(doc)
		state.syncFindMarks(doc)
	}
	selection := doc.Editor.Selection()
	composition, composing := doc.Editor.Composition()
	id, barID, horizontalID := editorID, scrollbarID, horizontalBarID
	if pane == 1 {
		id, barID, horizontalID = rightEditorID, rightScrollbarID, rightHorizontalID
	}
	representations := state.codeRepresentations()
	if doc.Lightweight() && state.cachedLightweightPlainASCII(doc, value) {
		representations = nil
	}
	snapshot := components.CodeEditorSnapshot{
		ID: id, Label: "Text editor", Value: value,
		ShapedBidi: true, Direction: editorDirection(doc),
		ReadOnly:       state.isReadOnly(doc),
		MarkerGutter:   true,
		ShowCaret:      selection.Start == selection.End,
		Caret:          doc.Editor.ByteOffset(doc.Editor.Caret()),
		CaretColor:     palette.accent,
		SelectionStart: doc.Editor.ByteOffset(selection.Start), SelectionEnd: doc.Editor.ByteOffset(selection.End),
		FontSize: float32(fontSize), TabWidth: state.tabWidth, Wrap: state.wrap && !doc.Lightweight(), LineNumbers: state.showLineNumbers,
		CurrentLine: true, MatchBrackets: true,
		ShowWhitespace: state.showWhitespace, ShowEOL: state.showEOL, ShowIndentGuides: state.showIndentGuides, ShowWrapSymbol: state.showWrapSymbol, InvisibleColor: palette.invisible,
		Representations: representations,
		MonoFace:        state.editorMonoFace(),
		ScrollbarID:     barID, HorizontalScrollbarID: horizontalID,
		Language: state.languageFor(doc), Highlight: state.syntax.Highlight,
	}
	if doc.Lightweight() {
		snapshot.Language, snapshot.Highlight = "", nil
	}
	if snapshot.Language == ".nfo" {
		snapshot.MonoFace, snapshot.Highlight = gfx.MonoClassic, nil
	}
	if state.rainbowCSV && (strings.EqualFold(snapshot.Language, ".csv") || strings.EqualFold(snapshot.Language, ".tsv")) {
		suffix := ":rainbow-light"
		if state.renderTheme != syntax.ClassicLight {
			suffix = ":rainbow-dark"
		}
		snapshot.Language = strings.ToLower(snapshot.Language) + suffix
	}
	if snapshot.Language == ".go" {
		highlighter := state.goHighlighters[doc]
		if highlighter == nil {
			if state.goHighlighters == nil {
				state.goHighlighters = make(map[*document.Document]*syntax.GoHighlighter)
			}
			highlighter = syntax.NewGoHighlighter(&state.syntax)
			state.goHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.goHighlighters, doc)
	}
	if strings.EqualFold(snapshot.Language, ".json5") || strings.EqualFold(snapshot.Language, ".jsonc") {
		highlighter := state.json5Highlighters[doc]
		if highlighter == nil {
			if state.json5Highlighters == nil {
				state.json5Highlighters = make(map[*document.Document]*syntax.JSON5Highlighter)
			}
			highlighter = syntax.NewJSON5Highlighter(&state.syntax)
			state.json5Highlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.json5Highlighters, doc)
	}
	if strings.EqualFold(snapshot.Language, ".iss") {
		highlighter := state.innoHighlighters[doc]
		if highlighter == nil {
			if state.innoHighlighters == nil {
				state.innoHighlighters = make(map[*document.Document]*syntax.InnoHighlighter)
			}
			highlighter = syntax.NewInnoHighlighter()
			state.innoHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.innoHighlighters, doc)
	}
	if strings.EqualFold(snapshot.Language, ".mib") {
		highlighter := state.asn1Highlighters[doc]
		if highlighter == nil {
			if state.asn1Highlighters == nil {
				state.asn1Highlighters = make(map[*document.Document]*syntax.ASN1Highlighter)
			}
			highlighter = syntax.NewASN1Highlighter()
			state.asn1Highlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.asn1Highlighters, doc)
	}
	if strings.EqualFold(snapshot.Language, ".kix") {
		highlighter := state.kixHighlighters[doc]
		if highlighter == nil {
			if state.kixHighlighters == nil {
				state.kixHighlighters = make(map[*document.Document]*syntax.KixHighlighter)
			}
			highlighter = syntax.NewKixHighlighter()
			state.kixHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.kixHighlighters, doc)
	}
	language, _ := syntax.LanguageByMode(snapshot.Language)
	if language.Mode == ".orc" {
		highlighter := state.csoundHighlighters[doc]
		if highlighter == nil {
			if state.csoundHighlighters == nil {
				state.csoundHighlighters = make(map[*document.Document]*syntax.CSoundHighlighter)
			}
			highlighter = syntax.NewCSoundHighlighter()
			state.csoundHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.csoundHighlighters, doc)
	}
	if language.Mode == ".reb" {
		highlighter := state.rebolHighlighters[doc]
		if highlighter == nil {
			if state.rebolHighlighters == nil {
				state.rebolHighlighters = make(map[*document.Document]*syntax.REBOLHighlighter)
			}
			highlighter = syntax.NewREBOLHighlighter()
			state.rebolHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.rebolHighlighters, doc)
	}
	if language.Mode == ".avs" {
		highlighter := state.avsHighlighters[doc]
		if highlighter == nil {
			if state.avsHighlighters == nil {
				state.avsHighlighters = make(map[*document.Document]*syntax.AviSynthHighlighter)
			}
			highlighter = syntax.NewAviSynthHighlighter()
			state.avsHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.avsHighlighters, doc)
	}
	if language.Mode == ".bas" {
		highlighter := state.freeBasicHighlighters[doc]
		if highlighter == nil {
			if state.freeBasicHighlighters == nil {
				state.freeBasicHighlighters = make(map[*document.Document]*syntax.FreeBasicHighlighter)
			}
			highlighter = syntax.NewFreeBasicHighlighter()
			state.freeBasicHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.freeBasicHighlighters, doc)
	}
	if language.Mode == ".osx" {
		highlighter := state.oscriptHighlighters[doc]
		if highlighter == nil {
			if state.oscriptHighlighters == nil {
				state.oscriptHighlighters = make(map[*document.Document]*syntax.OScriptHighlighter)
			}
			highlighter = syntax.NewOScriptHighlighter()
			state.oscriptHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.oscriptHighlighters, doc)
	}
	if language.Mode == ".pb" {
		highlighter := state.pureBasicHighlighters[doc]
		if highlighter == nil {
			if state.pureBasicHighlighters == nil {
				state.pureBasicHighlighters = make(map[*document.Document]*syntax.PureBasicHighlighter)
			}
			highlighter = syntax.NewPureBasicHighlighter()
			state.pureBasicHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.pureBasicHighlighters, doc)
	}
	if language.Mode == ".gui" {
		highlighter := state.gui4CliHighlighters[doc]
		if highlighter == nil {
			if state.gui4CliHighlighters == nil {
				state.gui4CliHighlighters = make(map[*document.Document]*syntax.Gui4CliHighlighter)
			}
			highlighter = syntax.NewGui4CliHighlighter()
			state.gui4CliHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.gui4CliHighlighters, doc)
	}
	if language.Mode == ".t2t" {
		highlighter := state.txt2tagsHighlighters[doc]
		if highlighter == nil {
			if state.txt2tagsHighlighters == nil {
				state.txt2tagsHighlighters = make(map[*document.Document]*syntax.Txt2tagsHighlighter)
			}
			highlighter = syntax.NewTxt2tagsHighlighter()
			state.txt2tagsHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.txt2tagsHighlighters, doc)
	}
	if language.Mode == ".hws" {
		highlighter := state.hollywoodHighlighters[doc]
		if highlighter == nil {
			if state.hollywoodHighlighters == nil {
				state.hollywoodHighlighters = make(map[*document.Document]*syntax.HollywoodHighlighter)
			}
			highlighter = syntax.NewHollywoodHighlighter()
			state.hollywoodHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.hollywoodHighlighters, doc)
	}
	if language.Mode == ".pro" {
		highlighter := state.visualPrologHighlighters[doc]
		if highlighter == nil {
			if state.visualPrologHighlighters == nil {
				state.visualPrologHighlighters = make(map[*document.Document]*syntax.VisualPrologHighlighter)
			}
			highlighter = syntax.NewVisualPrologHighlighter()
			state.visualPrologHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.visualPrologHighlighters, doc)
	}
	if language.Mode == ".src" {
		highlighter := state.escriptHighlighters[doc]
		if highlighter == nil {
			if state.escriptHighlighters == nil {
				state.escriptHighlighters = make(map[*document.Document]*syntax.ESCRIPTHighlighter)
			}
			highlighter = syntax.NewESCRIPTHighlighter()
			state.escriptHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.escriptHighlighters, doc)
	}
	if language.Mode == ".bc" {
		highlighter := state.baanHighlighters[doc]
		if highlighter == nil {
			if state.baanHighlighters == nil {
				state.baanHighlighters = make(map[*document.Document]*syntax.BaanCHighlighter)
			}
			highlighter = syntax.NewBaanCHighlighter()
			state.baanHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.baanHighlighters, doc)
	}
	if language.Mode == ".asp" || language.Mode == ".jsp" {
		highlighter := state.serverPageHighlighters[doc]
		if highlighter == nil {
			if state.serverPageHighlighters == nil {
				state.serverPageHighlighters = make(map[*document.Document]*syntax.ServerPageHighlighter)
			}
			highlighter = new(syntax.ServerPageHighlighter)
			state.serverPageHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(language.Mode, value)
	} else {
		delete(state.serverPageHighlighters, doc)
	}
	if language.Mode == ".rc" {
		highlighter := state.resourceHighlighters[doc]
		if highlighter == nil {
			if state.resourceHighlighters == nil {
				state.resourceHighlighters = make(map[*document.Document]*syntax.ResourceHighlighter)
			}
			highlighter = syntax.NewResourceHighlighter(&state.syntax)
			state.resourceHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.resourceHighlighters, doc)
	}
	state.applyUDLHighlight(doc, &snapshot)
	var styleTokens map[gfx.Color]gfx.Color
	if state.editorStyle != nil {
		styleTokens = state.editorStyle.tokens
	}
	state.renderTheme.ApplyColors(snapshot.Language, &snapshot, styleTokens)
	if language.Mode == ".ans" {
		background := state.ansiBackgrounds[doc]
		if background == nil {
			if state.ansiBackgrounds == nil {
				state.ansiBackgrounds = make(map[*document.Document]*syntax.ANSIBackground)
			}
			background = new(syntax.ANSIBackground)
			state.ansiBackgrounds[doc] = background
		}
		snapshot.MarkLayers = background.AppendLayers(value, snapshot.MarkLayers)
	} else {
		delete(state.ansiBackgrounds, doc)
	}
	state.applyChangeDecorations(&snapshot, doc)
	state.paintRectangleSelection(&snapshot, doc, pane)
	state.paintMultiSelection(&snapshot, doc, pane)
	foldScope, hideScope, badgeScope := leftFoldScope, hideLineScope, leftFoldBadgeScope
	if pane == 1 {
		foldScope, hideScope, badgeScope = rightFoldScope, rightHideLineScope, rightFoldBadgeScope
	}
	if len(regions) != 0 || len(hidden) != 0 {
		snapshot.FoldGutter = true
		if provisional {
			snapshot.FoldedLines = provisionalFoldRanges(regions, hidden, state.folded[doc])
		} else {
			snapshot.FoldedLines = state.visualFoldRanges(doc)
		}
		for _, region := range regions {
			marker := components.CodeEditorFoldMarker{
				Line: region.Header, ID: foldScope.At(region.Header), Collapsed: state.folded[doc][region.Header],
			}
			if marker.Collapsed {
				marker.PlaceholderID = badgeScope.At(region.Header)
			}
			snapshot.FoldMarkers = append(snapshot.FoldMarkers, marker)
		}
		for _, group := range hidden {
			header := group.Start - 1
			snapshot.FoldMarkers = slices.DeleteFunc(snapshot.FoldMarkers, func(marker components.CodeEditorFoldMarker) bool { return marker.Line == header })
			snapshot.FoldMarkers = append(snapshot.FoldMarkers, components.CodeEditorFoldMarker{
				Line: header, ID: hideScope.At(header), PlaceholderID: badgeScope.At(header), Collapsed: true, Label: "Show hidden lines",
			})
		}
		slices.SortFunc(snapshot.FoldMarkers, func(left, right components.CodeEditorFoldMarker) int { return left.Line - right.Line })
	}
	if doc.LineEnding() == document.CRLF {
		snapshot.EOLLabel = "CRLF"
	} else if doc.LineEnding() == document.CR {
		snapshot.EOLLabel = "CR"
	} else {
		snapshot.EOLLabel = "LF"
	}
	if state.showEOL {
		state.eolLabels[pane] = doc.EOLLabels(state.eolLabels[pane])
		snapshot.EOLLabels = state.eolLabels[pane]
	}
	var bookmarks []int
	if state.provisional.doc == doc {
		// A live preedit has not yet committed its line mapping. Painting the
		// pre-composition lines keeps bookmarks from walking on every frame.
		if stored := state.bookmarks[doc]; stored != nil {
			bookmarks = stored.lines
		}
	} else {
		bookmarks = state.bookmarkLines(doc)
	}
	for _, line := range bookmarks {
		snapshot.GutterMarkers = append(snapshot.GutterMarkers, components.CodeEditorGutterMarker{Line: line, Color: palette.bookmark})
	}
	for style, color := range palette.tokenMarks {
		var spans []text.Span
		if provisional {
			if stored := state.styledMarks[doc]; stored != nil && style < len(stored.styles) {
				spans = stored.styles[style]
			}
		} else {
			spans = state.styleSpans(doc, style)
		}
		if len(spans) != 0 {
			if state.renderTheme == syntax.ClassicLight {
				color.Alpha = 100.0 / 255
			}
			snapshot.MarkLayers = append(snapshot.MarkLayers, components.CodeEditorMarkLayer{Spans: spans, Color: color})
		}
	}
	if state.incrementOpen && state.incrementHighlight && doc == state.space.Current() {
		snapshot.Marks = state.incrementMatches
		snapshot.CurrentMark = text.Span{Start: snapshot.SelectionStart, End: snapshot.SelectionEnd}
	} else if state.searchOpen && doc == state.space.Current() {
		snapshot.Marks = state.searchMarks()
		snapshot.CurrentMark = text.Span{Start: snapshot.SelectionStart, End: snapshot.SelectionEnd}
	} else if state.markedDocument == doc {
		snapshot.MarkLayers = append(snapshot.MarkLayers, components.CodeEditorMarkLayer{Spans: state.markedSpans, Color: palette.findMark})
	}
	if state.renderTheme != syntax.ClassicLight && len(snapshot.Marks) > 0 {
		snapshot.MarkLayers = append(snapshot.MarkLayers, components.CodeEditorMarkLayer{Spans: snapshot.Marks, Color: palette.findMatch})
		snapshot.Marks = nil
	}
	if composing {
		snapshot.CompositionStart = doc.Editor.ByteOffset(composition.Start)
		snapshot.CompositionEnd = doc.Editor.ByteOffset(composition.End)
	}
	if view := state.comparison; view != nil && view.docs[pane] == doc {
		view.decorate(&snapshot, pane, palette)
	}
	state.codeEditorForPane(pane).Paint(canvas, theme, bounds, snapshot)
	state.paintStickyScroll(canvas, bounds, pane, doc, value)
	for _, marker := range snapshot.FoldMarkers {
		if !canvas.Clicked(marker.ID) && !canvas.Clicked(marker.PlaceholderID) {
			continue
		}
		if marker.ID.Scope() == hideScope {
			state.showHiddenLines(doc, marker.Line)
		} else {
			state.toggleFold(doc, marker.Line)
		}
		break
	}
	if !state.splitEnabled && !state.distractionFree && !state.postIt.active &&
		len(state.space.Documents) == 1 && state.space.IsSoleBlankUntitled() && doc.Editor.RuneCount() == 0 &&
		!state.editorCommandFocusBlocked() && state.commandPalette == nil {
		state.paintEmptyEditorWatermark(canvas, bounds)
	}
	state.paintSmartOverlays(canvas, bounds, pane, doc, value)
}

func (state *model) paintEmptyEditorWatermark(canvas *gfx.Canvas, bounds gfx.Rect) {
	if bounds.Width < 520 || bounds.Height < 260 {
		return
	}
	palette := state.palette()
	muted := palette.muted
	muted.Alpha = 0.62
	borderColor := palette.chromeLine
	keyFill := palette.tabs
	items := [...]struct {
		english, chinese, command string
	}{
		{"Open File", "打开文件", "Open..."},
		{"Quick File Switcher", "快速切换文件", shortcuts.QuickSwitcher},
		{"Command Palette", "命令面板", shortcuts.CommandPalette},
		{"Preferences", "偏好设置", "Preferences..."},
	}
	const rowHeight, panelWidth = float32(28), float32(290)
	panelHeight := float32(len(items)) * rowHeight
	startX := bounds.X + (bounds.Width-panelWidth)/2
	startY := bounds.Y + max(48, (bounds.Height-panelHeight)/2)
	if startY+panelHeight > bounds.Y+bounds.Height-24 {
		return
	}
	fontSize := state.interfaceSize(12)
	badgeSize := state.interfaceSize(11)
	for index, item := range items {
		row := gfx.Rect{X: startX, Y: startY + float32(index)*rowHeight, Width: panelWidth, Height: rowHeight}
		label := state.tr(item.english, item.chinese)
		badge := formatShortcut(state.shortcuts.Binding(item.command))
		badgeWidth := float32(0)
		if badge != "" {
			badgeWidth = canvas.TextWidth(badge, badgeSize) + 14
			badgeRect := gfx.Rect{X: row.X + row.Width - badgeWidth, Y: row.Y + 4, Width: badgeWidth, Height: 20}
			canvas.RoundedBorder(badgeRect, 4, 1, borderColor, keyFill)
			canvas.LabelCenter(badge, badgeRect, gfx.TextStyle{Size: badgeSize, Color: muted})
		}
		labelWidth := row.Width - badgeWidth - 12
		canvas.Label(label, gfx.Rect{X: row.X, Y: row.Y, Width: max(0, labelWidth), Height: rowHeight}, gfx.TextStyle{Size: fontSize, Color: muted})
	}
}

func (state *model) paintModernCheckbox(canvas *gfx.Canvas, palette *themePalette, box gfx.Rect, checked bool) {
	if checked {
		canvas.RoundedBorder(box, 3, 1, palette.accent, palette.accent)
		markColor := palette.activeTab
		if state.renderTheme != syntax.ClassicLight {
			markColor = palette.editorBackground
		}
		canvas.DrawIcon(checkIcon, box.Inset(gfx.All(1)), markColor)
		return
	}
	canvas.RoundedBorder(box, 3, 1, palette.border, palette.popup)
}

func (state *model) paintSearch(canvas *gfx.Canvas, width, y float32) {
	palette := state.palette()
	surface := state.settingsColors()
	panelH := state.searchPanelHeight()
	canvas.Fill(gfx.Rect{Y: y, Width: width, Height: panelH}, surface.sidebar)
	canvas.Fill(gfx.Rect{Y: y, Width: width, Height: 1}, surface.border)
	card := gfx.Rect{X: 8, Y: y + 4, Width: max(40, width-16), Height: max(32, panelH-8)}
	canvas.Elevate(card, 9, gfx.ShadowXS)
	canvas.RoundedBorder(card, 9, 1, surface.border, surface.card)
	fieldWidth := min(330, max(170, width-380))
	fieldTheme := state.uiTheme()
	fieldTheme.Metrics.ControlHeight, fieldTheme.Metrics.FontSizeM, fieldTheme.Metrics.RadiusControl = 26, 12, 6
	fieldTheme.Border, fieldTheme.Ring = surface.btnBorder, palette.accent
	fieldTheme.Background, fieldTheme.Foreground = palette.inputBackground, palette.text
	paintField := func(id gfx.ID, editorValue string, row float32, label string) {
		label = state.preferenceText(label)
		state.interfaceLabel(canvas, label, gfx.Rect{X: 14, Y: y + row, Width: 56, Height: 26}, palette.text, 12)
		components.PaintInput(canvas, fieldTheme, gfx.Rect{X: 70, Y: y + row, Width: fieldWidth, Height: 25}, components.InputSnapshot{
			ID: id, Label: label, Value: editorValue, PlatformEditing: canvas.Focused() == id,
		})
	}
	paintField(queryID, state.query.String(), 8, "Find:")
	paintField(replacementID, state.replacement.String(), 38, "Replace:")
	if state.searchFocusPending {
		canvas.RequestFocus(queryID)
		state.searchFocusPending = false
	}
	x := 78 + fieldWidth
	searchAction := func(id gfx.ID, label string, top float32, buttonWidth float32, primary bool) bool {
		label = state.preferenceText(label)
		bounds := gfx.Rect{X: x, Y: y + top, Width: buttonWidth, Height: 25}
		background, borderColor, textColor, weight := surface.btnBg, surface.btnBorder, surface.btnText, gfx.WeightRegular
		if primary {
			background, borderColor, textColor, weight = surface.primaryBg, surface.primaryBg, surface.primaryText, gfx.WeightMedium
		}
		if canvas.Hovered() == id {
			if primary {
				background = surface.primaryHoverBg
			} else {
				background = surface.btnHoverBg
			}
		}
		canvas.RoundedBorder(bounds, 7, 1, borderColor, background)
		canvas.LabelCenter(canvas.FitLine(label, 11, weight, bounds.Width-8), bounds, gfx.TextStyle{Size: 11, Weight: weight, Color: textColor})
		x += buttonWidth + 5
		return hitButton(canvas, id, bounds, label)
	}
	if searchAction(findNextID, "Next", 8, 64, true) {
		state.find(false)
	}
	if searchAction(findPreviousID, "Previous", 8, 74, false) {
		state.find(true)
	}
	if searchAction(findAllCurrentID, "Find All", 8, 72, false) {
		state.findAllCurrent()
	}
	if avail := (width - 35) - (x + 6); avail >= 64 {
		if current, total, ok := state.searchMatchCount(); ok {
			countText, countColor := state.tr("No results", "无结果"), palette.danger
			if total > 0 {
				countColor = palette.muted
				if current > 0 {
					countText = fmt.Sprintf("%d / %d", current, total)
				} else {
					countText = fmt.Sprintf(state.tr("%d matches", "%d 处"), total)
				}
			}
			badgeWidth := min(avail, max(54, canvas.TextWidth(countText, 11)+14))
			badgeBounds := gfx.Rect{X: x + 6, Y: y + 10, Width: badgeWidth, Height: 21}
			canvas.RoundedBorder(badgeBounds, 4, 1, palette.chromeLine, palette.toolbar)
			canvas.LabelCenter(canvas.FitLine(countText, 11, gfx.WeightRegular, badgeWidth-8), badgeBounds, gfx.TextStyle{Size: 11, Color: countColor})
		}
	}
	x = 78 + fieldWidth
	if searchAction(replaceID, "Replace", 38, 70, false) {
		doc := state.space.Current()
		if doc.LargeFile() != nil {
			state.prepareLargeReplace(true)
		} else if state.isReadOnly(doc) {
			state.notice = "Read-only document"
		} else {
			state.bookmarkLines(doc)
			replaced, _, err := doc.ReplaceCurrentWithEdit(state.query.String(), state.replacement.String(), state.searchOptions)
			state.bookmarkLines(doc)
			if err != nil {
				state.notice = err.Error()
			} else if !replaced {
				state.find(false)
			}
		}
	}
	if searchAction(replaceAllID, "Replace All", 38, 87, false) {
		doc := state.space.Current()
		if doc.LargeFile() != nil {
			if state.searchInSelection {
				state.notice = "Selection replacement is not supported in large files"
			} else {
				state.prepareLargeReplace(false)
			}
		} else if state.isReadOnly(doc) {
			state.notice = "Read-only document"
		} else {
			state.bookmarkLines(doc)
			var count int
			var err error
			if state.searchInSelection {
				count, err = doc.ReplaceAllInSelectionWith(state.query.String(), state.replacement.String(), state.searchOptions)
			} else {
				count, _, err = doc.ReplaceAllWithEdits(state.query.String(), state.replacement.String(), state.searchOptions)
			}
			state.bookmarkLines(doc)
			if err != nil {
				state.notice = err.Error()
			} else {
				state.notice = fmt.Sprintf("Replaced %d occurrence(s)", count)
			}
		}
	}
	if searchAction(replaceOpenID, "Replace Open", 38, 88, false) {
		state.replaceAllOpenDocuments()
	}
	options := []struct {
		id      gfx.ID
		label   string
		x, span float32
		checked *bool
	}{
		{matchCaseID, "Match case", 12, 119, &state.searchOptions.MatchCase},
		{wholeWordID, "Whole word", 137, 119, &state.searchOptions.WholeWord},
		{regexID, "Regular expression", 262, 138, &state.searchOptions.Regex},
		{searchInSelectionID, "In selection", 500, 128, &state.searchInSelection},
	}
	for _, option := range options {
		label := state.preferenceText(option.label)
		box := gfx.Rect{X: option.x, Y: y + 72, Width: 14, Height: 14}
		state.paintModernCheckbox(canvas, palette, box, *option.checked)
		state.interfaceLabel(canvas, label, gfx.Rect{X: option.x + 20, Y: y + 66, Width: option.span - 20, Height: 25}, palette.text, 11)
		canvas.HitWithOptions(option.id, gfx.Rect{X: option.x, Y: y + 66, Width: option.span, Height: 25}, label, gfx.HitOptions{Role: gfx.RoleCheckbox, Checked: *option.checked})
		if canvas.Clicked(option.id) {
			*option.checked = !*option.checked
		}
	}
	state.paintSearchGuidance(canvas, width, y)
	closeBounds := gfx.Rect{X: width - 29, Y: y + 6, Width: 22, Height: 22}
	canvas.DrawIcon(closeIcon, controlIconBounds(closeBounds), palette.muted)
	if hitButton(canvas, searchCloseID, closeBounds, state.preferenceText("Close search")) {
		state.searchOpen = false
		if state.largeSearch != nil {
			doc := state.largeSearch.doc
			state.cancelLargeSearch()
			state.setLargeSearchNotice(doc, "Search canceled")
		}
	}
}

func (state *model) paintGoTo(canvas *gfx.Canvas, width, y float32) {
	palette := state.palette()
	canvas.Fill(gfx.Rect{Y: y, Width: width, Height: goToHeight}, palette.menuBar)
	canvas.Fill(gfx.Rect{Y: y, Width: width, Height: 1}, palette.border)
	state.interfaceLabel(canvas, state.preferenceText("Go to line:"), gfx.Rect{X: 12, Y: y + 8, Width: 76, Height: 26}, palette.text, 12)
	theme := state.uiTheme()
	theme.Metrics.ControlHeight, theme.Metrics.FontSizeM, theme.Metrics.RadiusControl = 26, 12, 6
	components.PaintInput(canvas, theme, gfx.Rect{X: 90, Y: y + 8, Width: 160, Height: 26}, components.InputSnapshot{
		ID: goToFieldID, Label: state.preferenceText("Line number"), Value: state.goToField.String(), PlatformEditing: canvas.Focused() == goToFieldID,
	})
	button := gfx.Rect{X: 259, Y: y + 8, Width: 48, Height: 26}
	canvas.RoundedBorder(button, 6, 1, palette.border, palette.toolbar)
	canvas.LabelCenter(state.preferenceText("Go"), button, gfx.TextStyle{Size: 12, Color: palette.text})
	if hitButton(canvas, goToButtonID, button, state.preferenceText("Go to line")) {
		state.goToLine()
	}
	closeBounds := gfx.Rect{X: width - 29, Y: y + 9, Width: 22, Height: 22}
	canvas.DrawIcon(closeIcon, controlIconBounds(closeBounds), palette.muted)
	if hitButton(canvas, goToCloseID, closeBounds, state.preferenceText("Close go to line")) {
		state.goToOpen = false
	}
}

func (state *model) paintFilesDialog(canvas *gfx.Canvas, size gfx.Size) {
	palette := state.palette()
	canvas.SetEscapeTarget(filesCancelID)
	canvas.PushLayer(5)
	canvas.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, gfx.RGBA(0, 0, 0, 0.20))
	canvas.HitWithOptions(filesBackdropID, gfx.Rect{Width: size.Width, Height: size.Height}, state.preferenceText("Find in Files dialog"), gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	canvas.PushLayer(6)
	width, height, shift := min(560, size.Width-32), float32(346), float32(0)
	title := "Find in Files"
	if state.filesReplaceMode {
		height, shift, title = 384, 38, "Replace in Files"
	}
	x, y := (size.Width-width)/2, (size.Height-height)/2
	canvas.RoundedBorder(gfx.Rect{X: x, Y: y, Width: width, Height: height}, 10, 1, palette.border, palette.popup)
	state.interfaceLabel(canvas, state.preferenceText(title), gfx.Rect{X: x + 18, Y: y + 12, Width: width - 36, Height: 26}, palette.text, 15)
	fieldTheme := state.uiTheme()
	fieldTheme.Metrics.ControlHeight, fieldTheme.Metrics.FontSizeM, fieldTheme.Metrics.RadiusControl = 26, 12, 6
	fieldTheme.Border, fieldTheme.Ring = palette.border, palette.accent
	fieldTheme.Background, fieldTheme.Foreground = palette.inputBackground, palette.text
	field := func(id gfx.ID, label, value string, offset, fieldWidth float32) {
		label = state.preferenceText(label)
		state.interfaceLabel(canvas, label, gfx.Rect{X: x + 18, Y: y + offset, Width: 76, Height: 26}, palette.text, 12)
		components.PaintInput(canvas, fieldTheme, gfx.Rect{X: x + 94, Y: y + offset, Width: fieldWidth, Height: 26}, components.InputSnapshot{
			ID: id, Label: label, Value: value, PlatformEditing: canvas.Focused() == id,
		})
	}
	field(queryID, "Find:", state.query.String(), 45, width-116)
	if state.filesReplaceMode {
		field(replacementID, "Replace:", state.replacement.String(), 81, width-116)
	}
	field(filesRootID, "Directory:", state.filesRoot.String(), 81+shift, width-201)
	field(filesPatternID, "Filter:", state.filesPattern.String(), 117+shift, min(220, width-116))
	button := func(id gfx.ID, label string, bounds gfx.Rect) bool {
		label = state.preferenceText(label)
		background := palette.toolbar
		if canvas.Hovered() == id {
			background = palette.hover
		}
		canvas.RoundedBorder(bounds, 6, 1, palette.border, background)
		canvas.LabelCenter(canvas.FitLine(label, 12, gfx.WeightRegular, bounds.Width-8), bounds, gfx.TextStyle{Size: 12, Color: palette.text})
		return hitButton(canvas, id, bounds, label)
	}
	if button(filesBrowseID, "Browse...", gfx.Rect{X: x + width - 96, Y: y + 81 + shift, Width: 78, Height: 26}) {
		state.browseFilesDirectory()
	}
	checkbox := func(id gfx.ID, label string, checked *bool, left, top, span float32) {
		label = state.preferenceText(label)
		box := gfx.Rect{X: left, Y: top + 6, Width: 14, Height: 14}
		state.paintModernCheckbox(canvas, palette, box, *checked)
		state.interfaceLabel(canvas, label, gfx.Rect{X: left + 20, Y: top, Width: span - 20, Height: 26}, palette.text, 11)
		canvas.HitWithOptions(id, gfx.Rect{X: left, Y: top, Width: span, Height: 26}, label, gfx.HitOptions{Role: gfx.RoleCheckbox, Checked: *checked})
		if canvas.Clicked(id) {
			*checked = !*checked
		}
	}
	state.interfaceLabel(canvas, state.preferenceText("Encoding:"), gfx.Rect{X: x + 18, Y: y + 151 + shift, Width: 76, Height: 26}, palette.text, 12)
	segmentX := x + float32(94)
	for _, mode := range []struct {
		id       gfx.ID
		label    string
		encoding document.Encoding
		width    float32
	}{
		{filesUnicodeID, "Unicode (auto)", document.UTF8, 111},
		{filesGB18030ID, "GB18030", document.GB18030, 92},
		{filesWindowsID, "Windows-1252", document.Windows1252, 119},
	} {
		label := state.preferenceText(mode.label)
		bounds := gfx.Rect{X: segmentX, Y: y + 151 + shift, Width: mode.width, Height: 26}
		selected := state.filesEncoding == mode.encoding
		background, foreground := palette.toolbar, palette.text
		if selected || canvas.Hovered() == mode.id {
			background = palette.hover
		}
		if selected {
			foreground = palette.accent
		}
		canvas.Border(bounds, 1, palette.border, background)
		canvas.LabelCenter(canvas.FitLine(label, 11, gfx.WeightRegular, bounds.Width-8), bounds, gfx.TextStyle{Size: 11, Color: foreground})
		canvas.HitWithOptions(mode.id, bounds, label, gfx.HitOptions{Role: gfx.RoleRadio, Checked: selected})
		if canvas.Clicked(mode.id) {
			state.filesEncoding = mode.encoding
		}
		segmentX += mode.width
	}
	checkbox(filesRecursiveID, "In all sub-folders", &state.filesRecursive, x+94, y+183+shift, 170)
	checkbox(matchCaseID, "Match case", &state.searchOptions.MatchCase, x+18, y+215+shift, 112)
	checkbox(wholeWordID, "Whole word", &state.searchOptions.WholeWord, x+136, y+215+shift, 116)
	checkbox(regexID, "Regular expression", &state.searchOptions.Regex, x+260, y+215+shift, 157)
	if state.searchOptions.Regex && state.query.String() != "" {
		bounds := gfx.Rect{X: x + width - 106, Y: y + 217 + shift, Width: 88, Height: 21}
		canvas.RoundedBorder(bounds, 3, 1, palette.border, palette.toolbar)
		canvas.LabelCenter("RE2 Only", bounds, gfx.TextStyle{Size: 11, Color: palette.accent})
		canvas.HitWithOptions(searchEngineBadgeID, bounds, "RE2 Only", gfx.HitOptions{SkipFocus: true, Hint: state.preferenceText("Directory search supports RE2 only")})
	}
	if state.filesSearching {
		state.interfaceLabel(canvas, state.preferenceText("Working..."), gfx.Rect{X: x + 18, Y: y + 304 + shift, Width: 160, Height: 26}, palette.muted, 12)
	} else if state.filesReplaceMode {
		if button(replacePreviewID, "Preview", gfx.Rect{X: x + width - 190, Y: y + 301 + shift, Width: 82, Height: 29}) {
			state.startReplacePreview()
		}
	} else if button(filesSearchID, "Find All", gfx.Rect{X: x + width - 190, Y: y + 301, Width: 82, Height: 29}) {
		state.startFileSearch()
	}
	if state.filesMessage != "" {
		message := state.statusMessage(state.filesMessage)
		bounds := gfx.Rect{X: x + 18, Y: y + 244 + shift, Width: width - 36, Height: 48}
		for index, line := range canvas.WrapLines(nil, message, 11, gfx.WeightRegular, bounds.Width, 2) {
			smallLabel(canvas, line, gfx.Rect{X: bounds.X, Y: bounds.Y + float32(index)*20, Width: bounds.Width, Height: 20}, palette.danger, 11)
		}
		canvas.HitWithOptions(searchErrorHintID, bounds, message, gfx.HitOptions{SkipFocus: true, Hint: message})
	}
	if button(filesCancelID, "Cancel", gfx.Rect{X: x + width - 98, Y: y + 301 + shift, Width: 80, Height: 29}) {
		state.cancelFilesDialog()
		canvas.RequestFocus(state.commandEditorFocusID())
	}
	canvas.PopLayer()
	canvas.PopLayer()
}

func (state *model) paintReplaceConfirm(canvas *gfx.Canvas, size gfx.Size) {
	palette := state.palette()
	plan := state.replacePlan
	if plan == nil {
		return
	}
	if !state.filesApplying {
		canvas.SetEscapeTarget(replaceCancelID)
	}
	canvas.PushLayer(7)
	canvas.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, gfx.RGBA(0, 0, 0, 0.25))
	canvas.HitWithOptions(replaceBackdropID, gfx.Rect{Width: size.Width, Height: size.Height}, state.preferenceText("Replace in Files preview"), gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	canvas.PushLayer(8)
	width, height := min(560, size.Width-32), min(320, size.Height-32)
	x, y := (size.Width-width)/2, (size.Height-height)/2
	state.paintDialogSurface(canvas, gfx.Rect{X: x, Y: y, Width: width, Height: height})
	title := fmt.Sprintf("Replace %d matches in %d files?", plan.Replacements, len(plan.Changes))
	if state.chineseUI {
		title = fmt.Sprintf("替换 %d 个文件中的 %d 处匹配？", len(plan.Changes), plan.Replacements)
	}
	smallLabel(canvas, title, gfx.Rect{X: x + 20, Y: y + 14, Width: width - 40, Height: 30}, palette.text, 15)
	warning := fmt.Sprintf(state.tr("%d files skipped. Files are saved one by one; batch undo is unavailable.", "跳过 %d 个文件。文件逐个保存，无法整批撤销。"), plan.FilesSkipped)
	warning = canvas.FitLine(warning, 11, gfx.WeightRegular, width-40)
	smallLabel(canvas, warning, gfx.Rect{X: x + 20, Y: y + 47, Width: width - 40, Height: 24}, palette.muted, 11)
	for index, change := range plan.Changes {
		if index >= 6 {
			break
		}
		row := gfx.Rect{X: x + 20, Y: y + 78 + float32(index)*25, Width: width - 40, Height: 24}
		label := fmt.Sprintf(state.tr("%s  (%d replacements)", "%s（替换 %d 处）"), filepath.Base(change.Path), change.Count)
		label = canvas.FitLine(label, 12, gfx.WeightRegular, row.Width)
		smallLabel(canvas, label, row, palette.text, 12)
	}
	if len(plan.Changes) > 6 {
		smallLabel(canvas, fmt.Sprintf(state.tr("and %d more files", "另有 %d 个文件"), len(plan.Changes)-6), gfx.Rect{X: x + 20, Y: y + 228, Width: width - 40, Height: 22}, palette.muted, 11)
	}
	if state.filesApplying {
		smallLabel(canvas, state.preferenceText("Applying changes..."), gfx.Rect{X: x + 20, Y: y + height - 43, Width: 190, Height: 28}, palette.muted, 12)
	} else if state.notice == "Save or close modified tabs before replacing files" ||
		state.notice == "Close tabs opened with another encoding before replacing files" {
		message := canvas.FitLine(state.statusMessage(state.notice), 11, gfx.WeightRegular, width-40)
		smallLabel(canvas, message, gfx.Rect{X: x + 20, Y: y + height - 70, Width: width - 40, Height: 24}, palette.danger, 11)
	}
	button := func(id gfx.ID, label string, bounds gfx.Rect) bool {
		label = state.preferenceText(label)
		canvas.Border(bounds, 1, palette.border, palette.toolbar)
		canvas.LabelCenter(canvas.FitLine(label, 12, gfx.WeightRegular, bounds.Width-8), bounds, gfx.TextStyle{Size: 12, Color: palette.text})
		return hitButton(canvas, id, bounds, label)
	}
	if !state.filesApplying {
		if button(replaceConfirmID, "Replace Files", gfx.Rect{X: x + width - 215, Y: y + height - 43, Width: 105, Height: 29}) {
			state.startReplaceApply()
		}
		if button(replaceCancelID, "Cancel", gfx.Rect{X: x + width - 98, Y: y + height - 43, Width: 80, Height: 29}) {
			state.cancelReplacePreview()
		}
	}
	canvas.PopLayer()
	canvas.PopLayer()
}

func (state *model) paintFileResults(canvas *gfx.Canvas, width, y, height float32) {
	palette := state.palette()
	canvas.Fill(gfx.Rect{Y: y, Width: width, Height: height}, palette.popup)
	canvas.Fill(gfx.Rect{Y: y, Width: width, Height: 1}, palette.border)
	canvas.Fill(gfx.Rect{Y: y + 1, Width: width, Height: 28}, palette.menuBar)
	if canvas.Focused() == resultsPaneID || canvas.Focused().Scope() == resultScope {
		canvas.Fill(gfx.Rect{Y: y + 1, Width: width, Height: 2}, palette.accent)
	}
	splitterRect := gfx.Rect{Y: y - 2, Width: width, Height: 6}
	if canvas.Hovered() == resultsSplitterID || state.resultResizing {
		canvas.Fill(gfx.Rect{Y: y, Width: width, Height: 2}, palette.accent)
	}
	canvas.HitWithOptions(resultsSplitterID, splitterRect, "Resize find results", gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeVertical, SkipFocus: true})
	query := state.resultQuery
	if query == "" {
		query = state.query.String()
	}
	count := fmt.Sprintf(state.tr("%d matches", "%d 条匹配"), len(state.fileResults.Matches))
	if state.fileResults.Truncated {
		count = fmt.Sprintf(state.tr("first %d matches shown", "仅显示前 %d 条"), len(state.fileResults.Matches))
		query = canvas.FitLine(query, 12, gfx.WeightRegular, max(36, min(160, width*0.23)))
	}
	heading := fmt.Sprintf(state.tr("Find result: %s  (%s, %d files, %d skipped)", "查找结果：%s（%s，已搜索 %d 个文件，跳过 %d 个）"), query, count, state.fileResults.FilesSearched, state.fileResults.FilesSkipped)
	if state.resultDocument != nil {
		heading = fmt.Sprintf(state.tr("Find result: %s  (%s in %s)", "查找结果：%s（%s，%s）"), query, count, state.resultDocument.Name)
	} else if state.resultOpenDocuments {
		heading = fmt.Sprintf(state.tr("Find result: %s  (%s in open documents)", "查找结果：%s（%s，已打开文档）"), query, count)
		if state.fileResults.FilesSkipped != 0 {
			query = canvas.FitLine(query, 12, gfx.WeightRegular, max(36, min(160, width*0.23)))
			heading = fmt.Sprintf(state.tr("Find result: %s  (%s in open documents, %d large files skipped)", "查找结果：%s（%s，已打开文档，跳过 %d 个大文件）"), query, count, state.fileResults.FilesSkipped)
		}
	}
	heading = canvas.FitLine(heading, 12, gfx.WeightRegular, width-48)
	smallLabel(canvas, heading, gfx.Rect{X: 10, Y: y + 1, Width: width - 48, Height: 27}, palette.text, 12)
	closeBounds := gfx.Rect{X: width - 29, Y: y + 4, Width: 22, Height: 22}
	canvas.DrawIcon(closeIcon, controlIconBounds(closeBounds), palette.muted)
	if hitButton(canvas, resultsCloseID, closeBounds, state.preferenceText("Close find results")) {
		if focus := state.dismissFileResults(canvas.Focused()); focus != (gfx.ID{}) {
			canvas.RequestFocusOnce(focus)
		}
		return
	}
	canvas.HitWithOptions(resultsPaneID, gfx.Rect{Y: y + 29, Width: width, Height: height - 29}, state.preferenceText("Find results"), gfx.HitOptions{Role: gfx.RoleGroup})
	visible := max(1, int((height-30)/22))
	viewportMoved := visible != state.resultVisible || state.resultScrolled
	state.resultScrolled = false
	// On shrink, keep a visible selection in view without undoing manual scrolling.
	if visible < state.resultVisible && state.resultSelected >= state.resultOffset+visible &&
		state.resultSelected < state.resultOffset+state.resultVisible {
		state.resultOffset = state.resultSelected - visible + 1
	}
	state.resultVisible = visible
	state.resultOffset = min(state.resultOffset, max(0, len(state.fileResults.Matches)-visible))
	if focused := canvas.Focused(); viewportMoved && focused.Scope() == resultScope {
		end := min(state.resultOffset+visible, len(state.fileResults.Matches))
		if !slices.Contains(state.resultRowIDs[state.resultOffset:end], focused) {
			canvas.RequestFocusOnce(resultsPaneID)
		}
	}
	for row := 0; row < visible && state.resultOffset+row < len(state.fileResults.Matches); row++ {
		index := state.resultOffset + row
		match := state.fileResults.Matches[index]
		id := state.resultRowID(index)
		bounds := gfx.Rect{X: 6, Y: y + 30 + float32(row)*22, Width: width - 12, Height: 22}
		if index == state.resultSelected {
			canvas.Rounded(bounds, 5, palette.selectedRow)
			canvas.Rounded(gfx.Rect{X: bounds.X + 2, Y: bounds.Y + 4, Width: 2, Height: bounds.Height - 8}, 1, palette.accent)
		} else if canvas.Hovered() == id {
			canvas.Rounded(bounds, 5, palette.hover)
		}
		name := filepath.Base(match.Path)
		if state.resultDocument != nil {
			name = state.resultDocument.Name
		} else if state.resultOpenDocuments && index < len(state.resultDocuments) {
			name = state.resultDocuments[index].Name
		}
		location := fmt.Sprintf(":%d:%d", match.Line, match.Column)
		nameWidth := min(max(40, width*0.24), canvas.TextWidthStyle(name, gfx.TextStyle{Size: 11, Weight: gfx.WeightSemibold})+4)
		locWidth := canvas.TextWidth(location, 11) + 4
		rx := bounds.X + 10
		canvas.Label(canvas.FitLine(name, 11, gfx.WeightSemibold, nameWidth), gfx.Rect{X: rx, Y: bounds.Y, Width: nameWidth, Height: 22}, gfx.TextStyle{Size: 11, Weight: gfx.WeightSemibold, Color: palette.text})
		rx += nameWidth
		canvas.Label(location, gfx.Rect{X: rx, Y: bounds.Y, Width: locWidth, Height: 22}, gfx.TextStyle{Size: 11, Color: palette.accent})
		rx += locWidth + 8
		previewAvail := bounds.X + bounds.Width - rx - 8
		if previewAvail > 20 {
			state.paintResultPreviewHighlighted(canvas, match.Preview, query, gfx.Rect{X: rx, Y: bounds.Y, Width: previewAvail, Height: 22}, palette)
		}
		canvas.HitWithOptions(id, bounds, match.Path, gfx.HitOptions{Role: gfx.RoleButton, Hint: match.Preview, Selected: index == state.resultSelected})
		if canvas.Clicked(id) {
			if selected := state.openFileResult(index); selected && state.space.Current().LargeFile() != nil {
				state.resultFocusMode = false
				canvas.RequestFocusOnce(state.commandEditorFocusID())
			}
		}
	}
}

func (state *model) paintResultPreviewHighlighted(canvas *gfx.Canvas, preview, query string, bounds gfx.Rect, palette *themePalette) {
	style := gfx.TextStyle{Size: 11, Color: palette.muted, Mono: true}
	if query == "" {
		canvas.Label(canvas.FitLine(preview, 11, gfx.WeightRegular, bounds.Width), bounds, style)
		return
	}
	lowerPreview, lowerQuery := strings.ToLower(preview), strings.ToLower(query)
	idx := strings.Index(lowerPreview, lowerQuery)
	if idx < 0 || idx+len(lowerQuery) > len(preview) {
		canvas.Label(canvas.FitLine(preview, 11, gfx.WeightRegular, bounds.Width), bounds, style)
		return
	}
	prefix := preview[:idx]
	matched := preview[idx : idx+len(lowerQuery)]
	suffix := preview[idx+len(lowerQuery):]
	canvas.Clip(bounds)
	x := bounds.X
	if prefix != "" {
		w := canvas.TextWidthStyle(prefix, style)
		canvas.Label(prefix, gfx.Rect{X: x, Y: bounds.Y, Width: w + 2, Height: bounds.Height}, style)
		x += w
	}
	hlStyle := gfx.TextStyle{Size: 11, Color: palette.accent, Weight: gfx.WeightSemibold, Mono: true}
	mw := canvas.TextWidthStyle(matched, hlStyle)
	if x < bounds.X+bounds.Width {
		canvas.Rounded(gfx.Rect{X: x - 1, Y: bounds.Y + 3, Width: mw + 2, Height: bounds.Height - 6}, 3, palette.toolbarSelected)
		canvas.Label(matched, gfx.Rect{X: x, Y: bounds.Y, Width: mw + 2, Height: bounds.Height}, hlStyle)
		x += mw
	}
	if suffix != "" && x < bounds.X+bounds.Width {
		rem := bounds.X + bounds.Width - x
		canvas.Label(canvas.FitLine(suffix, 11, gfx.WeightRegular, rem), gfx.Rect{X: x, Y: bounds.Y, Width: rem, Height: bounds.Height}, style)
	}
	canvas.Unclip()
}

func (state *model) paintStatus(canvas *gfx.Canvas, width, y float32) {
	palette := state.palette()
	canvas.Fill(gfx.Rect{Y: y, Width: width, Height: statusHeight}, palette.statusBar)
	canvas.Fill(gfx.Rect{Y: y, Width: width, Height: 1}, palette.chromeLine)
	doc := state.space.Current()
	large := doc.LargeFile() != nil
	if state.noChangeNoticeDoc != nil {
		if state.notice != noChangeNavigationNotice || doc != state.noChangeNoticeDoc {
			state.retireNoChangeNotice("")
		} else if consumer, err := doc.ChangeHistory(); err != nil {
			state.retireNoChangeNotice(err.Error())
		} else if consumer.Revision() != state.noChangeNoticeRevision {
			state.retireNoChangeNotice("")
		}
	}
	line, column := 0, 0
	if large {
		line, column, _ = state.largeView(doc, state.activePane).position()
	} else {
		line, column = doc.Position()
	}
	message := state.notice
	if state.largeNoticeDoc != nil && message == state.largeNoticeText && state.largeNoticeDoc != doc {
		message = ""
	}
	if message == "Searching large file..." && (state.largeSearch == nil || state.largeSearch.doc != doc) {
		message = ""
	}
	if large {
		status := state.largeStatus(doc)
		if state.largeView(doc, state.activePane).clipped {
			status += "   Long line clipped"
		}
		if err := doc.LargeFile().Progress().Err; err != nil {
			status += "   Index stopped: " + err.Error()
		}
		if message != "" && message != "Large File (Read-Only)" {
			status = message + "   |   " + status
		}
		message = status
	} else if message == "" && state.macroRecording {
		message = fmt.Sprintf("Recording macro (%d steps)", len(state.macroSteps))
	} else if message == "" && !large && doc != nil && doc.Editor != nil {
		sel := doc.Editor.Selection()
		if sel.Start != sel.End {
			start, end := doc.Editor.ByteOffset(sel.Start), doc.Editor.ByteOffset(sel.End)
			raw := doc.Editor.String()
			if start >= 0 && start < end && end <= len(raw) {
				if delta, ok := logfilter.SelectionTimestampDelta(raw[start:end]); ok {
					message = state.tr("Log Δt: ", "日志时间差：") + logfilter.FormatDelta(delta)
				}
			}
		}
	}
	for _, hover := range []struct {
		id    gfx.ID
		label string
	}{
		{newID, "New"}, {openID, "Open"}, {saveID, "Save"}, {undoID, "Undo"},
		{redoID, "Redo"}, {cutID, "Cut"}, {copyID, "Copy"}, {pasteID, "Paste"}, {searchID, "Find"},
	} {
		if canvas.Hovered() == hover.id {
			message = hover.label
			break
		}
	}
	encoding := doc.EncodingLabel()
	mode, modeWidth := "INS", float32(38)
	if state.isReadOnly(doc) {
		mode, modeWidth = "READ ONLY", 72
	}
	if doc.Lightweight() {
		mode, modeWidth = "Lightweight Edit", 104
		if state.isReadOnly(doc) {
			mode, modeWidth = "Lightweight · Read-Only", 145
		}
	}
	if large {
		mode, modeWidth = "", 0
		if state.canEnableOverlay(doc) {
			mode, modeWidth = state.tr("Enable Editing", "启用大文件编辑"), 116
		}
	}
	modeID := gfx.ID{}
	if large && state.canEnableOverlay(doc) {
		modeID = statusLargeEditID
	}
	cells := [...]struct {
		id    gfx.ID
		label string
		width float32
	}{
		{gfx.ID{}, fmt.Sprintf(state.tr("length: %d", "长度：%d"), doc.Editor.RuneCount()), 91},
		{gfx.ID{}, fmt.Sprintf(state.tr("lines: %d", "行数：%d"), doc.LineCount()), 78},
		{statusGoToID, fmt.Sprintf(state.tr("Ln: %d  Col: %d", "行：%d 列：%d"), line, column), 112},
		{statusEncodingID, encoding, 85}, {statusEOLID, doc.NewlineLabel(), 112},
		{statusLanguageID, state.languageLabel(doc), 105}, {modeID, state.statusMessage(mode), modeWidth},
	}
	shown := cells[:]
	if large || width < 850 {
		shown = cells[2:]
	}
	if width < 850 {
		cells[2].width, cells[3].width, cells[4].width, cells[5].width = 90, 68, 83, 68
	}
	total := float32(0)
	for _, cell := range shown {
		total += cell.width
	}
	messageWidth := max(0, width-total-20)
	state.interfaceLabel(canvas, state.statusMessage(message), gfx.Rect{X: 10, Y: y + 1, Width: messageWidth, Height: statusHeight - 2}, palette.muted, 11)
	x := width - total
	for _, cell := range shown {
		if cell.width > 0 {
			state.paintStatusAction(canvas, cell.id, gfx.Rect{X: x, Y: y + 1, Width: cell.width, Height: statusHeight - 1}, cell.label)
		}
		x += cell.width
	}
}

func (state *model) paintOpenMenu(canvas *gfx.Canvas, size gfx.Size) {
	palette := state.palette()
	if state.menuOpen < 0 || state.menuOpen >= len(menuCommands) || menuHidden(state.menuOpen) {
		return
	}
	canvas.SetEscapeTarget(menuDismissID)
	canvas.PushLayer(1)
	canvas.HitWithOptions(menuDismissID, gfx.Rect{Y: menuHeight, Width: size.Width, Height: size.Height - menuHeight}, "Close menu", gfx.HitOptions{Role: gfx.RoleButton})
	if canvas.Clicked(menuDismissID) {
		state.pasteSpecialOpen = false
		state.menuOpen, state.recentOpen, state.lineMenuOpen, state.caseMenuOpen, state.sessionMenuOpen, state.bookmarkMenuOpen, state.changeHistoryMenuOpen, state.closeMultipleMenuOpen, state.containingMenuOpen, state.autoMenuOpen, state.selectedSearchMenuOpen, state.blankMenuOpen, state.copyPathsMenuOpen, state.readOnlyMenuOpen, state.onSelectionMenuOpen, state.multiAllMenuOpen, state.multiNextMenuOpen = -1, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false
		state.insertDateOpen = false
		state.markJumpMenuOpen = false
		state.styleMenuMode = ""
		state.hashMenuOpen = false
		state.productivityMenu = ""
		state.symbolMenuOpen = false
		state.viewTabMenuOpen = false
		state.themeMenuOpen = false
		state.namedBrowserMenuOpen = false
		state.foldMenuOpen = false
		state.windowSortMenuOpen = false
		state.commentMenuOpen = false
		state.eolMenuOpen = false
		state.charsetMenuOpen = false
		state.savedMacroMenuOpen = false
		canvas.PopLayer()
		return
	}
	canvas.PopLayer()
	x := float32(8)
	for index := 0; index < state.menuOpen; index++ {
		if menuHidden(index) {
			continue
		}
		x += canvas.TextWidth(state.preferenceText(menuLabels[index]), state.interfaceSize(11)) + 19
	}
	if state.menuOpen == 11 {
		state.paintWindowMenu(canvas, size, x)
		return
	}
	if state.menuOpen == 5 {
		state.paintLanguageMenu(canvas, size, x)
		return
	}
	if state.menuOpen == 3 {
		state.paintViewMenu(canvas, size, x)
		return
	}
	if state.menuOpen == 9 {
		state.paintRunMenu(canvas, size, x)
		return
	}
	commands := menuCommands[state.menuOpen]
	count := 0
	for _, command := range commands {
		if command != "" {
			count++
		}
	}
	width := float32(218)
	if state.menuOpen == 0 {
		width = min(310, size.Width-12)
	} else if state.menuOpen == 1 {
		width = min(260, size.Width-8)
	} else if state.menuOpen == 2 {
		width = 270
	}
	if x+width > size.Width {
		x = max(2, size.Width-width-2)
	}
	rowHeight := float32(27)
	visible, controls := count, float32(0)
	if state.menuOpen == 0 {
		rowHeight = fileMenuRowHeight
	}
	available := size.Height - menuHeight - statusHeight - 8
	if state.menuOpen == 6 {
		rowHeight = min(rowHeight, (available-8)/float32(count))
	}
	if state.menuOpen == 0 && float32(count)*rowHeight+8 > available {
		rowHeight, controls = 20, 44
		visible = min(count, max(1, int((available-controls-8)/rowHeight)))
	}
	if (state.menuOpen == 1 || state.menuOpen == 2) && float32(count)*rowHeight+8 > available {
		rowHeight, controls = 24, 44
		visible = min(count, max(1, int((available-controls-8)/rowHeight)))
	}
	if state.menuOpen == 1 {
		state.editMenuVisible = visible
		state.editMenuOffset = min(max(0, state.editMenuOffset), count-visible)
	}
	if state.menuOpen == 0 {
		state.fileMenuVisible = visible
		state.fileMenuOffset = min(max(0, state.fileMenuOffset), count-visible)
	}
	if state.menuOpen == 2 {
		state.searchMenuVisible = visible
		state.revealSearchSubmenuParent()
		state.searchMenuOffset = min(max(0, state.searchMenuOffset), count-visible)
	}
	if state.menuOpen != 0 && state.menuOpen != 1 && state.menuOpen != 2 && float32(count)*20 > available {
		available = size.Height - menuHeight - 8
	}
	if state.menuOpen != 0 && state.menuOpen != 1 && state.menuOpen != 2 && float32(count)*rowHeight > available {
		minimum := float32(20)
		if state.menuOpen == 2 {
			minimum = 16
		}
		rowHeight = max(minimum, available/float32(count))
	}
	canvas.PushLayer(2)
	canvas.PushOverlayClip(gfx.Rect{Width: size.Width, Height: size.Height})
	height := float32(visible)*rowHeight + controls + 8
	panel := gfx.Rect{X: x, Y: menuHeight, Width: width, Height: height}
	state.paintElevatedSurface(canvas, panel, 8)
	if state.menuOpen == 0 {
		canvas.HitWithOptions(fileMenuPanelID, panel, "File menu", gfx.HitOptions{Role: gfx.RoleMenu})
	} else if state.menuOpen == 1 {
		canvas.HitWithOptions(editMenuPanelID, panel, "Edit menu", gfx.HitOptions{Role: gfx.RoleMenu})
	} else if state.menuOpen == 2 {
		canvas.HitWithOptions(searchMenuPanelID, panel, "Search menu", gfx.HitOptions{Role: gfx.RoleMenu})
	}
	if controls > 0 {
		previousID, nextID, noun := editMenuPreviousID, editMenuNextID, "Edit"
		if state.menuOpen == 0 {
			previousID, nextID, noun = fileMenuPreviousID, fileMenuNextID, "File"
		} else if state.menuOpen == 2 {
			previousID, nextID, noun = searchMenuPreviousID, searchMenuNextID, "Search"
		}
		for _, control := range []struct {
			id    gfx.ID
			icon  gfx.Icon
			label string
			y     float32
			step  int
		}{
			{previousID, upIcon, "Previous " + noun + " commands", menuHeight + 4, -1},
			{nextID, downIcon, "Next " + noun + " commands", menuHeight + height - 26, 1},
		} {
			bounds := gfx.Rect{X: x + 4, Y: control.y, Width: width - 8, Height: 22}
			canvas.DrawIcon(control.icon, gfx.Rect{X: bounds.X + bounds.Width/2 - 8, Y: bounds.Y + 3, Width: 16, Height: 16}, palette.muted)
			if hitButton(canvas, control.id, bounds, control.label) {
				if state.menuOpen == 0 {
					state.fileMenuOffset = min(max(0, state.fileMenuOffset+control.step), count-visible)
				} else if state.menuOpen == 2 {
					state.searchMenuOffset = min(max(0, state.searchMenuOffset+control.step), count-visible)
					state.closeSearchSubmenus()
				} else {
					state.editMenuOffset = min(max(0, state.editMenuOffset+control.step), count-visible)
				}
			}
		}
	}
	rows := gfx.Rect{X: x + 4, Y: menuHeight + 4 + controls/2, Width: width - 8, Height: float32(visible) * rowHeight}
	if controls > 0 {
		canvas.Clip(rows)
	}
	// Dispatch after declaring rows: closing the menu changes their index basis.
	selected := ""
	menuHot := canvas.Hovered()
	if menuHot.Scope() != menuItemScope {
		menuHot = canvas.FocusVisible()
	}
	settingsOrder := [...]int{0, 14, 15, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 16}
	for row := 0; row < visible; row++ {
		index := row
		if state.menuOpen == 0 {
			index += state.fileMenuOffset
		} else if state.menuOpen == 1 {
			index += state.editMenuOffset
		} else if state.menuOpen == 2 {
			index += state.searchMenuOffset
		} else if state.menuOpen == 6 && row < len(settingsOrder) {
			index = settingsOrder[row]
		}
		command := commands[index]
		item := gfx.Rect{X: rows.X, Y: rows.Y + float32(row)*rowHeight, Width: rows.Width, Height: rowHeight}
		id := menuItemScope.At(index)
		if row > 0 && menuDividerBefore(state.menuOpen, index) {
			canvas.Fill(gfx.Rect{X: item.X + 8, Y: item.Y, Width: item.Width - 16, Height: 1}, palette.chromeLine)
		}
		if menuHot == id {
			canvas.Rounded(item, 5, palette.hover)
		}
		checked := state.menuSelected(command)
		iconSize := float32(14)
		iconY := item.Y + (rowHeight-iconSize)/2
		if rowHeight < 18 {
			iconSize = 11
			iconY = item.Y + (rowHeight-iconSize)/2
		}
		disabled := state.menuOpen == 11 && command == "Recent Window" ||
			command == enableLargeEditCommand && !state.canEnableOverlay(state.space.Current()) ||
			command == postItCommand && (state.requestDecoration == nil || state.requestAlwaysOnTop == nil || state.postIt.pending)
		if checked {
			canvas.DrawIcon(checkIcon, gfx.Rect{X: item.X + 6, Y: iconY, Width: iconSize, Height: iconSize}, palette.accent)
		} else if icon, ok := menuCommandIcon(command); ok {
			canvas.DrawIcon(icon, gfx.Rect{X: item.X + 6, Y: iconY, Width: iconSize, Height: iconSize}, menuIconColor(palette, command, menuHot == id, disabled))
		}
		hasSubmenu := (state.menuOpen == 7 && command != formatDocumentCommand && command != enableLargeEditCommand) || command == "Recent Files" || command == "Line Operations" || command == "Insert" || command == "Convert Case" || command == "Comment/Uncomment" || command == "EOL Conversion" || command == "Show Symbol" || command == "Tab" || command == "Fold Level" || command == "Unfold Level" || command == "Sort By" || command == "Blank Operations" || command == "Copy to Clipboard" || command == "On Selection" || command == "Multi-select All" || command == "Multi-select Next" || command == "Read-Only in Notepad++" || command == "Auto-Completion" || command == "Sessions" || command == "Bookmark" || command == "Change History" || command == "Jump Up" || command == "Jump Down" || command == "Style All Occurrences of Token" || command == "Style One Token" || command == "Clear Style" || command == "Copy Styled Text" || command == "Close Multiple Documents" || command == "Open Containing Folder" || command == "Selected Text Search" || command == "Character sets" || command == "Open as Encoding..." || command == "Saved Macros" || command == pasteSpecialCommand
		if hasSubmenu {
			canvas.DrawIcon(rightIcon, gfx.Rect{X: item.X + item.Width - 21, Y: iconY, Width: iconSize, Height: iconSize}, palette.muted)
		}
		fontSize := float32(12)
		if rowHeight < 18 {
			fontSize = 11
		}
		fontSize = state.interfaceSize(fontSize)
		shortcut := ""
		if !hasSubmenu {
			if binding := state.shortcuts.Binding(command); !binding.Empty() {
				shortcut = formatShortcut(binding)
			}
		}
		shortcutWidth := float32(0)
		if shortcut != "" {
			shortcutWidth = canvas.TextWidth(shortcut, 11) + 12
			smallLabel(canvas, shortcut, gfx.Rect{X: item.X + item.Width - shortcutWidth - 4, Y: item.Y, Width: shortcutWidth, Height: item.Height}, palette.muted, 11)
		}
		display := state.preferenceText(command)
		label := canvas.FitLine(display, fontSize, gfx.WeightRegular, max(20, item.Width-30-shortcutWidth))
		color := palette.text
		if disabled {
			color = palette.muted
		}
		smallLabel(canvas, label, gfx.Rect{X: item.X + 27, Y: item.Y, Width: max(20, item.Width-30-shortcutWidth), Height: item.Height}, color, fontSize)
		canvas.HitWithOptions(id, item, display, gfx.HitOptions{Role: gfx.RoleMenuItem, Checked: checked, Hint: display, Disabled: disabled})
		if !disabled && canvas.Clicked(id) {
			selected = command
		}
	}
	if controls > 0 {
		canvas.Unclip()
	}
	if selected != "" {
		state.command(selected)
	}
	searchParentY := func(command string) float32 {
		index := slices.Index(commands, command) - state.searchMenuOffset
		return rows.Y + float32(index)*rowHeight
	}
	if state.recentOpen && state.menuOpen == 0 {
		state.paintRecentMenu(canvas, size, x+width)
	}
	if state.charsetMenuOpen && (state.menuOpen == 0 || state.menuOpen == 4) {
		state.paintCharsetMenu(canvas, size, x+width)
	}
	if state.savedMacroMenuOpen && state.menuOpen == 8 {
		state.paintSavedMacroMenu(canvas, size, x+width)
	}
	if state.lineMenuOpen && state.menuOpen == 1 {
		state.paintLineMenu(canvas, size, x+width)
	}
	if state.insertDateOpen && state.menuOpen == 1 {
		state.paintInsertDateMenu(canvas, size, x+width)
	}
	if state.hashMenuOpen && state.menuOpen == 7 {
		state.paintHashMenu(canvas, size, x, x+width, rows.Y+float32(state.hashMenuIndex)*rowHeight)
	}
	if state.productivityMenu != "" && state.menuOpen == 7 {
		index := slices.Index(commands, state.productivityMenu)
		state.paintProductivityMenu(canvas, size, x, x+width, rows.Y+float32(index)*rowHeight)
	}
	if state.windowSortMenuOpen && state.menuOpen == 11 {
		state.paintWindowSortMenu(canvas, size, x+width)
	}
	if state.sessionMenuOpen && state.menuOpen == 0 {
		state.paintSessionMenu(canvas, size, x+width)
	}
	if state.caseMenuOpen && state.menuOpen == 1 {
		state.paintCaseMenu(canvas, size, x+width)
	}
	if state.commentMenuOpen && state.menuOpen == 1 {
		state.paintCommentMenu(canvas, size, x+width)
	}
	if state.eolMenuOpen && state.menuOpen == 1 {
		state.paintEOLMenu(canvas, size, x+width)
	}
	if state.blankMenuOpen && state.menuOpen == 1 {
		state.paintBlankMenu(canvas, size, x+width)
	}
	if state.copyPathsMenuOpen && state.menuOpen == 1 {
		state.paintCopyPathsMenu(canvas, size, x+width)
	}
	if state.pasteSpecialOpen && state.menuOpen == 1 {
		index := slices.Index(commands, pasteSpecialCommand) - state.editMenuOffset
		state.paintPasteSpecial(canvas, size, x+width, rows.Y+float32(index)*rowHeight)
	}
	if state.onSelectionMenuOpen && state.menuOpen == 1 {
		state.paintOnSelectionMenu(canvas, size, x+width)
	}
	if (state.multiAllMenuOpen || state.multiNextMenuOpen) && state.menuOpen == 1 {
		state.paintMultiSelectMenu(canvas, size, x+width)
	}
	if state.readOnlyMenuOpen && state.menuOpen == 1 {
		state.paintReadOnlyMenu(canvas, size, x+width)
	}
	if state.bookmarkMenuOpen && state.menuOpen == 2 {
		state.paintBookmarkMenu(canvas, size, x+width, searchParentY("Bookmark"))
	}
	if state.changeHistoryMenuOpen && state.menuOpen == 2 {
		state.paintChangeHistoryMenu(canvas, size, x+width, searchParentY("Change History"))
	}
	if state.markJumpMenuOpen && state.menuOpen == 2 {
		state.paintMarkJumpMenu(canvas, size, x+width, searchParentY(state.searchSubmenuParent()))
	}
	if state.styleMenuMode != "" && state.menuOpen == 2 {
		state.paintStylePopup(canvas, size, x+width, searchParentY(state.searchSubmenuParent()), state.styleMenuMode)
	}
	if state.closeMultipleMenuOpen && state.menuOpen == 0 {
		state.paintCloseMultipleMenu(canvas, size, x+width)
	}
	if state.containingMenuOpen && state.menuOpen == 0 {
		state.paintContainingFolderMenu(canvas, size, x+width)
	}
	if state.autoMenuOpen && state.menuOpen == 1 {
		state.paintAutoCompletionMenu(canvas, size, x+width)
	}
	if state.selectedSearchMenuOpen && state.menuOpen == 2 {
		state.paintSelectedSearchMenu(canvas, size, x+width, searchParentY("Selected Text Search"))
	}
	canvas.PopOverlayClip()
	canvas.PopLayer()
}

func (state *model) menuSelected(command string) bool {
	doc := state.space.Current()
	if language, ok := state.languageForCommand(command); ok {
		current := state.languageFor(doc)
		if current == language || language == "" && current == ".txt" {
			return true
		}
		if spec, ok := syntax.LanguageByMode(current); ok {
			return spec.Mode == language
		}
		return false
	}
	switch command {
	case projectPanelCommand:
		return state.projects.visible
	case "Change History: Margin", "Change History: Indicator", "Change History: Both", "Change History: Off":
		view := state.changeHistoryView
		if view == "" {
			view = "margin"
		}
		want := map[string]string{
			"Change History: Margin":    "margin",
			"Change History: Indicator": "indicator",
			"Change History: Both":      "both",
			"Change History: Off":       "off",
		}[command]
		return view == want
	case "Unix (LF)":
		return doc.LineEnding() == document.LF
	case "Windows (CR LF)":
		return doc.LineEnding() == document.CRLF
	case "Macintosh (CR)":
		return doc.LineEnding() == document.CR
	case "UTF-8":
		return doc.Encoding() == document.UTF8
	case "UTF-8 BOM":
		return doc.UTF8BOM()
	case "UTF-16 LE":
		return doc.Encoding() == document.UTF16LE
	case "UTF-16 BE":
		return doc.Encoding() == document.UTF16BE
	case "GB18030":
		return doc.Encoding() == document.GB18030
	case "Windows-1252":
		return doc.Encoding() == document.Windows1252
	case "Show Line Numbers":
		return state.showLineNumbers
	case "Show Space and Tab":
		return state.showWhitespace
	case "Show End of Line":
		return state.showEOL
	case "Show Indent Guide":
		return state.showIndentGuides
	case "Show Wrap Symbol":
		return state.showWrapSymbol
	case "Show Non-Printing Characters":
		return state.showNonPrinting
	case "Show Control Characters & Unicode EOL":
		return state.showControls
	case "Show All Characters":
		return state.showWhitespace && state.showEOL && state.showNonPrinting && state.showControls
	case "Always on Top":
		return state.alwaysOnTop
	case "Word Wrap":
		return state.wrap
	case "Tab Width: 2":
		return state.tabWidth == 2
	case "Tab Width: 4":
		return state.tabWidth == 4
	case "Tab Width: 8":
		return state.tabWidth == 8
	case "Indent: Language Default":
		return state.indentMode == "language"
	case "Indent: Tabs":
		return state.indentMode == "tabs"
	case "Indent: Spaces":
		return state.indentMode == "spaces"
	case "Auto Indent":
		return state.autoIndent
	case "Pair Brackets":
		return state.autoClose
	case "Record Macro":
		return state.macroRecording
	case "Split View":
		return state.splitEnabled
	case "Toggle Full Screen Mode":
		return state.fullscreen
	case distractionFreeCommand:
		return state.distractionFree
	case postItCommand:
		return state.postIt.active
	case "Synchronize Zoom Across Views":
		return state.zoomSync
	case "Folder as Workspace":
		return state.folderVisible
	case "Document Map":
		return state.documentMapVisible
	case "Monitoring (tail -f)":
		return state.monitors[state.paneDocument(state.activePane)] != nil
	case "Function List":
		return state.functionListVisible
	case "Document List":
		return state.documentListVisible
	case outlinePanelCommand:
		return state.outlineVisible
	case markdownPreviewCommand:
		return state.markdownPreviewOpen
	case stickyScrollCommand:
		return state.stickyScroll
	case csvTableCommand:
		return state.isCSVTableActive(doc)
	case characterPanelCommand:
		return state.characterVisible
	case "Synchronize Vertical Scrolling":
		return state.syncVertical
	case "Synchronize Horizontal Scrolling":
		return state.syncHorizontal
	case textDirectionRTL:
		return doc.RTL
	case textDirectionLTR:
		return !doc.RTL
	case "Begin/End Select":
		return state.selectAnchors[state.activePane].doc == doc
	case "Begin/End Select in Column Mode":
		return state.rectangles[state.activePane].doc == doc && state.rectangles[state.activePane].pending
	case "Read-Only on Current Document":
		return state.readOnly[doc]
	case "Read-Only Attribute in Windows", "File Read-Only Attribute":
		readonly, _ := document.FileReadOnly(doc.Path)
		return readonly
	}
	return false
}

func (state *model) languageLabel(doc *document.Document) string {
	mode := state.languageFor(doc)
	if definition := state.udlForMode(mode); definition != nil {
		return definition.Name
	}
	if mode == ".txt" {
		mode = ""
	}
	if spec, ok := syntax.LanguageByMode(mode); ok {
		return spec.Label
	}
	return "Normal text file"
}

func (state *model) paintCloseDialog(canvas *gfx.Canvas, size gfx.Size) {
	palette := state.palette()
	if state.pendingClose >= len(state.space.Documents) {
		state.pendingClose = -1
		return
	}
	canvas.PushLayer(3)
	canvas.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, gfx.RGBA(0, 0, 0, 0.25))
	canvas.HitWithOptions(dialogBackdropID, gfx.Rect{Width: size.Width, Height: size.Height}, "Save changes dialog", gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	canvas.PushLayer(4)
	width := float32(388)
	x, y := (size.Width-width)/2, (size.Height-158)/2
	state.paintDialogSurface(canvas, gfx.Rect{X: x, Y: y, Width: width, Height: 158})
	state.interfaceLabel(canvas, fmt.Sprintf(state.tr("Save changes to %s?", "保存对 %s 的修改？"), state.space.Documents[state.pendingClose].Name), gfx.Rect{X: x + 20, Y: y + 18, Width: width - 40, Height: 30}, palette.text, 15)
	state.interfaceLabel(canvas, state.tr("Your changes will be lost if you discard them.", "放弃后，未保存的修改将丢失。"), gfx.Rect{X: x + 20, Y: y + 56, Width: width - 40, Height: 25}, palette.muted, 12)
	buttons := []struct {
		id    gfx.ID
		label string
		x     float32
	}{
		{saveCloseID, state.tr("Save", "保存"), x + 75}, {discardID, state.tr("Discard", "放弃"), x + 159}, {cancelCloseID, state.tr("Cancel", "取消"), x + 270},
	}
	for _, button := range buttons {
		bounds := gfx.Rect{X: button.x, Y: y + 105, Width: 80, Height: 30}
		canvas.Border(bounds, 1, palette.border, palette.toolbar)
		canvas.LabelCenter(button.label, bounds, gfx.TextStyle{Size: 12, Color: palette.text})
		if hitButton(canvas, button.id, bounds, button.label) {
			switch button.id {
			case saveCloseID:
				state.finishClose(false)
			case discardID:
				state.finishClose(true)
			case cancelCloseID:
				state.cancelClose()
			}
		}
	}
	canvas.PopLayer()
	canvas.PopLayer()
}

// provisionalFoldRanges renders the fold geometry a live preedit has not
// committed: the cached regions and manually hidden ranges at their
// pre-composition positions instead of re-deriving them from the transient
// text. The terminal event replaces this with visualFoldRanges on a later
// paint.
func provisionalFoldRanges(regions []syntax.FoldRegion, hidden []hiddenLineRange, folded map[int]bool) []components.CodeEditorFoldRange {
	var ranges []components.CodeEditorFoldRange
	lastEnd := -1
	for _, region := range regions {
		if folded[region.Header] && region.Header > lastEnd {
			ranges = append(ranges, components.CodeEditorFoldRange{Header: region.Header, LastLine: region.LastLine})
			lastEnd = region.LastLine
		}
	}
	for _, group := range hidden {
		ranges = append(ranges, components.CodeEditorFoldRange{Header: group.Start - 1, LastLine: group.End})
	}
	slices.SortFunc(ranges, func(left, right components.CodeEditorFoldRange) int { return left.Header - right.Header })
	merged := ranges[:0]
	for _, candidate := range ranges {
		if len(merged) != 0 && candidate.Header <= merged[len(merged)-1].LastLine {
			merged[len(merged)-1].LastLine = max(merged[len(merged)-1].LastLine, candidate.LastLine)
		} else {
			merged = append(merged, candidate)
		}
	}
	return merged
}
