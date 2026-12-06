package main

import (
	"math"
	"runtime"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/assets"
	"vivapad/internal/crashguard"
	"vivapad/internal/document"
	"vivapad/internal/macro"
)

func primary() gfx.Modifiers {
	if runtime.GOOS == "darwin" {
		return gfx.ModifierMeta
	}
	return gfx.ModifierControl
}

func newConfig(state *model) app.Config {
	if state != nil {
		state.customTitlebar = true
	}
	clearColor := classicPalette.editorBackground
	var controls func() app.WindowControlsStyle
	if state != nil {
		clearColor = state.effectivePalette().editorBackground
		controls = state.windowControlsStyle
	}
	config := app.Config{
		Tree: &tree, Title: "VivaPad", Width: 1280, Height: 800,
		MinWidth: 640, MinHeight: 400,
		WindowMode:     app.WindowCustomTitlebar,
		TitlebarHeight: customTitlebarHeightFor(state, false),
		ClearColor: app.Color{
			Red: float64(clearColor.Red), Green: float64(clearColor.Green),
			Blue: float64(clearColor.Blue), Alpha: float64(clearColor.Alpha),
		},
		WindowControls: controls,
		Invalidator:    &state.invalidator,
		Icon:           assets.WindowIcon(),
	}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		// Numbered tabs, tab cycling and split-tab clicks can update paneDocs
		// directly. Settle whole-document selection before painting the new owner.
		state.leaveLargeDocument(state.paneDocument(state.activePane))
		state.beginThemeFrame()
		state.paint(canvas, size)
		// Tab hit handling can select the new owner during paint itself.
		state.leaveLargeDocument(state.paneDocument(state.activePane))
	}
	config.OnActivate = func() {
		state.gitStatus.invalidate()
		state.refreshHexView()
		if state.recoveryWriter != nil {
			if err, _ := state.recoveryWriter.Status(); err != nil {
				state.queueRecovery(true)
			}
		}
		state.invalidator.Invalidate()
	}
	config.OnFullscreen = state.observeFullscreen
	config.OnDeactivate = func() gfx.EventResult {
		state.autoSaveOnDeactivate()
		state.cancelLargeCompositionsExcept(nil, -1)
		return gfx.EventResult{Repaint: true}
	}
	config.TextInput = func(context app.TextInputContext) *app.TextInput {
		input := state.resolveTextInput(context)
		state.reconcileTextOwner(context.ID, input)
		if input == nil || input.DisableIME || input.OnEvent == nil || context.ID != editorID && context.ID != rightEditorID {
			return input
		}
		editor, generation := state.compositionOwner.editor, state.compositionGeneration
		// Large inputs own an opaque identity and stale-callback guard themselves;
		// there is deliberately no document Editor to snapshot here.
		if editor == nil {
			return input
		}
		onEvent := input.OnEvent
		input.OnEvent = func(event app.TextEvent) (app.TextState, error) {
			if event.CompositionPhase != text.CompositionNone &&
				(state.compositionOwner.target != context.ID || state.compositionOwner.editor != editor || state.compositionGeneration != generation) {
				return app.TextStateOf(editor), nil
			}
			return onEvent(event)
		}
		return input
	}
	config.OnPointer = func(event gfx.PointerEvent) gfx.EventResult {
		if state.overlayModal() {
			return gfx.EventResult{}
		}
		if state.hexView != nil {
			return state.hexPointer(event)
		}
		if state.m5 != nil || state.batchConvert != nil || state.nppImport != nil || state.commandPalette != nil {
			return gfx.EventResult{}
		}
		if isComparePreview(event.Target) {
			if view := state.activeComparison(); view != nil && (view.saved || view.clipboard) {
				result := view.preview.Pointer(event)
				state.syncCompareFrom(view, view.savedPane)
				result.Handled = true
				if event.Kind == gfx.PointerDown {
					result.Focus = comparePreviewID
				}
				return result
			}
			return gfx.EventResult{Handled: true}
		}
		if event.Kind == gfx.PointerDown {
			state.pointerCompositionAway(event.Target)
		}
		if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonSecondary &&
			!state.editorCommandFocusBlocked() && state.statusPopup.kind.IsZero() {
			if doc, pane, ok := state.tabByHitTarget(event.Target); ok {
				return state.openTabContextMenu(event, doc, pane)
			}
		}
		if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonSecondary &&
			(event.Target == editorID || event.Target == rightEditorID) &&
			!state.editorCommandFocusBlocked() && state.statusPopup.kind.IsZero() {
			return state.openEditorContextMenu(event)
		}
		if state.prefsResizeMode != 0 {
			if event.Kind == gfx.PointerMove {
				dx := event.X - state.prefsResizeStartX
				dy := event.Y - state.prefsResizeStartY
				maxW, maxH := max(0, event.Viewport.Width-32), max(0, event.Viewport.Height-48)
				minW, minH := min(float32(560), maxW), min(float32(360), maxH)
				w, h := state.prefsResizeStartW, state.prefsResizeStartH
				switch state.prefsResizeMode {
				case 1:
					w += 2 * dx
				case 2:
					h += 2 * dy
				case 3:
					w += 2 * dx
					h += 2 * dy
				case 4:
					w -= 2 * dx
				case 5:
					h -= 2 * dy
				case 6:
					w -= 2 * dx
					h -= 2 * dy
				case 7:
					w += 2 * dx
					h -= 2 * dy
				case 8:
					w -= 2 * dx
					h += 2 * dy
				}
				switch state.prefsResizeMode {
				case 1, 3, 4, 6, 7, 8:
					state.prefsCustomWidth = max(minW, min(w, maxW))
				}
				switch state.prefsResizeMode {
				case 2, 3, 5, 6, 7, 8:
					state.prefsCustomHeight = max(minH, min(h, maxH))
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			state.prefsResizeMode = 0
			state.persistLayoutSizes()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary && state.preferencesOpen {
			var mode int
			switch event.Target {
			case prefsResizeRightID:
				mode = 1
			case prefsResizeBottomID:
				mode = 2
			case prefsResizeCornerID:
				mode = 3
			case prefsResizeLeftID:
				mode = 4
			case prefsResizeTopID:
				mode = 5
			case prefsResizeTopLeftID:
				mode = 6
			case prefsResizeTopRightID:
				mode = 7
			case prefsResizeBottomLeftID:
				mode = 8
			}
			if mode != 0 {
				state.prefsResizeMode = mode
				state.prefsResizeStartX, state.prefsResizeStartY = event.X, event.Y
				state.prefsResizeStartW, state.prefsResizeStartH = state.preferencesDialogSize(event.Viewport)
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		if state.leftDockResizing {
			if event.Kind == gfx.PointerMove {
				state.leftDockCustomWidth = max(150, min(event.X, event.Viewport.Width-180, 420))
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			state.leftDockResizing = false
			state.persistLayoutSizes()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary && event.Target == leftDockSplitterID {
			state.leftDockResizing = true
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.resultResizing {
			if event.Kind == gfx.PointerMove {
				delta := state.resultResizeStartY - event.Y
				state.resultCustomHeight = max(110, min(state.resultResizeStartH+delta, max(120, event.Viewport.Height*0.65)))
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			state.resultResizing = false
			state.persistLayoutSizes()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary && event.Target == resultsSplitterID {
			state.resultResizing = true
			state.resultResizeStartY = event.Y
			state.resultResizeStartH = state.activeResultPaneHeight(event.Viewport.Height)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.tabDragDoc != nil {
			if event.Kind == gfx.PointerMove {
				if !state.tabDragging && (math.Abs(float64(event.X-state.tabDragStartX)) >= 8 || math.Abs(float64(event.Y-state.tabDragStartY)) >= 12) {
					state.tabDragging = true
				}
				if state.tabDragging {
					state.tabDragX, state.tabDragY = event.X, event.Y
					return gfx.EventResult{Handled: true, Repaint: true}
				}
			} else if event.Kind == gfx.PointerUp {
				wasDragging := state.tabDragging
				doc, pane, target, splitZone := state.tabDragDoc, state.tabDragPane, state.tabDragTarget, state.tabDropSplitZone
				state.tabDragDoc, state.tabDragging, state.tabDropSplitZone = nil, false, 0
				if wasDragging {
					if splitZone > 0 {
						state.dropDraggedTabToSplit(doc, splitZone)
					} else {
						state.reorderDraggedTab(doc, pane, target)
					}
					return gfx.EventResult{Handled: true, Repaint: true}
				}
			}
		}
		if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary && event.ClickCount == 1 &&
			!state.editorCommandFocusBlocked() && !state.menuOverflowOpen && state.statusPopup.kind.IsZero() {
			scope := event.Target.Scope()
			if scope == tabScope || scope == leftTabScope || scope == rightTabScope {
				if doc, pane, ok := state.tabByHitTarget(event.Target); ok {
					state.tabDragDoc, state.tabDragPane = doc, pane
					state.tabDragStartX, state.tabDragX = event.X, event.X
					state.tabDragStartY, state.tabDragY = event.Y, event.Y
					state.tabDragging, state.tabDropSplitZone = false, 0
				}
			}
		}
		if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonMiddle &&
			!state.editorCommandFocusBlocked() && !state.menuOverflowOpen && state.statusPopup.kind.IsZero() {
			if doc, pane, ok := state.tabByHitTarget(event.Target); ok {
				state.cancelMacroForCommand()
				if pane < 0 {
					if index := state.documentIndex(doc); index >= 0 {
						state.closeTab(index)
					}
				} else {
					state.closePaneTab(pane, doc)
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary && event.ClickCount == 2 &&
			!state.editorCommandFocusBlocked() && !state.menuOverflowOpen && state.statusPopup.kind.IsZero() {
			switch event.Target {
			case tabBarID:
				state.cancelMacroForCommand()
				state.showInActivePane(state.space.NewDocument())
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
			case leftPaneID, rightPaneID:
				if state.splitEnabled {
					pane := 0
					if event.Target == rightPaneID {
						pane = 1
					}
					state.activatePane(pane)
					state.cancelMacroForCommand()
					state.showInActivePane(state.space.NewDocument())
					return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
				}
			}
		}
		if event.Kind == gfx.PointerDown || event.Kind == gfx.PointerUp {
			state.menuPointerShift = event.Modifiers&gfx.ModifierShift != 0
		}
		if result, handled := state.changeHistoryMenuPointer(event); handled {
			return result
		}
		if result, handled := state.largePointer(event); handled {
			return result
		}
		if result := state.altEditorPointer(event); result.Handled {
			return result
		}
		if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary && (event.Target == editorID || event.Target == rightEditorID) {
			pane := paneForTarget(event.Target)
			state.multiSelections[pane] = multiSelectionState{}
			state.rectangles[pane] = rectangleSelection{}
		}
		if event.Target.Scope() == wordCompletionScope {
			return gfx.EventResult{}
		}
		if event.Kind == gfx.PointerDown {
			state.wordCompletion = nil
		}
		if state.documentMapDragging {
			if event.Kind == gfx.PointerMove || event.Kind == gfx.PointerUp {
				state.scrollFromDocumentMap(event.Y)
				state.syncScrollFrom(state.activePane)
				if event.Kind == gfx.PointerUp {
					state.documentMapDragging = false
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		if state.documentMapVisible && event.Target == documentMapID && event.Kind == gfx.PointerDown {
			state.documentMapDragging = true
			state.scrollFromDocumentMap(event.Y)
			state.syncScrollFrom(state.activePane)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if event.Kind == gfx.PointerDown {
			switch {
			case event.Target == resultsPaneID || event.Target.Scope() == resultScope:
				state.resultFocusMode = true
			case event.Target.Scope() == menuScope || event.Target.Scope() == menuItemScope:
			default:
				state.resultFocusMode = false
			}
		}
		if state.readOnlyDragDoc != nil && (event.Kind == gfx.PointerMove || event.Kind == gfx.PointerUp) {
			doc := state.readOnlyDragDoc
			if event.Kind == gfx.PointerUp || state.documentIndex(doc) < 0 {
				state.readOnlyDragDoc = nil
				return gfx.EventResult{Handled: true}
			}
			if offset, ok := state.codeEditorForPane(state.readOnlyDragPane).OffsetAt(gfx.Point{X: event.X, Y: event.Y}); ok {
				doc.Editor.MoveTo(doc.Editor.RuneIndex(offset), true)
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary && (event.Target == editorID || event.Target == rightEditorID) {
			pane := paneForTarget(event.Target)
			doc := state.paneDocument(pane)
			if state.isReadOnly(doc) {
				state.activatePane(pane)
				if offset, ok := state.codeEditorForPane(pane).OffsetAt(gfx.Point{X: event.X, Y: event.Y}); ok {
					doc.Editor.MoveTo(doc.Editor.RuneIndex(offset), event.Modifiers&gfx.ModifierShift != 0)
					state.readOnlyDragDoc, state.readOnlyDragPane = doc, pane
					return gfx.EventResult{Handled: true, Repaint: true, Focus: event.Target}
				}
			}
		}
		if state.splitEnabled {
			if event.Kind == gfx.PointerDown && event.Target == splitterID {
				state.splitDragging = true
				return gfx.EventResult{Handled: true}
			}
			if state.splitDragging {
				if event.Kind == gfx.PointerMove {
					if state.splitHorizontal {
						h := max(140, state.splitHeight)
						minimum := min(120, max(56, (h-8)/2))
						topChrome := state.menuBarHeight() + toolbarHeight + tabHeight
						position := event.Y - topChrome
						state.splitRatio = min(max(position, minimum), h-minimum-8) / h
					} else {
						width := max(160, state.splitWidth)
						minimum := min(200, max(70, (width-8)/2))
						position := event.X - state.folderPanelWidth(event.Viewport.Width)
						state.splitRatio = min(max(position, minimum), width-minimum-8) / width
					}
					return gfx.EventResult{Handled: true, Repaint: true}
				}
				state.splitDragging = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if pane := paneForTarget(event.Target); pane >= 0 {
				if event.Kind == gfx.PointerDown {
					state.activatePane(pane)
				}
				result := state.codeEditorForPane(pane).Pointer(event)
				state.syncScrollFrom(pane)
				return result
			}
		}
		return state.codeEditor().Pointer(event)
	}
	config.OnScroll = func(event gfx.ScrollEvent) gfx.EventResult {
		if state.overlayModal() {
			return gfx.EventResult{Handled: true}
		}
		if state.hexView != nil {
			return state.hexScroll(event)
		}
		if palette := state.commandPalette; palette != nil {
			if palette.visible > 0 && (event.Target == palettePanelID || event.Target.Scope() == paletteRowScope) {
				palette.offset = min(max(0, palette.offset+scrollListStep(event)), max(0, len(palette.matches)-palette.visible))
				palette.selected = min(max(palette.selected, palette.offset), palette.offset+palette.visible-1)
				palette.navigated = true
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if dialog := state.nppImport; dialog != nil {
			if event.Target == nppListID || event.Target.Scope() == nppRows {
				dialog.offset = max(0, dialog.offset+scrollListStep(event))
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if dialog := state.batchConvert; dialog != nil {
			if event.Target == batchListID || event.Target.Scope() == batchRows {
				dialog.offset = min(max(0, dialog.offset+scrollListStep(event)), max(0, dialog.rowCount()-dialog.visible))
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.m5 != nil {
			return gfx.EventResult{Handled: true}
		}
		if state.mapper != nil {
			if event.Target == mapperPanelID || event.Target.Scope() == mapperRows {
				state.mapper.offset = max(0, state.mapper.offset+scrollListStep(event))
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.preferencesOpen && state.preferencesPage == preferencesShortcutsPage && state.prefMapper != nil &&
			(event.Target == prefMapperPanelID || event.Target.Scope() == prefMapperRows) {
			state.prefMapper.offset = max(0, state.prefMapper.offset+scrollListStep(event))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if !state.statusPopup.kind.IsZero() {
			if event.Target == statusMenuID || event.Target.Scope() == statusChoiceScope {
				state.statusPopup.offset = max(0, state.statusPopup.offset+scrollListStep(event))
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if isComparePreview(event.Target) {
			if view := state.activeComparison(); view != nil && view.saved {
				result := view.preview.Scroll(event)
				state.syncCompareFrom(view, view.savedPane)
				return result
			}
			return gfx.EventResult{Handled: true}
		}
		if state.saveSessionOptionsOpen {
			return gfx.EventResult{Handled: true}
		}
		if state.byteRangeOpen && (event.Target == byteRangePanelID || event.Target.Scope() == byteRangeModeScope || event.Target == byteRangeStartID || event.Target == byteRangeEndID) {
			return gfx.EventResult{Handled: true}
		}
		if state.columnDialogOpen {
			return gfx.EventResult{Handled: true}
		}
		if state.preferencesOpen {
			if state.printPreferenceField(event.Target) {
				return gfx.EventResult{}
			}
			if state.preferencesMaxScroll > 0 {
				step := float32(36)
				if event.StepY(36) < 0 {
					step = -36
				}
				next := min(max(0, state.preferencesScrollY+step), state.preferencesMaxScroll)
				if next != state.preferencesScrollY {
					state.preferencesScrollY = next
					return gfx.EventResult{Handled: true, Repaint: true}
				}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.menuOpen == 0 && (event.Target == fileMenuPanelID || event.Target == fileMenuPreviousID || event.Target == fileMenuNextID || event.Target.Scope() == menuItemScope) {
			step := 1
			if event.StepY(20) < 0 {
				step = -1
			}
			state.fileMenuOffset = min(max(0, state.fileMenuOffset+step), max(0, fileMenuCount()-state.fileMenuVisible))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.menuOpen == 9 && (event.Target == runMenuPanelID || event.Target == runMenuPreviousID || event.Target == runMenuNextID || event.Target.Scope() == runNamedScope) {
			step := 1
			if event.StepY(23) < 0 {
				step = -1
			}
			state.runMenuOffset = min(max(0, state.runMenuOffset+step), max(0, len(state.namedRuns)+2-state.runMenuVisible))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.menuOpen == 1 && (event.Target == editMenuPanelID || event.Target == editMenuPreviousID || event.Target == editMenuNextID || event.Target.Scope() == menuItemScope) {
			step := 1
			if event.StepY(24) < 0 {
				step = -1
			}
			state.editMenuOffset = min(max(0, state.editMenuOffset+step), max(0, len(menuCommands[1])-state.editMenuVisible))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.menuOpen == 2 && (event.Target == searchMenuPanelID || event.Target == searchMenuPreviousID || event.Target == searchMenuNextID || event.Target.Scope() == menuItemScope) {
			step := 1
			if event.StepY(24) < 0 {
				step = -1
			}
			state.searchMenuOffset = min(max(0, state.searchMenuOffset+step), max(0, len(menuCommands[2])-state.searchMenuVisible))
			state.closeSearchSubmenus()
			return gfx.EventResult{Handled: true, Repaint: true, Focus: searchMenuPanelID}
		}
		if state.markJumpMenuOpen && event.Target.Scope() == markJumpScope {
			return gfx.EventResult{Handled: true}
		}
		if state.styleMenuMode != "" && event.Target.Scope() == styleMenuScope {
			return gfx.EventResult{Handled: true}
		}
		if state.menuOpen == 3 && (event.Target == viewMenuPanelID || event.Target == viewMenuPreviousID || event.Target == viewMenuNextID || event.Target.Scope() == menuItemScope) {
			step := 1
			if event.StepY(20) < 0 {
				step = -1
			}
			state.viewMenuOffset = min(max(0, state.viewMenuOffset+step), max(0, len(menuCommands[3])-state.viewMenuVisible))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.summaryOpen || state.helpMode != noHelp || state.webSearchOpen || state.feedback.open || state.onboarding.open {
			return gfx.EventResult{Handled: true}
		}
		if state.activeDock() == "characters" && (event.Target == characterPanelID || event.Target.Scope() == characterCellScope) {
			step := 1
			if event.StepY(21) < 0 {
				step = -1
			}
			state.moveCharacterPanel(step)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.activeDock() == "projects" && (event.Target == projectsPanelID || event.Target.Scope() == projectRows || event.Target.Scope() == projectRemoveRows) {
			state.projects.offset = max(0, state.projects.offset+scrollListStep(event))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.documentListVisible && state.activeDock() == "documents" &&
			(event.Target == documentListPanelID || event.Target.Scope() == documentListRowScope || event.Target.Scope() == documentListRowCloseScope) {
			step := 1
			if event.StepY(23) < 0 {
				step = -1
			}
			state.documentListOffset = min(max(0, state.documentListOffset+step), max(0, len(state.documentListRows)-state.documentListVisibleRows))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.menuOpen == 11 && (event.Target == windowRecentPanelID || event.Target == windowRecentPreviousID || event.Target == windowRecentNextID || event.Target.Scope() == windowRecentScope) {
			step := 1
			if event.StepY(23) < 0 {
				step = -1
			}
			state.windowRecentOffset = min(max(0, state.windowRecentOffset+step), max(0, min(40, len(state.activeViewTabs()))-state.windowRecentVisible))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.windowsDialogOpen {
			if event.Target == windowsPanelID || event.Target.Scope() == windowsRowScope {
				return state.scrollWindowsDialog(event)
			}
			return gfx.EventResult{Handled: true}
		}
		if state.tabPicker.open {
			if state.tabPickerContainsTarget(event.Target) {
				return state.scrollTabOverflowPicker(event)
			}
			return gfx.EventResult{Handled: true}
		}
		if state.functionListVisible && state.activeDock() == "functions" &&
			(event.Target == functionPanelID || event.Target.Scope() == functionSymbolScope) {
			return state.scrollFunctionList(event)
		}
		if state.outlineVisible && state.activeDock() == "outline" &&
			(event.Target == outlinePanelID || event.Target.Scope() == outlineRowScope || event.Target.Scope() == outlineToggleScope) {
			return state.scrollOutlinePanel(event)
		}
		if state.markdownPreviewOpen && event.Target == markdownPreviewID {
			return state.scrollMarkdownPreview(event)
		}
		if state.snippetsUI != nil && state.snippetsUI.open &&
			(event.Target == snippetsListID || event.Target.Scope() == snippetsRowScope) {
			step := 1
			if event.StepY(44) < 0 {
				step = -1
			}
			state.snippetsUI.offset = min(max(0, state.snippetsUI.offset+step), max(0, len(state.snippetsUI.filtered)-max(1, state.snippetsUI.visible)))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if event.Target == csvTablePanelID || event.Target.Scope() == csvRowScope || event.Target.Scope() == csvColScope || event.Target.Scope() == csvCellScope {
			if doc := state.activeCSVTableDoc(); state.isCSVTableActive(doc) {
				st := state.ensureCSVTable(doc)
				step := 3
				if event.StepY(24) < 0 {
					step = -3
				}
				st.scrollRow = min(max(0, st.scrollRow+step), max(0, len(st.filtered)-max(1, st.visibleRows)))
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		if state.localHistoryUI != nil && state.localHistoryUI.open &&
			(event.Target == localHistoryListID || event.Target.Scope() == localHistoryRowScope) {
			step := 1
			if event.StepY(42) < 0 {
				step = -1
			}
			state.localHistoryUI.offset = min(max(0, state.localHistoryUI.offset+step), max(0, len(state.localHistoryUI.entries)-max(1, state.localHistoryUI.visible)))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.clipboardRingUI != nil && state.clipboardRingUI.open &&
			(event.Target == clipboardRingListID || event.Target.Scope() == clipboardRingRowScope) {
			step := 1
			if event.StepY(42) < 0 {
				step = -1
			}
			state.clipboardRingUI.offset = min(max(0, state.clipboardRingUI.offset+step), max(0, len(state.clipboardRingUI.filtered)-max(1, state.clipboardRingUI.visible)))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.draftTrashUI != nil && state.draftTrashUI.open &&
			(event.Target == draftTrashListID || event.Target.Scope() == draftTrashRowScope) {
			step := 1
			if event.StepY(44) < 0 {
				step = -1
			}
			state.draftTrashUI.offset = min(max(0, state.draftTrashUI.offset+step), max(0, len(state.draftTrashUI.entries)-max(1, state.draftTrashUI.visible)))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.pipelineVisible() && (event.Target == pipelinePaneID || event.Target == pipelineQueryID) {
			return state.scrollPipelinePanel(event)
		}
		if state.documentMapVisible && event.Target == documentMapID {
			result := state.codeEditor().Scroll(event)
			state.syncScrollFrom(state.activePane)
			return result
		}
		if state.menuOpen == 5 &&
			(event.Target == languagePanelID || event.Target == languagePrevID || event.Target == languageNextID || event.Target.Scope() == menuItemScope) {
			step := 1
			if event.StepY(22) < 0 {
				step = -1
			}
			state.languageOffset = min(max(0, state.languageOffset+step), max(0, len(state.availableLanguageCommands())-state.languageVisible))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.macroRunOpen && state.macroSourceOpen &&
			(event.Target == macroSourcePrevID || event.Target == macroSourceNextID || event.Target.Scope() == macroSourceScope) {
			step := 1
			if event.StepY(24) < 0 {
				step = -1
			}
			state.macroSourceOffset = min(max(0, state.macroSourceOffset+step), max(0, state.macroSourceCount()-state.macroSourceVisible))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.renameDoc != nil || state.renamePlan != nil || state.pendingTrash != nil {
			return gfx.EventResult{Handled: true}
		}
		if state.hashDialogOpen {
			if event.Target == hashInputID && state.hashMode == hashFromText {
				state.hashInputLayout.ScrollBy(event.DeltaY)
			} else if event.Target == hashResultID {
				state.hashResultLayout.ScrollBy(event.DeltaY)
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.lineMenuOpen && state.menuOpen == 1 &&
			(event.Target == linePanelID || event.Target == linePrevID || event.Target == lineNextID || event.Target.Scope() == lineScope) {
			step := 1
			if event.StepY(24) < 0 {
				step = -1
			}
			state.lineMenuOffset = min(max(0, state.lineMenuOffset+step), max(0, len(lineCommands)-state.lineMenuVisible))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.charsetMenuOpen && (state.menuOpen == 0 || state.menuOpen == 4) &&
			(event.Target == charsetPanelID || event.Target == charsetPrevID || event.Target == charsetNextID || event.Target.Scope() == charsetScope) {
			step := 1
			if event.StepY(22) < 0 {
				step = -1
			}
			state.charsetOffset = min(max(0, state.charsetOffset+step), max(0, len(document.LegacyEncodings())-state.charsetVisible))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.savedMacroMenuOpen && state.menuOpen == 8 &&
			(event.Target == savedMacroPanelID || event.Target == savedMacroPrevID || event.Target == savedMacroNextID || event.Target.Scope() == savedMacroScope) {
			step := 1
			if event.StepY(22) < 0 {
				step = -1
			}
			state.savedMacroOffset = min(max(0, state.savedMacroOffset+step), max(0, len(state.namedMacros)-state.savedMacroVisible))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.viewTabMenuOpen && state.menuOpen == 3 &&
			(event.Target == viewTabPanelID || event.Target == viewTabPreviousID || event.Target == viewTabNextID || event.Target.Scope() == viewTabScope) {
			step := 1
			if event.StepY(21) < 0 {
				step = -1
			}
			state.viewTabOffset = min(max(0, state.viewTabOffset+step), max(0, len(viewTabCommands)-state.viewTabVisible))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.folderVisible && (event.Target == folderPanelID || event.Target.Scope() == folderRowScope) {
			state.folderWatchRefreshPending = false
			step := 1
			if event.StepY(22) < 0 {
				step = -1
			}
			visible := max(1, int((event.Viewport.Height-state.menuBarHeight()-toolbarHeight-tabHeight-statusHeight-36)/22))
			state.folderOffset = min(max(0, state.folderOffset+step), max(0, len(state.folderRows())-visible))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if _, pane, ok := state.tabByHitTarget(event.Target); ok || event.Target == tabBarID || (state.splitEnabled && (event.Target == leftPaneID || event.Target == rightPaneID)) {
			delta := event.DeltaX
			if delta == 0 {
				delta = event.DeltaY
			}
			step := 0
			if delta > 0 {
				step = 1
			} else if delta < 0 {
				step = -1
			}
			if step != 0 {
				if event.Target == rightPaneID || pane == 1 {
					docs := state.paneTabs(1)
					state.paneTabOffset[1] = min(max(0, state.paneTabOffset[1]+step), max(0, len(docs)-max(1, state.paneTabVisible[1])))
				} else if event.Target == leftPaneID || pane == 0 {
					docs := state.paneTabs(0)
					state.paneTabOffset[0] = min(max(0, state.paneTabOffset[0]+step), max(0, len(docs)-max(1, state.paneTabVisible[0])))
				} else if !state.splitEnabled && (ok || event.Target == tabBarID) {
					state.tabOffset = min(max(0, state.tabOffset+step), max(0, len(state.space.Documents)-max(1, state.tabVisible)))
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		if event.Target == resultsPaneID || event.Target.Scope() == resultScope {
			step := 1
			if event.StepY(22) < 0 {
				step = -1
			}
			visible := max(1, int((state.activeResultPaneHeight(event.Viewport.Height)-30)/22))
			offset := min(max(0, state.resultOffset+step), max(0, len(state.fileResults.Matches)-visible))
			if offset != state.resultOffset {
				state.resultOffset = offset
				state.resultScrolled = true
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if lf := state.logFilter; lf != nil && lf.open && (event.Target == logFilterPaneID || event.Target.Scope() == logFilterRowScope) {
			step := 1
			if event.StepY(22) < 0 {
				step = -1
			}
			visible := max(1, lf.visible)
			lf.offset = min(max(0, lf.offset+step), max(0, len(lf.result.Matches)-visible))
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		pane := paneForTarget(event.Target)
		if pane < 0 || pane == 1 && !state.splitEnabled {
			return gfx.EventResult{}
		}
		if doc := state.paneDocument(pane); doc.LargeFile() != nil {
			return state.scrollLarge(pane, doc, event)
		}
		result := state.codeEditorForPane(pane).Scroll(event)
		state.syncScrollFrom(pane)
		return result
	}
	config.OnFileDrop = func(event gfx.FileDropEvent) gfx.EventResult {
		if state.overlayModal() {
			return gfx.EventResult{}
		}
		if state.hexView != nil || state.mapper != nil || state.m5 != nil || state.batchConvert != nil || state.nppImport != nil || state.commandPalette != nil {
			return gfx.EventResult{}
		}
		if state.saveSessionOptionsOpen || state.columnDialogOpen || state.preferencesOpen || state.runDialogOpen || state.summaryOpen || state.helpMode != noHelp || state.feedback.open || state.onboarding.open || state.webSearchOpen || state.pendingClose >= 0 || state.pendingReload >= 0 || state.filesDialogOpen || state.replaceConfirmOpen || state.largeReplaceConfirmOpen || state.renameDoc != nil || state.renamePlan != nil || state.pendingTrash != nil || state.dateTimeDialogOpen || state.hashDialogOpen || state.windowsDialogOpen {
			return gfx.EventResult{}
		}
		if event.Phase == gfx.FileDropDrop {
			if pane := paneForTarget(event.Target); pane >= 0 {
				state.activatePane(pane)
			}
			if state.openDocumentPaths(event.Paths) {
				if state.recentOpen {
					// Opening files can replace the row under a held menu click.
					state.menuOpen, state.recentOpen = -1, false
				}
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
			}
		}
		return gfx.EventResult{Handled: true, Repaint: event.Phase == gfx.FileDropDrop}
	}
	config.OnShortcut = func(event gfx.KeyEvent) gfx.EventResult {
		if result, handled := state.largeCompositionKey(event); handled {
			return result
		}
		if state.overlayModal() {
			state.refuseLargeModalKey(event)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.hexView != nil {
			return state.hexKey(event, true)
		}
		if state.editorContext.state.IsOpen() || state.tabContext.state.IsOpen() {
			return gfx.EventResult{Handled: true}
		}
		if result := state.dispatchPaletteShortcut(event); result.Handled {
			return result
		}
		if event.Key == gfx.KeyEnter && !event.Release && event.Target == csvCellInputID {
			if doc := state.activeCSVTableDoc(); state.isCSVTableActive(doc) {
				state.applyCSVCellEdit(doc, state.ensureCSVTable(doc))
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		if res, ok := state.handleSearchHistoryKey(event); ok {
			return res
		}
		if event.Key == gfx.KeyEscape && event.Modifiers == 0 {
			return gfx.EventResult{}
		}
		if state.commandPalette != nil {
			binding, ok := eventShortcut(event)
			return gfx.EventResult{Handled: event.Target != paletteInputID || ok && findShortcut(state.shortcuts, binding) != ""}
		}
		if dialog := state.nppImport; dialog != nil {
			return gfx.EventResult{Handled: dialog.textInput(event.Target) == nil}
		}
		if dialog := state.batchConvert; dialog != nil {
			return gfx.EventResult{Handled: dialog.textInput(event.Target) == nil}
		}
		if state.m5 != nil {
			return gfx.EventResult{Handled: state.m5TextInput(event.Target) == nil}
		}
		if state.mapper != nil {
			return state.shortcutMapperKey(event, true)
		}
		if !state.statusPopup.kind.IsZero() {
			return gfx.EventResult{Handled: true}
		}
		if isComparePreview(event.Target) {
			if result := state.dispatchShortcut(event); result.Handled {
				return result
			}
			return gfx.EventResult{Handled: event.Modifiers&primary() != 0}
		}
		if state.saveSessionOptionsOpen {
			return gfx.EventResult{Handled: true}
		}
		if state.byteRangeOpen && event.Target == byteRangePanelID {
			return gfx.EventResult{Handled: true}
		}
		if state.columnDialogOpen {
			if state.columnField(event.Target) {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.preferencesOpen {
			if state.preferencesPage == preferencesShortcutsPage && state.prefMapper != nil && state.prefMapper.capturing {
				return state.shortcutMapperKeyFor(state.prefMapper, event, true, true)
			}
			if state.preferencesSearchField(event.Target) || state.adminSaveCacheField(event.Target) || state.printPreferenceField(event.Target) || (state.preferencesPage == preferencesShortcutsPage && event.Target == prefMapperSearchID) {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.runDialogOpen {
			if event.Target == runDialogInputID || event.Target == runDialogNameID {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.clipboardRingUI != nil && state.clipboardRingUI.open {
			if event.Target == clipboardRingFilterID {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.timeSliceUI != nil && state.timeSliceUI.open {
			if state.timeSliceField(event.Target) != nil {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.summaryOpen || state.helpMode != noHelp || state.feedback.open || state.onboarding.open || (state.localHistoryUI != nil && state.localHistoryUI.open) || (state.draftTrashUI != nil && state.draftTrashUI.open) {
			return gfx.EventResult{Handled: true}
		}
		if state.webSearchOpen {
			return gfx.EventResult{Handled: event.Target != webSearchTemplateID}
		}
		if state.windowsDialogOpen {
			if event.Key == gfx.KeyUnknown && event.Text == " " {
				return state.windowsDialogSpace(event)
			}
			return gfx.EventResult{Handled: true}
		}
		if state.tabPicker.open {
			if event.Target == tabPickerInputID {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.functionListVisible && state.activeDock() == "functions" && event.Target == functionFilterID {
			return gfx.EventResult{}
		}
		if state.menuOpen == 5 && event.Target == languageFilterID {
			return gfx.EventResult{}
		}
		if state.pipelineVisible() && event.Target == pipelineQueryID {
			return gfx.EventResult{}
		}
		if state.outlineVisible && state.activeDock() == "outline" && event.Target == outlineFilterID {
			return gfx.EventResult{}
		}
		if state.folderVisible && state.activeDock() == "workspace" && (event.Target == folderFilterInputID || event.Target == folderCrudInputID) {
			return gfx.EventResult{}
		}
		if state.macroSaveOpen || state.macroRunOpen {
			if event.Target == macroNameID || event.Target == macroCountID {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.hashDialogOpen {
			if state.hashMode == hashFromText && event.Target == hashInputID {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.dateTimeDialogOpen {
			if event.Target == dateTimeFieldID {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.renameDoc != nil {
			if event.Target == renameFieldID {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.renamePlan != nil || state.pendingTrash != nil {
			return gfx.EventResult{Handled: true}
		}
		if state.filesDialogOpen {
			if state.filesDialogField(event.Target) {
				if res, ok := state.handleSearchFieldOptionChord(event); ok {
					return res
				}
				plainText := event.Key == gfx.KeyUnknown && event.Text != "" && event.Modifiers&^gfx.ModifierShift == 0
				// GTK offers the input-method toggle here before filtering it through the IME.
				inputMethodToggle := event.Modifiers == gfx.ModifierControl &&
					(event.Key == gfx.KeySpace || event.Key == gfx.KeyUnknown && event.Text == " ")
				if plainText || inputMethodToggle {
					return gfx.EventResult{}
				}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.pendingClose >= 0 || state.pendingReload >= 0 || state.replaceConfirmOpen || state.largeReplaceConfirmOpen {
			return gfx.EventResult{Handled: true}
		}
		if res, ok := state.handleSearchFieldOptionChord(event); ok {
			return res
		}
		return state.dispatchShortcut(event)
	}
	config.OnKey = func(event gfx.KeyEvent) gfx.EventResult {
		if result, handled := state.largeCompositionKey(event); handled {
			return result
		}
		if state.overlayModal() {
			state.refuseLargeModalKey(event)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.hexView != nil {
			return state.hexKey(event, false)
		}
		if state.editorContext.state.IsOpen() {
			if event.Key == gfx.KeyEscape && !event.Release {
				state.editorContext.state = state.editorContext.state.Escape()
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.tabContext.state.IsOpen() {
			if event.Key == gfx.KeyEscape && !event.Release {
				state.tabContext.state = state.tabContext.state.Escape()
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
			}
			return gfx.EventResult{Handled: true}
		}
		if result := state.dispatchPaletteShortcut(event); result.Handled {
			return result
		}
		if state.commandPalette != nil {
			return state.paletteKey(event)
		}
		if state.nppImport != nil {
			state.refuseLargeModalKey(event)
			if event.Key == gfx.KeyEscape && !event.Release {
				if state.closeNPPImportDialog() {
					return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
				}
				return gfx.EventResult{Handled: true}
			}
			return gfx.EventResult{}
		}
		if state.batchConvert != nil {
			if event.Key == gfx.KeyEscape && !event.Release {
				if state.closeBatchConvertDialog() {
					return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
				}
				return gfx.EventResult{Handled: true}
			}
			return gfx.EventResult{}
		}
		if state.m5 != nil {
			if event.Key == gfx.KeyEscape && !event.Release {
				state.closeM5Dialog()
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
			}
			return gfx.EventResult{}
		}
		if state.mapper != nil {
			return state.shortcutMapperKey(event, false)
		}
		if !state.statusPopup.kind.IsZero() && event.Key == gfx.KeyEscape {
			state.statusPopup = statusPopup{}
			return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
		}
		if !state.statusPopup.kind.IsZero() {
			return gfx.EventResult{}
		}
		if event.Key == gfx.KeyEscape && state.largeSearch != nil {
			doc := state.largeSearch.doc
			state.cancelLargeSearch()
			state.setLargeSearchNotice(doc, "Search canceled")
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.markDialogOpen {
			if event.Key == gfx.KeyEscape && state.menuOpen < 0 {
				state.markDialogOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if event.Key == gfx.KeyEnter && event.Target == queryID {
				state.markAll()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		if state.saveSessionOptionsOpen {
			if event.Key == gfx.KeyEscape {
				state.saveSessionOptionsOpen = false
			} else if event.Key == gfx.KeyEnter {
				state.saveNPPSession(state.saveSessionIncludeWorkspace)
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.byteRangeOpen {
			if event.Key == gfx.KeyEscape {
				state.byteRangeOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if event.Key == gfx.KeyEnter && (event.Target == byteRangeStartID || event.Target == byteRangeEndID || event.Target == byteRangeFindID) {
				state.findByteRange()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if event.Target == byteRangeStartID || event.Target == byteRangeEndID {
				return gfx.EventResult{}
			}
		}
		if state.columnDialogOpen {
			if event.Key == gfx.KeyEscape {
				state.columnDialogOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if event.Key == gfx.KeyEnter && state.columnField(event.Target) {
				state.applyColumnDialog()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.columnField(event.Target) {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.preferencesOpen {
			if state.preferencesPage == preferencesShortcutsPage && state.prefMapper != nil && state.prefMapper.capturing {
				return state.shortcutMapperKeyFor(state.prefMapper, event, false, true)
			}
			if event.Key == gfx.KeyEscape {
				state.escapePreferences()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if event.Key == gfx.KeyEnter && state.adminSaveCacheField(event.Target) {
				state.applyAdminSaveCacheDraft()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.preferencesSearchField(event.Target) || state.adminSaveCacheField(event.Target) || state.printPreferenceField(event.Target) || (state.preferencesPage == preferencesShortcutsPage && event.Target == prefMapperSearchID) {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.runDialogOpen {
			switch event.Key {
			case gfx.KeyEscape:
				state.cancelRunDialog()
				return gfx.EventResult{Handled: true, Repaint: true}
			case gfx.KeyEnter:
				if event.Target == runDialogInputID || event.Target == runDialogNameID {
					state.applyRunDialog()
					return gfx.EventResult{Handled: true, Repaint: true}
				}
			}
			if event.Target == runDialogInputID || event.Target == runDialogNameID {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.sharePackUI.open {
			if event.Key == gfx.KeyEscape {
				state.closeSharePackDialog()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		}
		if state.logMergeUI != nil && state.logMergeUI.open {
			if event.Key == gfx.KeyEscape {
				state.closeLogMergeDialog()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		}
		if state.onboarding.open {
			if event.Key == gfx.KeyEscape {
				state.closeOnboardingDialog()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		}
		if state.feedback.open {
			if event.Key == gfx.KeyEscape {
				state.closeFeedbackDialog()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		}
		if state.helpMode != noHelp {
			if event.Key == gfx.KeyEscape {
				state.closeHelp()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		}
		if state.webSearchOpen {
			switch {
			case event.Key == gfx.KeyEscape:
				state.closeWebSearchSettings()
			case event.Key == gfx.KeyEnter && event.Target == webSearchTemplateID:
				state.saveWebSearchSettings()
			default:
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.snippetsUI != nil && state.snippetsUI.open {
			if event.Key == gfx.KeyEscape && !event.Release {
				if state.snippetsUI.creating {
					state.snippetsUI.creating = false
				} else {
					state.closeSnippetsDialog()
					return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.snippetFieldTarget(event.Target) != nil {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.localHistoryUI != nil && state.localHistoryUI.open {
			if event.Key == gfx.KeyEscape && !event.Release {
				state.closeLocalHistoryDialog()
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.clipboardRingUI != nil && state.clipboardRingUI.open {
			return state.handleClipboardRingKey(event)
		}
		if state.timeSliceUI != nil && state.timeSliceUI.open {
			if event.Key == gfx.KeyEscape && !event.Release {
				state.closeTimeSliceDialog()
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
			}
			if event.Key == gfx.KeyEnter && !event.Release && !state.timeSliceUI.running {
				state.runTimeSliceExtract()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.timeSliceField(event.Target) != nil {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.draftTrashUI != nil && state.draftTrashUI.open {
			if event.Key == gfx.KeyEscape && !event.Release {
				state.closeDraftTrashDialog()
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
			}
			if event.Key == gfx.KeyEnter && !event.Release && state.draftTrashUI.selected >= 0 {
				state.restoreSelectedDraft()
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.summaryOpen {
			if event.Key == gfx.KeyEscape || event.Key == gfx.KeyEnter {
				state.summaryOpen = false
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.windowsDialogOpen {
			return state.windowsDialogKey(event)
		}
		if result, handled := state.handleTabOverflowPickerKey(event); handled {
			return result
		}
		if state.functionListVisible && state.activeDock() == "functions" && event.Target == functionFilterID {
			if result, handled := state.functionListKey(event); handled {
				return result
			}
		}
		if state.menuOpen == 5 && event.Target == languageFilterID {
			return gfx.EventResult{}
		}
		if result, handled := state.handlePipelineKey(event); handled {
			return result
		}
		if state.outlineVisible && state.activeDock() == "outline" && event.Target == outlineFilterID {
			if result, handled := state.outlineFilterKey(event); handled {
				return result
			}
		}
		if state.folderVisible && state.activeDock() == "workspace" {
			if result, handled := state.handleFolderCrudKey(event); handled {
				return result
			}
		}
		if state.wordCompletion != nil {
			if !state.validWordCompletion() {
				state.wordCompletion = nil
			} else {
				switch event.Key {
				case gfx.KeyEscape:
					state.wordCompletion = nil
					focus := editorID
					if state.activePane == 1 {
						focus = rightEditorID
					}
					return gfx.EventResult{Handled: true, Repaint: true, Focus: focus}
				case gfx.KeyDown, gfx.KeyUp:
					current := state.wordCompletion
					step := 1
					if event.Key == gfx.KeyUp {
						step = -1
					}
					current.selected = (current.selected + step + len(current.items)) % len(current.items)
					state.wordFocusPending = true
					return gfx.EventResult{Handled: true, Repaint: true}
				case gfx.KeyEnter, gfx.KeyTab:
					state.acceptWordCompletion(state.wordCompletion.selected)
					focus := editorID
					if state.activePane == 1 {
						focus = rightEditorID
					}
					return gfx.EventResult{Handled: true, Repaint: true, Focus: focus}
				default:
					state.wordCompletion = nil
				}
			}
		}
		if result, handled := state.changeHistoryMenuKey(event); handled {
			return result
		}
		if result, handled := state.bookmarkMenuKey(event); handled {
			return result
		}
		if result, handled := state.productivityMenuKey(event); handled {
			return result
		}
		if result, handled := state.recentMenuKey(event); handled {
			return result
		}
		if event.Key == gfx.KeyEscape && state.menuOpen < 0 && !state.menuOverflowOpen && state.calltip != nil {
			state.calltip = nil
			return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
		}
		if event.Key == gfx.KeyEscape {
			if state.styleMenuMode != "" {
				state.styleMenuMode = ""
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.markJumpMenuOpen {
				state.markJumpMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.macroSaveOpen || state.macroRunOpen {
				state.closeMacroDialog()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.hashDialogOpen {
				state.closeHashDialog()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.dateTimeDialogOpen {
				state.closeDateTimeDialog()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.renameDoc != nil || state.renamePlan != nil {
				state.cancelRename()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.pendingTrash != nil {
				state.dismissTrash()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.replaceConfirmOpen {
				state.cancelReplacePreview()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.largeReplaceConfirmOpen {
				state.cancelLargeReplace()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.filesDialogOpen {
				state.cancelFilesDialog()
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
			}
			if state.selectedSearchMenuOpen {
				state.selectedSearchMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.fileResultsVisible() {
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.dismissFileResults(event.Target)}
			}
			if state.pendingClose >= 0 {
				state.cancelClose()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.pendingReload >= 0 {
				state.cancelReload()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.recentOpen {
				state.recentOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.lineMenuOpen {
				state.lineMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.charsetMenuOpen {
				state.charsetMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.savedMacroMenuOpen {
				state.savedMacroMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.insertDateOpen {
				state.insertDateOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.hashMenuOpen {
				state.hashMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.symbolMenuOpen {
				state.symbolMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.viewTabMenuOpen {
				state.viewTabMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.themeMenuOpen {
				state.themeMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.namedBrowserMenuOpen {
				state.namedBrowserMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.foldMenuOpen {
				state.foldMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.windowSortMenuOpen {
				state.windowSortMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.menuOverflowOpen {
				state.menuOverflowOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.caseMenuOpen {
				state.caseMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.commentMenuOpen {
				state.commentMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.eolMenuOpen {
				state.eolMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.sessionMenuOpen {
				state.sessionMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.bookmarkMenuOpen {
				state.bookmarkMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.changeHistoryMenuOpen {
				state.changeHistoryMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.closeMultipleMenuOpen {
				state.closeMultipleMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.containingMenuOpen {
				state.containingMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.autoMenuOpen {
				state.autoMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.blankMenuOpen {
				state.blankMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.copyPathsMenuOpen {
				state.copyPathsMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.pasteSpecialOpen {
				state.pasteSpecialOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.onSelectionMenuOpen {
				state.onSelectionMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.multiAllMenuOpen || state.multiNextMenuOpen {
				state.multiAllMenuOpen, state.multiNextMenuOpen = false, false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.readOnlyMenuOpen {
				state.readOnlyMenuOpen = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.searchAssist.popover != searchPopoverNone {
				state.searchAssist.popover = searchPopoverNone
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.menuOpen >= 0 || state.searchOpen || state.goToOpen {
				result := gfx.EventResult{Handled: true, Repaint: true}
				if state.searchOpen || state.goToOpen {
					result.Focus = state.commandEditorFocusID()
				}
				state.menuOpen, state.searchOpen, state.goToOpen = -1, false, false
				return result
			}
			if state.incrementOpen {
				state.closeIncrementalSearch()
				focus := editorID
				if state.splitEnabled && state.activePane == 1 {
					focus = rightEditorID
				}
				return gfx.EventResult{Handled: true, Repaint: true, Focus: focus}
			}
			if doc := state.activeCSVTableDoc(); state.isCSVTableActive(doc) &&
				(event.Target == csvTableFilterID || event.Target == csvCellInputID || event.Target == csvTablePanelID || event.Target.Scope() == csvRowScope || event.Target.Scope() == csvColScope || event.Target.Scope() == csvCellScope) {
				st := state.ensureCSVTable(doc)
				if event.Target == csvCellInputID && st.table != nil && st.editRow >= 0 && st.editCol >= 0 {
					st.cellEditor = text.NewEditor(st.table.Cell(st.editRow, st.editCol))
					return gfx.EventResult{Handled: true, Repaint: true, Focus: csvTableFilterID}
				}
				st.open = false
				state.requestEditorCommandFocus()
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
			}
			if state.logFilter != nil && state.logFilter.open &&
				(event.Target == logFilterQueryID || event.Target == logFilterPaneID || event.Target.Scope() == logFilterRowScope || event.Target.Scope() == logFilterPresetScope) {
				state.closeLogFilter()
				return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
			}
			if event.Modifiers == 0 {
				if result := state.dispatchShortcut(event); result.Handled {
					return result
				}
			}
			if state.postIt.active {
				state.command(postItCommand)
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if state.fullscreen {
				state.command(state.fullscreenExitCommand())
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		if state.renameDoc != nil {
			if event.Key == gfx.KeyEnter && event.Target == renameFieldID {
				state.applyUntitledRename()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		}
		if state.dateTimeDialogOpen {
			if event.Key == gfx.KeyEnter && event.Target == dateTimeFieldID {
				state.applyDateTimeSettings()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if event.Target == dateTimeFieldID {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.macroSaveOpen || state.macroRunOpen {
			if event.Key == gfx.KeyEnter && (event.Target == macroNameID || event.Target == macroCountID) {
				state.applyMacroDialog()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if event.Target == macroNameID || event.Target == macroCountID {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.hashDialogOpen {
			if state.hashMode == hashFromText && event.Target == hashInputID {
				return gfx.EventResult{}
			}
			return gfx.EventResult{Handled: true}
		}
		if state.renamePlan != nil || state.pendingTrash != nil {
			return gfx.EventResult{Handled: true}
		}
		if state.filesDialogOpen {
			if event.Key == gfx.KeyEnter && state.filesDialogField(event.Target) {
				if state.filesReplaceMode {
					state.startReplacePreview()
				} else {
					state.startFileSearch()
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		}
		if state.pendingClose >= 0 || state.pendingReload >= 0 || state.replaceConfirmOpen || state.largeReplaceConfirmOpen {
			return gfx.EventResult{Handled: true}
		}
		if isComparePreview(event.Target) {
			if result := state.dispatchShortcut(event); result.Handled {
				return result
			}
			result := gfx.EventResult{Handled: true}
			if event.Key == gfx.KeyEscape || event.Key == gfx.KeyTab {
				result.Focus = state.commandEditorFocusID()
			}
			return result
		}
		if result := state.folderWorkspaceKey(event); result.Handled {
			return result
		}
		if (event.Target == editorID || event.Target == rightEditorID) && event.Modifiers == gfx.ModifierAlt|gfx.ModifierShift {
			pane := paneForTarget(event.Target)
			if state.paneDocument(pane).LargeFile() == nil && state.extendRectangleKey(pane, event) {
				state.activatePane(pane)
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		if res, ok := state.handleSearchHistoryKey(event); ok {
			return res
		}
		if result := state.dispatchShortcut(event); result.Handled {
			return result
		}
		if state.resultsOpen && (event.Target == resultsPaneID || event.Target.Scope() == resultScope) {
			index := state.resultSelected
			handled := true
			switch event.Key {
			case gfx.KeyDown:
				index++
			case gfx.KeyUp:
				if index < 0 {
					index = len(state.fileResults.Matches)
				}
				index--
			case gfx.KeyHome:
				index = 0
			case gfx.KeyEnd:
				index = len(state.fileResults.Matches) - 1
			case gfx.KeyPageDown:
				index += max(1, state.resultVisible)
			case gfx.KeyPageUp:
				index -= max(1, state.resultVisible)
			case gfx.KeyEnter:
				if index >= 0 && state.openFileResult(index) {
					state.resultFocusMode = false
					focus := editorID
					if state.splitEnabled && state.activePane == 1 {
						focus = rightEditorID
					}
					return gfx.EventResult{Handled: true, Repaint: true, Focus: focus}
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			default:
				handled = false
			}
			if handled {
				if len(state.fileResults.Matches) != 0 {
					state.selectFileResult(min(max(0, index), len(state.fileResults.Matches)-1))
				}
				return gfx.EventResult{Handled: true, Repaint: true, Focus: resultsPaneID}
			}
		}
		if res, ok := state.handleSearchFieldOptionChord(event); ok {
			return res
		}
		if state.searchOpen && event.Target == queryID && event.Key == gfx.KeyEnter {
			state.find(event.Modifiers&gfx.ModifierShift != 0)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if event.Target == goToFieldID && event.Key == gfx.KeyEnter {
			state.goToLine()
			return gfx.EventResult{Handled: true, Repaint: true, Focus: state.commandEditorFocusID()}
		}
		if state.incrementOpen && event.Target == incrementQueryID && event.Key == gfx.KeyEnter {
			state.findIncremental(event.Modifiers&gfx.ModifierShift != 0, true)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.logFilter != nil && state.logFilter.open && event.Target == logFilterQueryID && event.Key == gfx.KeyEnter {
			state.runLogFilter()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if result := state.splitKey(event, state.splitWidth); result.Handled {
			return result
		}
		pane := paneForTarget(event.Target)
		if pane < 0 || event.Target != editorID && event.Target != rightEditorID {
			return gfx.EventResult{}
		}
		state.activatePane(pane)
		doc := state.paneDocument(pane)
		if doc.LargeFile() != nil {
			return state.largeKey(doc, event)
		}
		if event.Modifiers == 0 && !event.Release && state.moveMultiSelection(pane, multiMovementForKey(event.Key)) {
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.moveShapedHorizontal(pane, doc, event) {
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if state.isReadOnly(doc) && (event.Key == gfx.KeyLeft || event.Key == gfx.KeyRight) {
			modifiers := event.Modifiers &^ gfx.ModifierShift
			extend := event.Modifiers&gfx.ModifierShift != 0
			switch {
			case modifiers == 0:
				if event.Key == gfx.KeyLeft {
					doc.Editor.MoveLeft(extend)
				} else {
					doc.Editor.MoveRight(extend)
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			case modifiers == gfx.ModifierControl || runtime.GOOS == "darwin" && modifiers == gfx.ModifierAlt:
				doc.Editor.MoveWord(event.Key == gfx.KeyRight, extend)
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		if command, ok := components.CodeEditorCommandForKey(event); event.Key == gfx.KeyTab && ok {
			if state.isReadOnly(doc) {
				state.notice = "Read-only document"
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if event.Modifiers == 0 && state.tryExpandSnippetAtCaret(doc, pane) {
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			state.cancelLiveComposition()
			state.applyCodeCommand(doc, command)
			state.recordMacro(doc, macro.Step{Kind: macro.CodeStep, Code: command})
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		movement, extend := components.TextareaMovementForKey(event.Key, event.Modifiers)
		if movement == components.TextareaMoveNone {
			return gfx.EventResult{}
		}
		value := doc.Editor.String()
		next := state.codeEditorForPane(pane).Move(value, doc.Editor.ByteOffset(doc.Editor.Caret()), movement)
		doc.Editor.MoveTo(doc.Editor.RuneIndex(next), extend)
		if state.macroRecording {
			state.cancelMacroUnsupported("movement")
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	config.OnCloseRequest = func(allow func()) {
		if state.overlayModal() {
			state.notice = state.tr("Finish or cancel the large-file operation before closing", "请先完成或取消大文件操作，再关闭窗口")
			state.invalidator.Invalidate()
			return
		}
		if state.hexView != nil {
			state.closeHexView()
			state.invalidator.Invalidate()
			return
		}
		if state.commandPalette != nil {
			state.closeCommandPalette()
			state.requestEditorCommandFocus()
			return
		}
		if state.nppImport != nil {
			state.closeNPPImportDialog()
			return
		}
		if state.batchConvert != nil {
			state.closeBatchConvertDialog()
			return
		}
		if state.m5 != nil {
			state.closeM5Dialog()
			return
		}
		if state.mapper != nil {
			state.closeShortcutMapper()
			return
		}
		// The pending exit already owns the session snapshot and close callback.
		if state.allowClose != nil {
			return
		}
		if state.saveSessionOptionsOpen {
			state.notice = "Finish or cancel Save Session before closing"
			state.invalidator.Invalidate()
			return
		}
		if state.columnDialogOpen {
			state.notice = "Finish or cancel Column Editor before closing"
			state.invalidator.Invalidate()
			return
		}
		if state.preferencesOpen {
			state.notice = "Close Preferences before exiting"
			state.invalidator.Invalidate()
			return
		}
		if state.localHistoryUI != nil && state.localHistoryUI.open {
			state.notice = state.tr("Close Local History before exiting", "请先关闭本地历史记录窗口后再退出")
			state.invalidator.Invalidate()
			return
		}
		if state.draftTrashUI != nil && state.draftTrashUI.open {
			state.notice = state.tr("Close Closed Drafts before exiting", "请先关闭草稿回收站窗口后再退出")
			state.invalidator.Invalidate()
			return
		}
		if state.timeSliceUI != nil && state.timeSliceUI.open {
			state.notice = state.tr("Close Slice Log by Time Window before exiting", "请先关闭按时间窗截取日志窗口后再退出")
			state.invalidator.Invalidate()
			return
		}
		if state.clipboardRingUI != nil && state.clipboardRingUI.open {
			state.notice = state.tr("Close Clipboard History before exiting", "请先关闭剪贴板历史窗口后再退出")
			state.invalidator.Invalidate()
			return
		}
		if state.snippetsUI != nil && state.snippetsUI.open {
			state.notice = state.tr("Close Code Snippets before exiting", "请先关闭代码片段库后再退出")
			state.invalidator.Invalidate()
			return
		}
		if state.runDialogOpen {
			state.notice = "Finish or cancel Run before closing"
			state.invalidator.Invalidate()
			return
		}
		if state.renameDoc != nil || state.renamePlan != nil {
			state.notice = "Finish or cancel Rename before closing"
			state.invalidator.Invalidate()
			return
		}
		if state.pendingTrash != nil {
			state.notice = "Finish or cancel Move to Recycle Bin before closing"
			state.invalidator.Invalidate()
			return
		}
		if state.batchActive {
			state.notice = "Finish or cancel the batch close before exiting"
			state.invalidator.Invalidate()
			return
		}
		if state.pendingReload >= 0 {
			state.notice = "Finish or cancel Reload from Disk before closing"
			state.invalidator.Invalidate()
			return
		}
		if state.replaceConfirmOpen {
			state.notice = "Finish or cancel Replace in Files before closing"
			state.invalidator.Invalidate()
			return
		}
		if state.largeReplaceConfirmOpen {
			state.notice = "Finish or cancel large file replacement before closing"
			state.invalidator.Invalidate()
			return
		}
		state.closingDocs = append(state.closingDocs[:0], state.space.Documents...)
		state.closingTabSettings = nil
		state.closingActive = state.space.Current()
		state.closingPaneDocs, state.closingSplit = state.paneDocs, state.splitEnabled
		state.closingActivePane, state.closingDivider = state.activePane, state.splitRatio
		state.closingOwners = make(map[*document.Document]int, len(state.paneOwner))
		for doc, pane := range state.paneOwner {
			state.closingOwners[doc] = pane
		}
		state.continueWindowClose(allow)
	}
	config.OnWake = func() {
		state.consumeOverlaySave()
		state.observeOverlayJournalErrors()
		if state.overlayModal() {
			return
		}
		state.consumeHexSearch()
		state.consumeNPPImportJob()
		// Keep the target snapshot stable until its writes and UI handoff complete.
		// Pending watcher/search notifications are consumed on the next wake.
		if dialog := state.nppImport; dialog != nil && dialog.job != nil && dialog.job.applying {
			return
		}
		state.consumeScheduledUpdate()
		state.consumePaletteIndex()
		state.consumeBatchJob()
		state.consumeFileSearch()
		state.consumeLargeSearch()
		state.consumeLogFilter()
		state.consumeTimeSlice()
		state.consumeExtensionResult()
		state.consumeLargeEnd()
		state.consumeLargeCopy()
		state.consumeLargeReplace()
		state.consumeFolderChanges()
		state.consumeMonitorChanges()
		state.consumeExternalChanges()
		state.observeRecoveryError()
		state.consumeUpdate()
	}
	config.OnClosed = func() {
		if state.globalHotkeyHandle != nil {
			_ = state.globalHotkeyHandle.Close()
			state.globalHotkeyHandle = nil
		}
		if state.unregisterCrashHook != nil {
			state.unregisterCrashHook()
			state.unregisterCrashHook = nil
		}
		state.cancelLogFilterJob()
		state.cancelTimeSliceJob()
		state.closeExtensionsRuntime()
		state.shutdownOverlayJournals()
		closingSave := state.largeSave
		state.largeSave, state.overlayEnableDoc = nil, nil
		if closingSave != nil {
			closingSave.cancel()
			crashguard.Go(func() {
				<-closingSave.done
				_ = closingSave.doc.FinishOverlaySave(closingSave.work)
				_ = closingSave.doc.Close()
			})
		}
		if state.hexView != nil {
			state.hexView.dispose()
			state.hexView = nil
		}
		if dialog := state.nppImport; dialog != nil && dialog.job != nil {
			job := dialog.job
			state.nppImport = nil
			crashguard.Go(func() {
				<-job.done
				if job.reply.writer != nil {
					job.reply.writer.close()
				}
			})
		}
		state.closeCommandPalette()
		if dialog := state.batchConvert; dialog != nil && dialog.job != nil {
			dialog.job.cancel()
		}
		state.closeUpdates()
		state.cleanupAllCompressedArchives()
		state.cleanupMergedLogTemps()
		state.unwatchAppearance()
		state.nativeThemeChoice = ""
		state.cancelFileSearch()
		state.cancelLargeSearch()
		state.cancelLargeEnd()
		state.cancelLargeCopy()
		if state.largeReplace != nil && state.largeReplace.cancel != nil {
			state.largeReplace.cancel()
		}
		state.stopFolderWatching()
		state.stopAllMonitors()
		if watcher := state.externalWatcher; watcher != nil {
			state.externalWatcher = nil
			closeFileWatcher(watcher.close)
		}
		clear(state.externalBindings)
		clear(state.externalChanges)
		for _, doc := range state.space.Documents {
			if closingSave != nil && closingSave.doc == doc {
				continue
			}
			_ = doc.Close()
		}
		if state.recoveryWriter != nil {
			state.recoveryWriter.Wait()
		}
	}
	return config
}
