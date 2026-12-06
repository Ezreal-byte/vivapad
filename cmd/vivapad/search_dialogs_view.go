package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
	"vivapad/internal/syntax"
)

var (
	filesHeaderCloseID    = tree.ID(page, "files-header-close")
	findNewlineBtnID      = tree.ID(page, "find-insert-newline")
	replaceNewlineBtnID   = tree.ID(page, "replace-insert-newline")
	replaceFileCheckScope = tree.Sub(page, tree.Name("replace-file-checks"))
	bottomDockTabScope    = tree.Sub(page, tree.Name("bottom-dock-tabs"))
)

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
	showNLBtn := width >= 780
	extraBtnsW := float32(0)
	if showNLBtn {
		extraBtnsW = 24
	}
	fieldWidth := min(330, max(150, width-404-extraBtnsW))
	fieldTheme := state.uiTheme()
	fieldTheme.Metrics.ControlHeight, fieldTheme.Metrics.FontSizeM, fieldTheme.Metrics.RadiusControl = 26, 12, 6
	fieldTheme.Border, fieldTheme.Ring = surface.btnBorder, palette.accent
	fieldTheme.Background, fieldTheme.Foreground = palette.inputBackground, palette.text
	paintField := func(id, histID, nlID gfx.ID, histKind searchPopoverKind, editor *text.Editor, row float32, label, histHint string) {
		label = state.preferenceText(label)
		state.interfaceLabel(canvas, label, gfx.Rect{X: 14, Y: y + row, Width: 56, Height: 26}, palette.text, 12)
		components.PaintInput(canvas, fieldTheme, gfx.Rect{X: 70, Y: y + row, Width: fieldWidth, Height: 25}, components.InputSnapshot{
			ID: id, Label: label, Value: editor.String(), PlatformEditing: canvas.Focused() == id,
		})
		hx := 72 + fieldWidth
		if showNLBtn {
			nlRect := gfx.Rect{X: hx, Y: y + row, Width: 22, Height: 25}
			bg := surface.btnBg
			if canvas.Hovered() == nlID {
				bg = surface.btnHoverBg
			}
			canvas.RoundedBorder(nlRect, 5, 1, surface.btnBorder, bg)
			canvas.LabelCenter("↵", nlRect, gfx.TextStyle{Size: 11, Color: palette.muted})
			nlHint := state.tr("Insert newline (multi-line search)", "插入换行符（多行查找替换）")
			canvas.HitWithOptions(nlID, nlRect, nlHint, gfx.HitOptions{Role: gfx.RoleButton, Hint: nlHint, SkipFocus: true})
			if canvas.Clicked(nlID) {
				editor.Insert("\n")
				if id == queryID && state.searchOpen {
					state.livePreviewFindMatch()
				}
				canvas.RequestFocus(id)
			}
			hx += 24
		}
		state.paintSearchHistoryButton(canvas, histID, histKind, gfx.Rect{X: hx, Y: y + row, Width: 22, Height: 25}, histHint)
	}
	paintField(queryID, findHistoryBtnID, findNewlineBtnID, searchPopoverFindHistory, state.query, 7, "Find:", state.tr("Find History", "查找历史"))
	paintField(replacementID, replaceHistoryBtnID, replaceNewlineBtnID, searchPopoverReplaceHistory, state.replacement, 35, "Replace:", state.tr("Replace History", "替换历史"))
	if state.searchFocusPending {
		canvas.RequestFocus(queryID)
		state.searchFocusPending = false
	}
	x := 100 + fieldWidth + extraBtnsW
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
	if searchAction(findNextID, "Next", 7, 64, true) {
		state.find(false)
	}
	if searchAction(findPreviousID, "Previous", 7, 74, false) {
		state.find(true)
	}
	if searchAction(findAllCurrentID, "Find All", 7, 72, false) {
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
			badgeBounds := gfx.Rect{X: x + 6, Y: y + 9, Width: badgeWidth, Height: 21}
			canvas.RoundedBorder(badgeBounds, 4, 1, palette.chromeLine, palette.toolbar)
			canvas.LabelCenter(canvas.FitLine(countText, 11, gfx.WeightRegular, badgeWidth-8), badgeBounds, gfx.TextStyle{Size: 11, Color: countColor})
		}
	}
	x = 100 + fieldWidth + extraBtnsW
	if searchAction(replaceID, "Replace", 35, 70, false) {
		state.recordFindHistory(state.query.String())
		state.recordReplaceHistory(state.replacement.String())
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
	if searchAction(replaceAllID, "Replace All", 35, 87, false) {
		state.recordFindHistory(state.query.String())
		state.recordReplaceHistory(state.replacement.String())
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
	if searchAction(replaceOpenID, "Replace Open", 35, 88, false) {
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
		box := gfx.Rect{X: option.x, Y: y + 67, Width: 14, Height: 14}
		state.paintModernCheckbox(canvas, palette, box, *option.checked)
		state.interfaceLabel(canvas, label, gfx.Rect{X: option.x + 20, Y: y + 63, Width: option.span - 20, Height: 22}, palette.text, 11)
		canvas.HitWithOptions(option.id, gfx.Rect{X: option.x, Y: y + 63, Width: option.span, Height: 22}, label, gfx.HitOptions{Role: gfx.RoleCheckbox, Checked: *option.checked})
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
	surface := state.settingsColors()
	canvas.SetEscapeTarget(filesCancelID)
	canvas.PushLayer(5)
	// Backdrop-free non-blocking sheet: keep live code editor fully visible without darkening!
	canvas.HitWithOptions(filesBackdropID, gfx.Rect{Width: size.Width, Height: size.Height}, state.preferenceText("Find in Files dialog"), gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	canvas.PushLayer(6)
	width, height, shift := min(560, size.Width-32), float32(346), float32(0)
	if size.Width >= 920 {
		width = min(640, size.Width-32)
	} else if size.Width < 700 {
		width = min(608, size.Width-16)
	}
	title := "Find in Files"
	if state.filesReplaceMode {
		height, shift, title = 384, 38, "Replace in Files"
	}
	topChrome := state.menuBarHeight() + toolbarHeight + tabHeight + 10
	x := max(16, size.Width-width-20)
	y := min(max(16, topChrome), max(16, size.Height-height-36))
	if size.Width < 760 {
		x, y = (size.Width-width)/2, (size.Height-height)/2
	}
	shell := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	canvas.Elevate(shell, 12, gfx.ShadowLG)
	canvas.RoundedBorder(shell, 12, 1, surface.accentBorder, surface.canvas)
	state.settingsLabel(canvas, state.preferenceText(title), gfx.Rect{X: x + 18, Y: y + 12, Width: width - 68, Height: 26}, palette.text, 15, gfx.WeightSemibold)
	if state.paintDialogHeaderClose(canvas, filesHeaderCloseID, gfx.Rect{X: x + width - 42, Y: y + 12, Width: 26, Height: 26}, state.tr("Close", "关闭")) {
		state.cancelFilesDialog()
		canvas.RequestFocus(state.commandEditorFocusID())
		canvas.PopLayer()
		canvas.PopLayer()
		return
	}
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
	button := func(id gfx.ID, label string, bounds gfx.Rect, primary bool) bool {
		label = state.preferenceText(label)
		return state.settingsButton(canvas, id, bounds, label, primary)
	}
	if button(filesBrowseID, "Browse...", gfx.Rect{X: x + width - 96, Y: y + 81 + shift, Width: 78, Height: 26}, false) {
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
		bounds := gfx.Rect{X: x + width - 102, Y: y + 219 + shift, Width: 84, Height: 20}
		canvas.Rounded(bounds, 10, surface.accentSoft)
		canvas.LabelCenter("RE2 Only", bounds, gfx.TextStyle{Size: 10.5, Weight: gfx.WeightSemibold, Color: surface.accent})
		canvas.HitWithOptions(searchEngineBadgeID, bounds, "RE2 Only", gfx.HitOptions{SkipFocus: true, Hint: state.preferenceText("Directory search supports RE2 only")})
	}
	if state.filesSearching {
		state.interfaceLabel(canvas, state.preferenceText("Working..."), gfx.Rect{X: x + 18, Y: y + 304 + shift, Width: 160, Height: 26}, palette.muted, 12)
	} else if state.filesReplaceMode {
		if button(replacePreviewID, "Preview", gfx.Rect{X: x + width - 190, Y: y + 301 + shift, Width: 82, Height: 29}, true) {
			state.startReplacePreview()
		}
	} else if button(filesSearchID, "Find All", gfx.Rect{X: x + width - 190, Y: y + 301, Width: 82, Height: 29}, true) {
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
	if button(filesCancelID, "Cancel", gfx.Rect{X: x + width - 98, Y: y + 301 + shift, Width: 80, Height: 29}, false) {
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
	shownRows := min(6, len(plan.Changes))
	extraNoteH := float32(0)
	if len(plan.Changes) > 6 {
		extraNoteH = 22
	}
	idealH := 138 + float32(shownRows)*26 + extraNoteH
	width, height := min(540, size.Width-32), min(max(204, idealH), min(340, size.Height-32))
	x, y := (size.Width-width)/2, (size.Height-height)/2
	state.paintDialogSurface(canvas, gfx.Rect{X: x, Y: y, Width: width, Height: height})
	selectedFiles, selectedMatches := 0, 0
	for _, ch := range plan.Changes {
		if state.replaceExcluded == nil || !state.replaceExcluded[ch.Path] {
			selectedFiles++
			selectedMatches += ch.Count
		}
	}
	title := fmt.Sprintf("Replace %d matches in %d/%d files?", selectedMatches, selectedFiles, len(plan.Changes))
	if state.chineseUI {
		title = fmt.Sprintf("替换已选 %d/%d 个文件中的 %d 处匹配？", selectedFiles, len(plan.Changes), selectedMatches)
	}
	smallLabel(canvas, title, gfx.Rect{X: x + 20, Y: y + 14, Width: width - 40, Height: 30}, palette.text, 15)
	warning := fmt.Sprintf(state.tr("%d files skipped. Uncheck any file below to exclude it before replacing.", "跳过 %d 个文件。可取消勾选下方任意文件以排除替换。"), plan.FilesSkipped)
	warning = canvas.FitLine(warning, 11, gfx.WeightRegular, width-40)
	smallLabel(canvas, warning, gfx.Rect{X: x + 20, Y: y + 46, Width: width - 40, Height: 22}, palette.muted, 11)
	for index, change := range plan.Changes {
		if index >= 6 {
			break
		}
		checked := state.replaceExcluded == nil || !state.replaceExcluded[change.Path]
		row := gfx.Rect{X: x + 20, Y: y + 76 + float32(index)*26, Width: width - 40, Height: 24}
		cbID := replaceFileCheckScope.At(index)
		box := gfx.Rect{X: row.X, Y: row.Y + 5, Width: 14, Height: 14}
		state.paintModernCheckbox(canvas, palette, box, checked)
		label := fmt.Sprintf(state.tr("%s  (%d replacements)", "%s（替换 %d 处）"), filepath.Base(change.Path), change.Count)
		label = canvas.FitLine(label, 12, gfx.WeightRegular, row.Width-22)
		rowInk := palette.text
		if !checked {
			rowInk = palette.muted
		}
		smallLabel(canvas, label, gfx.Rect{X: row.X + 22, Y: row.Y, Width: row.Width - 22, Height: row.Height}, rowInk, 12)
		if !state.filesApplying {
			canvas.HitWithOptions(cbID, row, label, gfx.HitOptions{Role: gfx.RoleCheckbox, Checked: checked, SkipFocus: true})
			if canvas.Clicked(cbID) {
				if state.replaceExcluded == nil {
					state.replaceExcluded = make(map[string]bool)
				}
				state.replaceExcluded[change.Path] = checked
			}
		}
	}
	if len(plan.Changes) > 6 {
		smallLabel(canvas, fmt.Sprintf(state.tr("and %d more files", "另有 %d 个文件"), len(plan.Changes)-6), gfx.Rect{X: x + 20, Y: y + 76 + float32(shownRows)*26, Width: width - 40, Height: 22}, palette.muted, 11)
	}
	if state.filesApplying {
		smallLabel(canvas, state.preferenceText("Applying changes..."), gfx.Rect{X: x + 20, Y: y + height - 43, Width: 190, Height: 28}, palette.muted, 12)
	} else if state.notice == "Save or close modified tabs before replacing files" ||
		state.notice == "Close tabs opened with another encoding before replacing files" {
		message := canvas.FitLine(state.statusMessage(state.notice), 11, gfx.WeightRegular, width-40)
		smallLabel(canvas, message, gfx.Rect{X: x + 20, Y: y + height - 68, Width: width - 40, Height: 22}, palette.danger, 11)
	}
	if !state.filesApplying {
		confirmLabel := state.preferenceText("Replace Files")
		cancelLabel := state.preferenceText("Cancel")
		confirmBounds := gfx.Rect{X: x + width - 216, Y: y + height - 44, Width: 108, Height: 30}
		cancelBounds := gfx.Rect{X: x + width - 98, Y: y + height - 44, Width: 80, Height: 30}
		if state.settingsButton(canvas, replaceConfirmID, confirmBounds, confirmLabel, selectedFiles > 0) && selectedFiles > 0 {
			state.startReplaceApply()
		}
		if state.settingsButton(canvas, replaceCancelID, cancelBounds, cancelLabel, false) {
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
	exportReserved := state.paintResultsExportButton(canvas, width, y)
	heading = canvas.FitLine(heading, 12, gfx.WeightRegular, max(40, width-48-exportReserved))
	smallLabel(canvas, heading, gfx.Rect{X: 10, Y: y + 1, Width: max(40, width-48-exportReserved), Height: 27}, palette.text, 12)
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
