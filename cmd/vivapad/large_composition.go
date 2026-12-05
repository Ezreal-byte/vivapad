package main

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
	"vivapad/internal/largefile"
)

// The preview uses Viva's own tentative state machine on a bounded, private
// viewport snapshot. It never writes Document.Editor or the overlay. The sole
// intentional difference from composition.go is P3's deferred selection delete:
// cancellation leaves the original selection and bytes intact.
type largePreedit struct {
	preview    *text.Editor
	base       string
	value      string
	markedSel  app.TextRange
	lines      []largefile.Line
	starts     []int
	start, end int64 // overlay logical bytes, never viewport indexes
	version    uint64
	whole      bool
}

func largeCompositionEvent(event app.TextEvent) bool {
	return event.CompositionPhase != text.CompositionNone || event.Kind == app.TextSetMarked ||
		event.Kind == app.TextUnmark || event.Kind == app.TextCancelComposition
}

// Normally the host consumes these keys first. Headless Driver and platform
// fallbacks may still deliver them; never dispatch a second application edit.
func (state *model) largeCompositionKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	doc := state.paneDocument(state.activePane)
	if doc == nil || doc.LargeFile() == nil || state.largeView(doc, state.activePane).preedit == nil || event.Release {
		return gfx.EventResult{}, false
	}
	if event.Key == gfx.KeyEscape {
		state.cancelLargeComposition(doc)
	} else if event.Modifiers&primary() != 0 {
		binding, ok := eventShortcut(event)
		if ok {
			switch findShortcut(state.shortcuts, binding) {
			case "Undo", "Redo", "Cut", "Save", "Save All":
				state.cancelLargeComposition(doc)
			case "Select All":
				state.selectAllLarge(doc)
			}
		}
	}
	return gfx.EventResult{Handled: true, Repaint: true}, true
}

func (state *model) cancelLargeComposition(doc *document.Document) bool {
	canceled := false
	for _, view := range state.largeViews[doc] {
		if view != nil && view.preedit != nil {
			view.preedit, view.imeOwner = nil, nil
			canceled = true
		}
	}
	if canceled {
		state.invalidator.Invalidate()
	}
	return canceled
}

func (state *model) cancelLargeCompositionsExcept(doc *document.Document, pane int) {
	for candidate, views := range state.largeViews {
		for index, view := range views {
			if view != nil && (candidate != doc || index != pane) {
				if view.preedit != nil {
					state.invalidator.Invalidate()
				}
				view.preedit, view.imeOwner = nil, nil
			}
		}
	}
}

func (state *model) newLargePreedit(doc *document.Document, pane int) *largePreedit {
	start, end, ok := state.largeEditRange(doc)
	if !ok {
		return nil
	}
	view := state.largeView(doc, pane)
	a, _ := view.selection()
	preview := text.NewEditor(view.value)
	// Keep selected bytes even in the native rollback base. Only the terminal
	// overlay Replace deletes them. Raw UTF-16 then refers to that unchanged base.
	preview.MoveTo(utf8.RuneCountInString(view.value[:a]), false)
	if !preview.EnableTentativeComposition() {
		return nil
	}
	return &largePreedit{preview: preview, base: view.value,
		lines: append([]largefile.Line(nil), view.lines...), starts: append([]int(nil), view.starts...),
		start: start, end: end, version: doc.Overlay().Version(), whole: view.selectAll}
}

func runeByteOffset(value string, index int) int {
	for at := range value {
		if index <= 0 {
			return at
		}
		index--
	}
	return len(value)
}

// Match compositionReplacementStart and Viva's compositionUTF16RangeFor:
// UTF-16 takes precedence, split surrogates/out-of-range fall to snapshot EOF,
// and length is relative to the converted start (without integer addition).
// Coordinates are native viewport coordinates in the ORIGINAL rollback base;
// P3 has made no ordinary selection deletion in the underlying document.
func (p *largePreedit) replacement(event app.TextEvent) (int64, int64) {
	base := text.NewEditor(p.base)
	a, b := event.Replacement.Start, event.Replacement.End
	if event.HasReplacementUTF16 {
		raw := event.ReplacementUTF16
		a = compositionReplacementStart(p.base, event)
		b = base.RuneCount()
		if raw.Start >= 0 && base.RuneIndexToUTF16(a) == raw.Start {
			units := base.RuneIndexToUTF16(base.RuneCount()) - raw.Start
			if raw.Length >= 0 && raw.Length <= units {
				endUnits := raw.Start + raw.Length
				candidate := base.UTF16ToRuneIndex(endUnits)
				if base.RuneIndexToUTF16(candidate) == endUnits {
					b = candidate
				}
			}
		}
	} else {
		a, b = min(a, b), max(a, b)
		a, b = min(max(a, 0), base.RuneCount()), min(max(b, 0), base.RuneCount())
	}
	logical := func(index int) int64 {
		at := runeByteOffset(p.base, index)
		row := strings.Count(p.base[:at], "\n")
		return p.lines[row].DisplayOffset + int64(at-p.starts[row])
	}
	return logical(a), logical(b)
}

func (state *model) applyLargeComposition(doc *document.Document, pane int, event app.TextEvent) {
	view := state.largeView(doc, pane)
	phase := event.CompositionPhase
	if phase == text.CompositionNone {
		switch event.Kind {
		case app.TextSetMarked:
			phase = text.CompositionUpdate
		case app.TextUnmark:
			phase = text.CompositionCommit
		case app.TextCancelComposition:
			phase = text.CompositionCancel
		}
	}
	p := view.preedit
	if p != nil && p.version != doc.Overlay().Version() {
		state.cancelLargeComposition(doc)
		return
	}
	switch phase {
	case text.CompositionCancel:
		state.cancelLargeComposition(doc)
		return
	case text.CompositionEmptyCommit:
		if p != nil {
			state.cancelLargeComposition(doc)
			return
		}
		if !event.HasReplacement && !event.HasReplacementUTF16 {
			return
		}
	case text.CompositionCommit:
		if p == nil {
			return
		}
	case text.CompositionUpdate, text.CompositionResult:
		if !utf8.ValidString(event.Text) || len(event.Text) > largeInputLimit {
			state.notice = state.tr("Invalid or oversized IME text", "输入法文本无效或过大")
			return
		}
	default:
		return
	}
	if phase == text.CompositionUpdate && event.Text == "" {
		state.cancelLargeComposition(doc)
		return
	}
	if (phase == text.CompositionUpdate || phase == text.CompositionResult || phase == text.CompositionEmptyCommit) &&
		event.HasReplacementUTF16 && (event.ReplacementUTF16.Start < 0 || event.ReplacementUTF16.Length < 0) {
		return
	}
	if p == nil {
		p = state.newLargePreedit(doc, pane)
		if p == nil || len(p.lines) == 0 {
			return
		}
	}
	if phase == text.CompositionUpdate {
		if view.preedit != nil && (event.HasReplacement || event.HasReplacementUTF16) {
			return // Viva refuses an explicit replacement on an active Update.
		}
		if view.preedit == nil && (event.HasReplacement || event.HasReplacementUTF16) {
			p.start, p.end = p.replacement(event)
			p.whole = false
			p.preview.MoveTo(compositionReplacementStart(p.base, event), false)
		}
		if !p.preview.ApplyComposition(text.CompositionEvent{Phase: phase, Text: event.Text,
			Selected: text.Range{Start: event.MarkedSelection.Start, End: event.MarkedSelection.End}}) {
			return
		}
		p.value = event.Text
		p.markedSel = event.MarkedSelection
		view.preedit = p
		state.invalidator.Invalidate()
		return
	}
	value := event.Text
	if phase == text.CompositionEmptyCommit {
		value = ""
	}
	start, end := p.start, p.end
	whole := p.whole
	if phase == text.CompositionCommit {
		_, active := p.preview.Composition()
		if !active {
			return
		}
		value = p.value
	} else if event.HasReplacement || event.HasReplacementUTF16 {
		start, end = p.replacement(event)
		whole = false
	} else if value == "" {
		// Empty Result never deletes an implicit selection (composition.go).
		state.cancelLargeComposition(doc)
		return
	}
	value, ok := state.largeInputValue(doc, value, true)
	if !ok {
		return
	}
	if start == end && value == "" {
		// A valid empty explicit Result/EmptyCommit is a no-op. In particular,
		// it must not collapse an implicit selection or whole-document selection.
		state.cancelLargeComposition(doc)
		return
	}
	if !whole {
		for _, line := range p.lines {
			shownEnd := line.DisplayOffset + int64(len(line.Text))
			if line.Clipped && start <= shownEnd && end > shownEnd {
				state.largeClippedNotice()
				return
			}
		}
	}
	// One existing Replace owns history, journal, clipping and budget preflight.
	// Retire even a refused commit: retrying must start a fresh composition.
	state.cancelLargeComposition(doc)
	view.selectAll = whole
	state.replaceLarge(doc, start, end, value)
}

func (p *largePreedit) sanitizedShown() string {
	if p == nil || p.value == "" {
		return ""
	}
	shown := p.value[:runeByteOffset(p.value, 120)]
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, shown)
}

// An empty Viva editor supplies only its opaque capability identity. No file
// contents are ever put in this owner, or in Document.Editor.
func (view *largeView) imeBounds() gfx.Rect {
	area := view.textArea
	cell, height := max(1, view.cellWidth), max(1, view.rowHeight)
	x, y := area.X, area.Y
	_, _, off := view.position()
	if view.preedit != nil {
		off = view.preedit.start
	}
	for index, line := range view.lines {
		if off >= line.DisplayOffset && off <= line.DisplayOffset+int64(len(line.Text)) {
			prefix := line.Text[:int(off-line.DisplayOffset)]
			cols := largeDisplayColumns(prefix, view.tabWidth)
			if view.preedit != nil {
				shown := view.preedit.sanitizedShown()
				shownRunes := utf8.RuneCountInString(shown)
				clauseRune := min(max(0, min(view.preedit.markedSel.Start, view.preedit.markedSel.End)), shownRunes)
				if clauseRune > 0 {
					cols = largeDisplayColumnsFrom(shown[:runeByteOffset(shown, clauseRune)], cols, view.tabWidth)
				}
			}
			x = area.X + float32(cols)*cell - view.scrollX
			y = area.Y + float32(index)*height - view.fraction
			break
		}
		if off > line.DisplayOffset {
			x, y = area.X+area.Width-cell, area.Y+area.Height-height
		}
	}
	width, height := min(cell, max(1, area.Width)), min(height, max(1, area.Height))
	return gfx.Rect{X: min(max(x, area.X), area.X+max(0, area.Width-width)),
		Y: min(max(y, area.Y), area.Y+max(0, area.Height-height)), Width: width, Height: height}
}

// Same scalar cell widths and tab stops as Viva's codeCells. Bidi controls are
// invisible in that renderer. This is a grid calculation, not a rune count.
func largeDisplayColumns(value string, tabWidth int) int {
	return largeDisplayColumnsFrom(value, 0, tabWidth)
}

func largeDisplayColumnsFrom(value string, startCol, tabWidth int) int {
	column := startCol
	tabWidth = min(16, max(1, tabWidth))
	for _, r := range value {
		switch {
		case r == '\t':
			column += tabWidth - column%tabWidth
		case unicode.Is(unicode.Bidi_Control, r):
		default:
			column += text.CellWidth(r)
		}
	}
	return column
}

func (view *largeView) OffsetAt(point gfx.Point) (int, bool) { return view.placement.OffsetAt(point) }
func (view *largeView) CaretBounds() (gfx.Rect, bool) {
	return view.imeBounds(), view.textArea.Height > 0
}

// Paint only one row over the unchanged CodeEditor layout. Suffix text shifts
// visually, while hit testing and every byte mapping still use view.value.
func (state *model) paintLargePreedit(canvas *gfx.Canvas, view *largeView) {
	p := view.preedit
	if p == nil {
		return
	}
	_, active := p.preview.Composition()
	if !active {
		return
	}
	for index, line := range view.lines {
		if p.start < line.DisplayOffset || p.start > line.DisplayOffset+int64(len(line.Text)) {
			continue
		}
		at := int(p.start - line.DisplayOffset)
		column := largeDisplayColumns(line.Text[:at], view.tabWidth)
		x := view.textArea.X + float32(column)*view.cellWidth - view.scrollX
		y := view.textArea.Y + float32(index)*view.rowHeight - view.fraction
		shown := p.sanitizedShown()
		colors := state.palette()
		canvas.Clip(view.textArea)
		canvas.Fill(gfx.Rect{X: x, Y: y, Width: max(0, view.textArea.X+view.textArea.Width-x), Height: view.rowHeight}, colors.editorBackground)
		totalCols := largeDisplayColumnsFrom(shown, column, view.tabWidth) - column
		width := float32(totalCols) * view.cellWidth
		preeditBg := colors.accent
		preeditBg.Alpha = 0.12
		if width > 0 {
			canvas.Fill(gfx.Rect{X: x, Y: y, Width: width, Height: view.rowHeight}, preeditBg)
		}
		style := gfx.TextStyle{Size: view.fontSize, Color: colors.editorForeground, Mono: true, MonoFace: view.monoFace}
		// Explicit cell positions also preserve tabs after the inserted preedit.
		col := column
		for _, r := range shown + line.Text[at:] {
			if r == '\t' {
				col += view.tabWidth - col%view.tabWidth
				continue
			}
			canvas.Label(string(r), gfx.Rect{X: x + float32(col-column)*view.cellWidth, Y: y, Width: max(view.cellWidth, float32(text.CellWidth(r))*view.cellWidth), Height: view.rowHeight}, style)
			col += text.CellWidth(r)
		}
		shownRunes := utf8.RuneCountInString(shown)
		selA := min(max(0, min(p.markedSel.Start, p.markedSel.End)), shownRunes)
		selB := min(max(0, max(p.markedSel.Start, p.markedSel.End)), shownRunes)
		if selA < selB {
			baseLine := colors.accent
			baseLine.Alpha = 0.40
			canvas.Fill(gfx.Rect{X: x, Y: y + view.rowHeight - 2, Width: width, Height: 1}, baseLine)
			cStart := largeDisplayColumnsFrom(shown[:runeByteOffset(shown, selA)], column, view.tabWidth) - column
			cEnd := largeDisplayColumnsFrom(shown[:runeByteOffset(shown, selB)], column, view.tabWidth) - column
			canvas.Fill(gfx.Rect{X: x + float32(cStart)*view.cellWidth, Y: y + view.rowHeight - 2, Width: max(2, float32(cEnd-cStart)*view.cellWidth), Height: 2}, colors.accent)
		} else {
			canvas.Fill(gfx.Rect{X: x, Y: y + view.rowHeight - 2, Width: width, Height: 1.5}, colors.accent)
		}
		caretRunes := min(max(0, p.markedSel.End), shownRunes)
		if caretRunes == 0 && p.markedSel.Start == 0 && p.markedSel.End == 0 {
			caretRunes = shownRunes
		}
		caretCols := largeDisplayColumnsFrom(shown[:runeByteOffset(shown, caretRunes)], column, view.tabWidth) - column
		canvas.Fill(gfx.Rect{X: x + float32(caretCols)*view.cellWidth, Y: y + 1, Width: 1.5, Height: max(2, view.rowHeight-2)}, colors.accent)
		canvas.Unclip()
		return
	}
}

// Keep the placement implementation private to this pane.
var _ gfx.TextPlacement = (*largeView)(nil)
