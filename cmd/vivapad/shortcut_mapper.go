package main

import (
	"cmp"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/shortcuts"
)

const shortcutMapperCommand = "Shortcut Mapper..."

var (
	mapperSearchID  = tree.ID(page, "shortcut-search")
	mapperCaptureID = tree.ID(page, "shortcut-capture")
	mapperClearID   = tree.ID(page, "shortcut-clear")
	mapperResetID   = tree.ID(page, "shortcut-reset")
	mapperResetAll  = tree.ID(page, "shortcut-reset-all")
	mapperApplyID   = tree.ID(page, "shortcut-apply")
	mapperReplaceID = tree.ID(page, "shortcut-replace-conflict")
	mapperCloseID   = tree.ID(page, "shortcut-close")
	mapperPrevID    = tree.ID(page, "shortcut-previous")
	mapperNextID    = tree.ID(page, "shortcut-next")
	mapperPanelID   = tree.ID(page, "shortcut-list")
	mapperDialogID  = tree.ID(page, "shortcut-dialog")
	mapperRows      = tree.Sub(page, tree.Name("shortcut-rows"))
)

type shortcutMapper struct {
	search              *text.Editor
	catalog, rows       []shortcuts.Command
	filter, selected    string
	message, warning    string
	conflictID          string
	draft               shortcuts.Chord
	pending, capturing  bool
	failed, focusSearch bool
	offset, visible     int
}

func (state *model) shortcutCatalog() []shortcuts.Command {
	catalog := shortcuts.Defaults()
	seen := make(map[string]bool)
	for _, command := range catalog {
		seen[command.ID] = true
	}
	add := func(id, name string) {
		if id != "" && !seen[id] {
			catalog = append(catalog, shortcuts.Command{ID: id, Name: name})
			seen[id] = true
		}
	}
	for _, menu := range menuCommands {
		for _, command := range menu {
			add(command, command)
		}
	}
	for _, commands := range [][]string{
		productivityCommands(structuredToolsMenu), productivityCommands(encodingToolsMenu), compareCommands,
		lineCommands[:], caseCommands[:], commentCommands[:], viewTabCommands[:], eolCommands[:],
		bookmarkCommands[:], blankCommands[:], copyPathsCommands[:], symbolCommands[:],
		insertDateCommands[:], sessionCommands[:], closeMultipleCommands[:], readOnlyCommands[:],
		autoCompletionCommands[:], selectedSearchCommands[:], tabColorCommands[:],
	} {
		for _, command := range commands {
			add(command, command)
		}
	}
	for _, language := range languageCommands {
		add(language.Label, language.Label)
	}
	for _, item := range state.namedMacros {
		add("macro:"+item.Name, "Macro: "+item.Name)
	}
	for _, item := range state.namedRuns {
		add("run:"+item.Name, "Run: "+item.Name)
	}
	for index := range catalog {
		if catalog[index].Name == "" {
			catalog[index].Name = catalog[index].ID
		}
	}
	slices.SortFunc(catalog, func(left, right shortcuts.Command) int {
		return cmp.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name))
	})
	return catalog
}

func (state *model) openShortcutMapper() {
	catalog := state.shortcutCatalog()
	err := state.shortcuts.Register(catalog)
	state.mapper = &shortcutMapper{search: text.NewEditor(""), catalog: catalog, focusSearch: true}
	if err != nil {
		state.mapper.message, state.mapper.failed = err.Error(), true
	}
	state.menuOverflowOpen = false
	state.wordCompletion, state.calltip = nil, nil
}

func formatShortcut(binding shortcuts.Chord) string {
	if binding.Empty() {
		return "Unassigned"
	}
	return binding.Format(runtime.GOOS)
}

func (state *model) formatShortcutLabel(binding shortcuts.Chord) string {
	if binding.Empty() {
		return state.tr("Unassigned", "未绑定")
	}
	return binding.Format(runtime.GOOS)
}

func (state *model) mapperCommandDisplay(command shortcuts.Command) string {
	if !state.chineseUI {
		return command.Name
	}
	if strings.HasPrefix(command.ID, "macro:") {
		return "宏：" + strings.TrimPrefix(command.Name, "Macro: ")
	}
	if strings.HasPrefix(command.ID, "run:") {
		return "运行：" + strings.TrimPrefix(command.Name, "Run: ")
	}
	return state.preferenceText(command.Name)
}

func (state *model) refreshMapperRows() {
	mapper := state.mapper
	query := strings.ToLower(strings.TrimSpace(mapper.search.String()))
	if query != mapper.filter {
		mapper.filter, mapper.offset = query, 0
	}
	mapper.rows = mapper.rows[:0]
	for _, command := range mapper.catalog {
		binding := state.shortcuts.Binding(command.ID)
		displayName := state.mapperCommandDisplay(command)
		match := strings.Contains(strings.ToLower(command.Name), query) ||
			strings.Contains(strings.ToLower(displayName), query) ||
			strings.Contains(strings.ToLower(state.formatShortcutLabel(binding)), query) ||
			strings.Contains(strings.ToLower(formatShortcut(binding)), query) ||
			strings.Contains(strings.ToLower(binding.Format("windows")), query)
		if !match && binding == command.Default {
			for _, alias := range command.Aliases {
				match = match || strings.Contains(strings.ToLower(alias.Format(runtime.GOOS)), query)
			}
		}
		if match {
			mapper.rows = append(mapper.rows, command)
		}
	}
}

func (state *model) closeShortcutMapper() {
	state.mapper = nil
	state.requestNativeChooserFocus()
}

func (state *model) systemConflictWarning(binding shortcuts.Chord) string {
	sys, ok := shortcuts.SystemConflictFor(runtime.GOOS, binding)
	if !ok {
		return ""
	}
	osName := shortcuts.PlatformDisplayName(runtime.GOOS)
	return state.tr(
		fmt.Sprintf("System shortcut conflict (%s: %s) — OS may intercept it", osName, sys.English),
		fmt.Sprintf("与 %s 系统快捷键冲突（%s），可能被系统优先拦截", osName, sys.Chinese),
	)
}

func (state *model) stageShortcut(binding shortcuts.Chord) {
	mapper := state.mapper
	mapper.draft, mapper.pending, mapper.capturing = binding, true, false
	mapper.message, mapper.warning, mapper.conflictID, mapper.failed = "", "", "", false
	if err := state.shortcuts.Conflict(mapper.selected, binding); err != nil {
		mapper.failed = true
		var conflict *shortcuts.ConflictError
		if errors.As(err, &conflict) {
			if conflict.CommandID == "" {
				en, zh, ok := shortcuts.ReservedBuiltinConflict(binding)
				if !ok {
					en, zh = conflict.Command, conflict.Command
				}
				mapper.message = state.tr(
					"Reserved built-in shortcut: "+en,
					"内置保留快捷键冲突："+zh,
				)
			} else {
				translated := state.preferenceText(conflict.Command)
				if state.chineseUI && translated != conflict.Command {
					mapper.message = fmt.Sprintf("快捷键已被 %s (%s) 占用", translated, conflict.Command)
				} else {
					mapper.message = state.tr(
						"Shortcut already assigned to "+conflict.Command,
						"快捷键已被 "+conflict.Command+" 占用",
					)
				}
				if !state.shortcuts.IsFixed(conflict.CommandID) {
					mapper.conflictID = conflict.CommandID
				}
			}
		} else {
			mapper.message = err.Error()
		}
		return
	}
	mapper.warning = state.systemConflictWarning(binding)
}

func (state *model) updateShortcut(action gfx.ID) {
	mapper := state.mapper
	var err error
	switch action {
	case mapperApplyID:
		if !mapper.pending || mapper.failed {
			return
		}
		err = state.shortcuts.Set(mapper.selected, mapper.draft)
	case mapperReplaceID:
		if !mapper.pending || mapper.conflictID == "" {
			return
		}
		err = state.shortcuts.ReplaceConflict(mapper.selected, mapper.draft)
	case mapperResetID:
		err = state.shortcuts.Reset(mapper.selected)
	case mapperResetAll:
		err = state.shortcuts.ResetAll()
	}
	mapper.capturing = false
	if err != nil {
		mapper.message, mapper.failed = err.Error(), true
		return
	}
	mapper.conflictID, mapper.failed, mapper.pending = "", false, false
	mapper.warning = state.systemConflictWarning(state.shortcuts.Binding(mapper.selected))
	mapper.message = state.tr("Shortcuts saved", "快捷键已保存")
}

func (state *model) shortcutMapperKey(event gfx.KeyEvent, printable bool) gfx.EventResult {
	mapper := state.mapper
	result := gfx.EventResult{Handled: true, Repaint: true}
	if event.Release {
		return result
	}
	if event.Key == gfx.KeyEscape {
		if mapper.capturing {
			mapper.capturing = false
			mapper.message = ""
			return result
		}
		state.closeShortcutMapper()
		result.Focus = state.commandEditorFocusID()
		return result
	}
	if mapper.capturing {
		if event.Key.IsModifier() || event.Repeat {
			return result
		}
		if binding, ok := eventShortcut(event); ok {
			state.stageShortcut(binding)
		} else {
			mapper.message, mapper.failed = state.tr("Use a function key or a modified key", "请使用功能键（F1-F12）或修饰键组合"), true
		}
		return result
	}
	if event.Target == mapperSearchID || !printable {
		return gfx.EventResult{}
	}
	return result
}

func (state *model) paintShortcutMapper(canvas *gfx.Canvas, size gfx.Size) {
	mapper := state.mapper
	state.refreshMapperRows()
	palette := state.palette()
	viewport := gfx.Rect{Width: size.Width, Height: size.Height}
	width, height := min(690, size.Width-32), min(584, size.Height-32)
	x, y := (size.Width-width)/2, (size.Height-height)/2
	canvas.SetEscapeTarget(mapperCloseID)
	canvas.PushFocusScope(mapperDialogID)
	canvas.TrapFocus(mapperDialogID)
	canvas.PushLayer(5)
	canvas.Fill(viewport, gfx.RGBA(0, 0, 0, .35))
	canvas.HitWithOptions(dialogBackdropID, viewport, "Shortcut Mapper", gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})
	canvas.PushLayer(6)
	panel := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	state.paintElevatedSurface(canvas, panel, 10)
	left, inner := x+18, width-36
	smallLabel(canvas, state.tr("Shortcut Mapper", "快捷键管理"), gfx.Rect{X: left, Y: y + 12, Width: inner, Height: 24}, palette.text, 15)
	theme := state.uiTheme()
	theme.Metrics.ControlHeight, theme.Metrics.FontSizeM, theme.Metrics.RadiusControl = 30, 12, 6
	components.PaintInput(canvas, theme, gfx.Rect{X: left, Y: y + 42, Width: inner, Height: 30}, components.InputSnapshot{
		ID:              mapperSearchID,
		Label:           state.tr("Search shortcuts", "搜索快捷键"),
		Placeholder:     state.tr("Search command name, Unassigned, or keys (e.g. Save, Ctrl+S)", "搜索命令名称、未绑定或按键组合（如 保存、未绑定、⌘S / Ctrl+S）"),
		Value:           mapper.search.String(),
		PlatformEditing: canvas.Focused() == mapperSearchID,
	})
	if mapper.focusSearch {
		canvas.RequestFocusOnce(mapperSearchID)
		mapper.focusSearch = false
	}
	if canvas.Clicked(mapperSearchID) {
		mapper.capturing = false
	}
	list := gfx.Rect{X: left, Y: y + 80, Width: inner, Height: height - 196}
	canvas.RoundedBorder(list, 6, 1, palette.border, palette.popup)
	canvas.HitWithOptions(mapperPanelID, list, "Shortcut commands", gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})
	shortWidth := min(float32(210), inner/3)
	nameWidth := inner - shortWidth - 32
	canvas.Fill(gfx.Rect{X: left + 1, Y: list.Y + 1, Width: inner - 2, Height: 24}, palette.toolbar)
	canvas.Fill(gfx.Rect{X: left + 1, Y: list.Y + 24, Width: inner - 2, Height: 1}, palette.chromeLine)
	smallLabel(canvas, state.tr("Command", "命令"), gfx.Rect{X: left + 10, Y: list.Y + 1, Width: nameWidth, Height: 23}, palette.muted, 11)
	smallLabel(canvas, state.tr("Shortcut", "快捷键"), gfx.Rect{X: left + 10 + nameWidth, Y: list.Y + 1, Width: shortWidth, Height: 23}, palette.muted, 11)
	const rowHeight = 24
	mapper.visible = max(1, int((list.Height-28)/rowHeight))
	maximum := max(0, len(mapper.rows)-mapper.visible)
	mapper.offset = min(max(0, mapper.offset), maximum)
	for row, command := range mapper.rows[mapper.offset:min(len(mapper.rows), mapper.offset+mapper.visible)] {
		rowID := mapperRows.At(mapper.offset + row)
		bounds := gfx.Rect{X: left + 4, Y: list.Y + 26 + float32(row)*rowHeight, Width: inner - 30, Height: rowHeight - 1}
		binding := state.shortcuts.Binding(command.ID)
		selected := command.ID == mapper.selected
		if selected || canvas.FocusVisible() == rowID {
			canvas.Rounded(bounds, 5, palette.selectedRow)
		} else if canvas.Hovered() == rowID {
			canvas.Rounded(bounds, 5, palette.hover)
		}
		label := state.formatShortcutLabel(binding)
		if command.Fixed {
			label += "  ·  " + state.tr("System", "系统内置")
		}
		color := palette.text
		if binding.Empty() {
			color = palette.muted
		}
		if selected && mapper.pending {
			label = state.formatShortcutLabel(mapper.draft)
			if mapper.failed {
				color = palette.danger
			} else if mapper.warning != "" {
				color = palette.warning
			} else {
				color = palette.accent
			}
		} else if !command.Fixed {
			if _, ok := shortcuts.SystemConflictFor(runtime.GOOS, binding); ok {
				label += "  ·  " + state.tr("OS", "系统冲突")
				color = palette.warning
			}
		}
		displayName := state.mapperCommandDisplay(command)
		smallLabel(canvas, canvas.FitLine(displayName, 12, gfx.WeightRegular, nameWidth-10), gfx.Rect{X: bounds.X + 8, Y: bounds.Y, Width: nameWidth - 10, Height: bounds.Height}, palette.text, 12)
		smallLabel(canvas, canvas.FitLine(label, 12, gfx.WeightRegular, shortWidth), gfx.Rect{X: bounds.X + 8 + nameWidth, Y: bounds.Y, Width: shortWidth, Height: bounds.Height}, color, 12)
		canvas.HitWithOptions(rowID, bounds, command.Name, gfx.HitOptions{Role: gfx.RoleButton, Hint: label, Selected: selected})
		if canvas.Clicked(rowID) && !selected {
			mapper.selected = command.ID
			mapper.message, mapper.conflictID = "", ""
			mapper.pending, mapper.capturing, mapper.failed = false, false, false
			mapper.warning = state.systemConflictWarning(binding)
		}
	}
	if len(mapper.rows) == 0 {
		smallLabel(canvas, state.tr("No matching commands", "没有匹配的命令"), gfx.Rect{X: left + 10, Y: list.Y + 27, Width: inner - 20, Height: rowHeight}, palette.muted, 12)
	}
	for _, control := range []struct {
		id    gfx.ID
		icon  gfx.Icon
		label string
		y     float32
		step  int
	}{{mapperPrevID, upIcon, "Previous shortcuts", list.Y + 26, -1}, {mapperNextID, downIcon, "Next shortcuts", list.Y + list.Height - 24, 1}} {
		bounds := gfx.Rect{X: left + inner - 24, Y: control.y, Width: 22, Height: 22}
		canvas.DrawIcon(control.icon, controlIconBounds(bounds), palette.muted)
		if hitButton(canvas, control.id, bounds, control.label) {
			mapper.offset = min(max(0, mapper.offset+control.step), maximum)
		}
	}
	bannerRect := gfx.Rect{X: left, Y: y + height - 104, Width: inner, Height: 34}
	statusText := mapper.message
	statusColor := palette.muted
	if mapper.capturing && statusText == "" {
		statusText = state.tr("Press a shortcut combination (Esc to cancel)...", "请按下目标快捷键组合（按 Esc 取消录制）...")
		statusColor = palette.accent
	} else if mapper.failed {
		statusColor = palette.danger
		fill := palette.danger
		fill.Alpha = 0.10
		border := palette.danger
		border.Alpha = 0.35
		canvas.RoundedBorder(bannerRect, 6, 1, border, fill)
	} else if mapper.warning != "" {
		statusText = mapper.warning
		statusColor = palette.warning
		fill := palette.warning
		fill.Alpha = 0.12
		border := palette.warning
		border.Alpha = 0.35
		canvas.RoundedBorder(bannerRect, 6, 1, border, fill)
	} else if statusText != "" && !mapper.pending {
		statusColor = palette.accent
	} else if mapper.selected == "" {
		statusText = state.tr("Select a command above, then click Record Keys to customize", "先在上方列表中选择命令，再点击「录制按键」进行自定义")
	}
	textWidth := inner - 16
	if mapper.failed && mapper.conflictID != "" && mapper.pending {
		textWidth = inner - 108
		replaceRect := gfx.Rect{X: bannerRect.X + bannerRect.Width - 92, Y: bannerRect.Y + 5, Width: 86, Height: 24}
		replaceBg := palette.danger
		if canvas.Hovered() == mapperReplaceID || canvas.Focused() == mapperReplaceID {
			replaceBg.Alpha = 0.88
		}
		canvas.Rounded(replaceRect, 5, replaceBg)
		replaceLabel := state.tr("Override", "覆盖占用")
		canvas.LabelCenter(replaceLabel, replaceRect, gfx.TextStyle{Size: 11, Color: gfx.RGBA(1, 1, 1, 1)})
		canvas.HitWithOptions(mapperReplaceID, replaceRect, replaceLabel, gfx.HitOptions{Role: gfx.RoleButton})
		if canvas.Clicked(mapperReplaceID) {
			state.updateShortcut(mapperReplaceID)
		}
	}
	smallLabel(canvas, canvas.FitLine(statusText, 12, gfx.WeightRegular, max(40, textWidth)), gfx.Rect{X: bannerRect.X + 8, Y: bannerRect.Y, Width: max(40, textWidth), Height: bannerRect.Height}, statusColor, 12)

	locked := mapper.selected == "" || nativeEditShortcut(mapper.selected)
	applyLabel := state.tr("Apply", "应用")
	if mapper.pending && !mapper.failed && mapper.warning != "" {
		applyLabel = state.tr("Apply Anyway", "仍要应用")
	}
	captureLabel := state.tr("Record Keys", "录制按键")
	if mapper.capturing {
		captureLabel = state.tr("Listening...", "等待按键...")
	}
	buttons := []struct {
		id       gfx.ID
		label    string
		disabled bool
		accent   bool
	}{
		{mapperCaptureID, captureLabel, locked, mapper.capturing},
		{mapperClearID, state.tr("Clear", "清空"), locked, false},
		{mapperResetID, state.tr("Reset Binding", "重置此项"), locked, false},
		{mapperResetAll, state.tr("Reset All", "全部重置"), false, false},
		{mapperApplyID, applyLabel, !mapper.pending || mapper.failed, mapper.pending && !mapper.failed},
		{mapperCloseID, state.tr("Close", "关闭"), false, false},
	}
	for index, button := range buttons {
		buttonWidth := (inner - 5*6) / 6
		bounds := gfx.Rect{X: left + float32(index)*(buttonWidth+6), Y: y + height - 56, Width: buttonWidth, Height: 32}
		color, background, borderColor := palette.text, palette.toolbar, palette.border
		if button.disabled {
			color = palette.muted
		} else if button.accent {
			background = palette.accent
			borderColor = palette.accent
			color = gfx.RGBA(1, 1, 1, 1)
		} else if canvas.Hovered() == button.id || canvas.Focused() == button.id {
			background = palette.hover
		}
		canvas.RoundedBorder(bounds, 6, 1, borderColor, background)
		canvas.LabelCenter(canvas.FitLine(button.label, 12, gfx.WeightRegular, bounds.Width-8), bounds, gfx.TextStyle{Size: 12, Color: color})
		canvas.HitWithOptions(button.id, bounds, button.label, gfx.HitOptions{Role: gfx.RoleButton, Disabled: button.disabled})
		if button.disabled || !canvas.Clicked(button.id) {
			continue
		}
		switch button.id {
		case mapperCaptureID:
			mapper.capturing, mapper.failed, mapper.pending, mapper.conflictID = true, false, false, ""
			mapper.message, mapper.warning = "", ""
			canvas.RequestFocusOnce(mapperCaptureID)
		case mapperClearID:
			state.stageShortcut(shortcuts.Chord{})
		case mapperCloseID:
			state.closeShortcutMapper()
			canvas.RequestFocusOnce(state.commandEditorFocusID())
		default:
			state.updateShortcut(button.id)
		}
	}
	canvas.PopLayer()
	canvas.PopLayer()
	canvas.PopFocusScope()
}
