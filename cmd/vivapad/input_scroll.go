package main

import (
	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
	"vivapad/internal/wheelsmooth"
)

func (state *model) handleScroll(event gfx.ScrollEvent) gfx.EventResult {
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
		if view := state.activeComparison(); view != nil && view.isPreview() {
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
	if state.archiveExplorer.visible && state.activeDock() == "archive" &&
		(event.Target == archivePanelID || event.Target.Scope() == archiveRowScope || event.Target.Scope() == archiveCheckScope) {
		return state.scrollArchivePanel(event)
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
	if state.smoothWheel && (state.application != nil || state.forceSmoothWheel) && !event.Precise && wheelsmooth.IsDiscreteWheel(event.DeltaX, event.DeltaY) {
		linePx := max(float32(16), float32(state.paneFontSize(pane))*1.45)
		targetPx := float32(event.StepY(linePx)) * linePx * 3
		if targetPx != 0 {
			event.DeltaY = state.wheelSmooth[pane].Push(targetPx)
			event.Precise = true
		}
	}
	result := state.codeEditorForPane(pane).Scroll(event)
	state.syncScrollFrom(pane)
	return result
}
