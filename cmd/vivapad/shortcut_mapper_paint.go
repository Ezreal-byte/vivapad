package main

import (
	"runtime"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"vivapad/internal/shortcuts"
	"vivapad/internal/syntax"
)

type shortcutMapperViewIDs struct {
	search, panel, prev, next              gfx.ID
	capture, clear, reset, resetAll, apply gfx.ID
	replace, closeBtn                      gfx.ID
	rows                                   gfx.Scope
	embedded                               bool
}

func (state *model) paintShortcutMapper(canvas *gfx.Canvas, size gfx.Size) {
	mapper := state.mapper
	state.refreshMapperRows()
	width, height := min(float32(690), size.Width-32), min(float32(584), size.Height-32)
	shell, closeShell, closed := state.beginModalShell(canvas, size, modalShellSpec{
		PanelID:       mapperDialogID,
		EscapeID:      mapperCloseID,
		HeaderCloseID: mapperHeaderCloseID,
		BackdropLabel: "Shortcut Mapper",
		Title:         state.tr("Shortcut Mapper", "快捷键管理"),
		Width:         width,
		Height:        height,
		BaseLayer:     5,
		TrapFocus:     true,
		OnClose: func() {
			state.closeShortcutMapper()
			canvas.RequestFocusOnce(state.commandEditorFocusID())
		},
	})
	if closed {
		return
	}
	defer closeShell()

	body := gfx.Rect{X: shell.X + 18, Y: shell.Y + 42, Width: shell.Width - 36, Height: shell.Height - 58}
	state.paintShortcutMapperWorkbench(canvas, body, mapper, shortcutMapperViewIDs{
		search:   mapperSearchID,
		panel:    mapperPanelID,
		prev:     mapperPrevID,
		next:     mapperNextID,
		capture:  mapperCaptureID,
		clear:    mapperClearID,
		reset:    mapperResetID,
		resetAll: mapperResetAll,
		apply:    mapperApplyID,
		replace:  mapperReplaceID,
		closeBtn: mapperCloseID,
		rows:     mapperRows,
		embedded: false,
	})
}

func (state *model) paintShortcutsPreferences(canvas *gfx.Canvas, body gfx.Rect) {
	mapper := state.ensurePrefMapper()
	state.refreshMapperRowsFor(mapper)
	state.paintShortcutMapperWorkbench(canvas, body, mapper, shortcutMapperViewIDs{
		search:   prefMapperSearchID,
		panel:    prefMapperPanelID,
		prev:     prefMapperPrevID,
		next:     prefMapperNextID,
		capture:  prefMapperCaptureID,
		clear:    prefMapperClearID,
		reset:    prefMapperResetID,
		resetAll: prefMapperResetAll,
		apply:    prefMapperApplyID,
		replace:  prefMapperReplaceID,
		rows:     prefMapperRows,
		embedded: true,
	})
}

func (state *model) paintShortcutMapperWorkbench(canvas *gfx.Canvas, body gfx.Rect, mapper *shortcutMapper, ids shortcutMapperViewIDs) {
	palette := state.palette()
	surface := state.settingsColors()
	compact := ids.embedded && (body.Width < 460 || body.Height < 360)

	searchH := float32(30)
	searchRect := gfx.Rect{X: body.X, Y: body.Y, Width: body.Width, Height: searchH}
	if ids.embedded {
		resetAllLabel := state.tr("Reset All", "全部重置")
		if compact {
			resetAllLabel = state.tr("Reset", "重设")
		}
		resetAllW := state.settingsButtonWidth(canvas, resetAllLabel)
		searchRect.Width = max(80, body.Width-resetAllW-8)
		resetAllRect := gfx.Rect{X: searchRect.X + searchRect.Width + 8, Y: body.Y, Width: resetAllW, Height: searchH}
		if state.settingsButton(canvas, ids.resetAll, resetAllRect, resetAllLabel, false) {
			state.updateShortcutFor(mapper, ids.resetAll)
		}
	}

	searchBorder, searchBorderW := surface.border, float32(1)
	if canvas.Focused() == ids.search {
		searchBorder, searchBorderW = surface.accent, 1.5
	}
	canvas.RoundedBorder(searchRect, 8, searchBorderW, searchBorder, surface.card)
	canvas.DrawIcon(searchIcon, gfx.Rect{X: searchRect.X + 9, Y: searchRect.Y + 8, Width: 13, Height: 13}, palette.muted)
	textContent := gfx.Rect{X: searchRect.X + 27, Y: searchRect.Y, Width: max(0, searchRect.Width-35), Height: searchRect.Height}
	inputTheme := state.uiTheme()
	inputTheme.Metrics.ControlHeight, inputTheme.Metrics.FontSizeM, inputTheme.Metrics.RadiusControl = searchRect.Height, state.interfaceSize(11), 8
	inputTheme.Background, inputTheme.Foreground = surface.card, palette.text
	inputTheme.MutedForeground = palette.muted
	placeholder := state.tr("Search command name, Unassigned, or keys (e.g. Save, Ctrl+S)", "搜索命令名称、未绑定或按键组合（如 保存、未绑定、⌘S / Ctrl+S）")
	if ids.embedded {
		placeholder = state.tr("Filter command or keys", "搜索命令、未绑定或按键组合")
	}
	components.PaintInputContent(canvas, inputTheme, searchRect, textContent, components.InputSnapshot{
		ID:              ids.search,
		Label:           state.tr("Search shortcuts", "搜索快捷键"),
		Placeholder:     placeholder,
		Value:           mapper.search.String(),
		PlatformEditing: canvas.Focused() == ids.search,
	})
	if mapper.focusSearch && !ids.embedded {
		canvas.RequestFocusOnce(ids.search)
		mapper.focusSearch = false
	}
	if canvas.Clicked(ids.search) {
		mapper.capturing = false
	}

	bannerH := float32(32)
	actionH := float32(32)
	listTop := body.Y + searchH + 10
	listH := max(float32(90), body.Height-searchH-10-bannerH-actionH-16)
	listRect := gfx.Rect{X: body.X, Y: listTop, Width: body.Width, Height: listH}
	if state.renderTheme == syntax.ClassicLight {
		canvas.Elevate(listRect, 10, gfx.ShadowXS)
	}
	canvas.RoundedBorder(listRect, 10, 1, surface.border, surface.card)
	canvas.HitWithOptions(ids.panel, listRect, state.tr("Shortcut list", "快捷键列表"), gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})

	headH := float32(26)
	canvas.Clip(listRect.Inset(gfx.All(1)))
	canvas.Fill(gfx.Rect{X: listRect.X + 1, Y: listRect.Y + 1, Width: listRect.Width - 2, Height: headH}, surface.tile)
	canvas.Fill(gfx.Rect{X: listRect.X + 1, Y: listRect.Y + headH, Width: listRect.Width - 2, Height: 1}, surface.divider)
	canvas.Unclip()

	shortColW := min(float32(210), max(124, listRect.Width*0.35))
	if compact {
		shortColW = min(float32(132), max(98, listRect.Width*0.28))
	}
	nameColW := max(60, listRect.Width-shortColW-44)
	state.settingsLabel(canvas, state.tr("Command", "命令"), gfx.Rect{X: listRect.X + 12, Y: listRect.Y + 1, Width: nameColW, Height: headH}, palette.muted, 11, gfx.WeightSemibold)
	state.settingsLabel(canvas, state.tr("Shortcut", "快捷键"), gfx.Rect{X: listRect.X + 12 + nameColW, Y: listRect.Y + 1, Width: shortColW, Height: headH}, palette.muted, 11, gfx.WeightSemibold)

	rowH := float32(26)
	if compact {
		rowH = 24
	}
	mapper.visible = max(1, int((listRect.Height-headH-6)/rowH))
	maximum := max(0, len(mapper.rows)-mapper.visible)
	mapper.offset = min(max(0, mapper.offset), maximum)

	rowsClip := gfx.Rect{X: listRect.X + 2, Y: listRect.Y + headH + 2, Width: listRect.Width - 28, Height: max(0, listRect.Height-headH-4)}
	canvas.Clip(rowsClip)
	for row, command := range mapper.rows[mapper.offset:min(len(mapper.rows), mapper.offset+mapper.visible)] {
		rowID := ids.rows.At(mapper.offset + row)
		bounds := gfx.Rect{X: listRect.X + 6, Y: listRect.Y + headH + 3 + float32(row)*rowH, Width: listRect.Width - 36, Height: rowH - 2}
		binding := state.shortcuts.Binding(command.ID)
		selected := command.ID == mapper.selected
		if selected || canvas.FocusVisible() == rowID {
			canvas.RoundedBorder(bounds, 6, 1, surface.accentBorder, surface.accentSoft)
		} else if canvas.Hovered() == rowID {
			canvas.Rounded(bounds, 6, surface.tile)
		}

		displayName := state.mapperCommandDisplay(command)
		nameStartX := bounds.X + 8
		maxNameW := max(20, nameColW-12)
		if !compact && maxNameW >= 180 {
			if catTag := state.shortcutCategoryLabel(command.ID); catTag != "" {
				tagW := canvas.TextWidth(catTag, 9.5) + 10
				tagRect := gfx.Rect{X: nameStartX, Y: bounds.Y + (bounds.Height-16)/2, Width: tagW, Height: 16}
				canvas.Rounded(tagRect, 4, surface.tile)
				canvas.LabelCenter(catTag, tagRect, gfx.TextStyle{Size: 9.5, Color: palette.muted})
				nameStartX += tagW + 6
				maxNameW = max(20, maxNameW-tagW-6)
			}
		}
		nameSize := state.interfaceSize(11.5)
		if compact {
			nameSize = state.interfaceSize(10.5)
		}
		canvas.Label(canvas.FitLine(displayName, nameSize, gfx.WeightRegular, maxNameW), gfx.Rect{X: nameStartX, Y: bounds.Y, Width: maxNameW, Height: bounds.Height}, gfx.TextStyle{
			Color: palette.text, Size: nameSize, Weight: gfx.WeightRegular,
		})

		label := state.formatShortcutLabel(binding)
		if command.Fixed {
			label += " · " + state.tr("Built-in", "内置")
		}
		color := palette.text
		pillBg, pillBorder := surface.tile, surface.border
		if binding.Empty() {
			color = palette.muted
		}
		if selected && mapper.pending {
			label = state.formatShortcutLabel(mapper.draft)
			switch {
			case mapper.failed:
				color = palette.danger
			case mapper.warning != "":
				color = palette.warning
			default:
				color, pillBg, pillBorder = surface.accent, surface.accentSoft, surface.accentBorder
			}
		} else if !command.Fixed {
			if _, ok := shortcuts.SystemConflictFor(runtime.GOOS, binding); ok {
				label += " · " + state.tr("OS", "系统冲突")
				color = palette.warning
			}
		}

		pillW := min(shortColW-6, canvas.TextWidth(label, state.interfaceSize(11))+14)
		pillH := min(float32(20), bounds.Height-2)
		pillRect := gfx.Rect{X: bounds.X + nameColW, Y: bounds.Y + (bounds.Height-pillH)/2, Width: max(24, pillW), Height: pillH}
		if !binding.Empty() || (selected && mapper.pending) {
			canvas.RoundedBorder(pillRect, 5, 1, pillBorder, pillBg)
		}
		canvas.LabelCenter(canvas.FitLine(label, state.interfaceSize(11), gfx.WeightRegular, pillRect.Width-6), pillRect, gfx.TextStyle{
			Size: state.interfaceSize(11), Color: color, Mono: !binding.Empty(),
		})

		canvas.HitWithOptions(rowID, bounds, command.Name, gfx.HitOptions{Role: gfx.RoleButton, Hint: label, Selected: selected})
		if canvas.Clicked(rowID) {
			if !selected {
				mapper.selected = command.ID
				mapper.message, mapper.conflictID = "", ""
				mapper.pending, mapper.capturing, mapper.failed = false, false, false
				mapper.warning = state.systemConflictWarning(binding)
			} else if !command.Fixed && !nativeEditShortcut(command.ID) {
				mapper.capturing, mapper.failed, mapper.pending, mapper.conflictID = !mapper.capturing, false, false, ""
				mapper.message, mapper.warning = "", ""
			}
		}
	}
	if len(mapper.rows) == 0 {
		state.interfaceLabel(canvas, state.tr("No matching commands", "没有匹配的命令"), gfx.Rect{X: listRect.X + 14, Y: listRect.Y + headH + 8, Width: listRect.Width - 40, Height: rowH}, palette.muted, 11.5)
	}
	canvas.Unclip()

	for _, ctl := range [2]struct {
		id    gfx.ID
		icon  gfx.Icon
		label string
		y     float32
		step  int
	}{
		{ids.prev, upIcon, state.tr("Previous shortcuts", "上一页快捷键"), listRect.Y + headH + 4, -1},
		{ids.next, downIcon, state.tr("Next shortcuts", "下一页快捷键"), listRect.Y + listRect.Height - 24, 1},
	} {
		btnRect := gfx.Rect{X: listRect.X + listRect.Width - 25, Y: ctl.y, Width: 20, Height: 20}
		canvas.DrawIcon(ctl.icon, controlIconBounds(btnRect), palette.muted)
		if hitButton(canvas, ctl.id, btnRect, ctl.label) {
			mapper.offset = min(max(0, mapper.offset+ctl.step), maximum)
		}
	}

	bannerRect := gfx.Rect{X: body.X, Y: listTop + listH + 8, Width: body.Width, Height: bannerH}
	statusText, statusColor := mapper.message, palette.muted
	switch {
	case mapper.capturing && statusText == "":
		statusText = state.tr("Press target key combo (Esc to cancel)", "请按下目标快捷键组合（按 Esc 取消）")
		statusColor = surface.accent
		canvas.RoundedBorder(bannerRect, 7, 1, surface.accentBorder, surface.accentSoft)
	case mapper.failed:
		statusColor = palette.danger
		fill, border := palette.danger, palette.danger
		fill.Alpha, border.Alpha = 0.10, 0.35
		canvas.RoundedBorder(bannerRect, 7, 1, border, fill)
	case mapper.warning != "":
		statusText, statusColor = mapper.warning, palette.warning
		fill, border := palette.warning, palette.warning
		fill.Alpha, border.Alpha = 0.12, 0.35
		canvas.RoundedBorder(bannerRect, 7, 1, border, fill)
	case statusText != "" && !mapper.pending:
		statusColor = surface.accent
	case mapper.selected == "":
		statusText = state.tr("Select a command (click again to record)", "选择命令（再次点击可直接录制按键）")
	}

	textW := bannerRect.Width - 16
	if mapper.failed && mapper.conflictID != "" && mapper.pending {
		replaceLabel := state.tr("Override", "覆盖占用")
		repW := state.settingsButtonWidth(canvas, replaceLabel)
		textW = max(40, bannerRect.Width-repW-20)
		replaceRect := gfx.Rect{X: bannerRect.X + bannerRect.Width - repW - 4, Y: bannerRect.Y + 4, Width: repW, Height: 24}
		replaceBg := palette.danger
		if canvas.Hovered() == ids.replace || canvas.Focused() == ids.replace {
			replaceBg.Alpha = 0.88
		}
		canvas.Rounded(replaceRect, 6, replaceBg)
		canvas.LabelCenter(replaceLabel, replaceRect, gfx.TextStyle{Size: state.interfaceSize(10.5), Color: gfx.RGBA(1, 1, 1, 1), Weight: gfx.WeightMedium})
		canvas.HitWithOptions(ids.replace, replaceRect, replaceLabel, gfx.HitOptions{Role: gfx.RoleButton})
		if canvas.Clicked(ids.replace) {
			state.updateShortcutFor(mapper, ids.replace)
		}
	}
	smallLabel(canvas, canvas.FitLine(statusText, state.interfaceSize(11.5), gfx.WeightRegular, max(40, textW)), gfx.Rect{X: bannerRect.X + 8, Y: bannerRect.Y, Width: max(40, textW), Height: bannerRect.Height}, statusColor, state.interfaceSize(11.5))

	locked := mapper.selected == "" || nativeEditShortcut(mapper.selected)
	applyLabel := state.tr("Apply", "应用")
	if mapper.pending && !mapper.failed && mapper.warning != "" {
		applyLabel = state.tr("Apply Anyway", "仍要应用")
	}
	captureLabel := state.tr("Record Keys", "录制按键")
	resetLabel := state.tr("Reset Binding", "重置此项")
	if compact {
		captureLabel, resetLabel = state.tr("Record", "录制"), state.tr("Reset", "重置")
		if mapper.pending && !mapper.failed && mapper.warning != "" {
			applyLabel = state.tr("Force", "强制")
		}
	}
	if mapper.capturing {
		captureLabel = state.tr("Listening...", "等待按键...")
	}

	type actionSpec struct {
		id       gfx.ID
		label    string
		disabled bool
		primary  bool
	}
	actions := []actionSpec{
		{ids.capture, captureLabel, locked, mapper.capturing},
		{ids.clear, state.tr("Clear", "清空"), locked, false},
		{ids.reset, resetLabel, locked, false},
	}
	if !ids.embedded {
		actions = append(actions, actionSpec{ids.resetAll, state.tr("Reset All", "全部重置"), false, false})
	}
	actions = append(actions, actionSpec{ids.apply, applyLabel, !mapper.pending || mapper.failed, mapper.pending && !mapper.failed})
	if !ids.embedded {
		actions = append(actions, actionSpec{ids.closeBtn, state.tr("Close", "关闭"), false, false})
	}

	btnY := bannerRect.Y + bannerH + 8
	gap := float32(8)
	if !ids.embedded {
		gap = 6
	}
	btnW := (body.Width - gap*float32(len(actions)-1)) / float32(len(actions))
	for i, btn := range actions {
		rect := gfx.Rect{X: body.X + float32(i)*(btnW+gap), Y: btnY, Width: btnW, Height: actionH}
		if state.paintDialogButton(canvas, btn.id, rect, btn.label, btn.primary, btn.disabled) {
			switch btn.id {
			case ids.capture:
				mapper.capturing, mapper.failed, mapper.pending, mapper.conflictID = true, false, false, ""
				mapper.message, mapper.warning = "", ""
				canvas.RequestFocusOnce(ids.capture)
			case ids.clear:
				state.stageShortcutFor(mapper, shortcuts.Chord{})
			case ids.closeBtn:
				state.closeShortcutMapper()
				canvas.RequestFocusOnce(state.commandEditorFocusID())
			default:
				state.updateShortcutFor(mapper, btn.id)
			}
		}
	}
}
