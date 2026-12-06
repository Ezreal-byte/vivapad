package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
	"vivapad/internal/crashguard"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
	"vivapad/internal/largefile"
	"vivapad/internal/logfilter"
	"vivapad/internal/syntax"
)

type largeView struct {
	preedit                                       *largePreedit
	imeOwner                                      *text.Editor
	textArea                                      gfx.Rect
	cellWidth, fontSize, scrollX                  float32
	monoFace                                      gfx.MonoFace
	tabWidth                                      int
	placement                                     *components.CodeEditor
	top, rows, loadedTop, loadedRows, loadedLines int
	loadedRevision                                uint64
	contentAnchor                                 largefile.LineAnchor
	loadedBytes                                   int64
	fraction, rowHeight                           float32
	bar, thumb                                    gfx.Rect
	grab                                          float32
	value                                         string
	lines                                         []largefile.Line
	starts                                        []int
	wrapOffsets                                   []int
	lineRowCounts                                 []int
	gutterY                                       []float32
	anchor, caret                                 int
	selectAll                                     bool
	rangeActive                                   bool
	rangeAnchor, rangeCaret                       int64
	viewportMultiline                             *syntax.MultilineHighlighter
	columnBase                                    int
	clipped                                       bool
	targetLine                                    int
	jump                                          bool
	preserveTop                                   bool
	end                                           bool
	hit                                           largefile.Match
	windowFocus                                   largefile.Match
	selectHit                                     bool
}

type largeEndJob struct {
	doc                *document.Document
	view               *largeView
	pane, line, column int
	caret, anchor, top int
	start, end         int64
	cancel             context.CancelFunc
	reply              chan largeEndReply
	selectionEnd       bool
}

type largeEndReply struct {
	count int
	err   error
}

func (state *model) cancelLargeEnd() {
	if job := state.largeEnd; job != nil {
		state.largeEnd = nil
		job.cancel()
		if state.notice == "Calculating large-file line end..." {
			state.notice = ""
		}
	}
}

func (state *model) startLargeEnd(doc *document.Document, view *largeView, pane, line, column int, start, end int64) {
	ctx, cancel := context.WithCancel(context.Background())
	job := &largeEndJob{doc: doc, view: view, pane: pane, line: line, column: column,
		caret: view.caret, anchor: view.anchor, top: view.top, start: start, end: end,
		cancel: cancel, reply: make(chan largeEndReply, 1)}
	state.largeEnd = job
	state.notice = "Calculating large-file line end..."
	wake := state.invalidator.Invalidate
	// Keep this worker bound to its original base if an overlay save swaps
	// Document.large before the canceled worker gets scheduled.
	file := doc.LargeFile()
	overlay := doc.Overlay()
	var version uint64
	if overlay != nil {
		version = overlay.Version()
	}
	crashguard.Go(func() {
		var count int
		var err error
		if overlay == nil {
			count, err = file.CountRunesContext(ctx, start, end)
		} else {
			reader := bufio.NewReaderSize(io.NewSectionReader(overlay, start, end-start), 1<<20)
			for {
				if count%4096 == 0 {
					if err = ctx.Err(); err != nil {
						break
					}
				}
				if _, _, err = reader.ReadRune(); err != nil {
					if err == io.EOF {
						err = nil
					}
					break
				}
				count++
			}
			if overlay.Version() != version {
				err = largefile.ErrChanged
			}
		}
		job.reply <- largeEndReply{count: count, err: err}
		wake()
	})
}

func (state *model) consumeLargeEnd() {
	job := state.largeEnd
	if job == nil {
		return
	}
	select {
	case reply := <-job.reply:
		state.cancelLargeEnd()
		if state.space.Current() != job.doc || state.paneDocument(job.pane) != job.doc ||
			state.activePane != job.pane || state.largeView(job.doc, job.pane) != job.view ||
			job.view.caret != job.caret || job.view.anchor != job.anchor || job.view.top != job.top || job.view.jump {
			return
		}
		if reply.err != nil {
			state.notice = reply.err.Error()
			return
		}
		state.focusLargePosition(job.doc, job.pane, job.line, job.end, job.column+reply.count)
		if job.selectionEnd {
			state.refreshLargeWindow(job.doc, job.pane)
			state.revealLargeSelectionTail(job.doc, job.column+reply.count)
		}
	default:
	}
}

func (state *model) largeView(doc *document.Document, pane int) *largeView {
	views := state.largeViews[doc]
	if views[pane] == nil {
		views[pane] = &largeView{top: 1, rows: 1, columnBase: 1}
		if state.largeViews == nil {
			state.largeViews = make(map[*document.Document][2]*largeView)
		}
		state.largeViews[doc] = views
		doc.LargeFile().SetWake(state.invalidator.Invalidate)
	}
	return views[pane]
}

func (view *largeView) selectedText() string {
	// Whole-document operations must use the logical source, never this window.
	if view.selectAll {
		return ""
	}
	return view.value[min(view.anchor, view.caret):max(view.anchor, view.caret)]
}

func (view *largeView) selection() (int, int) {
	if view.selectAll {
		return 0, len(view.value)
	}
	if view.rangeActive && view.rangeAnchor != view.rangeCaret {
		lo, hi := min(view.rangeAnchor, view.rangeCaret), max(view.rangeAnchor, view.rangeCaret)
		return view.fileOffsetToWindow(lo), view.fileOffsetToWindow(hi)
	}
	return min(view.anchor, view.caret), max(view.anchor, view.caret)
}

func (view *largeView) fileOffsetToWindow(fileOff int64) int {
	if len(view.lines) == 0 {
		return 0
	}
	if fileOff <= view.lines[0].DisplayOffset {
		return 0
	}
	for i, line := range view.lines {
		lineEnd := line.DisplayOffset + int64(len(line.Text))
		if fileOff <= lineEnd {
			return view.starts[i] + int(max(0, fileOff-line.DisplayOffset))
		}
		if i+1 < len(view.lines) && fileOff < view.lines[i+1].DisplayOffset {
			return view.starts[i] + len(line.Text)
		}
	}
	return len(view.value)
}

func (view *largeView) position() (int, int, int64) {
	if len(view.starts) == 0 || view.loadedTop != view.top {
		return view.top, 1, 0
	}
	index := strings.Count(view.value[:view.caret], "\n")
	start := view.starts[index]
	column := utf8.RuneCountInString(view.value[start:view.caret]) + 1
	if view.lines[index].DisplayOffset > view.lines[index].Offset && view.windowFocus.Line == view.lines[index].Number {
		column += view.columnBase - 1
	}
	return view.lines[index].Number, column, view.lines[index].DisplayOffset + int64(view.caret-start)
}

func (view *largeView) bottom(lines int) int { return max(1, lines-view.rows+1) }

func (view *largeView) topVisualRows() int {
	if len(view.lineRowCounts) > 0 && view.lineRowCounts[0] > 1 {
		return view.lineRowCounts[0]
	}
	return 1
}

func (view *largeView) updateWrapRowCounts(code *components.CodeEditor, wrap bool) {
	view.lineRowCounts = view.lineRowCounts[:0]
	if len(view.lines) == 0 {
		return
	}
	if !wrap || code == nil {
		for range view.lines {
			view.lineRowCounts = append(view.lineRowCounts, 1)
		}
		return
	}
	view.wrapOffsets = code.SoftWrapOffsets(view.wrapOffsets[:0])
	wIdx := 0
	for i, line := range view.lines {
		start := view.starts[i]
		end := start + len(line.Text)
		for wIdx < len(view.wrapOffsets) && view.wrapOffsets[wIdx] <= start {
			wIdx++
		}
		wraps := 0
		for wIdx < len(view.wrapOffsets) && view.wrapOffsets[wIdx] < end {
			wraps++
			wIdx++
		}
		view.lineRowCounts = append(view.lineRowCounts, 1+wraps)
	}
}

func (view *largeView) move(top int) {
	view.top, view.fraction, view.jump, view.end, view.preserveTop = top, 0, false, false, false
	view.contentAnchor = largefile.LineAnchor{}
	view.selectHit = false
	view.hit = largefile.Match{}
	view.windowFocus = largefile.Match{}
}

func (state *model) jumpLarge(doc *document.Document, line int, hit largefile.Match) {
	state.cancelLargeEnd()
	view := state.largeView(doc, state.activePane)
	view.targetLine, view.jump, view.end = line, true, false
	view.preserveTop = false
	view.hit, view.selectHit = hit, hit.Line != 0
	view.windowFocus = hit
	state.invalidator.Invalidate()
}

func (state *model) focusLargePosition(doc *document.Document, pane, line int, offset int64, column int) {
	state.cancelLargeEnd()
	view := state.largeView(doc, pane)
	view.targetLine, view.jump, view.end = line, true, false
	view.preserveTop = true
	view.hit, view.selectHit = largefile.Match{}, false
	view.windowFocus = largefile.Match{Line: line, Offset: offset, End: offset, Column: column}
	state.invalidator.Invalidate()
}

// refreshLargeWindow also runs synchronously after edits, before another key can
// observe stale window-relative caret positions. Read-only painting uses the same path.
func (state *model) refreshLargeWindow(doc *document.Document, pane int) largefile.Progress {
	view := state.largeView(doc, pane)
	progress := doc.LargeViewProgress(&view.top, &view.contentAnchor)
	lastTop := view.bottom(progress.Lines)
	if view.end {
		view.top, view.fraction = lastTop, 0
		if progress.Done {
			view.end = false
		}
	}
	if view.jump && (progress.Lines >= view.targetLine || progress.Done || progress.Err != nil) {
		if view.targetLine > progress.Lines {
			state.notice = fmt.Sprintf("Enter a line from 1 to %d", progress.Lines)
		} else if strings.HasPrefix(state.notice, "Indexing to line ") {
			state.notice = ""
		}
		view.targetLine = min(view.targetLine, progress.Lines)
		if !view.preserveTop || view.targetLine < view.top || view.targetLine >= view.top+view.rows {
			view.top = min(lastTop, max(1, view.targetLine-view.rows/3))
			view.fraction = 0
		}
	}
	view.top = min(max(1, view.top), lastTop)
	rows := view.rows + 3
	lineCount := min(rows, progress.Lines-view.top+1)
	firstLoaded := view.loadedTop != view.top || view.loadedRows != rows || view.loadedLines != lineCount
	updatedTail := view.loadedRevision != progress.Revision || view.loadedLines+view.loadedTop-1 >= progress.Lines && view.loadedBytes != progress.IndexedBytes
	jumpReady := view.jump && view.targetLine <= progress.Lines
	if firstLoaded || updatedTail || jumpReady {
		lines, err := doc.LargeViewportWindow(&view.contentAnchor, view.top, rows, view.windowFocus.Line, view.windowFocus.Offset, view.windowFocus.End)
		if err != nil {
			state.notice = "Large file read failed: " + err.Error()
		} else {
			old, oldTop := view.value, view.loadedTop
			var value strings.Builder
			view.starts = view.starts[:0]
			view.clipped = false
			for index, line := range lines {
				if index != 0 {
					value.WriteByte('\n')
				}
				view.starts = append(view.starts, value.Len())
				value.WriteString(line.Text)
				view.clipped = view.clipped || line.Clipped
			}
			view.lines, view.value = lines, value.String()
			view.loadedTop, view.loadedRows, view.loadedLines = view.top, rows, len(lines)
			view.loadedRevision, view.loadedBytes = progress.Revision, progress.IndexedBytes
			if oldTop != view.top || old != view.value {
				view.anchor, view.caret = 0, 0
			}
		}
	}
	code := state.codeEditorForPane(pane)
	if jumpReady {
		index := view.targetLine - view.loadedTop
		if index >= 0 && index < len(view.lines) {
			view.anchor, view.caret = view.starts[index], view.starts[index]
			view.columnBase = 1
			if view.windowFocus.Line != 0 {
				line := view.lines[index]
				offset := min(len(line.Text), int(max(0, view.windowFocus.Offset-line.DisplayOffset)))
				end := offset
				if view.selectHit {
					end = min(len(line.Text), int(max(0, view.windowFocus.End-line.DisplayOffset)))
				}
				view.anchor, view.caret = view.starts[index]+offset, view.starts[index]+end
				view.columnBase = view.windowFocus.Column - utf8.RuneCountInString(line.Text[:offset])
				code.Reveal(view.caret)
			} else {
				code.SetScrollX(0)
			}
			view.jump, view.selectHit, view.preserveTop = false, false, false
		}
	}
	if view.jump && (progress.Done || progress.Err != nil) && view.targetLine > progress.Lines {
		view.jump = false
	}
	return progress
}

func (state *model) paintLargePane(canvas *gfx.Canvas, bounds gfx.Rect, pane int, doc *document.Document) {
	view := state.largeView(doc, pane)
	if view.preedit != nil {
		state.largeInputAllowed(doc) // gate changes cancel before painting/native sync
	}
	palette, theme := state.palette(), state.editorTheme()
	font := float32(state.paneFontSize(pane))
	monoFace := state.editorMonoFace()
	cell, height := canvas.MonoCellSize(font, monoFace)
	rowH := max(height, float32(int(font*1.5+0.5)), 1)
	if state.editorLineHeight >= 1.1 && state.editorLineHeight <= 2.4 {
		rowH = max(height, float32(int(font*state.editorLineHeight+0.5)), 1)
	}
	view.rowHeight = rowH
	availEditorH := bounds.Height
	if bounds.Height >= 140 && bounds.Width >= 240 && state.hasActiveTokenStyles(doc) {
		availEditorH -= 28
	}
	view.rows = min(396, max(1, int((availEditorH-28)/view.rowHeight)))
	progress := state.refreshLargeWindow(doc, pane)
	bounds = state.paintTokenMarkerBar(canvas, bounds, pane, doc, view.value, view.preedit != nil)
	lastTop := view.bottom(progress.Lines)
	code := state.codeEditorForPane(pane)
	id, barID, horizontalID := editorID, scrollbarID, horizontalBarID
	if pane == 1 {
		id, barID, horizontalID = rightEditorID, rightScrollbarID, rightHorizontalID
	}
	const scrollbarWidth = 12
	const pad = 6
	numberWidth := float32(0)
	if state.showLineNumbers {
		numberWidth = float32(max(4, len(strconv.Itoa(progress.Lines))+1))*cell + pad
	}
	body := gfx.Rect{X: bounds.X + numberWidth, Y: bounds.Y, Width: max(1, bounds.Width-numberWidth-scrollbarWidth), Height: bounds.Height}
	if !state.wrap && view.fraction >= view.rowHeight {
		view.fraction = 0
	}
	code.SetScrollY(view.fraction)
	selectionStart, selectionEnd := view.selection()
	var markLayers []components.CodeEditorMarkLayer
	if tokens, ok := state.largeStyledTokens[doc]; ok {
		for style, tok := range tokens {
			if tok == "" {
				continue
			}
			spans := findLargeViewportTokenSpans(view.value, tok)
			if len(spans) == 0 {
				continue
			}
			col := palette.tokenMarks[style]
			if state.renderTheme == syntax.ClassicLight {
				col.Alpha = 100.0 / 255
			}
			markLayers = append(markLayers, components.CodeEditorMarkLayer{Spans: spans, Color: col})
		}
	}
	// This pane owns native placement below. Paint without CodeEditor's own hit
	// so there is exactly one editor target and a stable, clamped caret rectangle.
	largeLang := state.languageFor(doc)
	var largeHighlight func(string, string, []components.CodeEditorRun) []components.CodeEditorRun
	var largeHighlightLine func(string, int, string, []components.CodeEditorRun) []components.CodeEditorRun
	if largeLang != "" && largeLang != ".nfo" {
		if state.rainbowCSV && (strings.EqualFold(largeLang, ".csv") || strings.EqualFold(largeLang, ".tsv")) {
			suffix := ":rainbow-light"
			if state.renderTheme != syntax.ClassicLight {
				suffix = ":rainbow-dark"
			}
			largeLang = strings.ToLower(largeLang) + suffix
		}
		largeHighlight = state.syntax.Highlight
		if syntax.SupportsMultilineContext(largeLang) {
			if view.viewportMultiline == nil || view.viewportMultiline.Mode() != strings.ToLower(largeLang) {
				view.viewportMultiline = syntax.NewMultilineHighlighter(largeLang, &state.syntax)
			}
			largeHighlightLine = view.viewportMultiline.ForText(view.value)
		} else {
			view.viewportMultiline = nil
		}
	} else {
		view.viewportMultiline = nil
	}
	largeSnap := components.CodeEditorSnapshot{
		Focused: canvas.Focused() == id, Label: state.largeViewLabel(doc), Value: view.value, ReadOnly: state.isReadOnly(doc),
		ShowCaret: !view.rangeActive || view.rangeAnchor == view.rangeCaret, Caret: view.caret, SelectionStart: selectionStart, SelectionEnd: selectionEnd,
		FontSize: font, MonoFace: monoFace, TabWidth: state.tabWidth, Wrap: state.wrap, HorizontalScrollbarID: horizontalID,
		MarkLayers: markLayers, Language: largeLang, Highlight: largeHighlight, HighlightLine: largeHighlightLine,
	}
	if largeHighlight != nil {
		var styleTokens map[gfx.Color]gfx.Color
		if state.editorStyle != nil {
			styleTokens = state.editorStyle.tokens
		}
		state.renderTheme.ApplyColors(largeLang, &largeSnap, styleTokens)
	}
	code.Paint(canvas, theme, body, largeSnap)
	view.fraction = code.ScrollY()
	view.updateWrapRowCounts(code, state.wrap)
	view.cellWidth, view.fontSize, view.scrollX, view.monoFace = cell, font, code.ScrollX(), monoFace
	view.tabWidth = state.tabWidth
	if view.tabWidth <= 0 {
		view.tabWidth = 4
	}
	view.tabWidth = min(16, view.tabWidth)
	view.placement = code
	inset := theme.Metrics.TextInsetX()
	view.textArea = gfx.Rect{X: body.X + inset, Y: body.Y + 8, Width: max(1, body.Width-2*inset), Height: max(1, body.Height-28)}
	// Override only the native placement, keeping CodeEditor's byte hit testing.
	// Viva's self-placed native path prefers CaretBounds over TextInput.Bounds.
	canvas.HitWithOptions(id, view.textArea, state.largeViewLabel(doc), gfx.HitOptions{
		Role: gfx.RoleTextField, Cursor: gfx.PointerCursorText, Value: view.value, Multiline: true, ReadOnly: state.isReadOnly(doc),
		HideNativeOverlays: true, NavigationKeys: true, Placement: view,
		TextBounds: view.textArea, TextSize: font, TextColor: palette.editorForeground,
	})
	state.paintLargePreedit(canvas, view)
	if numberWidth > 0 {
		caretLine, _, _ := view.position()
		isLog := state.isLogDocument(doc)
		gutter := gfx.Rect{X: bounds.X, Y: bounds.Y, Width: numberWidth, Height: bounds.Height}
		canvas.Fill(gutter, palette.gutter)
		canvas.Clip(gfx.Rect{X: gutter.X, Y: gutter.Y + 8, Width: gutter.Width, Height: max(0, gutter.Height-28)})
		view.gutterY = view.gutterY[:0]
		visualRow := 0
		for index, line := range view.lines {
			spanRows := 1
			if index < len(view.lineRowCounts) && view.lineRowCounts[index] > 1 {
				spanRows = view.lineRowCounts[index]
			}
			y := bounds.Y + 8 + float32(visualRow)*view.rowHeight - view.fraction
			view.gutterY = append(view.gutterY, y)
			blockH := float32(spanRows) * view.rowHeight
			visualRow += spanRows
			if y+blockH < bounds.Y || y >= bounds.Y+bounds.Height-12 {
				continue
			}
			label := strconv.Itoa(line.Number)
			if line.Clipped {
				label += "*"
			}
			color, weight := palette.muted, gfx.WeightRegular
			if isLog {
				if lvlColor := state.logLevelColor(logfilter.DetectLevel(line.Text), palette); lvlColor != (gfx.Color{}) {
					canvas.Rounded(gfx.Rect{X: gutter.X + 1, Y: y + 2, Width: 3, Height: max(4, blockH-4)}, 1.5, lvlColor)
					if lvlColor == palette.danger || lvlColor == palette.warning {
						color = lvlColor
					}
				}
			}
			if line.Number == caretLine {
				color, weight = palette.editorForeground, gfx.WeightSemibold
			}
			canvas.Label(label, gfx.Rect{X: gutter.X + pad, Y: y, Width: numberWidth - pad, Height: view.rowHeight}, gfx.TextStyle{Size: font - 1, Color: color, Weight: weight})
		}
		canvas.Unclip()
	}
	view.bar = gfx.Rect{X: bounds.X + bounds.Width - scrollbarWidth, Y: bounds.Y, Width: scrollbarWidth, Height: max(1, bounds.Height-12)}
	thumbHeight := min(view.bar.Height, max(18, view.bar.Height*float32(float64(view.rows)/float64(max(1, progress.Lines)))))
	fraction := float64(view.top-1) / float64(max(1, lastTop-1))
	view.thumb = gfx.Rect{X: view.bar.X + 2, Y: view.bar.Y + float32(fraction*float64(view.bar.Height-thumbHeight)), Width: scrollbarWidth - 4, Height: thumbHeight}
	canvas.Fill(view.bar, palette.gutter)
	canvas.Rounded(view.thumb, 3, palette.muted)
	canvas.HitWithOptions(barID, view.bar, "Large file scrollbar", gfx.HitOptions{Role: gfx.RoleSlider, SkipFocus: true})
	if state.monitors[doc] != nil && state.monitorPaused[doc] && body.Width >= 220 && body.Height >= 80 {
		pillText := state.tr("↓ Resume Follow", "↓ 恢复跟随最新日志")
		pillW := min(body.Width-24, canvas.TextWidth(pillText, 11)+24)
		pill := gfx.Rect{X: body.X + body.Width - pillW - 14, Y: body.Y + body.Height - 40, Width: pillW, Height: 28}
		canvas.Rounded(gfx.Rect{X: pill.X, Y: pill.Y + 2, Width: pill.Width, Height: pill.Height + 1}, 14, gfx.RGBA(0, 0, 0, 0.16))
		bg := palette.accent
		if canvas.Hovered() == largeFollowResumeID {
			bg = palette.pin
		}
		fg := palette.activeTab
		if state.renderTheme != syntax.ClassicLight {
			fg = palette.editorBackground
		}
		canvas.Rounded(pill, 14, bg)
		canvas.LabelCenter(pillText, pill, gfx.TextStyle{Size: 11, Weight: gfx.WeightSemibold, Color: fg})
		if hitButton(canvas, largeFollowResumeID, pill, pillText) {
			delete(state.monitorPaused, doc)
			state.followLargeTail(doc)
		}
	}
}

func (state *model) largePointer(event gfx.PointerEvent) (gfx.EventResult, bool) {
	pane := paneForTarget(event.Target)
	if state.largeDrag != 0 {
		pane = state.largeDragPane
	}
	if pane < 0 || pane == 1 && !state.splitEnabled {
		return gfx.EventResult{}, false
	}
	doc := state.paneDocument(pane)
	if doc.LargeFile() == nil || state.largeDrag != 0 && state.largeDragDoc != doc {
		state.largeDrag, state.largeDragDoc = 0, nil
		return gfx.EventResult{}, false
	}
	view := state.largeView(doc, pane)
	if event.Kind == gfx.PointerDown || state.largeDrag != 0 && (event.Kind == gfx.PointerMove || event.Kind == gfx.PointerUp) {
		state.cancelLargeEnd()
	}
	code := state.codeEditorForPane(pane)
	if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary {
		switch event.Target {
		case editorID, rightEditorID:
			state.activatePane(pane)
			view.selectAll = false
			state.clearLargeSelectionNotice()
			state.cancelLargeCopy()
			if offset, ok := code.OffsetAt(gfx.Point{X: event.X, Y: event.Y}); ok {
				if event.Modifiers&gfx.ModifierShift == 0 {
					view.anchor = offset
					view.rangeActive = false
				} else if len(view.lines) > 0 {
					if !view.rangeActive {
						view.rangeAnchor = view.logicalOffset(view.anchor)
						view.rangeActive = true
					}
					view.rangeCaret = view.logicalOffset(offset)
				}
				view.caret = offset
				state.largeDrag = 1
			}
			state.largeDragPane, state.largeDragDoc = pane, doc
			return gfx.EventResult{Handled: true, Repaint: true, Focus: event.Target}, true
		case scrollbarID, rightScrollbarID:
			state.activatePane(pane)
			view.grab = view.thumb.Height / 2
			if event.Y >= view.thumb.Y && event.Y < view.thumb.Y+view.thumb.Height {
				view.grab = event.Y - view.thumb.Y
			}
			state.largeDrag, state.largeDragPane, state.largeDragDoc = 2, pane, doc
		}
	}
	if state.largeDrag != 0 {
		switch state.largeDrag {
		case 1:
			if len(view.lines) > 0 && (event.Y < view.textArea.Y || event.Y > view.textArea.Y+view.textArea.Height) {
				if !view.rangeActive {
					view.rangeAnchor = view.logicalOffset(view.anchor)
					view.rangeActive = true
				}
				stepLines := 1
				if event.Y < view.textArea.Y {
					stepLines = -max(1, min(6, int((view.textArea.Y-event.Y)/max(1, view.rowHeight))+1))
				} else {
					stepLines = max(1, min(6, int((event.Y-(view.textArea.Y+view.textArea.Height))/max(1, view.rowHeight))+1))
				}
				nextTop := min(view.bottom(doc.LineCount()), max(1, view.top+stepLines))
				if nextTop != view.top {
					view.move(nextTop)
					state.refreshLargeWindow(doc, pane)
				}
				if len(view.lines) > 0 {
					if stepLines < 0 {
						view.caret = 0
						view.rangeCaret = view.lines[0].DisplayOffset
					} else {
						last := view.lines[len(view.lines)-1]
						view.caret = len(view.value)
						view.rangeCaret = last.DisplayOffset + int64(len(last.Text))
					}
				}
			} else if offset, ok := code.OffsetAt(gfx.Point{X: event.X, Y: event.Y}); ok {
				view.caret = offset
				if view.rangeActive && len(view.lines) > 0 {
					view.rangeCaret = view.logicalOffset(offset)
				}
			}
		case 2:
			travel := max(1, view.bar.Height-view.thumb.Height)
			fraction := float64(min(1, max(0, (event.Y-view.grab-view.bar.Y)/travel)))
			last := view.bottom(doc.LineCount())
			top := 1 + int(math.Round(fraction*float64(last-1)))
			view.move(top)
			state.syncLargeMonitorPause(doc, top, last)
		}
		if event.Kind == gfx.PointerUp {
			state.largeDrag, state.largeDragDoc = 0, nil
		}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	return code.Pointer(event), true
}

func (state *model) scrollLarge(pane int, doc *document.Document, event gfx.ScrollEvent) gfx.EventResult {
	state.cancelLargeEnd()
	view := state.largeView(doc, pane)
	code := state.codeEditorForPane(pane)
	if event.Modifiers&gfx.ModifierShift != 0 {
		result := code.Scroll(event)
		direction := event.StepX(8)
		if direction == 0 {
			direction = event.StepY(max(1, view.rowHeight))
		}
		if state.advanceLargeSegment(doc, pane, direction) {
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return result
	}
	step := event.StepY(max(1, view.rowHeight))
	if step != 0 {
		rowH := max(float32(1), view.rowHeight)
		last := view.bottom(doc.LineCount())
		if !state.wrap {
			position := float64(view.top-1) + float64(view.fraction+step)/float64(rowH)
			position = min(float64(last-1), max(0, position))
			if top := int(position) + 1; top != view.top {
				view.move(top)
				state.syncLargeMonitorPause(doc, top, last)
			}
			view.fraction = float32(position-float64(view.top-1)) * rowH
		} else if step > 0 {
			rem := step
			for rem > 0 && view.top < last {
				topH := float32(max(1, view.topVisualRows())) * rowH
				if view.fraction+rem < topH {
					view.fraction += rem
					rem = 0
					break
				}
				rem -= topH - view.fraction
				nextTop := view.top + 1
				view.move(nextTop)
				state.syncLargeMonitorPause(doc, nextTop, last)
				view.lineRowCounts = nil
			}
			if rem > 0 {
				view.fraction = min(code.MaxScrollY(), view.fraction+rem)
			}
		} else {
			if view.fraction+step >= 0 {
				view.fraction += step
			} else if view.top > 1 {
				upRows := max(1, int(math.Ceil(float64(-(view.fraction+step))/float64(rowH))))
				nextTop := max(1, view.top-upRows)
				view.move(nextTop)
				state.syncLargeMonitorPause(doc, nextTop, last)
				view.lineRowCounts = nil
			} else {
				view.fraction = 0
			}
		}
	}
	direction := event.StepX(8)
	code.ScrollBy(direction, 0)
	state.advanceLargeSegment(doc, pane, direction)
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (state *model) syncLargeMonitorPause(doc *document.Document, top, lastTop int) {
	if state.monitors[doc] == nil {
		return
	}
	if state.monitorPaused == nil {
		state.monitorPaused = make(map[*document.Document]bool)
	}
	if top < lastTop {
		state.monitorPaused[doc] = true
	} else {
		delete(state.monitorPaused, doc)
	}
}

func (state *model) advanceLargeSegment(doc *document.Document, pane int, direction float32) bool {
	view := state.largeView(doc, pane)
	code := state.codeEditorForPane(pane)
	if direction == 0 || len(view.lines) == 0 {
		return false
	}
	index := strings.Count(view.value[:view.caret], "\n")
	if index >= len(view.lines) {
		return false
	}
	line := view.lines[index]
	column := 1
	if line.DisplayOffset > line.Offset && view.windowFocus.Line == line.Number {
		column = view.columnBase
	}
	if direction > 0 && code.ScrollX() >= code.MaxScrollX() && line.DisplayOffset+int64(len(line.Text)) < doc.LargeNavigableEnd(line) {
		state.focusLargePosition(doc, pane, line.Number, line.DisplayOffset+int64(len(line.Text)), column+utf8.RuneCountInString(line.Text))
		return true
	}
	if direction < 0 && code.ScrollX() <= 0 && line.DisplayOffset > line.Offset {
		target := max(line.Offset, line.DisplayOffset-largefile.MaxLineBytes/2)
		count, err := doc.LargeFile().CountRunes(target, line.DisplayOffset)
		if err != nil {
			state.notice = err.Error()
			return false
		}
		state.focusLargePosition(doc, pane, line.Number, target, column-count)
		return true
	}
	return false
}

func (state *model) largeKey(doc *document.Document, event gfx.KeyEvent) gfx.EventResult {
	if event.Release {
		return gfx.EventResult{}
	}
	view := state.largeView(doc, state.activePane)
	result := gfx.EventResult{Handled: true, Repaint: true}
	if view.preedit != nil {
		if event.Key == gfx.KeyEscape {
			state.cancelLargeComposition(doc)
		}
		return result
	}
	if event.Key == gfx.KeyEscape && (view.selectAll || view.rangeActive || state.largeCopy != nil) {
		view.selectAll = false
		view.rangeActive = false
		view.anchor = view.caret
		state.clearLargeSelectionNotice()
		state.cancelLargeCopy()
		return result
	}
	if view.selectAll {
		switch event.Key {
		case gfx.KeyLeft, gfx.KeyUp, gfx.KeyHome, gfx.KeyPageUp,
			gfx.KeyRight, gfx.KeyDown, gfx.KeyEnd, gfx.KeyPageDown:
			view.selectAll = false
			state.clearLargeSelectionNotice()
			state.cancelLargeCopy()
			if event.Key == gfx.KeyLeft || event.Key == gfx.KeyUp || event.Key == gfx.KeyHome || event.Key == gfx.KeyPageUp {
				state.focusLargePosition(doc, state.activePane, 1, 0, 1)
			} else {
				state.jumpLarge(doc, doc.LineCount(), largefile.Match{})
				state.refreshLargeWindow(doc, state.activePane)
				if len(view.lines) > 0 {
					last := view.lines[len(view.lines)-1]
					state.focusLargePosition(doc, state.activePane, last.Number, last.EndOffset, 1)
					state.refreshLargeWindow(doc, state.activePane)
					if last.Clipped {
						state.revealLargeSelectionTail(doc, 0)
						state.startLargeEnd(doc, view, state.activePane, last.Number, 1, last.Offset, last.EndOffset)
						state.largeEnd.selectionEnd = true
					}
				}
			}
			state.refreshLargeWindow(doc, state.activePane)
			return result
		}
	}
	switch event.Key {
	case gfx.KeyPageUp, gfx.KeyPageDown:
		state.cancelLargeEnd()
		extend := event.Modifiers&gfx.ModifierShift != 0
		if extend && len(view.lines) > 0 && !view.rangeActive {
			view.rangeAnchor = view.logicalOffset(view.anchor)
			view.rangeActive = true
		} else if !extend {
			view.rangeActive = false
		}
		step := max(1, view.rows-1)
		if event.Key == gfx.KeyPageUp {
			step = -step
		}
		view.move(min(view.bottom(doc.LineCount()), max(1, view.top+step)))
		if extend {
			state.refreshLargeWindow(doc, state.activePane)
			if len(view.lines) > 0 {
				if event.Key == gfx.KeyPageUp {
					view.caret = 0
					view.rangeCaret = view.lines[0].DisplayOffset
				} else {
					last := view.lines[len(view.lines)-1]
					view.caret = len(view.value)
					view.rangeCaret = last.DisplayOffset + int64(len(last.Text))
				}
			}
		}
	case gfx.KeyHome, gfx.KeyEnd:
		if event.Modifiers&primary() != 0 {
			state.cancelLargeEnd()
			extend := event.Modifiers&gfx.ModifierShift != 0
			if extend && len(view.lines) > 0 && !view.rangeActive {
				view.rangeAnchor = view.logicalOffset(view.anchor)
				view.rangeActive = true
			} else if !extend {
				view.rangeActive = false
			}
			if event.Key == gfx.KeyHome {
				view.move(1)
				view.anchor, view.caret = 0, 0
				if extend {
					view.rangeCaret = 0
				}
			} else {
				view.move(view.bottom(doc.LineCount()))
				view.end = true
				if extend {
					view.rangeCaret = doc.LargeContentLen()
				}
			}
			return result
		}
		fallthrough
	case gfx.KeyLeft, gfx.KeyRight, gfx.KeyUp, gfx.KeyDown:
		movement, extend := components.TextareaMovementForKey(event.Key, event.Modifiers)
		horizontal := event.Key == gfx.KeyLeft || event.Key == gfx.KeyRight
		if horizontal && movement == components.TextareaMoveNone {
			extend = event.Modifiers&gfx.ModifierShift != 0
		}
		if movement == components.TextareaMoveNone && (!horizontal || event.Modifiers&^gfx.ModifierShift != 0) {
			return gfx.EventResult{}
		}
		state.cancelLargeEnd()
		if horizontal && !extend && view.anchor != view.caret {
			if event.Key == gfx.KeyLeft {
				view.caret = min(view.anchor, view.caret)
			} else {
				view.caret = max(view.anchor, view.caret)
			}
			view.anchor = view.caret
			return result
		}
		line, column, absolute := view.position()
		if extend && event.Key == gfx.KeyUp && line == view.top && view.top > 1 && len(view.lines) > 0 {
			if !view.rangeActive {
				view.rangeAnchor = view.logicalOffset(view.anchor)
				view.rangeActive = true
			}
			view.move(view.top - 1)
			state.refreshLargeWindow(doc, state.activePane)
			if len(view.lines) > 0 {
				view.caret = 0
				view.rangeCaret = view.lines[0].DisplayOffset
			}
			return result
		}
		if extend && event.Key == gfx.KeyDown && line >= view.top+view.rows-1 && line < doc.LineCount() && len(view.lines) > 0 {
			if !view.rangeActive {
				view.rangeAnchor = view.logicalOffset(view.anchor)
				view.rangeActive = true
			}
			view.move(min(view.bottom(doc.LineCount()), view.top+1))
			state.refreshLargeWindow(doc, state.activePane)
			if len(view.lines) > 0 {
				last := view.lines[len(view.lines)-1]
				view.caret = len(view.value)
				view.rangeCaret = last.DisplayOffset + int64(len(last.Text))
			}
			return result
		}
		if !extend && event.Key == gfx.KeyUp && line == view.top && view.top > 1 {
			view.rangeActive = false
			state.jumpLarge(doc, line-1, largefile.Match{})
			return result
		}
		if !extend && event.Key == gfx.KeyDown && line >= view.top+view.rows-1 && line < doc.LineCount() {
			view.rangeActive = false
			state.jumpLarge(doc, line+1, largefile.Match{})
			return result
		}
		if index := line - view.loadedTop; index >= 0 && index < len(view.lines) {
			current := view.lines[index]
			first, last := view.starts[index], view.starts[index]+len(current.Text)
			if doc.OverlayEditing() && current.Clipped && event.Key == gfx.KeyRight && view.caret == last {
				state.largeClippedNotice()
				return result
			}
			var target int64
			var nextColumn int
			var reposition bool
			var err error
			switch {
			case event.Key == gfx.KeyHome && current.DisplayOffset > current.Offset:
				if extend {
					view.caret = first
					state.notice = "Selection stopped at loaded large-file segment"
					return result
				}
				target, nextColumn, reposition = current.Offset, 1, true
			case event.Key == gfx.KeyEnd && current.DisplayOffset+int64(len(current.Text)) < doc.LargeNavigableEnd(current):
				if extend {
					view.caret = last
					state.notice = "Selection stopped at loaded large-file segment"
					return result
				}
				state.startLargeEnd(doc, view, state.activePane, line, column, absolute, doc.LargeNavigableEnd(current))
				return result
			case event.Key == gfx.KeyRight && view.caret == last && absolute < doc.LargeNavigableEnd(current):
				target, err = doc.LargeFile().StepRune(absolute, current.Offset, doc.LargeNavigableEnd(current), false)
				nextColumn, reposition = column+1, true
			case event.Key == gfx.KeyLeft && view.caret == first && absolute > current.Offset:
				target, err = doc.LargeFile().StepRune(absolute, current.Offset, doc.LargeNavigableEnd(current), true)
				nextColumn, reposition = column-1, true
			}
			if err != nil {
				state.notice = err.Error()
				return result
			}
			if reposition {
				state.focusLargePosition(doc, state.activePane, line, target, nextColumn)
				return result
			}
		}
		if horizontal && movement == components.TextareaMoveNone {
			if event.Key == gfx.KeyLeft && view.caret > 0 {
				_, width := utf8.DecodeLastRuneInString(view.value[:view.caret])
				view.caret -= width
			} else if event.Key == gfx.KeyRight && view.caret < len(view.value) {
				_, width := utf8.DecodeRuneInString(view.value[view.caret:])
				view.caret += width
			}
		} else {
			view.caret = state.codeEditor().Move(view.value, view.caret, movement)
		}
		if !extend {
			view.anchor = view.caret
			view.rangeActive = false
		} else if view.rangeActive && len(view.lines) > 0 {
			view.rangeCaret = view.logicalOffset(view.caret)
		}
	default:
		if event.Key != gfx.KeyBackspace && event.Key != gfx.KeyDelete && event.Key != gfx.KeyEnter && event.Key != gfx.KeyTab && event.Text == "" {
			return gfx.EventResult{}
		}
		state.cancelLargeEnd()
		state.largeEditKey(doc, event)
	}
	return result
}

func (state *model) copyLarge(doc *document.Document) {
	view := state.largeView(doc, state.activePane)
	if view.selectAll {
		state.startLargeCopy(doc, false)
		return
	}
	if view.rangeActive && view.rangeAnchor != view.rangeCaret {
		state.copyLargeByteSpan(doc, min(view.rangeAnchor, view.rangeCaret), max(view.rangeAnchor, view.rangeCaret))
		return
	}
	if selected := view.selectedText(); selected != "" {
		sanitized := strings.ToValidUTF8(selected, "\uFFFD")
		if err := largeClipboardWrite(sanitized); err != nil {
			state.notice = err.Error()
		} else {
			state.recordClipboardHistory(sanitized)
			if selected == view.value {
				state.notice = "Copied loaded large-file window only"
			}
		}
	}
}

func (state *model) largeStatus(doc *document.Document) string {
	progress := doc.LargeProgress()
	line, column, _ := state.largeView(doc, state.activePane).position()
	total := strconv.Itoa(progress.Lines)
	if !progress.Done {
		total = "?"
	}
	mode := "Large File (Read-Only)"
	if doc.OverlayEditing() {
		mode = "Large File (Overlay Edit)"
		if j := state.overlayJournals[doc]; j != nil && j.failure() != nil {
			mode += state.tr(" — Recovery unavailable", " — 恢复不可用")
		}
	}
	sizeStr := fmt.Sprintf("%.1f MiB", float64(doc.LargeContentLen())/(1<<20))
	if d := state.largeOpenDuration[doc]; d > 0 {
		sizeStr += fmt.Sprintf(" · %.1f ms", max(0.1, float64(d.Microseconds())/1000.0))
	}
	status := fmt.Sprintf("%s   %s   Lines indexed: %d / %s   Ln: %d  Col: %d",
		mode, sizeStr, progress.Lines, total, line, column)
	if state.largeView(doc, state.activePane).selectAll {
		status += "   " + state.largeSelectionNotice(doc)
	} else if rv := state.largeView(doc, state.activePane); rv.rangeActive && rv.rangeAnchor != rv.rangeCaret {
		spanBytes := max(rv.rangeAnchor, rv.rangeCaret) - min(rv.rangeAnchor, rv.rangeCaret)
		status += fmt.Sprintf(state.tr("   Sel: %s", "   已选：%s"), largeSelectionSize(spanBytes))
	}
	return status
}

func (state *model) largeViewLabel(doc *document.Document) string {
	if doc.OverlayEditing() {
		return "Large File (Overlay Edit)"
	}
	return "Large File (Read-Only)"
}
