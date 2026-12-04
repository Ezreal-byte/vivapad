package main

import (
	"slices"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/syntax"
)

var (
	prefsResizeLeftID       = tree.ID(page, "preferences-resize-left")
	prefsResizeRightID      = tree.ID(page, "preferences-resize-right")
	prefsResizeTopID        = tree.ID(page, "preferences-resize-top")
	prefsResizeBottomID     = tree.ID(page, "preferences-resize-bottom")
	prefsResizeTopLeftID    = tree.ID(page, "preferences-resize-top-left")
	prefsResizeTopRightID   = tree.ID(page, "preferences-resize-top-right")
	prefsResizeBottomLeftID = tree.ID(page, "preferences-resize-bottom-left")
	prefsResizeCornerID     = tree.ID(page, "preferences-resize-corner")
)

type settingsSurface struct {
	canvas          gfx.Color
	sidebar         gfx.Color
	card            gfx.Color
	tile            gfx.Color
	tileHover       gfx.Color
	border          gfx.Color
	divider         gfx.Color
	navActive       gfx.Color
	navHover        gfx.Color
	navActiveText   gfx.Color
	navIcon         gfx.Color
	navActiveIcon   gfx.Color
	segTrack        gfx.Color
	segTrackBorder  gfx.Color
	segActive       gfx.Color
	segActiveBorder gfx.Color
	segActiveText   gfx.Color
	btnBg           gfx.Color
	btnBorder       gfx.Color
	btnHoverBg      gfx.Color
	btnText         gfx.Color
	primaryBg       gfx.Color
	primaryHoverBg  gfx.Color
	primaryText     gfx.Color
	toggleOn        gfx.Color
	toggleOff       gfx.Color
	brandBg         gfx.Color
	brandText       gfx.Color
}

func (state *model) settingsColors() settingsSurface {
	palette := state.palette()
	if state.renderTheme == syntax.ClassicLight {
		return settingsSurface{
			canvas:          gfx.RGB24(0xf3f4f6),
			sidebar:         gfx.RGB24(0xf8f9fb),
			card:            gfx.RGB24(0xffffff),
			tile:            gfx.RGB24(0xf3f4f6),
			tileHover:       gfx.RGB24(0xe9ecf1),
			border:          gfx.RGB24(0xe5e7eb),
			divider:         gfx.RGB24(0xeff1f4),
			navActive:       gfx.RGB24(0xe5e8ee),
			navHover:        gfx.RGB24(0xedeff3),
			navActiveText:   gfx.RGB24(0x111827),
			navIcon:         gfx.RGB24(0x6b7280),
			navActiveIcon:   gfx.RGB24(0x111827),
			segTrack:        gfx.RGB24(0xebedf0),
			segTrackBorder:  gfx.RGB24(0xe2e5ea),
			segActive:       gfx.RGB24(0xffffff),
			segActiveBorder: gfx.RGB24(0xd8dce3),
			segActiveText:   gfx.RGB24(0x111827),
			btnBg:           gfx.RGB24(0xffffff),
			btnBorder:       gfx.RGB24(0xd5d9e2),
			btnHoverBg:      gfx.RGB24(0xf3f4f6),
			btnText:         gfx.RGB24(0x1f2937),
			primaryBg:       gfx.RGB24(0x18181b),
			primaryHoverBg:  gfx.RGB24(0x27272a),
			primaryText:     gfx.RGB24(0xffffff),
			toggleOn:        gfx.RGB24(0x16a34a),
			toggleOff:       gfx.RGB24(0xd1d5db),
			brandBg:         gfx.RGB24(0x2563eb),
			brandText:       gfx.RGB24(0xffffff),
		}
	}
	return settingsSurface{
		canvas:          palette.editorBackground,
		sidebar:         palette.tabs,
		card:            palette.popup,
		tile:            palette.tab,
		tileHover:       palette.hover,
		border:          palette.border,
		divider:         palette.chromeLine,
		navActive:       palette.selectedRow,
		navHover:        palette.toolbarHover,
		navActiveText:   palette.text,
		navIcon:         palette.muted,
		navActiveIcon:   palette.accent,
		segTrack:        palette.tab,
		segTrackBorder:  palette.border,
		segActive:       palette.popup,
		segActiveBorder: palette.border,
		segActiveText:   palette.text,
		btnBg:           palette.toolbar,
		btnBorder:       palette.border,
		btnHoverBg:      palette.hover,
		btnText:         palette.text,
		primaryBg:       palette.accent,
		primaryHoverBg:  palette.accent,
		primaryText:     gfx.RGB24(0x111827),
		toggleOn:        gfx.RGB24(0x22c55e),
		toggleOff:       palette.border,
		brandBg:         palette.accent,
		brandText:       gfx.RGB24(0x111827),
	}
}

func (state *model) ensurePreferencesSearch() {
	if state.preferencesSearch == nil {
		state.preferencesSearch = text.NewEditor("")
	}
}

func (state *model) preferencesSearchField(id gfx.ID) bool {
	return state.preferencesOpen && id == preferencesSearchID
}

func (state *model) closePreferences() {
	state.preferencesOpen, state.printVariableOpen = false, false
	state.resetPreferencesPending = false
	state.prefsResizeMode = 0
	state.preferencesScrollY = 0
	state.preferencesMaxScroll = 0
	if state.preferencesSearch != nil && state.preferencesSearch.String() != "" {
		state.preferencesSearch = text.NewEditor("")
	}
	state.requestEditorCommandFocus()
}

func (state *model) preferencesDialogSize(viewport gfx.Size) (float32, float32) {
	maxW, maxH := max(0, viewport.Width-32), max(0, viewport.Height-48)
	minW, minH := min(float32(560), maxW), min(float32(360), maxH)
	width := float32(860)
	if state.prefsCustomWidth > 0 {
		width = state.prefsCustomWidth
	}
	height := float32(528)
	if state.prefsCustomHeight > 0 {
		height = state.prefsCustomHeight
	}
	return max(minW, min(width, maxW)), max(minH, min(height, maxH))
}

type preferencesCategory struct {
	id       gfx.ID
	page     int
	icon     gfx.Icon
	group    int
	title    string
	detail   string
	zh       string
	keywords string
}

func preferencesCategories() []preferencesCategory {
	return []preferencesCategory{
		{preferencesGeneralID, preferencesGeneralPage, settingsIcon, 0, "General", "Language, text size, and startup", "语言、文字大小和启动选项", "general language chinese english ui text size tab numbers updates shortcut mapper config reset 通用 语言 中文 英文 界面 字号 序号 更新 快捷键 配置 重置"},
		{preferencesSessionID, preferencesSessionPage, historyIcon, 0, "Session", "Restore session, drafts, and admin cache", "恢复上次会话、草稿与提权保存缓存", "session restore unsaved temp admin cache duration timeout clear 会话 恢复 未保存 临时 提权 缓存 时长"},
		{preferencesEditingID, preferencesEditingPage, codeIcon, 0, "Editing", "Tabs, indentation, and brackets", "制表符、缩进和括号", "editing tab width indent spaces tabs auto bracket detect editorconfig rainbow csv 编辑 制表符 缩进 空格 括号 自动检测"},
		{preferencesViewID, preferencesViewPage, eyeIcon, 0, "View", "Appearance and editor display", "主题和编辑器显示", "view theme light dark monokai font wrap line numbers whitespace eol indent guide zoom 视图 外观 主题 深色 浅色 字体 换行 行号 空白 行尾 缩进 缩放"},
		{preferencesSymbolsID, preferencesSymbolsPage, hashIcon, 0, "Symbols", "Non-printing characters", "不可打印字符", "symbols non-printing npc control unicode eol identity abbreviation codepoint 符号 不可打印 控制字符 码位 缩写"},
		{preferencesPrintID, preferencesPrintPage, printIcon, 1, "Print", "Page layout, colors, and margins", "页面布局、颜色和页边距", "print wysiwyg invert margin mm line numbers form feed 打印 颜色 页边距 行号 换页"},
		{preferencesPrintBandsID, preferencesPrintBandsPage, bookmarkIcon, 1, "Header/Footer", "Page headers, footers, and variables", "页眉、页脚和变量", "header footer left middle right variable path date time 页眉 页脚 变量 路径 日期 时间"},
		{preferencesPrintFontsID, preferencesPrintFontPage, paletteBrushIcon, 1, "Print Fonts", "Header and footer typography", "页眉和页脚的字号与样式", "print font size bold italic typography 打印字体 字号 粗体 斜体"},
		{preferencesAboutID, preferencesAboutPage, infoIcon, 2, "About & Updates", "VivaPad build and software updates", "VivaPad 构建信息和软件更新", "about version build commit platform update channel beta auto check download install links github issues 关于 版本 平台 构建 更新 渠道 下载 安装 反馈"},
	}
}

func (category preferencesCategory) matches(query string) bool {
	if query == "" {
		return true
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{category.title, category.detail, category.zh, category.keywords}, " "))
	for _, token := range strings.Fields(needle) {
		if !strings.Contains(haystack, token) {
			return false
		}
	}
	return true
}

func (state *model) paintPreferencesDialog(canvas *gfx.Canvas, size gfx.Size) {
	palette := state.palette()
	surface := state.settingsColors()
	escape := preferencesCloseID
	if state.resetPreferencesPending {
		escape = cancelResetPreferencesID
	}
	canvas.SetEscapeTarget(escape)
	canvas.PushLayer(3)
	viewport := gfx.Rect{Width: size.Width, Height: size.Height}
	canvas.Fill(viewport, gfx.RGBA(0, 0, 0, 0.30))
	canvas.HitWithOptions(dialogBackdropID, viewport, "Preferences dialog", gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	canvas.PushLayer(4)

	width, height := state.preferencesDialogSize(size)
	x, y := (size.Width-width)/2, (size.Height-height)/2
	shell := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	canvas.Elevate(shell, 12, gfx.ShadowLG)
	canvas.RoundedBorder(shell, 12, 1, surface.border, surface.canvas)

	sidebar := min(float32(204), max(float32(180), width*.27))
	if width < 700 {
		sidebar = min(float32(166), width*.273)
	}
	canvas.Clip(gfx.Rect{X: x + 1, Y: y + 1, Width: sidebar - 1, Height: height - 2})
	canvas.Rounded(shell.Inset(gfx.All(1)), 11, surface.sidebar)
	canvas.Unclip()
	canvas.Fill(gfx.Rect{X: x + sidebar, Y: y + 1, Width: 1, Height: height - 2}, surface.border)

	state.settingsLabel(canvas, state.tr("Settings", "设置"), gfx.Rect{X: x + 18, Y: y + 14, Width: sidebar - 32, Height: 28}, palette.text, 15, gfx.WeightSemibold)

	showSearch := height >= 440 && sidebar >= 164
	navTop := y + 48
	query := ""
	if showSearch {
		state.ensurePreferencesSearch()
		searchRect := gfx.Rect{X: x + 12, Y: y + 46, Width: sidebar - 24, Height: 30}
		searchBorder := surface.border
		if canvas.Focused() == preferencesSearchID {
			searchBorder = palette.accent
		}
		canvas.RoundedBorder(searchRect, 7, 1, searchBorder, surface.card)
		canvas.DrawIcon(searchIcon, gfx.Rect{X: searchRect.X + 9, Y: searchRect.Y + 8, Width: 13, Height: 13}, palette.muted)
		innerSearch := gfx.Rect{X: searchRect.X + 20, Y: searchRect.Y + 1, Width: searchRect.Width - 22, Height: searchRect.Height - 2}
		inputTheme := state.uiTheme()
		inputTheme.Metrics.ControlHeight, inputTheme.Metrics.FontSizeM, inputTheme.Metrics.RadiusControl = innerSearch.Height, state.interfaceSize(11), 6
		inputTheme.Border, inputTheme.Ring = gfx.Color{}, gfx.Color{}
		inputTheme.Background, inputTheme.Foreground = surface.card, palette.text
		inputTheme.MutedForeground = palette.muted
		components.PaintInput(canvas, inputTheme, innerSearch, components.InputSnapshot{
			ID:              preferencesSearchID,
			Label:           state.tr("Search settings", "搜索设置"),
			Placeholder:     state.tr("Search settings", "搜索设置"),
			Value:           canvas.FitLine(state.preferencesSearch.String(), state.interfaceSize(11), gfx.WeightRegular, innerSearch.Width-18),
			PlatformEditing: canvas.Focused() == preferencesSearchID,
		})
		query = state.preferencesSearch.String()
		navTop = y + 86
	} else if state.preferencesSearch != nil {
		query = state.preferencesSearch.String()
	}

	allCategories := preferencesCategories()
	filtered := make([]preferencesCategory, 0, len(allCategories))
	for _, cat := range allCategories {
		if cat.matches(query) {
			filtered = append(filtered, cat)
		}
	}
	if len(filtered) == 0 {
		state.interfaceLabel(canvas, state.tr("No matching settings", "无匹配设置项"), gfx.Rect{X: x + 16, Y: navTop + 8, Width: sidebar - 32, Height: 24}, palette.muted, 11)
	}

	active := allCategories[0]
	for _, cat := range allCategories {
		if cat.page == state.preferencesPage {
			active = cat
			break
		}
	}
	if len(filtered) > 0 {
		foundActive := false
		for _, cat := range filtered {
			if cat.page == state.preferencesPage {
				active = cat
				foundActive = true
				break
			}
		}
		if !foundActive && query != "" {
			active = filtered[0]
			state.preferencesPage = active.page
		}
	}

	showGroupDividers := height >= 440 && strings.TrimSpace(query) == ""
	dividerCount := 0
	if showGroupDividers {
		dividerCount = 2
	}
	navAvail := max(0, y+height-12-navTop-float32(dividerCount)*11)
	count := max(1, len(filtered))
	navHeight := min(float32(32), max(0, (navAvail-float32(count-1)*3)/float32(count)))
	compactNav := height < 440 || sidebar < 185
	iconSize := min(float32(14), max(11, navHeight-10))
	navTextSize := float32(12.5)
	if compactNav {
		iconSize = min(float32(12), iconSize)
		navTextSize = 11.5
	}
	navY := navTop
	prevGroup := -1
	for _, category := range filtered {
		if showGroupDividers && prevGroup >= 0 && category.group != prevGroup {
			canvas.Fill(gfx.Rect{X: x + 18, Y: navY + 4, Width: sidebar - 36, Height: 1}, surface.divider)
			navY += 10
		}
		prevGroup = category.group
		bounds := gfx.Rect{X: x + 10, Y: navY, Width: sidebar - 20, Height: navHeight}
		navY += navHeight + 3
		selected := state.preferencesPage == category.page
		ink, iconInk, weight := palette.text, surface.navIcon, gfx.WeightRegular
		if selected {
			active = category
			ink, iconInk, weight = surface.navActiveText, surface.navActiveIcon, gfx.WeightSemibold
			canvas.Rounded(bounds, 7, surface.navActive)
		} else if canvas.Hovered() == category.id {
			canvas.Rounded(bounds, 7, surface.navHover)
		}
		if canvas.FocusVisible() == category.id {
			canvas.RoundedBorder(bounds, 7, 1, palette.accent, gfx.Color{})
		}
		iconLeft := float32(10)
		textGap := float32(8)
		rightInset := float32(10)
		if compactNav {
			iconLeft, textGap, rightInset = 7, 6, 4
		}
		iconRect := gfx.Rect{X: bounds.X + iconLeft, Y: bounds.Y + (bounds.Height-iconSize)/2, Width: iconSize, Height: iconSize}
		canvas.DrawIcon(category.icon, iconRect, iconInk)
		label := state.preferenceText(category.title)
		labelRect := gfx.Rect{X: iconRect.X + iconRect.Width + textGap, Y: bounds.Y, Width: max(12, bounds.X+bounds.Width-iconRect.X-iconRect.Width-textGap-rightInset), Height: bounds.Height}
		state.settingsLabel(canvas, label, labelRect, ink, navTextSize, weight)
		canvas.HitWithOptions(category.id, bounds, label, gfx.HitOptions{Role: gfx.RoleTab, Selected: selected})
	}
	for _, category := range filtered {
		if canvas.Clicked(category.id) {
			state.preferencesPage, active = category.page, category
			state.resetPreferencesPending, state.printVariableOpen = false, false
			state.preferencesNotice = ""
			state.preferencesScrollY = 0
		}
	}

	// Right reading column: centered cleanly on wide screens.
	paneX := x + sidebar + 1
	paneW := width - sidebar - 2
	horizPad := float32(18)
	if paneW >= 540 {
		horizPad = 26
	}
	maxColW := float32(660)
	contentWidth := min(maxColW, max(100, paneW-horizPad*2))
	contentX := paneX + (paneW-contentWidth)/2

	compactHeader := height < 440
	headerHeight := float32(74)
	if compactHeader {
		headerHeight = 54
	}
	footerHeight := float32(46)
	footerY := y + height - footerHeight
	if compactHeader {
		state.settingsLabel(canvas, state.preferenceText(active.title), gfx.Rect{X: contentX, Y: y + 10, Width: contentWidth, Height: 22}, palette.text, 16, gfx.WeightSemibold)
		state.interfaceLabel(canvas, state.tr(active.detail, active.zh), gfx.Rect{X: contentX, Y: y + 32, Width: contentWidth, Height: 18}, palette.muted, 11)
	} else {
		state.settingsLabel(canvas, state.preferenceText(active.title), gfx.Rect{X: contentX, Y: y + 18, Width: contentWidth, Height: 26}, palette.text, 19, gfx.WeightSemibold)
		state.interfaceLabel(canvas, state.tr(active.detail, active.zh), gfx.Rect{X: contentX, Y: y + 46, Width: contentWidth, Height: 19}, palette.muted, 12)
	}
	body := gfx.Rect{X: contentX, Y: y + headerHeight, Width: contentWidth, Height: footerY - (y + headerHeight) - 10}
	rowHeight := min(float32(44), max(0, (body.Height-12)/7))
	state.preferencesMaxScroll = 0
	canvas.Clip(body)
	switch active.page {
	case preferencesEditingPage:
		state.paintEditingPreferences(canvas, body, rowHeight)
	case preferencesViewPage:
		state.paintViewPreferences(canvas, body, rowHeight)
	case preferencesPrintPage:
		state.paintPrintPreferences(canvas, body, rowHeight)
	case preferencesPrintBandsPage:
		state.paintPrintBandsPreferences(canvas, body, rowHeight)
	case preferencesPrintFontPage:
		state.paintPrintFontPreferences(canvas, body, rowHeight)
	case preferencesSymbolsPage:
		state.paintSymbolPreferences(canvas, body, rowHeight)
	case preferencesGeneralPage:
		state.paintGeneralPreferences(canvas, body, rowHeight)
	case preferencesSessionPage:
		state.paintSessionPreferences(canvas, body, rowHeight)
	case preferencesAboutPage:
		state.paintUpdatePreferences(canvas, body)
	}
	canvas.Unclip()

	canvas.Fill(gfx.Rect{X: x + sidebar + 1, Y: footerY, Width: width - sidebar - 2, Height: 1}, surface.border)
	footer := gfx.Rect{X: contentX, Y: footerY, Width: contentWidth, Height: footerHeight}
	closeBounds := settingsControl(footer, 82, 29)
	footer.Width -= closeBounds.Width + 12
	state.interfaceLabel(canvas, state.preferencesNotice, footer, palette.muted, 11)
	if state.settingsButton(canvas, preferencesCloseID, closeBounds, state.tr("Close", "关闭"), false) {
		state.closePreferences()
	}
	state.paintPreferencesResizeHandles(canvas, shell)
	canvas.PopLayer()
	canvas.PopLayer()
}

func (state *model) paintPreferencesResizeHandles(canvas *gfx.Canvas, shell gfx.Rect) {
	palette := state.palette()
	topLeft := gfx.Rect{X: shell.X - 9, Y: shell.Y - 9, Width: 18, Height: 18}
	topRight := gfx.Rect{X: shell.X + shell.Width - 9, Y: shell.Y - 9, Width: 18, Height: 18}
	bottomLeft := gfx.Rect{X: shell.X - 9, Y: shell.Y + shell.Height - 9, Width: 18, Height: 18}
	bottomRight := gfx.Rect{X: shell.X + shell.Width - 9, Y: shell.Y + shell.Height - 9, Width: 18, Height: 18}
	left := gfx.Rect{X: shell.X - 6, Y: shell.Y + 9, Width: 12, Height: max(0, shell.Height-18)}
	right := gfx.Rect{X: shell.X + shell.Width - 6, Y: shell.Y + 9, Width: 12, Height: max(0, shell.Height-18)}
	top := gfx.Rect{X: shell.X + 9, Y: shell.Y - 6, Width: max(0, shell.Width-18), Height: 12}
	bottom := gfx.Rect{X: shell.X + 9, Y: shell.Y + shell.Height - 6, Width: max(0, shell.Width-18), Height: 12}
	gripColor := palette.muted
	if canvas.Hovered() == prefsResizeCornerID || state.prefsResizeMode == 3 {
		gripColor = palette.accent
	}
	for _, pt := range [][2]float32{{6, 6}, {10, 6}, {6, 10}} {
		canvas.Rounded(gfx.Rect{X: shell.X + shell.Width - pt[0], Y: shell.Y + shell.Height - pt[1], Width: 2, Height: 2}, 1, gripColor)
	}
	resizeW := state.tr("Resize preferences width", "调整偏好设置宽度")
	resizeH := state.tr("Resize preferences height", "调整偏好设置高度")
	resizeDiag := state.tr("Resize preferences dialog", "调整偏好设置窗口大小")
	canvas.HitWithOptions(prefsResizeLeftID, left, resizeW, gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeHorizontal, SkipFocus: true})
	canvas.HitWithOptions(prefsResizeRightID, right, resizeW, gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeHorizontal, SkipFocus: true})
	canvas.HitWithOptions(prefsResizeTopID, top, resizeH, gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeVertical, SkipFocus: true})
	canvas.HitWithOptions(prefsResizeBottomID, bottom, resizeH, gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeVertical, SkipFocus: true})
	canvas.HitWithOptions(prefsResizeTopLeftID, topLeft, resizeDiag, gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeNWSE, SkipFocus: true})
	canvas.HitWithOptions(prefsResizeTopRightID, topRight, resizeDiag, gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeNESW, SkipFocus: true})
	canvas.HitWithOptions(prefsResizeBottomLeftID, bottomLeft, resizeDiag, gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeNESW, SkipFocus: true})
	canvas.HitWithOptions(prefsResizeCornerID, bottomRight, resizeDiag, gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeNWSE, SkipFocus: true})
}

type settingsCard struct {
	bounds gfx.Rect
	line   gfx.Color
}

const settingsCardGap = 12

func (state *model) settingsSectionHeading(canvas *gfx.Canvas, bounds gfx.Rect, label string) float32 {
	if label == "" {
		return 0
	}
	palette := state.palette()
	state.settingsLabel(canvas, label, gfx.Rect{X: bounds.X + 2, Y: bounds.Y, Width: bounds.Width - 4, Height: 20}, palette.muted, 11.5, gfx.WeightSemibold)
	return 22
}

func (state *model) settingsCard(canvas *gfx.Canvas, bounds gfx.Rect, height float32) settingsCard {
	bounds.Height = height
	surface := state.settingsColors()
	if state.renderTheme == syntax.ClassicLight {
		canvas.Elevate(bounds, 10, gfx.ShadowXS)
	}
	canvas.RoundedBorder(bounds, 10, 1, surface.border, surface.card)
	return settingsCard{bounds: bounds, line: surface.divider}
}

func (card settingsCard) row(canvas *gfx.Canvas, top, height float32) gfx.Rect {
	pad := float32(16)
	if card.bounds.Width < 400 {
		pad = 12
	}
	row := gfx.Rect{X: card.bounds.X + pad, Y: card.bounds.Y + top, Width: max(20, card.bounds.Width-pad*2), Height: height}
	if top > 0 {
		canvas.Fill(gfx.Rect{X: row.X, Y: row.Y, Width: row.Width, Height: 1}, card.line)
	}
	return row
}

func settingsControl(row gfx.Rect, width, height float32) gfx.Rect {
	width = min(width, row.Width)
	return gfx.Rect{X: row.X + row.Width - width, Y: row.Y + (row.Height-height)/2, Width: width, Height: height}
}

func (state *model) settingsLabel(canvas *gfx.Canvas, label string, bounds gfx.Rect, ink gfx.Color, size, weight float32) {
	size = state.interfaceSize(size)
	canvas.Label(canvas.FitLine(label, size, weight, bounds.Width), bounds, gfx.TextStyle{Color: ink, Size: size, Weight: weight})
}

func (state *model) settingsRowLabel(canvas *gfx.Canvas, label string, row, control gfx.Rect) {
	row.Width = max(20, control.X-row.X-10)
	state.settingsLabel(canvas, label, row, state.palette().text, 13, gfx.WeightMedium)
}

func (state *model) settingsRowTitleSubtitle(canvas *gfx.Canvas, title, subtitle string, row, control gfx.Rect) {
	textWidth := max(20, control.X-row.X-10)
	if subtitle == "" || row.Height < 46 {
		state.settingsLabel(canvas, title, gfx.Rect{X: row.X, Y: row.Y, Width: textWidth, Height: row.Height}, state.palette().text, 13, gfx.WeightMedium)
		return
	}
	palette := state.palette()
	top := row.Y + max(4, (row.Height-34)/2)
	state.settingsLabel(canvas, title, gfx.Rect{X: row.X, Y: top, Width: textWidth, Height: 19}, palette.text, 13, gfx.WeightMedium)
	state.interfaceLabel(canvas, subtitle, gfx.Rect{X: row.X, Y: top + 19, Width: textWidth, Height: 15}, palette.muted, 11)
}

func (state *model) paintEditingPreferences(canvas *gfx.Canvas, body gfx.Rect, height float32) {
	spacious := body.Height >= 380 && body.Width >= 460
	if spacious {
		h1 := min(float32(44), (body.Height-44-settingsCardGap)/7)
		headingH := state.settingsSectionHeading(canvas, body, state.tr("Indentation & Tabs", "缩进与制表符"))
		body.Y += headingH
		card := state.settingsCard(canvas, body, h1*4)
		widths := []int{2, 4, 8}
		widthLabels := []string{"2", "4", "8"}
		widthHits := []string{"Tab width: 2", "Tab width: 4", "Tab width: 8"}
		if state.chineseUI {
			widthHits = widthLabels
		}
		if index := state.settingsSegments(canvas, card.row(canvas, 0, h1), state.preferenceText("Tab width"), preferencesTabScope, widthLabels, widthHits, slices.Index(widths, state.tabWidth)); index >= 0 {
			state.command("Tab Width: " + widthLabels[index])
		}
		indentLabels := []string{"Language", "Tabs", "Spaces"}
		indentHits := []string{"Indent: Language", "Indent: Tabs", "Indent: Spaces"}
		if state.chineseUI {
			indentHits = state.settingsTranslations(indentLabels)
		}
		if index := state.settingsSegments(canvas, card.row(canvas, h1, h1), state.preferenceText("Indent using"), preferencesIndentScope,
			state.settingsTranslations(indentLabels), indentHits, slices.Index([]string{"language", "tabs", "spaces"}, state.indentMode)); index >= 0 {
			state.command([]string{"Indent: Language Default", "Indent: Tabs", "Indent: Spaces"}[index])
		}
		state.preferenceToggle(canvas, preferencesAutoIndentID, card.row(canvas, h1*2, h1), "Auto Indent", state.autoIndent, "Auto Indent")
		state.preferenceToggle(canvas, preferencesPairBracketsID, card.row(canvas, h1*3, h1), "Pair Brackets", state.autoClose, "Pair Brackets")

		body.Y += h1*4 + settingsCardGap
		headingH = state.settingsSectionHeading(canvas, body, state.tr("Language & File Intelligence", "语法检测与智能辅助"))
		body.Y += headingH
		card2 := state.settingsCard(canvas, body, h1*3)
		if state.paintPreferenceToggle(canvas, preferencesAutoDetectID, card2.row(canvas, 0, h1), state.preferenceText("Auto-detect new tab syntax"), state.preferenceText("Auto-detect new tab syntax"), state.autoDetectLanguage) {
			state.autoDetectLanguage = !state.autoDetectLanguage
			state.saveGeneralPreferences()
		}
		if state.paintPreferenceToggle(canvas, preferencesEditorConfigID, card2.row(canvas, h1, h1), state.preferenceText("Follow .editorconfig"), state.preferenceText("Follow .editorconfig"), state.editorConfigEnabled) {
			state.editorConfigEnabled = !state.editorConfigEnabled
			state.saveGeneralPreferences()
		}
		if state.paintPreferenceToggle(canvas, preferencesRainbowCSVID, card2.row(canvas, h1*2, h1), state.preferenceText("Rainbow CSV columns"), state.preferenceText("Rainbow CSV columns"), state.rainbowCSV) {
			state.rainbowCSV = !state.rainbowCSV
			state.saveGeneralPreferences()
		}
		return
	}

	card := state.settingsCard(canvas, body, height*7)
	widths := []int{2, 4, 8}
	widthLabels := []string{"2", "4", "8"}
	widthHits := []string{"Tab width: 2", "Tab width: 4", "Tab width: 8"}
	if state.chineseUI {
		widthHits = widthLabels
	}
	if index := state.settingsSegments(canvas, card.row(canvas, 0, height), state.preferenceText("Tab width"), preferencesTabScope, widthLabels, widthHits, slices.Index(widths, state.tabWidth)); index >= 0 {
		state.command("Tab Width: " + widthLabels[index])
	}
	indentLabels := []string{"Language", "Tabs", "Spaces"}
	indentHits := []string{"Indent: Language", "Indent: Tabs", "Indent: Spaces"}
	if state.chineseUI {
		indentHits = state.settingsTranslations(indentLabels)
	}
	if index := state.settingsSegments(canvas, card.row(canvas, height, height), state.preferenceText("Indent using"), preferencesIndentScope,
		state.settingsTranslations(indentLabels), indentHits, slices.Index([]string{"language", "tabs", "spaces"}, state.indentMode)); index >= 0 {
		state.command([]string{"Indent: Language Default", "Indent: Tabs", "Indent: Spaces"}[index])
	}
	state.preferenceToggle(canvas, preferencesAutoIndentID, card.row(canvas, height*2, height), "Auto Indent", state.autoIndent, "Auto Indent")
	state.preferenceToggle(canvas, preferencesPairBracketsID, card.row(canvas, height*3, height), "Pair Brackets", state.autoClose, "Pair Brackets")
	if state.paintPreferenceToggle(canvas, preferencesAutoDetectID, card.row(canvas, height*4, height), state.preferenceText("Auto-detect new tab syntax"), state.preferenceText("Auto-detect new tab syntax"), state.autoDetectLanguage) {
		state.autoDetectLanguage = !state.autoDetectLanguage
		state.saveGeneralPreferences()
	}
	if state.paintPreferenceToggle(canvas, preferencesEditorConfigID, card.row(canvas, height*5, height), state.preferenceText("Follow .editorconfig"), state.preferenceText("Follow .editorconfig"), state.editorConfigEnabled) {
		state.editorConfigEnabled = !state.editorConfigEnabled
		state.saveGeneralPreferences()
	}
	if state.paintPreferenceToggle(canvas, preferencesRainbowCSVID, card.row(canvas, height*6, height), state.preferenceText("Rainbow CSV columns"), state.preferenceText("Rainbow CSV columns"), state.rainbowCSV) {
		state.rainbowCSV = !state.rainbowCSV
		state.saveGeneralPreferences()
	}
}

func (state *model) paintLiveEditorPreview(canvas *gfx.Canvas, bounds gfx.Rect) {
	palette := state.palette()
	surface := state.settingsColors()
	if state.renderTheme == syntax.ClassicLight {
		canvas.Elevate(bounds, 10, gfx.ShadowXS)
	}
	canvas.RoundedBorder(bounds, 10, 1, surface.border, palette.editorBackground)

	headerH := float32(23)
	canvas.Clip(bounds.Inset(gfx.All(1)))
	canvas.Fill(gfx.Rect{X: bounds.X + 1, Y: bounds.Y + 1, Width: bounds.Width - 2, Height: headerH}, palette.tabs)
	canvas.Fill(gfx.Rect{X: bounds.X + 1, Y: bounds.Y + headerH, Width: bounds.Width - 2, Height: 1}, palette.chromeLine)
	canvas.Unclip()

	canvas.DrawIcon(fileIcon, gfx.Rect{X: bounds.X + 12, Y: bounds.Y + 5, Width: 13, Height: 13}, palette.muted)
	smallLabel(canvas, "main.go", gfx.Rect{X: bounds.X + 30, Y: bounds.Y + 2, Width: 90, Height: headerH}, palette.text, 11)

	activeThemeLabel := state.preferenceText("Classic Light")
	for _, option := range themeOptions {
		if state.themeChoice.Normalized() == option.choice {
			activeThemeLabel = state.preferenceText(option.label)
			break
		}
	}
	badgeW := canvas.TextWidthWeight(activeThemeLabel, 10.5, gfx.WeightMedium) + 14
	badgeRect := gfx.Rect{X: bounds.X + bounds.Width - badgeW - 10, Y: bounds.Y + 4, Width: badgeW, Height: 16}
	canvas.RoundedBorder(badgeRect, 8, 1, palette.border, palette.popup)
	canvas.LabelCenter(activeThemeLabel, badgeRect, gfx.TextStyle{Size: 10, Color: palette.muted, Weight: gfx.WeightMedium})

	lineH := float32(18)
	codeAreaH := bounds.Height - headerH - 2
	codeTop := bounds.Y + headerH + 1 + max(4, (codeAreaH-3*lineH)/2)
	gutterW := float32(0)
	if state.showLineNumbers {
		gutterW = 34
		canvas.Fill(gfx.Rect{X: bounds.X + 1, Y: bounds.Y + headerH + 1, Width: gutterW - 1, Height: bounds.Height - headerH - 2}, palette.dock)
		canvas.Fill(gfx.Rect{X: bounds.X + gutterW, Y: bounds.Y + headerH + 1, Width: 1, Height: bounds.Height - headerH - 2}, palette.chromeLine)
	}
	codeX := bounds.X + gutterW + 12

	type codeSpan struct {
		text  string
		color gfx.Color
	}
	kwColor, strColor, commentColor := palette.accent, palette.diff[1], palette.muted
	wsChar := ""
	if state.showWhitespace {
		wsChar = "····"
	} else {
		wsChar = "    "
	}
	eolChar := ""
	if state.showEOL {
		eolChar = " ↵"
	}
	previewLines := []struct {
		num   string
		spans []codeSpan
	}{
		{"1", []codeSpan{
			{"func ", kwColor},
			{"renderSettings", palette.editorForeground},
			{"() {", palette.muted},
			{eolChar, palette.invisible},
		}},
		{"2", []codeSpan{
			{wsChar, palette.invisible},
			{"mode := ", palette.editorForeground},
			{`"VivaPad"`, strColor},
			{"  ", palette.invisible},
			{"// " + state.tr("crisp native view", "原生清爽视图"), commentColor},
			{eolChar, palette.invisible},
		}},
		{"3", []codeSpan{
			{"}", palette.muted},
			{eolChar, palette.invisible},
		}},
	}

	if state.showIndentGuides {
		guideX := codeX + canvas.TextWidth("    ", 11.5)/2
		canvas.Fill(gfx.Rect{X: guideX, Y: codeTop + lineH, Width: 1, Height: lineH}, palette.chromeLine)
	}

	for index, line := range previewLines {
		ly := codeTop + float32(index)*lineH
		if index == 1 {
			canvas.Fill(gfx.Rect{X: bounds.X + gutterW + 1, Y: ly, Width: bounds.Width - gutterW - 2, Height: lineH}, palette.hover)
		}
		if state.showLineNumbers {
			canvas.Label(line.num, gfx.Rect{X: bounds.X + 10, Y: ly, Width: gutterW - 14, Height: lineH}, gfx.TextStyle{Size: 11, Color: palette.gutterForeground})
		}
		sx := codeX
		for _, span := range line.spans {
			if span.text == "" {
				continue
			}
			w := canvas.TextWidth(span.text, 11.5)
			if sx+w > bounds.X+bounds.Width-10 {
				break
			}
			canvas.Label(span.text, gfx.Rect{X: sx, Y: ly, Width: w + 4, Height: lineH}, gfx.TextStyle{Size: 11.5, Color: span.color})
			sx += w
		}
	}
}

func (state *model) paintViewPreferences(canvas *gfx.Canvas, body gfx.Rect, height float32) {
	var labels, hits [len(themeOptions)]string
	selected := -1
	for index, option := range themeOptions {
		labels[index] = state.preferenceText(option.label)
		hits[index] = state.tr(option.command(), labels[index])
		if state.themeChoice.Normalized() == option.choice {
			selected = index
		}
	}
	title := state.tr("Theme", "主题")
	extra := state.settingsSegmentExtra(canvas, body, title, labels[:])

	if body.Height >= 380 && body.Width >= 460 {
		previewH := min(float32(96), max(float32(84), body.Height-308))
		state.paintLiveEditorPreview(canvas, gfx.Rect{X: body.X, Y: body.Y, Width: body.Width, Height: previewH})
		body.Y += previewH + 10
		body.Height -= previewH + 10
	}

	height = min(height, max(0, (body.Height-settingsCardGap-extra)/8))
	appearance := state.settingsCard(canvas, body, height*2+extra)
	row, title := state.settingsSegmentRow(canvas, appearance, height, extra, title)
	if index := state.settingsSegments(canvas, row, title, preferencesThemeScope, labels[:], hits[:], selected); index >= 0 {
		state.command(themeOptions[index].command())
	}
	fontLabel := state.editorFontFamily
	if fontLabel == "" {
		fontLabel = state.preferenceText("System Default")
	}
	if state.settingsAction(canvas, appearance.row(canvas, height+extra, height), state.preferenceText("Editor font"), preferencesFontFamilyID, fontLabel) {
		cur := slices.Index(editorFontPresets, state.editorFontFamily)
		next := (cur + 1) % len(editorFontPresets)
		state.editorFontFamily = editorFontPresets[next]
		state.saveGeneralPreferences()
	}
	body.Y += appearance.bounds.Height + settingsCardGap
	options := [...]struct {
		id      gfx.ID
		label   string
		checked bool
		command string
	}{
		{preferencesLineNumbersID, "Line Numbers", state.showLineNumbers, "Show Line Numbers"},
		{preferencesWrapID, "Word Wrap", state.wrap, "Word Wrap"},
		{preferencesWhitespaceID, "Show Space and Tab", state.showWhitespace, "Show Space and Tab"},
		{preferencesEOLID, "Show End of Line", state.showEOL, "Show End of Line"},
		{preferencesIndentGuideID, "Show Indent Guide", state.showIndentGuides, "Show Indent Guide"},
		{preferencesZoomSyncID, "Synchronize Zoom Across Views", state.zoomSync, "Synchronize Zoom Across Views"},
	}
	card := state.settingsCard(canvas, body, height*float32(len(options)))
	for index, option := range options {
		state.preferenceToggle(canvas, option.id, card.row(canvas, float32(index)*height, height), option.label, option.checked, option.command)
	}
}

func (state *model) paintSymbolPreferences(canvas *gfx.Canvas, body gfx.Rect, height float32) {
	spacious := body.Height >= 380 && body.Width >= 460
	if spacious {
		height = min(float32(52), height+6)
		headingH := state.settingsSectionHeading(canvas, body, state.tr("Invisible & Control Symbols", "不可打印与控制字符显示"))
		body.Y += headingH
	}
	card := state.settingsCard(canvas, body, height*2)
	labels := state.settingsTranslations([]string{"Original", "Abbreviation", "Codepoint"})
	commands := []string{"Non-Printing Mode: Original", "Non-Printing Mode: Abbreviation", "Non-Printing Mode: Codepoint"}
	hits := commands
	if state.chineseUI {
		hits = labels
	}
	if index := state.settingsSegments(canvas, card.row(canvas, 0, height), state.preferenceText("Non-printing style"), preferencesNPCModeScope,
		labels, hits, slices.Index([]string{"identity", "abbreviation", "codepoint"}, state.npcMode)); index >= 0 {
		state.command(commands[index])
	}
	state.preferenceToggle(canvas, preferencesNPCIncludeID, card.row(canvas, height, height), "Include control / Unicode EOL", state.npcIncludeControls, "Include Control Characters in NPC Mode")
}

func (state *model) settingsTranslations(labels []string) []string {
	translated := make([]string, len(labels))
	for index, label := range labels {
		translated[index] = state.preferenceText(label)
	}
	return translated
}

func (state *model) settingsSegmentWidths(canvas *gfx.Canvas, labels []string) ([]float32, float32) {
	widths := make([]float32, len(labels))
	width := float32(4)
	for index, label := range labels {
		widths[index] = max(30, canvas.TextWidthWeight(label, state.interfaceSize(11), gfx.WeightMedium)+12)
		width += widths[index]
	}
	return widths, width
}

func (state *model) settingsSegmentSpace(canvas *gfx.Canvas, rowWidth float32, title string) float32 {
	if title == "" {
		return rowWidth
	}
	return rowWidth - canvas.TextWidthWeight(title, state.interfaceSize(13), gfx.WeightMedium) - 10
}

func (state *model) settingsSegmentExtra(canvas *gfx.Canvas, body gfx.Rect, title string, labels []string) float32 {
	_, width := state.settingsSegmentWidths(canvas, labels)
	pad := float32(32)
	if body.Width < 400 {
		pad = 24
	}
	if width > state.settingsSegmentSpace(canvas, body.Width-pad, title) {
		return 24
	}
	return 0
}

func (state *model) settingsSegmentRow(canvas *gfx.Canvas, card settingsCard, height, extra float32, title string) (gfx.Rect, string) {
	row := card.row(canvas, 0, height+extra)
	if extra > 0 {
		label := gfx.Rect{X: row.X, Y: row.Y + 5, Width: row.Width, Height: extra - 5}
		state.settingsLabel(canvas, title, label, state.palette().text, 13, gfx.WeightMedium)
		row.Y += extra
		row.Height -= extra
		return row, ""
	}
	return row, title
}

func (state *model) settingsSegments(canvas *gfx.Canvas, row gfx.Rect, title string, scope gfx.Scope, labels, hits []string, selected int) int {
	palette := state.palette()
	surface := state.settingsColors()
	size := state.interfaceSize(11)
	widths, width := state.settingsSegmentWidths(canvas, labels)
	track := settingsControl(row, min(width, max(4, state.settingsSegmentSpace(canvas, row.Width, title))), 28)
	if title != "" {
		state.settingsRowLabel(canvas, title, row, track)
	}
	canvas.RoundedBorder(track, 7, 1, surface.segTrackBorder, surface.segTrack)
	position := track.X + 2
	clicked := -1
	for index, label := range labels {
		itemWidth := widths[index] * (track.Width - 4) / (width - 4)
		item := gfx.Rect{X: position, Y: track.Y + 2, Width: itemWidth, Height: track.Height - 4}
		position += itemWidth
		id := scope.At(index)
		ink, weight := palette.muted, gfx.WeightRegular
		if index == selected {
			ink, weight = surface.segActiveText, gfx.WeightMedium
			canvas.Elevate(item, 6, gfx.ShadowXS)
			canvas.RoundedBorder(item, 6, 1, surface.segActiveBorder, surface.segActive)
		} else if canvas.Hovered() == id {
			canvas.Rounded(item, 6, surface.navHover)
			ink = palette.text
		}
		if canvas.FocusVisible() == id {
			canvas.RoundedBorder(item, 6, 1, palette.accent, gfx.Color{})
		}
		canvas.LabelCenter(canvas.FitLine(label, size, weight, item.Width-6), item, gfx.TextStyle{Color: ink, Size: size, Weight: weight})
		canvas.HitWithOptions(id, item, hits[index], gfx.HitOptions{Role: gfx.RoleRadio, Checked: index == selected})
		if index != selected && canvas.Clicked(id) {
			clicked = index
		}
	}
	return clicked
}

func (state *model) preferenceToggle(canvas *gfx.Canvas, id gfx.ID, row gfx.Rect, label string, checked bool, command string) {
	label = state.preferenceText(label)
	if state.paintPreferenceToggle(canvas, id, row, label, label, checked) {
		state.command(command)
	}
}

func (state *model) paintPreferenceToggle(canvas *gfx.Canvas, id gfx.ID, row gfx.Rect, text, label string, checked bool) bool {
	return state.paintPreferenceToggleState(canvas, id, row, text, label, checked, true)
}

func (state *model) paintPreferenceToggleState(canvas *gfx.Canvas, id gfx.ID, row gfx.Rect, text, label string, checked, enabled bool) bool {
	palette := state.palette()
	surface := state.settingsColors()
	if enabled && canvas.Hovered() == id {
		canvas.Rounded(row.Inset(gfx.Insets{Top: 3, Bottom: 3}), 6, surface.navHover)
	}
	track := settingsControl(row, 36, 20)
	fill := surface.toggleOff
	if !enabled {
		fill = surface.segTrack
	} else if checked {
		fill = surface.toggleOn
	}
	canvas.Rounded(track, 10, fill)
	thumb := gfx.Rect{X: track.X + 3, Y: track.Y + 3, Width: 14, Height: 14}
	if checked {
		thumb.X = track.X + track.Width - 17
	}
	if enabled {
		canvas.Elevate(thumb, 7, gfx.ShadowXS)
		canvas.Rounded(thumb, 7, gfx.RGB24(0xffffff))
	} else {
		canvas.Rounded(thumb, 7, surface.border)
	}
	if enabled && canvas.FocusVisible() == id {
		ring := gfx.Rect{X: track.X - 2, Y: track.Y - 2, Width: track.Width + 4, Height: track.Height + 4}
		canvas.RoundedBorder(ring, 12, 1, palette.accent, gfx.Color{})
	}
	labelRect := row
	labelRect.Width = max(20, track.X-row.X-10)
	ink := palette.text
	if !enabled {
		ink = palette.muted
	}
	state.settingsLabel(canvas, text, labelRect, ink, 13, gfx.WeightMedium)
	canvas.HitWithOptions(id, row, label, gfx.HitOptions{Role: gfx.RoleCheckbox, Checked: checked, Disabled: !enabled})
	return enabled && canvas.Clicked(id)
}

func (state *model) paintPreferenceToggleWithSubtitle(canvas *gfx.Canvas, id gfx.ID, row gfx.Rect, title, subtitle string, checked bool) bool {
	palette := state.palette()
	surface := state.settingsColors()
	if canvas.Hovered() == id {
		canvas.Rounded(row.Inset(gfx.Insets{Top: 3, Bottom: 3}), 6, surface.navHover)
	}
	track := settingsControl(row, 36, 20)
	fill := surface.toggleOff
	if checked {
		fill = surface.toggleOn
	}
	canvas.Rounded(track, 10, fill)
	thumb := gfx.Rect{X: track.X + 3, Y: track.Y + 3, Width: 14, Height: 14}
	if checked {
		thumb.X = track.X + track.Width - 17
	}
	canvas.Elevate(thumb, 7, gfx.ShadowXS)
	canvas.Rounded(thumb, 7, gfx.RGB24(0xffffff))
	if canvas.FocusVisible() == id {
		ring := gfx.Rect{X: track.X - 2, Y: track.Y - 2, Width: track.Width + 4, Height: track.Height + 4}
		canvas.RoundedBorder(ring, 12, 1, palette.accent, gfx.Color{})
	}
	state.settingsRowTitleSubtitle(canvas, title, subtitle, row, track)
	canvas.HitWithOptions(id, row, title, gfx.HitOptions{Role: gfx.RoleCheckbox, Checked: checked})
	return canvas.Clicked(id)
}

func (state *model) paintPreferenceChoice(canvas *gfx.Canvas, id gfx.ID, bounds gfx.Rect, text, label string, checked bool) bool {
	palette := state.palette()
	background := palette.popup
	if checked || canvas.Hovered() == id {
		background = palette.hover
	}
	canvas.Border(bounds, 1, palette.border, background)
	color := palette.text
	if checked {
		color = palette.accent
	}
	size := state.interfaceSize(11)
	canvas.LabelCenter(canvas.FitLine(text, size, gfx.WeightRegular, bounds.Width-6), bounds, gfx.TextStyle{Size: size, Color: color})
	canvas.HitWithOptions(id, bounds, label, gfx.HitOptions{Role: gfx.RoleRadio, Checked: checked})
	return canvas.Clicked(id) && !checked
}

func (state *model) paintPreferenceCheckbox(canvas *gfx.Canvas, id gfx.ID, bounds gfx.Rect, label string, checked bool) bool {
	palette := state.palette()
	if canvas.Hovered() == id {
		canvas.Fill(bounds, palette.hover)
	}
	box := gfx.Rect{X: bounds.X + 1, Y: bounds.Y + 5, Width: 17, Height: 17}
	canvas.Border(box, 1, palette.border, palette.popup)
	if checked {
		canvas.DrawIcon(checkIcon, box.Inset(gfx.All(2)), palette.accent)
	}
	state.interfaceLabel(canvas, label, gfx.Rect{X: bounds.X + 27, Y: bounds.Y, Width: bounds.Width - 29, Height: bounds.Height}, palette.text, 11)
	canvas.HitWithOptions(id, bounds, label, gfx.HitOptions{Role: gfx.RoleCheckbox, Checked: checked})
	return canvas.Clicked(id)
}
