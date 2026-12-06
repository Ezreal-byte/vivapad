package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/compare"
	"vivapad/internal/document"
	"vivapad/internal/syntax"
	"vivapad/internal/texttools"
)

const (
	compareMenu             = "Compare"
	compareSplitCommand     = "Compare Split Views"
	compareSavedCommand     = "Compare with Saved"
	compareClipboardCommand = "Compare with Clipboard"
	nextDiffCommand         = "Next Difference"
	previousDiffCommand     = "Previous Difference"
	clearCompareCommand     = "Clear Compare"
	compareLineLimit        = 1_000_000
)

var compareCommands = []string{compareSplitCommand, compareSavedCommand, compareClipboardCommand, compareGitHeadCommand, nextDiffCommand, previousDiffCommand, clearCompareCommand}

var readCompareClipboard = app.ClipboardText

var (
	comparePreviewID          = tree.ID(page, "compare-saved-preview")
	compareScrollID           = tree.ID(page, "compare-saved-scrollbar")
	compareHorizID            = tree.ID(page, "compare-saved-horizontal")
	compareSemanticID         = tree.ID(page, "compare-semantic")
	compareCopyHunkID         = tree.ID(page, "compare-copy-hunk")
	compareApplyAllID         = tree.ID(page, "compare-apply-all")
	compareBridgeApplyScope   = tree.Sub(page, tree.Name("compare-bridge-apply"))
	compareBridgeApplyLeftScp = tree.Sub(page, tree.Name("compare-bridge-apply-left"))
)

var writeCompareClipboard = app.SetClipboardText

type compareView struct {
	owner              *model
	docs               [2]*document.Document
	revs               [2]uint64
	hasRevs            bool
	values             [2]string
	starts             [2][]int
	result             compare.LineDiff
	options            compare.Options
	lastOptions        compare.Options
	forceRefresh       bool
	current            int
	seen               [2]float32
	positionDirty      bool
	reveal             bool
	saved              bool
	clipboard          bool
	gitHead            bool
	savedPane          int
	wasSplit           bool
	preview            components.CodeEditor
	previewMultiline   *syntax.MultilineHighlighter
	palette            *themePalette
	marks              [2][]components.CodeEditorMarkLayer
	bars               [2][]components.CodeEditorGutterBar
	semanticNormalized bool
}

func (view *compareView) isPreview() bool {
	return view.saved || view.clipboard || view.gitHead
}

func (state *model) compareCommand(command string) bool {
	switch command {
	case compareGitHeadCommand:
		state.compareWithGitHEAD()
		state.invalidator.Invalidate()
		return true
	case compareSplitCommand, compareSavedCommand, compareClipboardCommand:
		if command == compareSplitCommand && !state.splitEnabled && len(state.space.Documents) >= 2 {
			state.toggleSplit()
		}
		view := &compareView{owner: state, current: -1, wasSplit: state.splitEnabled, positionDirty: true}
		switch command {
		case compareSplitCommand:
			if !state.splitEnabled || state.paneDocument(0) == state.paneDocument(1) {
				state.notice = "Open two different documents in Split View to compare them"
				return true
			}
			view.docs = [2]*document.Document{state.paneDocument(0), state.paneDocument(1)}
		case compareSavedCommand:
			doc := state.space.Current()
			if doc.Path == "" {
				state.notice = "Save this document before comparing it with disk"
				return true
			}
			if !canCompareDocument(doc) {
				state.notice = "Compare is unavailable for large documents"
				return true
			}
			saved, err := document.ReadSearchSource(doc.Path, doc.Encoding(), document.LargeFileThreshold-1)
			if err != nil {
				state.notice = "Compare with Saved: " + err.Error()
				return true
			}
			view.saved, view.savedPane = true, 1-state.activePane
			view.docs[1-view.savedPane] = doc
			view.values[view.savedPane] = saved.Text
		case compareClipboardCommand:
			doc := state.space.Current()
			if !canCompareDocument(doc) {
				state.notice = "Compare is unavailable for large documents"
				return true
			}
			clipText, err := readCompareClipboard()
			if err != nil {
				state.notice = state.tr("Compare with Clipboard: ", "与剪贴板对比失败：") + err.Error()
				return true
			}
			normalized := strings.ReplaceAll(strings.ReplaceAll(clipText, "\r\n", "\n"), "\r", "\n")
			view.clipboard, view.savedPane = true, 1-state.activePane
			view.docs[1-view.savedPane] = doc
			view.values[view.savedPane] = normalized
		}
		if !view.refresh() {
			state.notice = "Compare is unavailable for large documents"
			return true
		}
		state.comparison = view
		state.notice = view.status()
	case nextDiffCommand, previousDiffCommand:
		view := state.activeComparison()
		if view == nil {
			state.notice = "No active comparison"
			return true
		}
		if len(view.result.Hunks) > 0 {
			count := len(view.result.Hunks)
			if command == nextDiffCommand {
				view.current = (view.current + 1) % count
			} else if view.current <= 0 {
				view.current = count - 1
			} else {
				view.current--
			}
			view.reveal = true
			for side, doc := range view.docs {
				if doc != nil {
					doc.Editor.MoveTo(doc.Editor.RuneIndex(view.hunkOffset(side)), false)
				}
			}
		}
		state.notice = view.status()
	case clearCompareCommand:
		state.clearComparison()
		state.notice = "Comparison cleared"
	default:
		return false
	}
	state.invalidator.Invalidate()
	return true
}

func (state *model) clearComparison() {
	if state.comparison != nil {
		state.comparison = nil
		state.syncNeedsCapture = true
	}
}

func canCompareDocument(doc *document.Document) bool {
	if doc == nil || doc.LargeFile() != nil || doc.Editor == nil {
		return false
	}
	return int64(doc.Editor.RuneCount()) < document.LargeFileThreshold
}

func (state *model) activeComparison() *compareView {
	view := state.comparison
	if view == nil {
		return nil
	}
	previewMode := view.isPreview()
	if state.distractionFree || state.splitEnabled != view.wasSplit ||
		previewMode && (state.activePane == view.savedPane || state.space.Current() != view.docs[1-view.savedPane]) ||
		!previewMode && view.docs != [2]*document.Document{state.paneDocument(0), state.paneDocument(1)} {
		state.clearComparison()
		state.notice = "Comparison cleared"
		return nil
	}
	return view
}

func (view *compareView) refresh() bool {
	values := view.values
	revs := view.revs
	for side, doc := range view.docs {
		if doc != nil {
			if !canCompareDocument(doc) {
				return false
			}
			if doc.Editor.CompositionActive() {
				return true
			}
			revs[side] = doc.Editor.TrackEdits()
			if view.owner != nil {
				values[side] = view.owner.cachedDocText(doc)
			} else {
				values[side] = doc.Editor.String()
			}
			if int64(len(values[side])) >= document.LargeFileThreshold {
				return false
			}
		}
	}
	if !view.forceRefresh && view.starts[0] != nil &&
		((view.hasRevs && revs == view.revs && values == view.values) || values == view.values) &&
		view.options == view.lastOptions {
		return true
	}
	for _, value := range values {
		if int64(len(value)) >= document.LargeFileThreshold || strings.Count(value, "\n") >= compareLineLimit {
			return false
		}
	}
	view.values = values
	view.revs, view.hasRevs = revs, true
	view.lastOptions, view.forceRefresh = view.options, false
	view.result = compare.DiffLinesWithOptions(values[0], values[1], view.options)
	for side, value := range values {
		starts := append(view.starts[side][:0], 0)
		for offset := 0; offset < len(value); offset++ {
			if value[offset] == '\n' {
				starts = append(starts, offset+1)
			}
		}
		view.starts[side] = starts
	}
	if view.current >= len(view.result.Hunks) {
		view.current = len(view.result.Hunks) - 1
	}
	view.palette, view.positionDirty, view.reveal = nil, true, false
	return true
}

func (view *compareView) status() string {
	count := len(view.result.Hunks)
	if count == 0 {
		return "Compare: files are identical"
	}
	message := fmt.Sprintf("Compare: %d difference blocks", count)
	if view.current >= 0 {
		message = fmt.Sprintf("Compare: difference %d of %d", view.current+1, count)
	}
	if view.result.Approximate {
		message += " (dense changes grouped)"
	}
	return message
}

func (view *compareView) offset(side, line int) int {
	if line >= len(view.starts[side]) {
		return len(view.values[side])
	}
	return view.starts[side][line]
}

func (view *compareView) hunkOffset(side int) int {
	start, _ := view.result.Hunks[view.current].Range(side)
	return view.offset(side, start)
}

func inlineDiffSpans(lineText, peerText string) []text.Span {
	lineTrimmed := strings.TrimRight(lineText, "\r\n")
	peerTrimmed := strings.TrimRight(peerText, "\r\n")
	if lineTrimmed == peerTrimmed {
		return nil
	}
	prefix := 0
	limit := min(len(lineTrimmed), len(peerTrimmed))
	for prefix < limit && lineTrimmed[prefix] == peerTrimmed[prefix] {
		prefix++
	}
	// Back off if we split a UTF-8 multi-byte rune.
	for prefix > 0 && prefix < len(lineTrimmed) && lineTrimmed[prefix]&0xC0 == 0x80 {
		prefix--
	}
	suffix := 0
	for suffix < len(lineTrimmed)-prefix && suffix < len(peerTrimmed)-prefix &&
		lineTrimmed[len(lineTrimmed)-1-suffix] == peerTrimmed[len(peerTrimmed)-1-suffix] {
		suffix++
	}
	end := len(lineTrimmed) - suffix
	for end < len(lineTrimmed) && lineTrimmed[end]&0xC0 == 0x80 {
		end++
	}
	peerEnd := len(peerTrimmed) - (len(lineTrimmed) - end)
	if end <= prefix {
		return nil
	}
	if peerEnd <= prefix {
		return []text.Span{{Start: prefix, End: end}}
	}
	midLine := lineTrimmed[prefix:end]
	midPeer := peerTrimmed[prefix:peerEnd]
	a := make([]rune, 0, len(midLine))
	offsets := make([]int, 0, len(midLine)+1)
	for pos, r := range midLine {
		a = append(a, r)
		offsets = append(offsets, pos)
	}
	offsets = append(offsets, len(midLine))
	b := []rune(midPeer)
	if len(a) == 0 || len(b) == 0 || len(a)*len(b) > 65536 {
		return []text.Span{{Start: prefix, End: end}}
	}
	cols := len(b) + 1
	dp := make([]int, (len(a)+1)*cols)
	for i := len(a) - 1; i >= 0; i-- {
		row := i * cols
		nextRow := (i + 1) * cols
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[row+j] = dp[nextRow+j+1] + 1
			} else {
				dp[row+j] = max(dp[nextRow+j], dp[row+j+1])
			}
		}
	}
	matched := make([]bool, len(a))
	for i, j := 0, 0; i < len(a) && j < len(b); {
		if a[i] == b[j] {
			matched[i] = true
			i++
			j++
		} else if dp[(i+1)*cols+j] >= dp[i*cols+j+1] {
			i++
		} else {
			j++
		}
	}
	var spans []text.Span
	for i := 0; i < len(a); {
		if matched[i] {
			i++
			continue
		}
		startI := i
		for i < len(a) && !matched[i] {
			i++
		}
		spans = append(spans, text.Span{
			Start: prefix + offsets[startI],
			End:   prefix + offsets[i],
		})
	}
	if len(spans) == 0 {
		return []text.Span{{Start: prefix, End: end}}
	}
	return spans
}

func (view *compareView) style(palette *themePalette) {
	if view.palette == palette {
		return
	}
	view.palette = palette
	for side := range view.values {
		layers := make([]components.CodeEditorMarkLayer, len(palette.diff)+1)
		for index, color := range palette.diff {
			layers[index].Color = color
			layers[index].Color.Alpha = 0.16
		}
		inlineSide := side
		if view.isPreview() && view.savedPane == 1 {
			inlineSide = 1 - side
		}
		layers[len(palette.diff)].Color = palette.diff[inlineSide]
		layers[len(palette.diff)].Color.Alpha = 0.36
		bars := view.bars[side][:0]
		for _, hunk := range view.result.Hunks {
			start, end := hunk.Range(side)
			peerStart, peerEnd := hunk.Range(1 - side)
			for line := start; line < end; line++ {
				kind := side
				if view.isPreview() && view.savedPane == 1 {
					kind = 1 - side
				}
				peerLine := -1
				if line-start < peerEnd-peerStart {
					kind = 2
					peerLine = peerStart + (line - start)
				}
				color := palette.diff[kind]
				bars = append(bars, components.CodeEditorGutterBar{Line: line, Fill: color, Stroke: color})
				from, to := view.offset(side, line), view.offset(side, line+1)
				if from < to {
					layers[kind].Spans = append(layers[kind].Spans, text.Span{Start: from, End: to})
					if peerLine >= 0 {
						pFrom, pTo := view.offset(1-side, peerLine), view.offset(1-side, peerLine+1)
						for _, span := range inlineDiffSpans(view.values[side][from:to], view.values[1-side][pFrom:pTo]) {
							layers[len(palette.diff)].Spans = append(layers[len(palette.diff)].Spans, text.Span{Start: from + span.Start, End: from + span.End})
						}
					}
				}
			}
		}
		view.marks[side], view.bars[side] = layers, bars
	}
}

func (view *compareView) decorate(snapshot *components.CodeEditorSnapshot, side int, palette *themePalette) {
	if len(view.bars[side]) == 0 || snapshot.Value != view.values[side] {
		return
	}
	snapshot.MarkLayers = append(snapshot.MarkLayers, view.marks[side]...)
	decorations := components.CodeEditorDecorations{GutterWidth: 9, GutterBackground: palette.gutter, GutterBars: view.bars[side]}
	if current, ok := snapshot.Decorations.(*components.CodeEditorDecorations); ok {
		decorations.IndicatorLayers = current.IndicatorLayers
		decorations.GutterBars = append(slices.Clone(current.GutterBars), view.bars[side]...)
		sort.SliceStable(decorations.GutterBars, func(first, second int) bool {
			return decorations.GutterBars[first].Line < decorations.GutterBars[second].Line
		})
	}
	snapshot.Decorations = &decorations
}

func (state *model) paintComparison(canvas *gfx.Canvas, bounds gfx.Rect, view *compareView) {
	palette := state.palette()
	view.style(palette)
	const barHeight = float32(32)
	bar := gfx.Rect{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: barHeight}
	canvas.Fill(bar, palette.tabs)
	canvas.Fill(gfx.Rect{X: bar.X, Y: bar.Y + bar.Height - 1, Width: bar.Width, Height: 1}, palette.chromeLine)
	count := len(view.result.Hunks)
	badgeText := state.tr("Identical", "完全一致")
	if count > 0 {
		if view.current >= 0 {
			h := view.result.Hunks[view.current]
			dl := h.LeftEnd - h.LeftStart
			dr := h.RightEnd - h.RightStart
			if dl != dr {
				badgeText = fmt.Sprintf(state.tr("Diff %d/%d (-%d/+%d)", "差异 %d/%d (-%d/+%d)"), view.current+1, count, dl, dr)
			} else {
				badgeText = fmt.Sprintf(state.tr("Diff %d / %d", "差异 %d / %d"), view.current+1, count)
			}
		} else {
			badgeText = fmt.Sprintf(state.tr("%d diffs", "%d 处差异"), count)
		}
	}
	rightX := bar.X + bar.Width - 10
	closeBtn := gfx.Rect{X: rightX - 68, Y: bar.Y + 4, Width: 68, Height: 24}
	nextBtn := gfx.Rect{X: closeBtn.X - 60, Y: bar.Y + 4, Width: 56, Height: 24}
	prevBtn := gfx.Rect{X: nextBtn.X - 60, Y: bar.Y + 4, Width: 56, Height: 24}
	copyHunkBtn := gfx.Rect{X: prevBtn.X - 52, Y: bar.Y + 4, Width: 48, Height: 24}
	applyAllBtn := gfx.Rect{X: copyHunkBtn.X - 58, Y: bar.Y + 4, Width: 54, Height: 24}
	applyRightBtn := gfx.Rect{X: applyAllBtn.X - 32, Y: bar.Y + 4, Width: 28, Height: 24}
	applyLeftBtn := gfx.Rect{X: applyRightBtn.X - 32, Y: bar.Y + 4, Width: 28, Height: 24}
	cursorX := applyLeftBtn.X
	surface := state.settingsColors()
	diffAction := func(id gfx.ID, rect gfx.Rect, label string, active, disabled bool) bool {
		bg, fg := palette.toolbar, palette.text
		border := palette.border
		if disabled {
			fg = palette.muted
		} else if active {
			bg = surface.accentSoft
			fg = surface.accent
			border = surface.accentBorder
		} else if canvas.Hovered() == id {
			bg = palette.hover
		}
		canvas.RoundedBorder(rect, 5, 1, border, bg)
		canvas.LabelCenter(canvas.FitLine(label, 11, gfx.WeightRegular, rect.Width-6), rect, gfx.TextStyle{Size: 11, Color: fg})
		canvas.HitWithOptions(id, rect, label, gfx.HitOptions{Role: gfx.RoleButton, Disabled: disabled})
		return !disabled && canvas.Clicked(id)
	}
	if bar.Width >= 660 {
		eolBtn := gfx.Rect{X: cursorX - 42, Y: bar.Y + 4, Width: 36, Height: 24}
		caseBtn := gfx.Rect{X: eolBtn.X - 44, Y: bar.Y + 4, Width: 40, Height: 24}
		spaceBtn := gfx.Rect{X: caseBtn.X - 48, Y: bar.Y + 4, Width: 44, Height: 24}
		if diffAction(compareSpaceID, spaceBtn, state.tr("Space", "空白"), view.options.IgnoreWhitespace, false) {
			view.options.IgnoreWhitespace = !view.options.IgnoreWhitespace
			view.forceRefresh = true
			view.refresh()
			state.notice = view.status()
		}
		if diffAction(compareCaseID, caseBtn, state.tr("Case", "大小写"), view.options.IgnoreCase, false) {
			view.options.IgnoreCase = !view.options.IgnoreCase
			view.forceRefresh = true
			view.refresh()
			state.notice = view.status()
		}
		if diffAction(compareEOLID, eolBtn, state.tr("EOL", "换行"), view.options.IgnoreEOL, false) {
			view.options.IgnoreEOL = !view.options.IgnoreEOL
			view.forceRefresh = true
			view.refresh()
			state.notice = view.status()
		}
		cursorX = spaceBtn.X
		if bar.Width >= 780 {
			semBtn := gfx.Rect{X: cursorX - 68, Y: bar.Y + 4, Width: 64, Height: 24}
			if diffAction(compareSemanticID, semBtn, state.tr("JSON/XML", "语义归一"), view.semanticNormalized, false) {
				state.normalizeComparisonStructured(view)
			}
			cursorX = semBtn.X
		}
	}
	badgeW := canvas.TextWidth(badgeText, 11) + 14
	badgeRect := gfx.Rect{X: cursorX - badgeW - 8, Y: bar.Y + 5, Width: badgeW, Height: 22}
	if badgeRect.X > bar.X+70 {
		canvas.RoundedBorder(badgeRect, 4, 1, palette.chromeLine, palette.popup)
		canvas.LabelCenter(badgeText, badgeRect, gfx.TextStyle{Size: 11, Color: palette.accent})
	}
	canApplyRight := count > 0 && view.docs[1] != nil && !state.isReadOnly(view.docs[1])
	canApplyLeft := count > 0 && view.docs[0] != nil && !state.isReadOnly(view.docs[0])
	if diffAction(compareApplyLeftID, applyLeftBtn, "←", false, !canApplyLeft) {
		state.applyCompareHunkAt(view, max(0, view.current), 1, 0)
	}
	if diffAction(compareApplyRightID, applyRightBtn, "→", false, !canApplyRight) {
		state.applyCompareHunkAt(view, max(0, view.current), 0, 1)
	}
	applyAllToRight := canApplyRight && (!canApplyLeft || state.activePane == 0)
	allLabel := state.tr("All →", "全采纳→")
	if !applyAllToRight && canApplyLeft {
		allLabel = state.tr("← All", "←全采纳")
	}
	if diffAction(compareApplyAllID, applyAllBtn, allLabel, false, !canApplyRight && !canApplyLeft) {
		if applyAllToRight {
			state.applyAllCompareHunks(view, 0, 1)
		} else {
			state.applyAllCompareHunks(view, 1, 0)
		}
	}
	if diffAction(compareCopyHunkID, copyHunkBtn, state.tr("Copy", "复制块"), false, count == 0) {
		state.copyCurrentCompareHunk(view)
	}
	if diffAction(comparePrevID, prevBtn, state.tr("↑ Prev", "↑ 上一处"), false, count == 0) {
		state.command(previousDiffCommand)
	}
	if diffAction(compareNextID, nextBtn, state.tr("↓ Next", "↓ 下一处"), false, count == 0) {
		state.command(nextDiffCommand)
	}
	if diffAction(compareCloseID, closeBtn, state.tr("Exit ×", "退出 ×"), false, false) {
		state.command(clearCompareCommand)
		return
	}
	previewSuffix := state.tr(" (Saved)", "（已保存）")
	previewHeaderSuffix := state.tr(" (Saved, Read-Only)", "（已保存，只读）")
	previewLabel := state.tr("Saved version (Read-Only)", "已保存版本（只读）")
	if view.clipboard {
		previewSuffix = state.tr(" (Clipboard)", "（剪贴板）")
		previewHeaderSuffix = state.tr(" (Clipboard, Read-Only)", "（剪贴板，只读）")
		previewLabel = state.tr("Clipboard snapshot (Read-Only)", "剪贴板快照（只读）")
	} else if view.gitHead {
		previewSuffix = " (Git HEAD)"
		previewHeaderSuffix = state.tr(" (Git HEAD, Read-Only)", "（Git HEAD，只读）")
		previewLabel = state.tr("Git HEAD revision (Read-Only)", "Git HEAD 版本（只读）")
	}
	leftLabel := ""
	if view.docs[0] != nil {
		leftLabel = view.docs[0].Name
	} else if view.docs[1] != nil {
		leftLabel = view.docs[1].Name + previewSuffix
	}
	rightLabel := ""
	if view.docs[1] != nil {
		rightLabel = view.docs[1].Name
	} else if view.docs[0] != nil {
		rightLabel = view.docs[0].Name + previewSuffix
	}
	title := canvas.FitLine(leftLabel+"  ⇄  "+rightLabel, 11, gfx.WeightSemibold, max(40, badgeRect.X-bar.X-18))
	canvas.Label(title, gfx.Rect{X: bar.X + 10, Y: bar.Y, Width: max(40, badgeRect.X-bar.X-18), Height: bar.Height}, gfx.TextStyle{Size: 11, Weight: gfx.WeightSemibold, Color: palette.text})
	bounds.Y, bounds.Height = bounds.Y+barHeight, max(40, bounds.Height-barHeight)
	bridgeW := float32(8)
	if bounds.Width >= 680 && count > 0 {
		bridgeW = 26
		if canApplyLeft && canApplyRight {
			bridgeW = 38
		}
	}
	position := max(120, min(bounds.Width-120-bridgeW, state.splitPosition(bounds.Width)-(bridgeW-8)/2))
	divider := gfx.Rect{X: bounds.X + position, Y: bounds.Y, Width: bridgeW, Height: bounds.Height}
	canvas.Fill(divider, palette.tabs)
	canvas.Fill(gfx.Rect{X: divider.X, Y: divider.Y, Width: 1, Height: divider.Height}, palette.chromeLine)
	canvas.Fill(gfx.Rect{X: divider.X + divider.Width - 1, Y: divider.Y, Width: 1, Height: divider.Height}, palette.chromeLine)
	if bridgeW == 8 && state.splitEnabled && !view.isPreview() {
		canvas.HitWithOptions(splitterID, divider, state.tr("Resize editor views", "调整左右分栏宽度"), gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeHorizontal})
	}
	left := gfx.Rect{X: bounds.X, Y: bounds.Y, Width: position, Height: bounds.Height}
	right := gfx.Rect{X: divider.X + divider.Width, Y: bounds.Y, Width: max(60, bounds.Width-position-bridgeW), Height: bounds.Height}
	for side, pane := range [2]gfx.Rect{left, right} {
		var label string
		if doc := view.docs[side]; doc != nil {
			label = doc.Name
			if view.isPreview() {
				label += state.tr(" (Current)", "（当前）")
			}
		} else {
			label = view.docs[1-side].Name + previewHeaderSuffix
		}
		header := gfx.Rect{X: pane.X, Y: pane.Y, Width: pane.Width, Height: 23}
		canvas.Border(header, 1, palette.border, palette.tabs)
		smallLabel(canvas, canvas.FitLine(label, 11, gfx.WeightRegular, max(0, header.Width-16)), header.Inset(gfx.All(5)), palette.text, 11)
		pane.Y, pane.Height = pane.Y+header.Height, pane.Height-header.Height
		if doc := view.docs[side]; doc != nil {
			state.paintPane(canvas, pane, side, doc)
		} else {
			theme := state.editorTheme()
			peerDoc := view.docs[1-side]
			previewLang := ""
			if peerDoc != nil {
				previewLang = state.languageFor(peerDoc)
			}
			var previewHighlight func(string, string, []components.CodeEditorRun) []components.CodeEditorRun
			var previewHighlightLine func(string, int, string, []components.CodeEditorRun) []components.CodeEditorRun
			if previewLang != "" && previewLang != ".nfo" {
				previewHighlight = state.syntax.Highlight
				if syntax.SupportsMultilineContext(previewLang) && len(view.values[side]) < asyncHighlightThresholdBytes {
					if view.previewMultiline == nil || view.previewMultiline.Mode() != strings.ToLower(previewLang) {
						view.previewMultiline = syntax.NewMultilineHighlighter(previewLang, &state.syntax)
					}
					previewHighlightLine = view.previewMultiline.ForText(view.values[side])
				}
			}
			snapshot := components.CodeEditorSnapshot{ID: comparePreviewID, Label: previewLabel, ReadOnly: true,
				Value: view.values[side], FontSize: float32(state.paneFontSize(1 - side)), MonoFace: state.editorMonoFace(), TabWidth: state.tabWidth,
				LineNumbers: state.showLineNumbers, Wrap: state.wrap, ScrollbarID: compareScrollID, HorizontalScrollbarID: compareHorizID,
				Language: previewLang, Highlight: previewHighlight, HighlightLine: previewHighlightLine}
			if previewHighlight != nil {
				var styleTokens map[gfx.Color]gfx.Color
				if state.editorStyle != nil {
					styleTokens = state.editorStyle.tokens
				}
				state.renderTheme.ApplyColors(previewLang, &snapshot, styleTokens)
			}
			view.decorate(&snapshot, side, palette)
			view.preview.Paint(canvas, theme, pane, snapshot)
		}
	}
	if bridgeW >= 24 && count > 0 {
		state.paintCompareBridgeConnectors(canvas, divider, bounds.Y+23, max(0, bounds.Height-23), view, canApplyLeft, canApplyRight)
	}
	state.syncCompareAfterPaint(view)
	if !view.isPreview() {
		state.syncScrollAfterPaint()
	}
}

func (state *model) compareEditor(view *compareView, side int) *components.CodeEditor {
	if view.isPreview() && side == view.savedPane {
		return &view.preview
	}
	return state.codeEditorForPane(side)
}

func (state *model) paintCompareBridgeConnectors(canvas *gfx.Canvas, divider gfx.Rect, contentTop, contentH float32, view *compareView, canApplyLeft, canApplyRight bool) {
	if contentH < 32 {
		return
	}
	palette := state.palette()
	surface := state.settingsColors()
	leftEd := state.compareEditor(view, 0)
	rightEd := state.compareEditor(view, 1)
	canvas.Clip(gfx.Rect{X: divider.X, Y: contentTop, Width: divider.Width, Height: contentH})
	lastPillEnd := contentTop + 2
	appliedIdx := -1
	appliedDir := 0 // 1 = left->right, -1 = right->left
	for idx, h := range view.result.Hunks {
		ly0, lok := leftEd.YAtOffset(view.offset(0, h.LeftStart))
		ry0, rok := rightEd.YAtOffset(view.offset(1, h.RightStart))
		if !lok && !rok {
			continue
		}
		ly := contentTop + (ly0 - leftEd.ScrollY()) + 8
		ry := contentTop + (ry0 - rightEd.ScrollY()) + 8
		if !lok {
			ly = ry
		} else if !rok {
			ry = ly
		}
		minY, maxY := min(ly, ry), max(ly, ry)+18
		if maxY < contentTop || minY > contentTop+contentH {
			continue
		}
		bandTint := palette.diff[2]
		bandTint.Alpha = 0.22
		if idx == view.current {
			bandTint = palette.accent
			bandTint.Alpha = 0.34
		}
		canvas.Fill(gfx.Rect{X: divider.X + 1, Y: max(contentTop, minY), Width: divider.Width - 2, Height: max(3, min(contentTop+contentH, maxY)-max(contentTop, minY))}, bandTint)
		// Alignment ticks at left and right edges of bridge
		tickColor := palette.diff[2]
		if idx == view.current {
			tickColor = palette.accent
		}
		canvas.Fill(gfx.Rect{X: divider.X + 1, Y: ly, Width: 5, Height: 2}, tickColor)
		canvas.Fill(gfx.Rect{X: divider.X + divider.Width - 6, Y: ry, Width: 5, Height: 2}, tickColor)

		if !canApplyRight && !canApplyLeft {
			continue
		}
		pillY := (ly + ry) / 2
		if pillY < lastPillEnd || pillY+18 > contentTop+contentH-2 {
			continue
		}
		if canApplyLeft && canApplyRight && divider.Width >= 36 {
			halfW := (divider.Width - 7) / 2
			leftPill := gfx.Rect{X: divider.X + 2, Y: pillY, Width: halfW, Height: 18}
			rightPill := gfx.Rect{X: leftPill.X + halfW + 3, Y: pillY, Width: halfW, Height: 18}
			lID := compareBridgeApplyLeftScp.At(idx)
			rID := compareBridgeApplyScope.At(idx)
			for _, item := range []struct {
				id   gfx.ID
				rect gfx.Rect
				txt  string
				hint string
				dir  int
			}{
				{lID, leftPill, "←", state.tr("Accept right into left", "采用右侧块到左侧"), -1},
				{rID, rightPill, "→", state.tr("Accept left into right", "采用左侧块到右侧"), 1},
			} {
				bg, fg, border := surface.card, palette.text, palette.border
				if idx == view.current {
					bg, fg, border = surface.accentSoft, surface.accent, surface.accentBorder
				}
				if canvas.Hovered() == item.id {
					bg, fg, border = palette.accent, surface.primaryText, palette.accent
				}
				canvas.RoundedBorder(item.rect, 4, 1, border, bg)
				canvas.LabelCenter(item.txt, item.rect, gfx.TextStyle{Size: 9.5, Weight: gfx.WeightSemibold, Color: fg})
				canvas.HitWithOptions(item.id, item.rect, item.hint, gfx.HitOptions{Role: gfx.RoleButton, Hint: item.hint, SkipFocus: true})
				if canvas.Clicked(item.id) {
					appliedIdx, appliedDir = idx, item.dir
				}
			}
		} else {
			pill := gfx.Rect{X: divider.X + 3, Y: pillY, Width: divider.Width - 6, Height: 18}
			btnID := compareBridgeApplyScope.At(idx)
			arrow, hint := "→", state.tr("Apply hunk to right", "应用此差异块到右侧")
			dir := 1
			if !canApplyRight {
				arrow, hint, dir = "←", state.tr("Apply hunk to left", "应用此差异块到左侧"), -1
			}
			bg, fg, border := surface.card, palette.text, palette.border
			if idx == view.current {
				bg, fg, border = surface.accentSoft, surface.accent, surface.accentBorder
			}
			if canvas.Hovered() == btnID {
				bg, fg, border = palette.accent, surface.primaryText, palette.accent
			}
			canvas.RoundedBorder(pill, 4, 1, border, bg)
			canvas.LabelCenter(arrow, pill, gfx.TextStyle{Size: 10.5, Weight: gfx.WeightSemibold, Color: fg})
			canvas.HitWithOptions(btnID, pill, hint, gfx.HitOptions{Role: gfx.RoleButton, Hint: hint, SkipFocus: true})
			if canvas.Clicked(btnID) {
				appliedIdx, appliedDir = idx, dir
			}
		}
		lastPillEnd = pillY + 21
	}
	canvas.Unclip()
	if appliedIdx >= 0 {
		view.current = appliedIdx
		if appliedDir > 0 && canApplyRight {
			state.applyCompareHunkAt(view, appliedIdx, 0, 1)
		} else if appliedDir < 0 && canApplyLeft {
			state.applyCompareHunkAt(view, appliedIdx, 1, 0)
		}
	}
}

func (state *model) applyCurrentCompareHunk(view *compareView, fromSide, toSide int) {
	if view == nil {
		return
	}
	state.applyCompareHunkAt(view, view.current, fromSide, toSide)
}

func applyCompareEdits(doc *document.Document, targetLen int, edits []document.ReplacementEdit) error {
	if doc == nil || len(edits) == 0 {
		return nil
	}
	delta := 0
	for _, ed := range edits {
		ed.Text = toolLineEndings.Replace(ed.Text)
		delta += len(ed.Text) - (ed.End - ed.Start)
	}
	if int64(targetLen+delta) >= document.LargeFileThreshold {
		return fmt.Errorf("comparison apply exceeds the 64 MiB editable limit")
	}
	normalized := make([]document.ReplacementEdit, len(edits))
	for i, ed := range edits {
		normalized[i] = document.ReplacementEdit{
			Start: ed.Start,
			End:   ed.End,
			Text:  toolLineEndings.Replace(ed.Text),
		}
	}
	batch, err := doc.PrepareTargetEdits(normalized)
	if err != nil {
		return err
	}
	return batch.Apply()
}

func compareHunkReplacement(view *compareView, hunk compare.Hunk, fromSide, toSide int) document.ReplacementEdit {
	fromStart, fromEnd := hunk.Range(fromSide)
	toStart, toEnd := hunk.Range(toSide)
	s0, s1 := view.offset(fromSide, fromStart), view.offset(fromSide, fromEnd)
	t0, t1 := view.offset(toSide, toStart), view.offset(toSide, toEnd)
	s0 = min(max(0, s0), len(view.values[fromSide]))
	s1 = min(max(s0, s1), len(view.values[fromSide]))
	t0 = min(max(0, t0), len(view.values[toSide]))
	t1 = min(max(t0, t1), len(view.values[toSide]))
	insertText := view.values[fromSide][s0:s1]
	if insertText != "" && !strings.HasSuffix(insertText, "\n") && t1 < len(view.values[toSide]) {
		insertText += "\n"
	}
	return document.ReplacementEdit{Start: t0, End: t1, Text: insertText}
}

func (state *model) applyCompareHunkAt(view *compareView, hunkIndex, fromSide, toSide int) {
	if view == nil || hunkIndex < 0 || hunkIndex >= len(view.result.Hunks) {
		return
	}
	target := view.docs[toSide]
	if target == nil || state.isReadOnly(target) {
		return
	}
	ed := compareHunkReplacement(view, view.result.Hunks[hunkIndex], fromSide, toSide)
	if err := applyCompareEdits(target, len(view.values[toSide]), []document.ReplacementEdit{ed}); err != nil {
		state.notice = err.Error()
		return
	}
	view.forceRefresh = true
	view.refresh()
	state.notice = state.tr("Applied difference to target document", "已将差异片段应用到目标文档")
}

func (state *model) applyAllCompareHunks(view *compareView, fromSide, toSide int) {
	if view == nil || len(view.result.Hunks) == 0 {
		return
	}
	target := view.docs[toSide]
	if target == nil || state.isReadOnly(target) {
		return
	}
	n := len(view.result.Hunks)
	edits := make([]document.ReplacementEdit, 0, n)
	for _, h := range view.result.Hunks {
		edits = append(edits, compareHunkReplacement(view, h, fromSide, toSide))
	}
	if err := applyCompareEdits(target, len(view.values[toSide]), edits); err != nil {
		state.notice = err.Error()
		return
	}
	view.forceRefresh = true
	view.refresh()
	msg := fmt.Sprintf(state.tr("Applied all %d difference blocks", "已全部采纳 %d 处差异块"), n)
	state.notice = msg
	state.showToast(msg)
}

func (state *model) copyCurrentCompareHunk(view *compareView) {
	if view == nil || len(view.result.Hunks) == 0 {
		return
	}
	idx := max(0, min(view.current, len(view.result.Hunks)-1))
	patch := compare.FormatUnifiedHunk(view.values[0], view.values[1], view.starts[0], view.starts[1], view.result.Hunks[idx])
	if patch == "" {
		return
	}
	if err := writeCompareClipboard(patch); err != nil {
		state.notice = err.Error()
		return
	}
	msg := fmt.Sprintf(state.tr("Copied diff hunk %d/%d", "已复制差异块 %d/%d"), idx+1, len(view.result.Hunks))
	state.notice = msg
	state.showToast(msg)
}

func canonicalizeStructuredPayload(src string) (string, bool) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return "", false
	}
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		if sorted, err := texttools.SortJSONKeys(src, "  "); err == nil {
			return strings.ReplaceAll(sorted, "\r\n", "\n"), true
		}
	}
	if strings.HasPrefix(trimmed, "<") {
		if formatted, err := texttools.FormatXML(src, "  "); err == nil {
			return strings.ReplaceAll(formatted, "\r\n", "\n"), true
		}
	}
	return "", false
}

func (state *model) normalizeComparisonStructured(view *compareView) {
	if view == nil {
		return
	}
	normalizedCount := 0
	for side := 0; side < 2; side++ {
		if doc := view.docs[side]; doc != nil {
			if state.isReadOnly(doc) {
				continue
			}
			current := doc.Editor.String()
			if canonical, ok := canonicalizeStructuredPayload(current); ok {
				if current != canonical {
					_, _ = applyToolReplacement(doc, "Normalize JSON/XML", current, 0, len(current), canonical)
				}
				normalizedCount++
			}
		} else if view.isPreview() && side == view.savedPane {
			if canonical, ok := canonicalizeStructuredPayload(view.values[side]); ok {
				view.values[side] = canonical
				normalizedCount++
			}
		}
	}
	if normalizedCount == 0 {
		state.notice = state.tr("Neither pane contains valid JSON or XML", "两侧均未检测到有效的 JSON 或 XML 内容")
		return
	}
	view.semanticNormalized = true
	view.forceRefresh = true
	view.refresh()
	msg := state.tr("Normalized JSON/XML keys and indentation", "已完成 JSON/XML 键序与缩进语义归一化")
	state.notice = msg
	state.showToast(msg)
}

func (state *model) compareWithTab(doc *document.Document) {
	active := state.space.Current()
	if doc == nil || active == nil || doc == active {
		state.notice = state.tr("Select a different tab to compare with the active tab", "请选择另一个标签页与当前标签页进行对比")
		return
	}
	if !canCompareDocument(doc) || !canCompareDocument(active) {
		state.notice = "Compare is unavailable for large documents"
		return
	}
	if !state.splitEnabled {
		state.toggleSplit()
	}
	state.paneDocs[0] = doc
	state.paneDocs[1] = active
	state.paneTabAnchor = [2]*document.Document{doc, active}
	state.paneTabScratch = [2][]*document.Document{}
	state.activePane = 1
	if idx := state.documentIndex(active); idx >= 0 {
		state.space.Select(idx)
	}
	state.command(compareSplitCommand)
}

func (state *model) syncCompareFrom(view *compareView, side int) {
	if len(view.starts[0]) == 0 || len(view.starts[1]) == 0 {
		return
	}
	source, peer := state.compareEditor(view, side), state.compareEditor(view, 1-side)
	if row, ok := source.VisualRowAtY(source.ScrollY()); ok {
		line := sort.SearchInts(view.starts[side], row.Start+1) - 1
		peerLine := view.result.PeerLine(side, max(0, line))
		peerOffset := view.offset(1-side, peerLine)
		if offset := view.starts[side][max(0, line)]; row.Start > offset && view.offset(1-side, peerLine+1) > peerOffset {
			peerOffset += min(row.Start-offset, view.offset(1-side, peerLine+1)-peerOffset-1)
		}
		if position, ok := peer.YAtOffset(peerOffset); ok {
			peer.SetScrollY(position)
		}
	}
	view.seen[side], view.seen[1-side] = source.ScrollY(), peer.ScrollY()
}

func (state *model) syncCompareAfterPaint(view *compareView) {
	left, right := state.compareEditor(view, 0), state.compareEditor(view, 1)
	before := [2]float32{left.ScrollY(), right.ScrollY()}
	if view.reveal && view.current >= 0 {
		for side, editor := range [2]*components.CodeEditor{left, right} {
			if target, ok := editor.YAtOffset(view.hunkOffset(side)); ok {
				editor.SetScrollY(target)
			}
		}
		view.reveal = false
	} else if view.positionDirty || before != view.seen {
		side := state.activePane
		if !view.positionDirty && before[side] == view.seen[side] {
			side = 1 - side
		}
		state.syncCompareFrom(view, side)
	}
	view.positionDirty = false
	view.seen = [2]float32{left.ScrollY(), right.ScrollY()}
	if view.seen != before {
		state.invalidator.Invalidate()
	}
}

func isComparePreview(target gfx.ID) bool {
	return target == comparePreviewID || target == compareScrollID || target == compareHorizID
}
