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
	"vivapad/internal/shortcuts"
	"vivapad/internal/syntax"
)

var toolbarContextModeID = tree.ID(page, "toolbar-context-mode")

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
	{"Show Line Numbers", "Word Wrap", "Zoom In", "Zoom Out", "Restore Default Zoom", "Split View", "Move to Other View", "Clone to Other View", "Folder as Workspace", "Show Symbol", "Tab", "Fold All", "Unfold All", "Fold Current Level", "Unfold Current Level", "Fold Level", "Unfold Level", "Document Map", "Function List", "Document List", "Synchronize Vertical Scrolling", "Synchronize Horizontal Scrolling", compareMenu, outlinePanelCommand, markdownPreviewCommand, hexViewCommand, stickyScrollCommand, projectPanelCommand, "Monitoring (tail -f)", "Synchronize Zoom Across Views", "Focus on Another View", "Hide Lines", textDirectionRTL, textDirectionLTR, "Summary...", "Always on Top", "Toggle Full Screen Mode", distractionFreeCommand, namedBrowserMenuCommand, postItCommand, splitHorizontallyCommand, themeMenuCommand},
	{"Unix (LF)", "Windows (CR LF)", "UTF-8", "UTF-8 BOM", "UTF-16 LE", "UTF-16 BE", "GB18030", "Windows-1252", "Character sets", batchConvertCommand},
	{"Normal Text", "Go", "JavaScript", "TypeScript", "Python", "JSON", "HTML", "CSS", "Markdown", "SQL"},
	{"Preferences...", "Tab Width: 2", "Tab Width: 4", "Tab Width: 8", "Indent: Language Default", "Indent: Tabs", "Indent: Spaces", "Auto Indent", "Pair Brackets", "Date Time Format...", "Change History: Margin", "Change History: Indicator", "Change History: Both", "Change History: Off", shortcutMapperCommand, styleConfiguratorCommand, nppImportCommand, installCLICommand},
	{"MD5", "SHA-1", "SHA-256", "SHA-512", structuredToolsMenu, encodingToolsMenu, compareMenu, formatDocumentCommand, filterLinesCommand, extractRegexMatchesCommand, extensionsCommand, enableLargeEditCommand, csvTableCommand, snippetsCommand, closedDraftsCommand, timeSliceCommand, clipboardRingCommand, textPipelineCommand},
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
	searchHeight      float32 = 90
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
	bottomDocks := state.activeBottomDocks()
	activeDock := state.resolvedBottomDock()
	dockSwitcherH := float32(0)
	if len(bottomDocks) > 1 {
		dockSwitcherH = 26
	}
	dockBodyH := float32(0)
	switch activeDock {
	case "results":
		dockBodyH = state.activeResultPaneHeight(size.Height)
	case "logfilter":
		dockBodyH = state.logFilterPanelHeight(size.Height)
	case "pipeline":
		dockBodyH = state.pipelinePanelHeight(size.Height)
	}
	bottom -= dockSwitcherH + dockBodyH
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
			state.paintLeftDockTabs(canvas, gfx.Rect{Y: leftBounds.Y, Width: leftBounds.Width, Height: 32})
			leftBounds.Y, leftBounds.Height = leftBounds.Y+32, leftBounds.Height-32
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
	if dockBodyH > 0 {
		dockTop := size.Height - status - dockBodyH - dockSwitcherH
		if dockSwitcherH > 0 {
			state.paintBottomDockSwitcher(canvas, size.Width, dockTop, bottomDocks, activeDock)
			dockTop += dockSwitcherH
		}
		switch activeDock {
		case "results":
			state.paintFileResults(canvas, size.Width, dockTop, dockBodyH)
		case "logfilter":
			state.paintLogFilterPanel(canvas, size.Width, dockTop, dockBodyH)
		case "pipeline":
			state.paintPipelinePanel(canvas, size.Width, dockTop, dockBodyH)
		}
	}
	if !state.distractionFree && !postIt {
		state.paintStatus(canvas, size.Width, size.Height-statusHeight)
	}
	state.paintStatusPopup(canvas, size)
	state.paintTabOverflowPicker(canvas, size)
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
	if state.draftTrashUI != nil && state.draftTrashUI.open {
		state.paintDraftTrashDialog(canvas, size)
	}
	if state.timeSliceUI != nil && state.timeSliceUI.open {
		state.paintTimeSliceDialog(canvas, size)
	}
	if state.clipboardRingUI != nil && state.clipboardRingUI.open {
		state.paintClipboardRingDialog(canvas, size)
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
	state.paintSearchAssistOverlay(canvas, size)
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
	state.tickAutoSave()
	state.snapshotRecovery()
}

func smallLabel(canvas *gfx.Canvas, value string, bounds gfx.Rect, color gfx.Color, size float32) {
	canvas.Label(value, bounds, gfx.TextStyle{Size: size, Color: color})
}

func hitButton(canvas *gfx.Canvas, id gfx.ID, bounds gfx.Rect, label string) bool {
	canvas.HitWithOptions(id, bounds, label, gfx.HitOptions{Role: gfx.RoleButton})
	return canvas.Clicked(id)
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
	type toolbarToggleItem struct {
		id       gfx.ID
		icon     gfx.Icon
		label    string
		command  string
		selected bool
	}
	var ctxBtn *toolbarToggleItem
	if width >= 960 {
		curDoc := state.space.Current()
		if state.splitEnabled {
			curDoc = state.paneDocument(state.activePane)
		}
		lang := state.languageFor(curDoc)
		ext := strings.ToLower(filepath.Ext(curDoc.Name))
		switch {
		case lang == ".md" || ext == ".md" || ext == ".markdown":
			ctxBtn = &toolbarToggleItem{toolbarContextModeID, eyeIcon, state.tr("Toggle Markdown Preview", "切换 Markdown 实时预览"), markdownPreviewCommand, state.markdownPreviewOpen}
		case lang == ".csv" || ext == ".csv" || ext == ".tsv" || state.isCSVTableActive(curDoc):
			ctxBtn = &toolbarToggleItem{toolbarContextModeID, codeIcon, state.tr("Toggle CSV Table View", "切换 CSV 表格视图"), csvTableCommand, state.isCSVTableActive(curDoc)}
		case lang == ".json" || lang == ".json5" || lang == ".yaml" || lang == ".xml":
			ctxBtn = &toolbarToggleItem{toolbarContextModeID, codeIcon, state.tr("Toggle Outline Panel", "切换结构大纲面板"), outlinePanelCommand, state.outlineVisible}
		}
	}
	extraRight := 0
	if quickX >= edge+340 {
		extraRight = 3
		if ctxBtn != nil {
			extraRight = 4
		}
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
		rightButtons := make([]toolbarToggleItem, 0, 4)
		if ctxBtn != nil {
			rightButtons = append(rightButtons, *ctxBtn)
		}
		rightButtons = append(rightButtons,
			toolbarToggleItem{toolbarSidebarID, sidebarIcon, state.tr("Toggle Workspace Panel", "切换工作区面板"), "Folder as Workspace", state.folderVisible},
			toolbarToggleItem{toolbarSplitID, splitIcon, state.tr("Toggle Split View", "切换分屏视图"), "Split View", state.splitEnabled},
			toolbarToggleItem{toolbarWrapID, wrapIcon, state.tr("Toggle Word Wrap", "切换自动换行"), "Word Wrap", state.wrap},
		)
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
	const tabGap = float32(4)
	if state.tabCloseLockedWidth > 0 {
		h := canvas.Hovered()
		if h != tabBarID && h.Scope() != tabScope && h.Scope() != tabCloseScope && h.Scope() != tabPinScope {
			state.tabCloseLockedWidth = 0
		}
	}
	tabWidthFor := func(index int) float32 {
		if state.tabCloseLockedWidth > 0 {
			return state.tabCloseLockedWidth
		}
		doc := state.space.Documents[index]
		if doc.Path == "" && isDefaultUntitledName(doc.Name) {
			return 154
		}
		label := state.tabDisplayName(doc, index)
		w := canvas.TextWidth(label, state.interfaceSize(12)) + 58
		return min(float32(166), max(float32(118), w))
	}
	countVisibleFrom := func(from int, avail float32) int {
		used := float32(0)
		n := 0
		for i := from; i < len(state.space.Documents); i++ {
			strideW := tabWidthFor(i) + tabGap
			if n > 0 && used+strideW > avail {
				break
			}
			used += strideW
			n++
		}
		return max(1, n)
	}
	totalTabsW := float32(0)
	for i := range state.space.Documents {
		totalTabsW += tabWidthFor(i) + tabGap
	}
	overflow := totalTabsW > contentWidth-10
	if !overflow && len(state.space.Documents) >= 2 && 7+totalTabsW+26 > contentWidth-30 {
		overflow = true
	}
	availTabSpan := contentWidth - 10
	if overflow {
		availTabSpan = contentWidth - 82
	}
	startGuess := min(max(0, state.tabOffset), max(0, len(state.space.Documents)-1))
	visible := countVisibleFrom(startGuess, availTabSpan)
	if state.tabActive != state.space.Active || state.tabVisible != visible {
		if state.space.Active < state.tabOffset {
			state.tabOffset = state.space.Active
		} else if state.space.Active >= state.tabOffset+visible {
			state.tabOffset = state.space.Active - visible + 1
		}
		visible = countVisibleFrom(min(max(0, state.tabOffset), max(0, len(state.space.Documents)-1)), availTabSpan)
		if state.space.Active >= state.tabOffset+visible {
			state.tabOffset = state.space.Active - visible + 1
		}
		state.tabActive = state.space.Active
		state.tabVisible = visible
	}
	state.tabOffset = min(max(0, state.tabOffset), max(0, len(state.space.Documents)-visible))
	start := state.tabOffset
	visible = countVisibleFrom(start, availTabSpan)
	selected, closed, pinning := -1, -1, -1
	hovered, focused := canvas.Hovered(), canvas.FocusVisible()
	dragActive := state.tabDragging && !state.splitEnabled
	dragSlot := -1
	renderedCount := min(visible, len(state.space.Documents)-start)
	slotXs := make([]float32, renderedCount+1)
	slotXs[0] = 7
	for s := 0; s < renderedCount; s++ {
		slotXs[s+1] = slotXs[s] + tabWidthFor(start+s) + tabGap
	}
	if dragActive {
		dragSlot = renderedCount
		for s := 0; s < renderedCount; s++ {
			mid := (slotXs[s] + slotXs[s+1]) / 2
			if state.tabDragX < mid {
				dragSlot = s
				break
			}
		}
		state.tabDragTarget = start + min(dragSlot, max(0, renderedCount-1))
	}
	for index := start; index < len(state.space.Documents) && index-start < visible; index++ {
		doc := state.space.Documents[index]
		slotIdx := index - start
		x := slotXs[slotIdx]
		tw := tabWidthFor(index)
		rect := gfx.Rect{X: x, Y: y + 4, Width: tw, Height: tabHeight - 4}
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
		pinRect := gfx.Rect{X: x + tw - 44, Y: y + 7, Width: 17, Height: 18}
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
		closeRect := gfx.Rect{X: x + tw - 22, Y: y + 7, Width: 17, Height: 18}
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
		if hitButton(canvas, closeID, closeRect, state.preferenceText("Close "+doc.Name)) {
			closed = index
		}
	}
	if dragActive && dragSlot >= 0 && dragSlot < len(slotXs) {
		indicatorX := slotXs[dragSlot] - 2
		canvas.Rounded(gfx.Rect{X: indicatorX, Y: y + 6, Width: 2, Height: tabHeight - 10}, 1, palette.accent)
	}
	if selected >= 0 {
		state.space.Select(selected)
		state.showInActivePane(state.space.Current())
		state.focusEditorOnTabClick(canvas)
	}
	if closed >= 0 {
		state.tabCloseLockedWidth = tabWidthFor(closed)
		state.closeTab(closed)
	}
	if pinning >= 0 {
		state.togglePinned(state.space.Documents[pinning], 0)
	}
	plusLimit := contentWidth - 6
	showQuickPicker := overflow || len(state.space.Documents) >= 2
	if overflow {
		plusLimit = contentWidth - 78
	} else if showQuickPicker {
		plusLimit = contentWidth - 32
	}
	plusRect := gfx.Rect{X: slotXs[renderedCount] + 2, Y: y + 6, Width: 22, Height: 22}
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
		left := gfx.Rect{X: contentWidth - 73, Y: y + 5, Width: 22, Height: 22}
		right := gfx.Rect{X: contentWidth - 49, Y: y + 5, Width: 22, Height: 22}
		canvas.RoundedBorder(left, 5, 1, palette.border, palette.toolbar)
		canvas.RoundedBorder(right, 5, 1, palette.border, palette.toolbar)
		canvas.DrawIcon(leftIcon, controlIconBounds(left), palette.text)
		canvas.DrawIcon(rightIcon, controlIconBounds(right), palette.text)
		if hitButton(canvas, tabLeftID, left, state.preferenceText("Previous tabs")) {
			state.tabOffset = max(0, state.tabOffset-1)
		}
		if hitButton(canvas, tabRightID, right, state.preferenceText("Next tabs")) {
			state.tabOffset = min(len(state.space.Documents)-visible, state.tabOffset+1)
		}
	}
	if showQuickPicker {
		pickerRect := gfx.Rect{X: contentWidth - 25, Y: y + 5, Width: 22, Height: 22}
		pickerBg := palette.toolbar
		if state.tabPicker.open {
			pickerBg = palette.selectedRow
		}
		canvas.RoundedBorder(pickerRect, 5, 1, palette.border, pickerBg)
		canvas.DrawIcon(downIcon, controlIconBounds(pickerRect), palette.text)
		pickerLabel := state.tr("All Open Tabs", "全部标签页")
		if hitButton(canvas, tabPickerBtnID, pickerRect, pickerLabel) {
			if state.tabPicker.open {
				state.closeTabOverflowPicker(true)
			} else {
				state.openTabOverflowPicker()
			}
		}
		if canvas.Hovered() == tabPickerBtnID {
			state.paintToolbarTooltip(canvas, pickerRect, pickerLabel)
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
			state.paintTabDragSplitOverlay(canvas, bounds)
			return
		}
		state.paintPane(canvas, bounds, 0, state.space.Current())
		state.paintTabDragSplitOverlay(canvas, bounds)
		return
	}
	state.splitWidth = bounds.Width
	state.splitHeight = bounds.Height
	if state.splitHorizontal {
		posY := state.splitVerticalPosition(bounds.Height)
		topPane := gfx.Rect{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: posY}
		divider := gfx.Rect{X: bounds.X, Y: bounds.Y + posY, Width: bounds.Width, Height: 8}
		bottomTabs := gfx.Rect{X: bounds.X, Y: divider.Y + 8, Width: bounds.Width, Height: tabHeight}
		bottomPane := gfx.Rect{X: bounds.X, Y: bottomTabs.Y + tabHeight, Width: bounds.Width, Height: max(40, bounds.Height-posY-8-tabHeight)}
		state.paintPane(canvas, topPane, 0, state.paneDocument(0))
		canvas.Fill(divider, palette.tabs)
		canvas.Fill(gfx.Rect{X: divider.X, Y: divider.Y + 3, Width: divider.Width, Height: 1}, palette.border)
		canvas.HitWithOptions(splitterID, divider, "Resize editor views", gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeVertical})
		state.paintPaneTabs(canvas, 1, bottomTabs)
		state.paintPane(canvas, bottomPane, 1, state.paneDocument(1))
		state.syncScrollAfterPaint()
		state.paintTabDragSplitOverlay(canvas, bounds)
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
	state.paintTabDragSplitOverlay(canvas, bounds)
}

func (state *model) paintTabDragSplitOverlay(canvas *gfx.Canvas, bounds gfx.Rect) {
	state.tabDropSplitZone = 0
	if !state.tabDragging || state.tabDragDoc == nil || bounds.Width < 320 || bounds.Height < 180 {
		return
	}
	px, py := state.tabDragX, state.tabDragY
	if px < bounds.X || px > bounds.X+bounds.Width || py < bounds.Y+28 || py > bounds.Y+bounds.Height {
		return
	}
	var dropRect gfx.Rect
	var label string
	if px >= bounds.X+bounds.Width*0.74 {
		state.tabDropSplitZone = 1
		dropRect = gfx.Rect{X: bounds.X + bounds.Width/2, Y: bounds.Y + 4, Width: bounds.Width/2 - 4, Height: bounds.Height - 8}
		label = state.tr("Release to Split Right", "松开以在右侧分屏打开")
	} else if py >= bounds.Y+bounds.Height*0.74 {
		state.tabDropSplitZone = 2
		dropRect = gfx.Rect{X: bounds.X + 4, Y: bounds.Y + bounds.Height/2, Width: bounds.Width - 8, Height: bounds.Height/2 - 4}
		label = state.tr("Release to Split Down", "松开以在下方上下分屏打开")
	} else {
		return
	}
	palette := state.palette()
	canvas.Rounded(dropRect, 10, gfx.RGBA(99, 102, 241, 0.14))
	canvas.RoundedBorder(dropRect, 10, 2, palette.accent, gfx.Color{})
	pillW := min(dropRect.Width-24, max(160, canvas.TextWidthWeight(label, 12.5, gfx.WeightSemibold)+34))
	pillH := float32(34)
	pill := gfx.Rect{
		X:      dropRect.X + (dropRect.Width-pillW)/2,
		Y:      dropRect.Y + (dropRect.Height-pillH)/2,
		Width:  pillW,
		Height: pillH,
	}
	canvas.Elevate(pill, 17, gfx.ShadowMD)
	canvas.RoundedBorder(pill, 17, 1, palette.accent, palette.popup)
	canvas.LabelCenter(label, pill, gfx.TextStyle{Size: 12.5, Weight: gfx.WeightSemibold, Color: palette.text})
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
	showEmptyLaunchpad := !state.splitEnabled && !state.distractionFree && !state.postIt.active &&
		len(state.space.Documents) == 1 && state.space.IsSoleBlankUntitled() && doc.Editor.RuneCount() == 0 &&
		!state.editorCommandFocusBlocked() && state.commandPalette == nil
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
		CurrentLine: !showEmptyLaunchpad, MatchBrackets: true,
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
	if snapshot.HighlightLine == nil && syntax.SupportsMultilineContext(snapshot.Language) {
		highlighter := state.multilineHighlighters[doc]
		if highlighter == nil || highlighter.Mode() != strings.ToLower(snapshot.Language) {
			if state.multilineHighlighters == nil {
				state.multilineHighlighters = make(map[*document.Document]*syntax.MultilineHighlighter)
			}
			highlighter = syntax.NewMultilineHighlighter(snapshot.Language, &state.syntax)
			state.multilineHighlighters[doc] = highlighter
		}
		snapshot.HighlightLine = highlighter.ForText(value)
	} else {
		delete(state.multilineHighlighters, doc)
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
		if snapshot.CurrentMark.Start == snapshot.CurrentMark.End && state.liveSearchDoc == doc && state.liveSearchMark.End > state.liveSearchMark.Start {
			snapshot.CurrentMark = state.liveSearchMark
			if state.renderTheme != syntax.ClassicLight {
				liveCol := palette.accent
				liveCol.Alpha = 0.35
				snapshot.MarkLayers = append(snapshot.MarkLayers, components.CodeEditorMarkLayer{Spans: []text.Span{state.liveSearchMark}, Color: liveCol})
			}
		}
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
	bounds = state.paintTokenMarkerBar(canvas, bounds, pane, doc, value, provisional)
	state.codeEditorForPane(pane).Paint(canvas, theme, bounds, snapshot)
	state.paintStickyScroll(canvas, bounds, pane, doc, value, snapshot.FoldGutter || len(snapshot.FoldMarkers) > 0, len(snapshot.ChangeLines) > 0)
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
	if showEmptyLaunchpad {
		state.paintEmptyEditorWatermark(canvas, bounds)
	}
	state.paintSmartOverlays(canvas, bounds, pane, doc, value)
}

func (state *model) paintCloseDialog(canvas *gfx.Canvas, size gfx.Size) {
	palette := state.palette()
	if state.pendingClose >= len(state.space.Documents) {
		state.pendingClose = -1
		return
	}
	canvas.PushLayer(3)
	canvas.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, gfx.RGBA(0, 0, 0, 0.25))
	canvas.HitWithOptions(dialogBackdropID, gfx.Rect{Width: size.Width, Height: size.Height}, state.preferenceText("Save changes dialog"), gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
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
