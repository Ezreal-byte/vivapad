package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/compressedlog"
	"vivapad/internal/document"
	"vivapad/internal/logmerge"
)

const archiveExplorerCommand = "Archive Explorer"

var (
	leftDockArchiveID   = tree.ID(page, "left-dock-archive")
	archivePanelID      = tree.ID(page, "archive-panel")
	archiveCloseID      = tree.ID(page, "archive-close")
	archiveFilterID     = tree.ID(page, "archive-filter")
	archiveSelectLogsID = tree.ID(page, "archive-select-logs")
	archiveMergeBtnID   = tree.ID(page, "archive-merge-selected")
	archiveRowScope     = tree.Sub(page, tree.Name("archive-rows"))
	archiveCheckScope   = tree.Sub(page, tree.Name("archive-checks"))
)

type archiveExplorerState struct {
	visible     bool
	filter      *text.Editor
	filterFocus bool
	offset      int
	pageRows    int
	selected    map[string]bool
	seeded      map[string]bool
}

func archiveSelectionKey(archivePath, entryPath string) string {
	return archivePath + "\x00" + entryPath
}

func (state *model) ensureArchiveFilter() *text.Editor {
	if state.archiveExplorer.filter == nil {
		state.archiveExplorer.filter = text.NewEditor("")
	}
	return state.archiveExplorer.filter
}

func (state *model) toggleArchiveExplorer() {
	state.archiveExplorer.visible = !state.archiveExplorer.visible
	if state.archiveExplorer.visible {
		state.activeLeftDock = "archive"
		state.archiveExplorer.filterFocus = true
	} else {
		state.activeLeftDock = state.activeDock()
	}
	state.invalidator.Invalidate()
}

func (state *model) seedArchiveExplorerFor(archivePath string, infos []compressedlog.EntryInfo) {
	if archivePath == "" || len(infos) == 0 {
		return
	}
	if state.archiveExplorer.seeded == nil {
		state.archiveExplorer.seeded = make(map[string]bool)
	}
	if state.archiveExplorer.seeded[archivePath] {
		return
	}
	state.archiveExplorer.seeded[archivePath] = true
	if state.archiveExplorer.selected == nil {
		state.archiveExplorer.selected = make(map[string]bool)
	}
	for _, info := range infos {
		if info.IsLog {
			state.archiveExplorer.selected[archiveSelectionKey(archivePath, info.Path)] = true
		}
	}
}

func (state *model) activeArchiveMeta() (*document.Document, *compressedDocMeta) {
	if state == nil || len(state.compressedArchives) == 0 {
		return nil, nil
	}
	doc := state.space.Current()
	if state.splitEnabled {
		doc = state.paneDocument(state.activePane)
	}
	if meta := state.compressedArchives[doc]; meta != nil {
		return doc, meta
	}
	for _, candidate := range state.space.Documents {
		if meta := state.compressedArchives[candidate]; meta != nil {
			return candidate, meta
		}
	}
	return nil, nil
}

func (state *model) archiveEntryInfos(meta *compressedDocMeta) []compressedlog.EntryInfo {
	if meta == nil {
		return nil
	}
	if len(meta.entryInfos) > 0 {
		return meta.entryInfos
	}
	infos := make([]compressedlog.EntryInfo, 0, len(meta.entries))
	for _, p := range meta.entries {
		base := filepath.Base(p)
		ext := strings.ToLower(filepath.Ext(base))
		infos = append(infos, compressedlog.EntryInfo{
			Path:  p,
			Name:  base,
			IsLog: ext == ".log" || ext == ".txt" || ext == ".jsonl" || ext == ".ndjson" || ext == ".out" || ext == ".err",
		})
	}
	return infos
}

func (state *model) scrollArchivePanel(event gfx.ScrollEvent) gfx.EventResult {
	_, meta := state.activeArchiveMeta()
	if meta == nil {
		return gfx.EventResult{}
	}
	filtered := compressedlog.FilterEntries(state.archiveEntryInfos(meta), state.ensureArchiveFilter().String())
	step := 1
	if event.StepY(24) < 0 {
		step = -1
	}
	state.archiveExplorer.offset = min(max(0, state.archiveExplorer.offset+step), max(0, len(filtered)-max(1, state.archiveExplorer.pageRows)))
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (state *model) mergeSelectedArchiveEntries(meta *compressedDocMeta) {
	if meta == nil || meta.archivePath == "" {
		return
	}
	infos := state.archiveEntryInfos(meta)
	var chosen []string
	for _, info := range infos {
		if state.archiveExplorer.selected[archiveSelectionKey(meta.archivePath, info.Path)] {
			chosen = append(chosen, info.Path)
		}
	}
	if len(chosen) < 2 {
		msg := state.tr("Select at least 2 archive log entries to merge", "请至少勾选 2 个归档日志条目进行合并")
		state.notice = msg
		state.showToast(msg)
		return
	}
	extracted, cleanup, err := compressedlog.ExtractEntriesToTemp(meta.archivePath, chosen, compressedlog.MaxDecompressedBytes)
	if err != nil {
		state.notice = state.tr("Archive merge failed: ", "归档日志合并失败：") + err.Error()
		return
	}
	defer func() {
		if cleanup != nil {
			_ = cleanup()
		}
	}()
	sources := make([]logmerge.Source, 0, len(extracted))
	for i, item := range extracted {
		sources = append(sources, logmerge.Source{
			Label: item.InnerName,
			Path:  item.TempPath,
			Color: logmerge.DefaultSourcePalette[i%len(logmerge.DefaultSourcePalette)],
		})
	}
	tempDir := filepath.Join(os.TempDir(), "vivapad-logmerge")
	outPath, stats, err := logmerge.MergeToTempFile(context.Background(), sources, tempDir, 0)
	if err != nil {
		state.notice = state.tr("Archive merge failed: ", "归档日志合并失败：") + err.Error()
		return
	}
	state.openMergedLogResult(outPath, stats)
}

func (state *model) paintArchivePanel(canvas *gfx.Canvas, bounds gfx.Rect) {
	palette := state.palette()
	surface := state.settingsColors()
	doc, meta := state.activeArchiveMeta()

	canvas.Fill(bounds, palette.dock)
	canvas.Fill(gfx.Rect{X: bounds.Width - 1, Y: bounds.Y, Width: 1, Height: bounds.Height}, palette.border)
	canvas.Fill(gfx.Rect{X: 0, Y: bounds.Y + 32, Width: bounds.Width, Height: 1}, palette.border)

	title := state.tr("Archive Explorer", "归档包浏览器")
	state.interfaceLabel(canvas, title, gfx.Rect{X: 9, Y: bounds.Y + 3, Width: max(20, bounds.Width-40), Height: 27}, palette.text, 11)

	closeBounds := gfx.Rect{X: bounds.Width - 25, Y: bounds.Y + 7, Width: 18, Height: 18}
	if canvas.Hovered() == archiveCloseID {
		canvas.Rounded(closeBounds, 5, palette.hover)
	}
	canvas.DrawIcon(closeIcon, closeBounds.Inset(gfx.All(3)), palette.muted)
	if hitButton(canvas, archiveCloseID, closeBounds, state.tr("Close Archive Explorer", "关闭归档包浏览器")) {
		state.archiveExplorer.visible = false
		state.activeLeftDock = state.activeDock()
	}

	if meta == nil {
		empty := state.tr("Open a .zip or .tar.gz bundle to browse & merge logs", "打开 .zip 或 .tar.gz 诊断包即可浏览并合并多日志")
		smallLabel(canvas, canvas.FitLine(empty, 11, gfx.WeightRegular, max(20, bounds.Width-20)),
			gfx.Rect{X: 10, Y: bounds.Y + 44, Width: max(20, bounds.Width-20), Height: 24}, palette.muted, 11)
		return
	}

	filterEd := state.ensureArchiveFilter()
	theme := state.uiTheme()
	theme.Metrics.ControlHeight, theme.Metrics.FontSizeM, theme.Metrics.RadiusControl = 26, 11, 6
	theme.Border, theme.Ring = palette.border, palette.accent
	components.PaintInput(canvas, theme, gfx.Rect{X: 8, Y: bounds.Y + 39, Width: max(40, bounds.Width-16), Height: 26}, components.InputSnapshot{
		ID:              archiveFilterID,
		Label:           state.tr("Filter archive files", "筛选归档内文件"),
		Placeholder:     state.tr("Filter archive files...", "筛选包内文件..."),
		Value:           filterEd.String(),
		PlatformEditing: canvas.Focused() == archiveFilterID,
	})
	if state.archiveExplorer.filterFocus {
		canvas.RequestFocus(archiveFilterID)
		state.archiveExplorer.filterFocus = false
	}

	allInfos := state.archiveEntryInfos(meta)
	filtered := compressedlog.FilterEntries(allInfos, filterEd.String())
	if state.archiveExplorer.selected == nil {
		state.archiveExplorer.selected = make(map[string]bool)
	}
	selectedCount := 0
	for _, info := range allInfos {
		if state.archiveExplorer.selected[archiveSelectionKey(meta.archivePath, info.Path)] {
			selectedCount++
		}
	}

	actionY := bounds.Y + 71
	selBtn := gfx.Rect{X: 8, Y: actionY, Width: max(62, min(88, (bounds.Width-22)*0.42)), Height: 24}
	mergeBtn := gfx.Rect{X: selBtn.X + selBtn.Width + 6, Y: actionY, Width: max(70, bounds.Width-selBtn.Width-22), Height: 24}

	selBg := palette.toolbar
	if canvas.Hovered() == archiveSelectLogsID {
		selBg = palette.hover
	}
	canvas.RoundedBorder(selBtn, 5, 1, palette.border, selBg)
	selLabel := state.tr("Select Logs", "全选日志")
	canvas.LabelCenter(canvas.FitLine(selLabel, 10.5, gfx.WeightRegular, selBtn.Width-8), selBtn, gfx.TextStyle{Size: 10.5, Color: palette.text})
	if hitButton(canvas, archiveSelectLogsID, selBtn, selLabel) {
		allChecked := true
		for _, info := range filtered {
			if !state.archiveExplorer.selected[archiveSelectionKey(meta.archivePath, info.Path)] {
				allChecked = false
				break
			}
		}
		for _, info := range filtered {
			state.archiveExplorer.selected[archiveSelectionKey(meta.archivePath, info.Path)] = !allChecked
		}
	}

	canMerge := selectedCount >= 2
	mergeBg, mergeFg, mergeBorder := palette.toolbar, palette.muted, palette.border
	if canMerge {
		mergeBg, mergeFg, mergeBorder = surface.accentSoft, surface.accent, surface.accentBorder
		if canvas.Hovered() == archiveMergeBtnID {
			mergeBg, mergeFg, mergeBorder = palette.accent, surface.primaryText, palette.accent
		}
	}
	canvas.RoundedBorder(mergeBtn, 5, 1, mergeBorder, mergeBg)
	mergeLabel := fmt.Sprintf(state.tr("Merge Logs (%d)", "合并日志 (%d)"), selectedCount)
	canvas.LabelCenter(canvas.FitLine(mergeLabel, 10.5, gfx.WeightSemibold, mergeBtn.Width-8), mergeBtn, gfx.TextStyle{Size: 10.5, Weight: gfx.WeightSemibold, Color: mergeFg})
	canvas.HitWithOptions(archiveMergeBtnID, mergeBtn, mergeLabel, gfx.HitOptions{Role: gfx.RoleButton, Disabled: !canMerge, SkipFocus: true})
	if canMerge && canvas.Clicked(archiveMergeBtnID) {
		state.mergeSelectedArchiveEntries(meta)
		return
	}

	footerH := float32(22)
	listTop := actionY + 30
	rowArea := gfx.Rect{X: 1, Y: listTop, Width: bounds.Width - 2, Height: max(0, bounds.Y+bounds.Height-listTop-footerH)}
	canvas.HitWithOptions(archivePanelID, rowArea, state.tr("Archive entries list", "归档包文件列表"), gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})

	const rowH = float32(24)
	state.archiveExplorer.pageRows = max(1, int(rowArea.Height/rowH))
	state.archiveExplorer.offset = min(max(0, state.archiveExplorer.offset), max(0, len(filtered)-state.archiveExplorer.pageRows))

	canvas.Clip(rowArea)
	openEntry := ""
	toggleKey := ""
	for pos := state.archiveExplorer.offset; pos < len(filtered) && pos-state.archiveExplorer.offset < state.archiveExplorer.pageRows; pos++ {
		item := filtered[pos]
		row := gfx.Rect{X: 4, Y: rowArea.Y + float32(pos-state.archiveExplorer.offset)*rowH, Width: rowArea.Width - 7, Height: rowH}
		rowID := archiveRowScope.At(pos & functionRowIndexMask)
		chkID := archiveCheckScope.At(pos & functionRowIndexMask)
		active := item.Path == meta.entryPath
		if active {
			canvas.Rounded(row, 5, palette.selectedRow)
			canvas.Rounded(gfx.Rect{X: row.X + 2, Y: row.Y + 4, Width: 2, Height: row.Height - 8}, 1, palette.accent)
		} else if canvas.Hovered() == rowID || canvas.Hovered() == chkID {
			canvas.Rounded(row, 5, palette.hover)
		}

		sKey := archiveSelectionKey(meta.archivePath, item.Path)
		checked := state.archiveExplorer.selected[sKey]
		chkBox := gfx.Rect{X: row.X + 6, Y: row.Y + 4, Width: 15, Height: 15}
		chkBg, chkBorder := palette.inputBackground, palette.border
		if checked {
			chkBg, chkBorder = palette.accent, palette.accent
		}
		canvas.RoundedBorder(chkBox, 3.5, 1, chkBorder, chkBg)
		if checked {
			canvas.DrawIcon(checkIcon, chkBox.Inset(gfx.All(2.5)), gfx.RGB24(0xffffff))
		}
		if hitButton(canvas, chkID, gfx.Rect{X: row.X + 2, Y: row.Y, Width: 22, Height: row.Height}, state.tr("Select for log merge: ", "勾选合并：")+item.Path) {
			toggleKey = sKey
		}

		sizeStr := compressedlog.FormatEntrySize(item.Bytes)
		sizeW := canvas.TextWidth(sizeStr, 9.5) + 8
		nameX := row.X + 26
		nameW := max(20, row.X+row.Width-nameX-sizeW-4)
		displayPath := item.Path
		canvas.Label(canvas.FitLine(displayPath, 10.8, gfx.WeightRegular, nameW),
			gfx.Rect{X: nameX, Y: row.Y, Width: nameW, Height: row.Height},
			gfx.TextStyle{Size: 10.8, Color: palette.text})
		if item.Bytes > 0 {
			canvas.Label(sizeStr, gfx.Rect{X: row.X + row.Width - sizeW, Y: row.Y, Width: sizeW, Height: row.Height},
				gfx.TextStyle{Size: 9.5, Mono: true, Color: palette.muted})
		}

		hitRect := gfx.Rect{X: nameX - 2, Y: row.Y, Width: max(16, row.X+row.Width-nameX+2), Height: row.Height}
		canvas.HitWithOptions(rowID, hitRect, item.Path, gfx.HitOptions{
			Role: gfx.RoleButton,
			Hint: fmt.Sprintf("%s (%s)", item.Path, sizeStr),
		})
		if canvas.Clicked(rowID) {
			openEntry = item.Path
		}
	}
	canvas.Unclip()

	footerRect := gfx.Rect{X: 9, Y: bounds.Y + bounds.Height - footerH, Width: max(20, bounds.Width-18), Height: footerH}
	canvas.Fill(gfx.Rect{X: 0, Y: footerRect.Y, Width: bounds.Width, Height: 1}, palette.border)
	footerText := fmt.Sprintf("%s · %d/%d", filepath.Base(meta.archivePath), len(filtered), len(allInfos))
	smallLabel(canvas, canvas.FitLine(footerText, 10, gfx.WeightRegular, footerRect.Width), footerRect, palette.muted, 10)

	if toggleKey != "" {
		state.archiveExplorer.selected[toggleKey] = !state.archiveExplorer.selected[toggleKey]
		state.invalidator.Invalidate()
	}
	if openEntry != "" && doc != nil {
		state.openCompressedArchiveEntry(doc, openEntry)
	}
}
