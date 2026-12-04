package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/compare"
	"vivapad/internal/document"
)

const (
	compareMenu         = "Compare"
	compareSplitCommand = "Compare Split Views"
	compareSavedCommand = "Compare with Saved"
	nextDiffCommand     = "Next Difference"
	previousDiffCommand = "Previous Difference"
	clearCompareCommand = "Clear Compare"
	compareLineLimit    = 200_000
)

var compareCommands = []string{compareSplitCommand, compareSavedCommand, nextDiffCommand, previousDiffCommand, clearCompareCommand}

var (
	comparePreviewID = tree.ID(page, "compare-saved-preview")
	compareScrollID  = tree.ID(page, "compare-saved-scrollbar")
	compareHorizID   = tree.ID(page, "compare-saved-horizontal")
)

type compareView struct {
	docs          [2]*document.Document
	values        [2]string
	starts        [2][]int
	result        compare.LineDiff
	current       int
	seen          [2]float32
	positionDirty bool
	reveal        bool
	saved         bool
	savedPane     int
	wasSplit      bool
	preview       components.CodeEditor
	palette       *themePalette
	marks         [2][]components.CodeEditorMarkLayer
	bars          [2][]components.CodeEditorGutterBar
}

func (state *model) compareCommand(command string) bool {
	switch command {
	case compareSplitCommand, compareSavedCommand:
		if command == compareSplitCommand && !state.splitEnabled && len(state.space.Documents) >= 2 {
			state.toggleSplit()
		}
		view := &compareView{current: -1, wasSplit: state.splitEnabled, positionDirty: true}
		if command == compareSplitCommand {
			if !state.splitEnabled || state.paneDocument(0) == state.paneDocument(1) {
				state.notice = "Open two different documents in Split View to compare them"
				return true
			}
			view.docs = [2]*document.Document{state.paneDocument(0), state.paneDocument(1)}
		} else {
			doc := state.space.Current()
			if doc.Path == "" {
				state.notice = "Save this document before comparing it with disk"
				return true
			}
			if !canCompareDocument(doc) {
				state.notice = "Compare is unavailable for large documents"
				return true
			}
			saved, err := document.ReadSearchSource(doc.Path, doc.Encoding(), document.LightweightThreshold-1)
			if err != nil {
				state.notice = "Compare with Saved: " + err.Error()
				return true
			}
			view.saved, view.savedPane = true, 1-state.activePane
			view.docs[1-view.savedPane] = doc
			view.values[view.savedPane] = saved.Text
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
	return doc != nil && doc.LargeFile() == nil && !doc.Lightweight() && int64(len(doc.Editor.String())) < document.LightweightThreshold
}

func (state *model) activeComparison() *compareView {
	view := state.comparison
	if view == nil {
		return nil
	}
	if state.distractionFree || state.splitEnabled != view.wasSplit ||
		view.saved && (state.activePane == view.savedPane || state.space.Current() != view.docs[1-view.savedPane]) ||
		!view.saved && view.docs != [2]*document.Document{state.paneDocument(0), state.paneDocument(1)} {
		state.clearComparison()
		state.notice = "Comparison cleared"
		return nil
	}
	return view
}

func (view *compareView) refresh() bool {
	values := view.values
	for side, doc := range view.docs {
		if doc != nil {
			if !canCompareDocument(doc) {
				return false
			}
			if doc.Editor.CompositionActive() {
				return true
			}
			values[side] = doc.Editor.String()
		}
	}
	if view.starts[0] != nil && values == view.values {
		return true
	}
	for _, value := range values {
		if strings.Count(value, "\n") >= compareLineLimit {
			return false
		}
	}
	view.values = values
	view.result = compare.DiffLines(values[0], values[1])
	for side, value := range values {
		starts := append(view.starts[side][:0], 0)
		for offset := 0; offset < len(value); offset++ {
			if value[offset] == '\n' {
				starts = append(starts, offset+1)
			}
		}
		view.starts[side] = starts
	}
	view.current, view.palette, view.positionDirty, view.reveal = -1, nil, true, false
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
		if view.saved && view.savedPane == 1 {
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
				if view.saved && view.savedPane == 1 {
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
			badgeText = fmt.Sprintf(state.tr("Diff %d / %d", "差异 %d / %d"), view.current+1, count)
		} else {
			badgeText = fmt.Sprintf(state.tr("%d diffs", "%d 处差异"), count)
		}
	}
	rightX := bar.X + bar.Width - 10
	closeBtn := gfx.Rect{X: rightX - 72, Y: bar.Y + 4, Width: 72, Height: 24}
	nextBtn := gfx.Rect{X: closeBtn.X - 64, Y: bar.Y + 4, Width: 58, Height: 24}
	prevBtn := gfx.Rect{X: nextBtn.X - 64, Y: bar.Y + 4, Width: 58, Height: 24}
	badgeW := canvas.TextWidth(badgeText, 11) + 16
	badgeRect := gfx.Rect{X: prevBtn.X - badgeW - 8, Y: bar.Y + 5, Width: badgeW, Height: 22}
	diffAction := func(id gfx.ID, rect gfx.Rect, label string, disabled bool) bool {
		bg, fg := palette.toolbar, palette.text
		if disabled {
			fg = palette.muted
		} else if canvas.Hovered() == id {
			bg = palette.hover
		}
		canvas.RoundedBorder(rect, 5, 1, palette.border, bg)
		canvas.LabelCenter(canvas.FitLine(label, 11, gfx.WeightRegular, rect.Width-6), rect, gfx.TextStyle{Size: 11, Color: fg})
		canvas.HitWithOptions(id, rect, label, gfx.HitOptions{Role: gfx.RoleButton, Disabled: disabled})
		return !disabled && canvas.Clicked(id)
	}
	if badgeRect.X > bar.X+80 {
		canvas.RoundedBorder(badgeRect, 4, 1, palette.chromeLine, palette.popup)
		canvas.LabelCenter(badgeText, badgeRect, gfx.TextStyle{Size: 11, Color: palette.accent})
	}
	if diffAction(comparePrevID, prevBtn, state.tr("↑ Prev", "↑ 上一处"), count == 0) {
		state.command(previousDiffCommand)
	}
	if diffAction(compareNextID, nextBtn, state.tr("↓ Next", "↓ 下一处"), count == 0) {
		state.command(nextDiffCommand)
	}
	if diffAction(compareCloseID, closeBtn, state.tr("Exit ×", "退出 ×"), false) {
		state.command(clearCompareCommand)
		return
	}
	leftLabel := ""
	if view.docs[0] != nil {
		leftLabel = view.docs[0].Name
	} else if view.docs[1] != nil {
		leftLabel = view.docs[1].Name + state.tr(" (Saved)", "（已保存）")
	}
	rightLabel := ""
	if view.docs[1] != nil {
		rightLabel = view.docs[1].Name
	} else if view.docs[0] != nil {
		rightLabel = view.docs[0].Name + state.tr(" (Saved)", "（已保存）")
	}
	title := canvas.FitLine(leftLabel+"  ⇄  "+rightLabel, 11, gfx.WeightSemibold, max(40, badgeRect.X-bar.X-18))
	canvas.Label(title, gfx.Rect{X: bar.X + 10, Y: bar.Y, Width: max(40, badgeRect.X-bar.X-18), Height: bar.Height}, gfx.TextStyle{Size: 11, Weight: gfx.WeightSemibold, Color: palette.text})
	bounds.Y, bounds.Height = bounds.Y+barHeight, max(40, bounds.Height-barHeight)
	position := state.splitPosition(bounds.Width)
	divider := gfx.Rect{X: bounds.X + position, Y: bounds.Y, Width: 8, Height: bounds.Height}
	canvas.Fill(divider, palette.tabs)
	canvas.Fill(gfx.Rect{X: divider.X + 3, Y: divider.Y, Width: 1, Height: divider.Height}, palette.chromeLine)
	if state.splitEnabled && !view.saved {
		canvas.HitWithOptions(splitterID, divider, state.tr("Resize editor views", "调整左右分栏宽度"), gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeHorizontal})
	}
	left := gfx.Rect{X: bounds.X, Y: bounds.Y, Width: position, Height: bounds.Height}
	right := gfx.Rect{X: divider.X + divider.Width, Y: bounds.Y, Width: bounds.Width - position - 8, Height: bounds.Height}
	for side, pane := range [2]gfx.Rect{left, right} {
		var label string
		if doc := view.docs[side]; doc != nil {
			label = doc.Name
			if view.saved {
				label += state.tr(" (Current)", "（当前）")
			}
		} else {
			label = view.docs[1-side].Name + state.tr(" (Saved, Read-Only)", "（已保存，只读）")
		}
		header := gfx.Rect{X: pane.X, Y: pane.Y, Width: pane.Width, Height: 23}
		canvas.Border(header, 1, palette.border, palette.tabs)
		smallLabel(canvas, canvas.FitLine(label, 11, gfx.WeightRegular, max(0, header.Width-16)), header.Inset(gfx.All(5)), palette.text, 11)
		pane.Y, pane.Height = pane.Y+header.Height, pane.Height-header.Height
		if doc := view.docs[side]; doc != nil {
			state.paintPane(canvas, pane, side, doc)
		} else {
			theme := state.editorTheme()
			snapshot := components.CodeEditorSnapshot{ID: comparePreviewID, Label: state.tr("Saved version (Read-Only)", "已保存版本（只读）"), ReadOnly: true,
				Value: view.values[side], FontSize: float32(state.paneFontSize(1 - side)), TabWidth: state.tabWidth,
				LineNumbers: state.showLineNumbers, Wrap: state.wrap, ScrollbarID: compareScrollID, HorizontalScrollbarID: compareHorizID}
			view.decorate(&snapshot, side, palette)
			view.preview.Paint(canvas, theme, pane, snapshot)
		}
	}
	state.syncCompareAfterPaint(view)
	if !view.saved {
		state.syncScrollAfterPaint()
	}
}

func (state *model) compareEditor(view *compareView, side int) *components.CodeEditor {
	if view.saved && side == view.savedPane {
		return &view.preview
	}
	return state.codeEditorForPane(side)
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
