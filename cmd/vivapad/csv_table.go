package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/csvtable"
	"vivapad/internal/document"
)

const csvTableCommand = "CSV Table View"

var (
	csvTablePanelID  = tree.ID(page, "csv-table-panel")
	csvTableFilterID = tree.ID(page, "csv-table-filter")
	csvExportJSONID  = tree.ID(page, "csv-export-json")
	csvExportMDID    = tree.ID(page, "csv-export-markdown")
	csvExportSQLID   = tree.ID(page, "csv-export-sql")
	csvCloseTableID  = tree.ID(page, "csv-close-table")
	csvCellInputID   = tree.ID(page, "csv-cell-input")
	csvCellApplyID   = tree.ID(page, "csv-cell-apply")
	csvCopyRowJSONID = tree.ID(page, "csv-copy-row-json")
	csvColScope      = tree.Sub(page, tree.Name("csv-table-cols"))
	csvRowScope      = tree.Sub(page, tree.Name("csv-table-rows"))
	csvCellScope     = tree.Sub(page, tree.Name("csv-table-cells"))
)

type csvTableState struct {
	open        bool
	filter      *text.Editor
	cellEditor  *text.Editor
	sortCol     int
	sortAsc     bool
	selectedCol int
	selectedRow int
	editRow     int
	editCol     int
	scrollRow   int
	scrollCol   int
	visibleRows int
	sigLen      int
	sigHash     uint64
	lastFilter  string
	table       *csvtable.Table
	parseErr    error
	filtered    []int
}

func (state *model) ensureCSVTable(doc *document.Document) *csvTableState {
	if state.csvTables == nil {
		state.csvTables = make(map[*document.Document]*csvTableState)
	}
	st := state.csvTables[doc]
	if st == nil {
		st = &csvTableState{
			filter:      text.NewEditor(""),
			cellEditor:  text.NewEditor(""),
			sortCol:     -1,
			sortAsc:     true,
			selectedCol: -1,
			selectedRow: -1,
			editRow:     -1,
			editCol:     -1,
		}
		state.csvTables[doc] = st
	}
	if st.cellEditor == nil {
		st.cellEditor = text.NewEditor("")
	}
	return st
}

func (state *model) activeCSVTableDoc() *document.Document {
	doc := state.space.Current()
	if state.splitEnabled {
		doc = state.paneDocument(state.activePane)
	}
	return doc
}

func (state *model) isCSVTableActive(doc *document.Document) bool {
	if doc == nil || doc.LargeFile() != nil || state.csvTables == nil {
		return false
	}
	st := state.csvTables[doc]
	return st != nil && st.open
}

func (state *model) toggleCSVTable() {
	doc := state.activeCSVTableDoc()
	if doc == nil {
		return
	}
	if doc.LargeFile() != nil {
		state.notice = state.tr("CSV Table View is unavailable for huge read-only files", "超大只读文件暂不支持表格视图")
		return
	}
	st := state.ensureCSVTable(doc)
	st.open = !st.open
	st.scrollRow = 0
	if !st.open {
		state.requestEditorCommandFocus()
	}
	state.invalidator.Invalidate()
}

func (st *csvTableState) sync(doc *document.Document, lang string) {
	if doc == nil || doc.Editor == nil {
		return
	}
	src := doc.Editor.String()
	sigLen, sigHash := contentSignature(src)
	if st.table == nil || st.sigLen != sigLen || st.sigHash != sigHash {
		ext := strings.ToLower(filepath.Ext(doc.Name))
		if ext == ".ndjson" || ext == ".jsonl" || csvtable.LooksLikeNDJSON(src) {
			tbl, _ := csvtable.ParseNDJSON(src, 50_000)
			if tbl != nil {
				st.table, st.parseErr = tbl, nil
			} else {
				st.table, st.parseErr = csvtable.Parse(src, 0)
			}
		} else {
			var delim rune
			if strings.Contains(strings.ToLower(lang), "tsv") || ext == ".tsv" {
				delim = '\t'
			}
			st.table, st.parseErr = csvtable.Parse(src, delim)
		}
		st.sigLen, st.sigHash = sigLen, sigHash
		st.lastFilter = "\x00"
	}
	q := ""
	if st.filter != nil {
		q = st.filter.String()
	}
	if q != st.lastFilter {
		if st.table != nil && st.parseErr == nil {
			st.filtered = st.table.FilterRows(q)
			if st.sortCol >= 0 && st.sortCol < len(st.table.Headers) {
				st.table.SortRows(st.filtered, st.sortCol, st.sortAsc)
			}
		} else {
			st.filtered = nil
		}
		st.lastFilter = q
		st.scrollRow = 0
	}
}

func (state *model) paintCSVTable(canvas *gfx.Canvas, bounds gfx.Rect, pane int, doc *document.Document) {
	st := state.ensureCSVTable(doc)
	st.sync(doc, state.languageFor(doc))

	palette := state.palette()
	surface := state.settingsColors()
	canvas.Fill(bounds, palette.editorBackground)

	barH := float32(36)
	bar := gfx.Rect{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: barH}
	canvas.Fill(bar, surface.sidebar)
	canvas.Fill(gfx.Rect{X: bar.X, Y: bar.Y + barH - 1, Width: bar.Width, Height: 1}, surface.border)

	// Top controls (right to left)
	rx := bar.X + bar.Width - 10
	backLabel := state.tr("Source", "返回源码")
	backW := state.settingsButtonWidth(canvas, backLabel)
	backRect := gfx.Rect{X: rx - backW, Y: bar.Y + 5, Width: backW, Height: 26}
	rx = backRect.X - 6

	sqlLabel := "SQL"
	sqlW := state.settingsButtonWidth(canvas, sqlLabel)
	sqlRect := gfx.Rect{X: rx - sqlW, Y: bar.Y + 5, Width: sqlW, Height: 26}
	rx = sqlRect.X - 4

	mdLabel := "Markdown"
	mdW := state.settingsButtonWidth(canvas, mdLabel)
	mdRect := gfx.Rect{X: rx - mdW, Y: bar.Y + 5, Width: mdW, Height: 26}
	rx = mdRect.X - 4

	jsonLabel := "JSON"
	jsonW := state.settingsButtonWidth(canvas, jsonLabel)
	jsonRect := gfx.Rect{X: rx - jsonW, Y: bar.Y + 5, Width: jsonW, Height: 26}
	rx = jsonRect.X - 6

	if bar.Width >= 520 {
		expPrefix := state.tr("Export:", "导出:")
		expW := canvas.TextWidthWeight(expPrefix, 10.5, gfx.WeightMedium) + 4
		expRect := gfx.Rect{X: rx - expW, Y: bar.Y + 5, Width: expW, Height: 26}
		state.interfaceLabel(canvas, expPrefix, gfx.Rect{X: expRect.X, Y: bar.Y + 9, Width: expW, Height: 18}, palette.muted, 10.5)
		rx = expRect.X - 8
	}

	filterW := max(80, min(260, rx-(bar.X+12)))
	filterRect := gfx.Rect{X: bar.X + 10, Y: bar.Y + 5, Width: filterW, Height: 26}
	theme := state.uiTheme()
	theme.Metrics.ControlHeight, theme.Metrics.FontSizeM, theme.Metrics.RadiusControl = 26, 11, 6
	theme.Border, theme.Ring = surface.btnBorder, palette.accent
	theme.Background, theme.Foreground = surface.card, palette.text
	components.PaintInput(canvas, theme, filterRect, components.InputSnapshot{
		ID:              csvTableFilterID,
		Label:           state.tr("Filter CSV rows", "筛选表格行"),
		Placeholder:     state.tr("Filter rows…", "筛选行…"),
		Value:           st.filter.String(),
		PlatformEditing: canvas.Focused() == csvTableFilterID,
	})

	exportResult := func(title, body, ext string) {
		created := state.space.NewDocument()
		if title != "" {
			created.Name = title
		}
		if body != "" {
			created.Editor.Insert(body)
			created.Editor.ClearHistory()
		}
		if ext != "" {
			state.languages[created] = ext
		}
		state.showInActivePane(created)
		msg := state.tr("Exported table to new tab", "已将表格数据导出至新标签页")
		state.notice = msg
		state.showToast(msg)
		state.invalidator.Invalidate()
	}

	if state.settingsButton(canvas, csvExportJSONID, jsonRect, jsonLabel, false) && st.table != nil {
		if out, err := st.table.ExportJSON(st.filtered); err == nil {
			exportResult("export.json", out, ".json")
		}
	}
	if state.settingsButton(canvas, csvExportMDID, mdRect, mdLabel, false) && st.table != nil {
		exportResult("export.md", st.table.ExportMarkdown(st.filtered), ".md")
	}
	if state.settingsButton(canvas, csvExportSQLID, sqlRect, sqlLabel, false) && st.table != nil {
		base := strings.TrimSuffix(filepath.Base(doc.Name), filepath.Ext(doc.Name))
		exportResult("export.sql", st.table.ExportSQL(base, st.filtered), ".sql")
	}
	if state.settingsButton(canvas, csvCloseTableID, backRect, backLabel, false) {
		st.open = false
		state.requestEditorCommandFocus()
		state.invalidator.Invalidate()
		return
	}

	footerH := float32(26)
	formulaH := float32(34)
	formulaRect := gfx.Rect{X: bounds.X, Y: bounds.Y + barH, Width: bounds.Width, Height: formulaH}
	canvas.Fill(formulaRect, surface.card)
	canvas.Fill(gfx.Rect{X: formulaRect.X, Y: formulaRect.Y + formulaH - 1, Width: formulaRect.Width, Height: 1}, surface.border)

	coordLabel := "fx"
	hasCell := st.table != nil && st.editRow >= 0 && st.editRow < len(st.table.Rows) && st.editCol >= 0 && st.editCol < len(st.table.Headers)
	if hasCell {
		coordLabel = fmt.Sprintf("R%d C%d", st.editRow+1, st.editCol+1)
	}
	coordW := max(float32(38), canvas.TextWidthWeight(coordLabel, 10.5, gfx.WeightSemibold)+16)
	coordBox := gfx.Rect{X: formulaRect.X + 10, Y: formulaRect.Y + 5, Width: coordW, Height: 24}
	canvas.RoundedBorder(coordBox, 6, 1, surface.accentBorder, surface.accentSoft)
	canvas.LabelCenter(coordLabel, coordBox, gfx.TextStyle{Size: 10.5, Color: surface.accent, Weight: gfx.WeightSemibold, Mono: true})

	copyRowLabel := state.tr("Copy Row", "复制行 JSON")
	copyRowW := state.settingsButtonWidth(canvas, copyRowLabel)
	copyRowRect := gfx.Rect{X: formulaRect.X + formulaRect.Width - 10 - copyRowW, Y: formulaRect.Y + 4, Width: copyRowW, Height: 26}
	applyLabel := state.tr("Apply Cell", "应用修改")
	applyW := state.settingsButtonWidth(canvas, applyLabel)
	applyRect := gfx.Rect{X: copyRowRect.X - 6 - applyW, Y: formulaRect.Y + 4, Width: applyW, Height: 26}

	cellInW := max(60, applyRect.X-(coordBox.X+coordBox.Width+8)-8)
	cellInRect := gfx.Rect{X: coordBox.X + coordBox.Width + 8, Y: formulaRect.Y + 4, Width: cellInW, Height: 26}
	components.PaintInput(canvas, theme, cellInRect, components.InputSnapshot{
		ID:              csvCellInputID,
		Label:           state.tr("Cell value", "单元格内容"),
		Placeholder:     state.tr("Click any cell to inspect or edit…", "点击下方任意单元格即可查看或就地修改…"),
		Value:           st.cellEditor.String(),
		PlatformEditing: canvas.Focused() == csvCellInputID,
	})
	if state.settingsButton(canvas, csvCellApplyID, applyRect, applyLabel, hasCell) && hasCell {
		state.applyCSVCellEdit(doc, st)
	}
	if state.settingsButton(canvas, csvCopyRowJSONID, copyRowRect, copyRowLabel, false) && hasCell {
		if out, err := st.table.ExportJSON([]int{st.editRow}); err == nil {
			_ = app.SetClipboardText(out)
			msg := state.tr("Copied row JSON to clipboard", "已复制当前行 JSON")
			state.notice = msg
			state.showToast(msg)
		}
	}

	gridBounds := gfx.Rect{X: bounds.X, Y: bounds.Y + barH + formulaH, Width: bounds.Width, Height: max(40, bounds.Height-barH-formulaH-footerH)}
	canvas.HitWithOptions(csvTablePanelID, gridBounds, state.tr("CSV Table", "CSV 表格"), gfx.HitOptions{Role: gfx.RoleGroup})

	if st.parseErr != nil || st.table == nil || len(st.table.Headers) == 0 {
		msg := state.tr("No tabular rows found", "未检测到有效的表格数据")
		if st.parseErr != nil {
			msg = state.tr("CSV parse error: ", "CSV 解析错误：") + st.parseErr.Error()
		}
		state.interfaceLabel(canvas, msg, gridBounds.Inset(gfx.All(16)), palette.muted, 12)
		return
	}

	cols := st.table.Headers
	rowNumW := float32(48)
	availColW := max(80, gridBounds.Width-rowNumW)
	minColW := float32(108)
	visibleCols := min(len(cols), max(1, int(availColW/minColW)))
	if st.scrollCol >= len(cols) {
		st.scrollCol = 0
	}
	if st.scrollCol+visibleCols > len(cols) {
		st.scrollCol = max(0, len(cols)-visibleCols)
	}
	colW := availColW / float32(visibleCols)

	headerH := float32(28)
	headerRect := gfx.Rect{X: gridBounds.X, Y: gridBounds.Y, Width: gridBounds.Width, Height: headerH}
	canvas.Fill(headerRect, surface.tile)
	canvas.Fill(gfx.Rect{X: headerRect.X, Y: headerRect.Y + headerH - 1, Width: headerRect.Width, Height: 1}, surface.border)
	canvas.LabelCenter("#", gfx.Rect{X: headerRect.X, Y: headerRect.Y, Width: rowNumW, Height: headerH}, gfx.TextStyle{Size: 11, Color: palette.muted, Weight: gfx.WeightSemibold})
	canvas.Fill(gfx.Rect{X: headerRect.X + rowNumW - 1, Y: headerRect.Y, Width: 1, Height: headerH}, surface.border)

	for ci := 0; ci < visibleCols; ci++ {
		colIdx := st.scrollCol + ci
		cx := headerRect.X + rowNumW + float32(ci)*colW
		cell := gfx.Rect{X: cx, Y: headerRect.Y, Width: colW, Height: headerH}
		id := csvColScope.At(colIdx)
		if st.selectedCol == colIdx {
			canvas.Fill(cell, palette.selectedRow)
		} else if canvas.Hovered() == id {
			canvas.Fill(cell, surface.navHover)
		}
		title := cols[colIdx]
		if st.sortCol == colIdx {
			if st.sortAsc {
				title += " ↑"
			} else {
				title += " ↓"
			}
		}
		canvas.Label(canvas.FitLine(title, 11.5, gfx.WeightSemibold, cell.Width-14), cell.Inset(gfx.Insets{Left: 8, Right: 6}), gfx.TextStyle{Size: 11.5, Weight: gfx.WeightSemibold, Color: palette.text})
		canvas.Fill(gfx.Rect{X: cx + colW - 1, Y: headerRect.Y, Width: 1, Height: headerH}, surface.border)
		canvas.HitWithOptions(id, cell, cols[colIdx], gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
		if canvas.Clicked(id) {
			if st.sortCol == colIdx {
				st.sortAsc = !st.sortAsc
			} else {
				st.sortCol, st.sortAsc = colIdx, true
			}
			st.selectedCol = colIdx
			st.table.SortRows(st.filtered, colIdx, st.sortAsc)
			state.invalidator.Invalidate()
		}
	}

	rowH := float32(24)
	bodyRect := gfx.Rect{X: gridBounds.X, Y: gridBounds.Y + headerH, Width: gridBounds.Width, Height: max(0, gridBounds.Height-headerH)}
	st.visibleRows = max(1, int(bodyRect.Height/rowH))
	st.scrollRow = min(st.scrollRow, max(0, len(st.filtered)-st.visibleRows))

	canvas.Clip(bodyRect)
	for r := 0; r < st.visibleRows && st.scrollRow+r < len(st.filtered); r++ {
		rowPos := st.scrollRow + r
		srcRow := st.filtered[rowPos]
		ry := bodyRect.Y + float32(r)*rowH
		rowRect := gfx.Rect{X: bodyRect.X, Y: ry, Width: bodyRect.Width, Height: rowH}
		rowID := csvRowScope.At(rowPos)
		if st.selectedRow == rowPos {
			canvas.Fill(rowRect, palette.selectedRow)
		} else if canvas.Hovered() == rowID {
			canvas.Fill(rowRect, surface.navHover)
		} else if r%2 == 1 {
			canvas.Fill(rowRect, surface.sidebar)
		}
		canvas.Fill(gfx.Rect{X: rowRect.X, Y: rowRect.Y + rowH - 1, Width: rowRect.Width, Height: 1}, surface.divider)
		rowNumRect := gfx.Rect{X: rowRect.X, Y: rowRect.Y, Width: rowNumW, Height: rowH}
		canvas.LabelCenter(fmt.Sprintf("%d", srcRow+1), rowNumRect, gfx.TextStyle{Size: 10.5, Color: palette.muted, Mono: true})
		canvas.HitWithOptions(rowID, rowNumRect, fmt.Sprintf("Row %d", srcRow+1), gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
		if canvas.Clicked(rowID) {
			st.selectedRow = rowPos
		}
		canvas.Fill(gfx.Rect{X: rowRect.X + rowNumW - 1, Y: rowRect.Y, Width: 1, Height: rowH}, surface.divider)

		rowData := st.table.Rows[srcRow]
		for ci := 0; ci < visibleCols; ci++ {
			colIdx := st.scrollCol + ci
			cx := rowRect.X + rowNumW + float32(ci)*colW
			val := ""
			if colIdx < len(rowData) {
				val = rowData[colIdx]
			}
			cellRect := gfx.Rect{X: cx, Y: rowRect.Y, Width: colW, Height: rowH}
			isActiveCell := st.editRow == srcRow && st.editCol == colIdx
			if isActiveCell {
				canvas.RoundedBorder(cellRect.Inset(gfx.All(1)), 4, 1.5, surface.accent, surface.accentSoft)
			} else if st.selectedCol == colIdx {
				tint := palette.selectedRow
				tint.Alpha *= 0.35
				canvas.Fill(cellRect, tint)
			}
			canvas.Label(canvas.FitLine(val, 11, gfx.WeightRegular, cellRect.Width-14), cellRect.Inset(gfx.Insets{Left: 8, Right: 6}), gfx.TextStyle{Size: 11, Color: palette.text, Mono: true})
			canvas.Fill(gfx.Rect{X: cx + colW - 1, Y: rowRect.Y, Width: 1, Height: rowH}, surface.divider)
			cellHitID := csvCellScope.At(rowPos*max(1, len(cols)) + colIdx)
			canvas.HitWithOptions(cellHitID, cellRect, fmt.Sprintf("R%dC%d %s", srcRow+1, colIdx+1, val), gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
			if canvas.Clicked(cellHitID) {
				st.selectedRow = rowPos
				st.selectedCol = colIdx
				st.editRow = srcRow
				st.editCol = colIdx
				st.cellEditor = text.NewEditor(val)
			}
		}
	}
	canvas.Unclip()

	// Footer summary + column stats
	footer := gfx.Rect{X: bounds.X, Y: bounds.Y + bounds.Height - footerH, Width: bounds.Width, Height: footerH}
	canvas.Fill(footer, surface.sidebar)
	canvas.Fill(gfx.Rect{X: footer.X, Y: footer.Y, Width: footer.Width, Height: 1}, surface.border)
	summary := fmt.Sprintf(state.tr("%d / %d rows · %d columns", "共 %d / %d 行 · %d 列"), len(st.filtered), len(st.table.Rows), len(st.table.Headers))
	if st.selectedCol >= 0 && st.selectedCol < len(st.table.Headers) {
		cs := st.table.ColumnStats(st.filtered, st.selectedCol)
		summary += fmt.Sprintf(state.tr("   |   Col %q: %d distinct", "   |   列 %q：唯一 %d"), st.table.Headers[st.selectedCol], cs.Distinct)
		if cs.HasNumeric {
			summary += fmt.Sprintf(state.tr(" · Sum %.4g · Avg %.4g", " · 求和 %.4g · 均值 %.4g"), cs.Sum, cs.Avg)
		}
	}
	state.interfaceLabel(canvas, summary, footer.Inset(gfx.Insets{Left: 10, Right: 10}), palette.muted, 11)
}

func (state *model) applyCSVCellEdit(doc *document.Document, st *csvTableState) {
	if doc == nil || st == nil || st.table == nil || doc.LargeFile() != nil || state.isReadOnly(doc) {
		return
	}
	if !st.table.SetCell(st.editRow, st.editCol, st.cellEditor.String()) {
		return
	}
	serialized, err := st.table.Serialize()
	if err != nil {
		state.notice = err.Error()
		return
	}
	state.recordLocalHistory(doc, "format")
	if err := replaceDocumentText(doc, serialized); err != nil {
		state.notice = err.Error()
		return
	}
	st.sigLen, st.sigHash = contentSignature(serialized)
	msg := state.tr("Updated CSV cell (Ctrl/Cmd+Z to undo)", "已更新单元格并写回源码（支持 Ctrl/Cmd+Z 撤销）")
	state.notice = msg
	state.showToast(msg)
	state.invalidator.Invalidate()
}
