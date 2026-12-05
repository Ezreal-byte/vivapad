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
	"vivapad/internal/syntax"
)

const shortcutMapperCommand = "Shortcut Mapper..."

var (
	mapperSearchID      = tree.ID(page, "shortcut-search")
	mapperCaptureID     = tree.ID(page, "shortcut-capture")
	mapperClearID       = tree.ID(page, "shortcut-clear")
	mapperResetID       = tree.ID(page, "shortcut-reset")
	mapperResetAll      = tree.ID(page, "shortcut-reset-all")
	mapperApplyID       = tree.ID(page, "shortcut-apply")
	mapperReplaceID     = tree.ID(page, "shortcut-replace-conflict")
	mapperCloseID       = tree.ID(page, "shortcut-close")
	mapperHeaderCloseID = tree.ID(page, "shortcut-header-close")
	mapperPrevID        = tree.ID(page, "shortcut-previous")
	mapperNextID        = tree.ID(page, "shortcut-next")
	mapperPanelID       = tree.ID(page, "shortcut-list")
	mapperDialogID      = tree.ID(page, "shortcut-dialog")
	mapperRows          = tree.Sub(page, tree.Name("shortcut-rows"))
	prefMapperSearchID  = tree.ID(page, "pref-shortcut-search")
	prefMapperCaptureID = tree.ID(page, "pref-shortcut-capture")
	prefMapperClearID   = tree.ID(page, "pref-shortcut-clear")
	prefMapperResetID   = tree.ID(page, "pref-shortcut-reset")
	prefMapperResetAll  = tree.ID(page, "pref-shortcut-reset-all")
	prefMapperApplyID   = tree.ID(page, "pref-shortcut-apply")
	prefMapperReplaceID = tree.ID(page, "pref-shortcut-replace-conflict")
	prefMapperPanelID   = tree.ID(page, "pref-shortcut-list")
	prefMapperPrevID    = tree.ID(page, "pref-shortcut-previous")
	prefMapperNextID    = tree.ID(page, "pref-shortcut-next")
	prefMapperRows      = tree.Sub(page, tree.Name("pref-shortcut-rows"))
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
	state.mapper = state.newShortcutMapper()
	state.menuOverflowOpen = false
	state.wordCompletion, state.calltip = nil, nil
}

func (state *model) newShortcutMapper() *shortcutMapper {
	catalog := state.shortcutCatalog()
	err := state.shortcuts.Register(catalog)
	m := &shortcutMapper{search: text.NewEditor(""), catalog: catalog, focusSearch: true}
	if err != nil {
		m.message, m.failed = err.Error(), true
	}
	return m
}

func (state *model) ensurePrefMapper() *shortcutMapper {
	if state.prefMapper == nil {
		state.prefMapper = state.newShortcutMapper()
	}
	return state.prefMapper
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
	return strings.TrimSuffix(state.preferenceText(command.Name), "…")
}

func (state *model) shortcutCategoryLabel(id string) string {
	switch {
	case strings.HasPrefix(id, "macro:"):
		return state.tr("Macro", "宏")
	case strings.HasPrefix(id, "run:") || id == "Run...":
		return state.tr("Run", "运行")
	}
	menuCats := [...]struct {
		idx int
		en  string
		zh  string
	}{
		{0, "File", "文件"},
		{1, "Edit", "编辑"},
		{2, "Search", "搜索"},
		{3, "View", "视图"},
		{4, "Encoding", "编码"},
		{5, "Language", "语言"},
		{6, "Settings", "设置"},
		{7, "Tools", "工具"},
		{8, "Macro", "宏"},
		{11, "Window", "窗口"},
		{12, "Help", "帮助"},
	}
	for _, mc := range menuCats {
		if slices.Contains(menuCommands[mc.idx], id) {
			return state.tr(mc.en, mc.zh)
		}
	}
	for _, lang := range languageCommands {
		if lang.Label == id {
			return state.tr("Language", "语言")
		}
	}
	switch id {
	case shortcuts.CommandPalette, shortcuts.QuickSwitcher:
		return state.tr("Navigate", "导航")
	}
	if strings.Contains(id, "Multi-Select") || strings.Contains(id, "Multi-select") || strings.Contains(id, "Duplicate Line") || strings.Contains(id, "Move Line") {
		return state.tr("Edit", "编辑")
	}
	switch {
	case slices.Contains(sessionCommands[:], id) || slices.Contains(closeMultipleCommands[:], id):
		return state.tr("File", "文件")
	case slices.Contains(lineCommands[:], id) || slices.Contains(caseCommands[:], id) || slices.Contains(commentCommands[:], id) ||
		slices.Contains(eolCommands[:], id) || slices.Contains(blankCommands[:], id) || slices.Contains(copyPathsCommands[:], id) ||
		slices.Contains(insertDateCommands[:], id) || slices.Contains(readOnlyCommands[:], id) || slices.Contains(autoCompletionCommands[:], id):
		return state.tr("Edit", "编辑")
	case slices.Contains(bookmarkCommands[:], id) || slices.Contains(selectedSearchCommands[:], id):
		return state.tr("Search", "搜索")
	case slices.Contains(viewTabCommands[:], id) || slices.Contains(symbolCommands[:], id) || slices.Contains(tabColorCommands[:], id) || slices.Contains(compareCommands, id):
		return state.tr("View", "视图")
	case slices.Contains(productivityCommands(structuredToolsMenu), id) || slices.Contains(productivityCommands(encodingToolsMenu), id):
		return state.tr("Tools", "工具")
	default:
		return state.tr("Global", "全局")
	}
}

func (state *model) refreshMapperRows() {
	state.refreshMapperRowsFor(state.mapper)
}

func (state *model) refreshMapperRowsFor(mapper *shortcutMapper) {
	if mapper == nil {
		return
	}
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
	if mapper == state.prefMapper {
		slices.SortStableFunc(mapper.rows, func(a, b shortcuts.Command) int {
			aEmpty := state.shortcuts.Binding(a.ID).Empty()
			bEmpty := state.shortcuts.Binding(b.ID).Empty()
			if aEmpty != bEmpty {
				if !aEmpty {
					return -1
				}
				return 1
			}
			return 0
		})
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
	state.stageShortcutFor(state.mapper, binding)
}

func (state *model) stageShortcutFor(mapper *shortcutMapper, binding shortcuts.Chord) {
	if mapper == nil {
		return
	}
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
	state.updateShortcutFor(state.mapper, action)
}

func (state *model) updateShortcutFor(mapper *shortcutMapper, action gfx.ID) {
	if mapper == nil {
		return
	}
	var err error
	switch action {
	case mapperApplyID, prefMapperApplyID:
		if !mapper.pending || mapper.failed {
			return
		}
		err = state.shortcuts.Set(mapper.selected, mapper.draft)
	case mapperReplaceID, prefMapperReplaceID:
		if !mapper.pending || mapper.conflictID == "" {
			return
		}
		err = state.shortcuts.ReplaceConflict(mapper.selected, mapper.draft)
	case mapperResetID, prefMapperResetID:
		err = state.shortcuts.Reset(mapper.selected)
	case mapperResetAll, prefMapperResetAll:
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
	return state.shortcutMapperKeyFor(state.mapper, event, printable, false)
}

func (state *model) shortcutMapperKeyFor(mapper *shortcutMapper, event gfx.KeyEvent, printable, embedded bool) gfx.EventResult {
	result := gfx.EventResult{Handled: true, Repaint: true}
	if mapper == nil {
		return result
	}
	if event.Release {
		return result
	}
	if event.Key == gfx.KeyEscape {
		if mapper.capturing {
			mapper.capturing = false
			mapper.message = ""
			return result
		}
		if embedded {
			state.closePreferences()
		} else {
			state.closeShortcutMapper()
		}
		result.Focus = state.commandEditorFocusID()
		return result
	}
	if mapper.capturing {
		if event.Key.IsModifier() || event.Repeat {
			return result
		}
		if binding, ok := eventShortcut(event); ok {
			state.stageShortcutFor(mapper, binding)
		} else {
			mapper.message, mapper.failed = state.tr("Use a function key or a modified key", "请使用功能键（F1-F12）或修饰键组合"), true
		}
		return result
	}
	searchID := mapperSearchID
	if embedded {
		searchID = prefMapperSearchID
	}
	if event.Target == searchID || !printable {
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
	smallLabel(canvas, state.tr("Shortcut Mapper", "快捷键管理"), gfx.Rect{X: left, Y: y + 12, Width: inner - 36, Height: 24}, palette.text, 15)
	if state.paintDialogHeaderClose(canvas, mapperHeaderCloseID, gfx.Rect{X: x + width - 42, Y: y + 11, Width: 26, Height: 26}, state.tr("Close", "关闭")) {
		state.closeShortcutMapper()
		canvas.RequestFocusOnce(state.commandEditorFocusID())
		canvas.PopLayer()
		canvas.PopLayer()
		canvas.PopFocusScope()
		return
	}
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
		catTag := state.shortcutCategoryLabel(command.ID)
		nameX := bounds.X + 8
		availNameW := nameWidth - 10
		if nameWidth >= 240 && catTag != "" {
			tagW := canvas.TextWidth(catTag, 9.5) + 10
			tagRect := gfx.Rect{X: nameX, Y: bounds.Y + (bounds.Height-16)/2, Width: tagW, Height: 16}
			canvas.Rounded(tagRect, 4, palette.toolbar)
			canvas.LabelCenter(catTag, tagRect, gfx.TextStyle{Size: 9.5, Color: palette.muted})
			nameX += tagW + 6
			availNameW -= tagW + 6
		}
		smallLabel(canvas, canvas.FitLine(displayName, 12, gfx.WeightRegular, max(20, availNameW)), gfx.Rect{X: nameX, Y: bounds.Y, Width: max(20, availNameW), Height: bounds.Height}, palette.text, 12)
		smallLabel(canvas, canvas.FitLine(label, 12, gfx.WeightRegular, shortWidth), gfx.Rect{X: bounds.X + 8 + nameWidth, Y: bounds.Y, Width: shortWidth, Height: bounds.Height}, color, 12)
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
		statusText = state.tr("Select a command above (click selected row or Record Keys to bind)", "在上方选择命令（再次点击该行或点「录制按键」可直接绑定）")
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

// paintShortcutsPreferences renders an embedded Precision Atelier keyboard shortcut
// customization workbench directly inside the Preferences window.
func (state *model) paintShortcutsPreferences(canvas *gfx.Canvas, body gfx.Rect) {
	mapper := state.ensurePrefMapper()
	state.refreshMapperRowsFor(mapper)
	palette := state.palette()
	surface := state.settingsColors()

	// Top Search Bar + Reset All
	compact := body.Width < 460 || body.Height < 360
	resetAllLabel := state.tr("Reset All", "全部重置")
	if compact {
		resetAllLabel = state.tr("Reset", "重设")
	}
	resetAllW := state.settingsButtonWidth(canvas, resetAllLabel)
	searchH := float32(30)
	searchRect := gfx.Rect{X: body.X, Y: body.Y, Width: max(80, body.Width-resetAllW-8), Height: searchH}
	resetAllRect := gfx.Rect{X: searchRect.X + searchRect.Width + 8, Y: body.Y, Width: resetAllW, Height: searchH}

	searchBorder, searchBorderW := surface.border, float32(1)
	if canvas.Focused() == prefMapperSearchID {
		searchBorder, searchBorderW = surface.accent, 1.5
	}
	canvas.RoundedBorder(searchRect, 8, searchBorderW, searchBorder, surface.card)
	canvas.DrawIcon(searchIcon, gfx.Rect{X: searchRect.X + 9, Y: searchRect.Y + 8, Width: 13, Height: 13}, palette.muted)
	textContent := gfx.Rect{X: searchRect.X + 27, Y: searchRect.Y, Width: max(0, searchRect.Width-35), Height: searchRect.Height}
	inputTheme := state.uiTheme()
	inputTheme.Metrics.ControlHeight, inputTheme.Metrics.FontSizeM, inputTheme.Metrics.RadiusControl = searchRect.Height, state.interfaceSize(11), 8
	inputTheme.Background, inputTheme.Foreground = surface.card, palette.text
	inputTheme.MutedForeground = palette.muted
	components.PaintInputContent(canvas, inputTheme, searchRect, textContent, components.InputSnapshot{
		ID:              prefMapperSearchID,
		Label:           state.tr("Search shortcuts", "搜索快捷键"),
		Placeholder:     state.tr("Filter command or keys", "搜索命令、未绑定或按键组合"),
		Value:           mapper.search.String(),
		PlatformEditing: canvas.Focused() == prefMapperSearchID,
	})
	if canvas.Clicked(prefMapperSearchID) {
		mapper.capturing = false
	}
	if state.settingsButton(canvas, prefMapperResetAll, resetAllRect, resetAllLabel, false) {
		state.updateShortcutFor(mapper, prefMapperResetAll)
	}

	bannerH := float32(30)
	actionH := float32(32)
	listTop := body.Y + searchH + 10
	listH := max(float32(90), body.Height-searchH-10-bannerH-actionH-16)
	listRect := gfx.Rect{X: body.X, Y: listTop, Width: body.Width, Height: listH}
	if state.renderTheme == syntax.ClassicLight {
		canvas.Elevate(listRect, 10, gfx.ShadowXS)
	}
	canvas.RoundedBorder(listRect, 10, 1, surface.border, surface.card)
	canvas.HitWithOptions(prefMapperPanelID, listRect, state.tr("Shortcut list", "快捷键列表"), gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})

	headH := float32(28)
	canvas.Clip(listRect.Inset(gfx.All(1)))
	canvas.Fill(gfx.Rect{X: listRect.X + 1, Y: listRect.Y + 1, Width: listRect.Width - 2, Height: headH}, surface.tile)
	canvas.Fill(gfx.Rect{X: listRect.X + 1, Y: listRect.Y + headH, Width: listRect.Width - 2, Height: 1}, surface.divider)
	canvas.Unclip()

	shortColW := min(float32(210), max(124, listRect.Width*0.36))
	if compact {
		shortColW = min(float32(132), max(98, listRect.Width*0.28))
	}
	nameColW := max(60, listRect.Width-shortColW-46)
	state.settingsLabel(canvas, state.tr("Command", "命令"), gfx.Rect{X: listRect.X + 14, Y: listRect.Y + 1, Width: nameColW, Height: headH}, palette.muted, 11, gfx.WeightSemibold)
	state.settingsLabel(canvas, state.tr("Shortcut", "快捷键"), gfx.Rect{X: listRect.X + 14 + nameColW, Y: listRect.Y + 1, Width: shortColW, Height: headH}, palette.muted, 11, gfx.WeightSemibold)

	rowH := float32(28)
	if compact {
		rowH = 24
	}
	mapper.visible = max(1, int((listRect.Height-headH-8)/rowH))
	maximum := max(0, len(mapper.rows)-mapper.visible)
	mapper.offset = min(max(0, mapper.offset), maximum)

	rowsClip := gfx.Rect{X: listRect.X + 2, Y: listRect.Y + headH + 2, Width: listRect.Width - 28, Height: max(0, listRect.Height-headH-4)}
	canvas.Clip(rowsClip)
	for row, command := range mapper.rows[mapper.offset:min(len(mapper.rows), mapper.offset+mapper.visible)] {
		rowID := prefMapperRows.At(mapper.offset + row)
		bounds := gfx.Rect{X: listRect.X + 6, Y: listRect.Y + headH + 4 + float32(row)*rowH, Width: listRect.Width - 36, Height: rowH - 2}
		binding := state.shortcuts.Binding(command.ID)
		selected := command.ID == mapper.selected
		if selected || canvas.FocusVisible() == rowID {
			canvas.RoundedBorder(bounds, 7, 1, surface.accentBorder, surface.accentSoft)
			canvas.Rounded(gfx.Rect{X: bounds.X + 2.5, Y: bounds.Y + 5, Width: 3, Height: bounds.Height - 10}, 1.5, surface.navBar)
		} else if canvas.Hovered() == rowID {
			canvas.Rounded(bounds, 7, surface.tile)
		}

		displayName := state.mapperCommandDisplay(command)
		nameStartX := bounds.X + 10
		maxNameW := max(20, nameColW-14)
		if !compact {
			catTag := state.shortcutCategoryLabel(command.ID)
			if catTag != "" && maxNameW >= 180 {
				tagW := canvas.TextWidth(catTag, 9.5) + 10
				tagRect := gfx.Rect{X: nameStartX, Y: bounds.Y + (bounds.Height-16)/2, Width: tagW, Height: 16}
				canvas.Rounded(tagRect, 4, surface.tile)
				canvas.LabelCenter(catTag, tagRect, gfx.TextStyle{Size: 9.5, Color: palette.muted})
				nameStartX += tagW + 6
				maxNameW = max(20, maxNameW-tagW-6)
			}
		}
		nameRect := gfx.Rect{X: nameStartX, Y: bounds.Y, Width: maxNameW, Height: bounds.Height}
		nameSize := state.interfaceSize(12)
		if compact {
			nameSize = state.interfaceSize(10.5)
		}
		for nameSize > 8.5 && canvas.TextWidthWeight(displayName, nameSize, gfx.WeightRegular) > maxNameW {
			nameSize -= 0.5
		}
		canvas.Clip(nameRect)
		canvas.Label(displayName, nameRect, gfx.TextStyle{
			Color: palette.text, Size: nameSize, Weight: gfx.WeightRegular,
		})
		canvas.Unclip()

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
			if mapper.failed {
				color = palette.danger
			} else if mapper.warning != "" {
				color = palette.warning
			} else {
				color = surface.accent
				pillBg, pillBorder = surface.accentSoft, surface.accentBorder
			}
		} else if !command.Fixed {
			if _, ok := shortcuts.SystemConflictFor(runtime.GOOS, binding); ok {
				label += " · " + state.tr("OS", "系统冲突")
				color = palette.warning
			}
		}

		pillW := min(shortColW-6, canvas.TextWidth(label, state.interfaceSize(11))+14)
		pillRect := gfx.Rect{X: bounds.X + nameColW, Y: bounds.Y + (bounds.Height-min(21, bounds.Height-2))/2, Width: max(24, pillW), Height: min(21, bounds.Height-2)}
		if !binding.Empty() || (selected && mapper.pending) {
			canvas.RoundedBorder(pillRect, 5, 1, pillBorder, pillBg)
		}
		canvas.Clip(pillRect)
		canvas.LabelCenter(label, gfx.Rect{X: pillRect.X, Y: pillRect.Y, Width: pillRect.Width, Height: pillRect.Height}, gfx.TextStyle{
			Size: state.interfaceSize(11), Color: color, Mono: !binding.Empty(),
		})
		canvas.Unclip()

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

	for _, control := range []struct {
		id    gfx.ID
		icon  gfx.Icon
		label string
		y     float32
		step  int
	}{
		{prefMapperPrevID, upIcon, state.tr("Previous shortcuts", "上一页快捷键"), listRect.Y + headH + 4, -1},
		{prefMapperNextID, downIcon, state.tr("Next shortcuts", "下一页快捷键"), listRect.Y + listRect.Height - 24, 1},
	} {
		bounds := gfx.Rect{X: listRect.X + listRect.Width - 26, Y: control.y, Width: 20, Height: 20}
		canvas.DrawIcon(control.icon, controlIconBounds(bounds), palette.muted)
		if hitButton(canvas, control.id, bounds, control.label) {
			mapper.offset = min(max(0, mapper.offset+control.step), maximum)
		}
	}

	// Status / conflict banner + bottom action bar
	bannerRect := gfx.Rect{X: body.X, Y: listTop + listH + 8, Width: body.Width, Height: bannerH}
	statusText := mapper.message
	statusColor := palette.muted
	if mapper.capturing && statusText == "" {
		statusText = state.tr("Press target key combo (Esc to cancel)", "请按下目标快捷键组合（按 Esc 取消）")
		statusColor = surface.accent
		canvas.RoundedBorder(bannerRect, 7, 1, surface.accentBorder, surface.accentSoft)
	} else if mapper.failed {
		statusColor = palette.danger
		fill := palette.danger
		fill.Alpha = 0.10
		border := palette.danger
		border.Alpha = 0.35
		canvas.RoundedBorder(bannerRect, 7, 1, border, fill)
	} else if mapper.warning != "" {
		statusText = mapper.warning
		statusColor = palette.warning
		fill := palette.warning
		fill.Alpha = 0.12
		border := palette.warning
		border.Alpha = 0.35
		canvas.RoundedBorder(bannerRect, 7, 1, border, fill)
	} else if statusText != "" && !mapper.pending {
		statusColor = surface.accent
	} else if mapper.selected == "" {
		statusText = state.tr("Select a command (click again to record)", "选择命令（再次点击可直接录制按键）")
	}
	textW := bannerRect.Width - 16
	if mapper.failed && mapper.conflictID != "" && mapper.pending {
		replaceLabel := state.tr("Override", "覆盖占用")
		repW := state.settingsButtonWidth(canvas, replaceLabel)
		textW = max(40, bannerRect.Width-repW-20)
		replaceRect := gfx.Rect{X: bannerRect.X + bannerRect.Width - repW - 4, Y: bannerRect.Y + 3, Width: repW, Height: 24}
		replaceBg := palette.danger
		if canvas.Hovered() == prefMapperReplaceID || canvas.Focused() == prefMapperReplaceID {
			replaceBg.Alpha = 0.88
		}
		canvas.Rounded(replaceRect, 6, replaceBg)
		canvas.LabelCenter(replaceLabel, replaceRect, gfx.TextStyle{Size: state.interfaceSize(10.5), Color: gfx.RGBA(1, 1, 1, 1), Weight: gfx.WeightMedium})
		canvas.HitWithOptions(prefMapperReplaceID, replaceRect, replaceLabel, gfx.HitOptions{Role: gfx.RoleButton})
		if canvas.Clicked(prefMapperReplaceID) {
			state.updateShortcutFor(mapper, prefMapperReplaceID)
		}
	}
	canvas.Clip(gfx.Rect{X: bannerRect.X + 8, Y: bannerRect.Y, Width: max(40, textW), Height: bannerRect.Height})
	canvas.Label(statusText, gfx.Rect{X: bannerRect.X + 8, Y: bannerRect.Y, Width: 1000, Height: bannerRect.Height}, gfx.TextStyle{Size: state.interfaceSize(11.5), Color: statusColor})
	canvas.Unclip()

	locked := mapper.selected == "" || nativeEditShortcut(mapper.selected)
	applyLabel := state.tr("Apply", "应用")
	if mapper.pending && !mapper.failed && mapper.warning != "" {
		applyLabel = state.tr("Apply Anyway", "仍要应用")
	}
	captureLabel := state.tr("Record Keys", "录制按键")
	resetLabel := state.tr("Reset Binding", "重置此项")
	if compact {
		captureLabel = state.tr("Record", "录制")
		resetLabel = state.tr("Reset", "重置")
		if mapper.pending && !mapper.failed && mapper.warning != "" {
			applyLabel = state.tr("Force", "强制")
		}
	}
	if mapper.capturing {
		captureLabel = state.tr("Press Keys", "请按键")
	}
	clearLabel := state.tr("Clear", "清空")

	actions := []struct {
		id       gfx.ID
		label    string
		disabled bool
		accent   bool
	}{
		{prefMapperCaptureID, captureLabel, locked, mapper.capturing},
		{prefMapperClearID, clearLabel, locked, false},
		{prefMapperResetID, resetLabel, locked, false},
		{prefMapperApplyID, applyLabel, !mapper.pending || mapper.failed, mapper.pending && !mapper.failed},
	}
	btnY := bannerRect.Y + bannerH + 8
	gap := float32(8)
	btnW := (body.Width - gap*float32(len(actions)-1)) / float32(len(actions))
	for i, btn := range actions {
		rect := gfx.Rect{X: body.X + float32(i)*(btnW+gap), Y: btnY, Width: btnW, Height: actionH}
		if state.settingsButtonWithDisabled(canvas, btn.id, rect, btn.label, btn.accent, btn.disabled) {
			switch btn.id {
			case prefMapperCaptureID:
				mapper.capturing, mapper.failed, mapper.pending, mapper.conflictID = true, false, false, ""
				mapper.message, mapper.warning = "", ""
				canvas.RequestFocusOnce(prefMapperCaptureID)
			case prefMapperClearID:
				state.stageShortcutFor(mapper, shortcuts.Chord{})
			default:
				state.updateShortcutFor(mapper, btn.id)
			}
		}
	}
}

func (state *model) settingsButtonWithDisabled(canvas *gfx.Canvas, id gfx.ID, bounds gfx.Rect, label string, emphasis, disabled bool) bool {
	if !disabled {
		return state.settingsButton(canvas, id, bounds, label, emphasis)
	}
	palette := state.palette()
	surface := state.settingsColors()
	canvas.RoundedBorder(bounds, 8, 1, surface.border, surface.tile)
	size := state.interfaceSize(11)
	canvas.LabelCenter(canvas.FitLine(label, size, gfx.WeightMedium, bounds.Width-10), bounds, gfx.TextStyle{Size: size, Color: palette.muted, Weight: gfx.WeightMedium})
	canvas.HitWithOptions(id, bounds, label, gfx.HitOptions{Role: gfx.RoleButton, Disabled: true})
	return false
}
