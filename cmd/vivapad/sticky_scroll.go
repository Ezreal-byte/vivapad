package main

import (
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
)

const stickyScrollCommand = "Sticky Scroll"

var stickyScrollScope = tree.Sub(page, tree.Name("sticky-scroll-headers"))

type stickyScopeItem struct {
	line   int // 1-based line number
	label  string
	indent int
}

// stickyScopesAtLine extracts up to 2 enclosing structural headers above topVisible1
// (1-based first visible line). Returns nil when at the top of file or no scope applies.
func stickyScopesAtLine(mode, src string, topVisible1 int) []stickyScopeItem {
	if topVisible1 <= 1 || src == "" {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	if len(lines) < 3 {
		return nil
	}
	limit := min(topVisible1-1, len(lines))
	lower := strings.ToLower(strings.TrimSpace(mode))

	var stack []stickyScopeItem
	switch {
	case lower == ".md" || lower == ".markdown":
		stack = stickyMarkdownScopes(lines, limit)
	case lower == ".py" || lower == ".yaml" || lower == ".yml":
		stack = stickyIndentScopes(lines, limit, lower == ".py")
	default:
		stack = stickyBraceScopes(lines, limit, lower == ".json" || lower == ".json5" || lower == ".jsonc")
	}
	if len(stack) == 0 {
		return nil
	}
	if len(stack) > 2 {
		stack = stack[len(stack)-2:]
	}
	return stack
}

func stickyBraceScopes(lines []string, limit int, isJSON bool) []stickyScopeItem {
	type frame struct {
		depth int
		item  stickyScopeItem
	}
	var stack []frame
	depth := 0
	for index := 0; index < limit; index++ {
		raw := lines[index]
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "*") {
			continue
		}
		opens := strings.Count(trimmed, "{")
		closes := strings.Count(trimmed, "}")
		leadingClose := 0
		for _, r := range trimmed {
			if r == '}' {
				leadingClose++
			} else {
				break
			}
		}
		if leadingClose > 0 {
			newDepth := max(0, depth-leadingClose)
			for len(stack) > 0 && stack[len(stack)-1].depth > newDepth {
				stack = stack[:len(stack)-1]
			}
		}
		nextDepth := max(0, depth+opens-closes)
		if opens > closes && isStickyHeaderCandidate(trimmed, isJSON) {
			label := strings.TrimSpace(strings.TrimSuffix(trimmed, "{"))
			if label == "" {
				label = trimmed
			}
			stack = append(stack, frame{
				depth: depth + 1,
				item:  stickyScopeItem{line: index + 1, label: label, indent: leadingIndentColumns(raw)},
			})
		}
		for len(stack) > 0 && stack[len(stack)-1].depth > nextDepth {
			stack = stack[:len(stack)-1]
		}
		depth = nextDepth
	}
	out := make([]stickyScopeItem, len(stack))
	for i, f := range stack {
		out[i] = f.item
	}
	return out
}

func isStickyHeaderCandidate(trimmed string, isJSON bool) bool {
	if trimmed == "{" {
		return false
	}
	if isJSON {
		return strings.Contains(trimmed, ":")
	}
	prefixes := []string{
		"func ", "type ", "class ", "struct ", "interface ", "enum ",
		"impl ", "fn ", "mod ", "namespace ", "export function ",
		"export class ", "export interface ", "function ", "async function ",
		"public ", "private ", "protected ",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(trimmed, p) {
			return true
		}
	}
	return strings.Contains(trimmed, "(") && !strings.HasPrefix(trimmed, "if ") && !strings.HasPrefix(trimmed, "for ") && !strings.HasPrefix(trimmed, "switch ")
}

func stickyIndentScopes(lines []string, limit int, isPython bool) []stickyScopeItem {
	var stack []stickyScopeItem
	for index := 0; index < limit; index++ {
		raw := lines[index]
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := leadingIndentColumns(raw)
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		if isPython {
			if (strings.HasPrefix(trimmed, "def ") || strings.HasPrefix(trimmed, "async def ") || strings.HasPrefix(trimmed, "class ")) && strings.HasSuffix(trimmed, ":") {
				stack = append(stack, stickyScopeItem{line: index + 1, label: strings.TrimSuffix(trimmed, ":"), indent: indent})
			}
		} else if colonIdx := strings.IndexByte(trimmed, ':'); colonIdx > 0 {
			after := strings.TrimSpace(trimmed[colonIdx+1:])
			if after == "" || strings.HasPrefix(after, "#") {
				stack = append(stack, stickyScopeItem{line: index + 1, label: strings.TrimSpace(trimmed[:colonIdx+1]), indent: indent})
			}
		}
	}
	return stack
}

func stickyMarkdownScopes(lines []string, limit int) []stickyScopeItem {
	var stack []stickyScopeItem
	for index := 0; index < limit; index++ {
		trimmed := strings.TrimSpace(lines[index])
		if !strings.HasPrefix(trimmed, "#") {
			continue
		}
		level := 0
		for level < len(trimmed) && trimmed[level] == '#' {
			level++
		}
		if level == 0 || level > 6 || level >= len(trimmed) || trimmed[level] != ' ' {
			continue
		}
		for len(stack) > 0 && stack[len(stack)-1].indent >= level {
			stack = stack[:len(stack)-1]
		}
		stack = append(stack, stickyScopeItem{line: index + 1, label: trimmed, indent: level})
	}
	return stack
}

func leadingIndentColumns(line string) int {
	cols := 0
	for _, r := range line {
		if r == ' ' {
			cols++
		} else if r == '\t' {
			cols += 4
		} else {
			break
		}
	}
	return cols
}

func (state *model) paintStickyScroll(canvas *gfx.Canvas, bounds gfx.Rect, pane int, doc *document.Document, value string, hasFoldGutter, hasChangeLane bool) {
	if !state.stickyScroll || doc == nil || doc.LargeFile() != nil || doc.Lightweight() || bounds.Width < 260 || bounds.Height < 140 {
		return
	}
	if state.editorCommandFocusBlocked() || state.commandPalette != nil || state.menuOpen >= 0 {
		return
	}
	firstLine0, _ := state.codeEditorForPane(pane).VisibleLines()
	if firstLine0 <= 0 {
		return
	}
	scopes := stickyScopesAtLine(state.languageFor(doc), value, firstLine0+1)
	if len(scopes) == 0 {
		return
	}

	palette := state.palette()
	surface := state.settingsColors()
	editorFont := float32(state.fontSize)
	if editorFont <= 0 {
		editorFont = 13
	}
	rowH := max(20, editorFont*1.45)
	stripW := max(100, bounds.Width-14)
	stripH := float32(len(scopes)) * rowH
	strip := gfx.Rect{X: bounds.X, Y: bounds.Y, Width: stripW, Height: stripH}

	// Match Viva CodeEditor's exact gutter lane geometry so line numbers and code align pixel-for-pixel.
	uiMetrics := state.uiTheme().Metrics
	inset := uiMetrics.TextInsetX()
	cellW := max(6.5, canvas.TextWidth("0", editorFont))
	lineH := editorFont * 1.45
	changeLane := float32(0)
	if hasChangeLane {
		changeLane = max(4, min(cellW*0.4, 8))
	}
	foldLane := float32(0)
	if hasFoldGutter {
		foldLane = 16
	}
	markerLane := lineH*0.4 + cellW
	numberX := strip.X + inset + changeLane + foldLane + markerLane
	numberLane := float32(0)
	if state.showLineNumbers {
		totalLines := strings.Count(value, "\n") + 1
		digits := max(len(strconv.Itoa(totalLines)), 2)
		numberLane = float32(digits+2) * cellW
	}
	contentX := numberX + numberLane

	canvas.PushLayer(1)
	canvas.Fill(strip, surface.card)
	canvas.Fill(gfx.Rect{X: strip.X, Y: strip.Y + strip.Height, Width: strip.Width, Height: 1}, surface.border)
	canvas.Fill(gfx.Rect{X: strip.X, Y: strip.Y + strip.Height + 1, Width: strip.Width, Height: 2}, gfx.RGBA(0, 0, 0, 0.08))
	for index, scope := range scopes {
		row := gfx.Rect{X: strip.X, Y: strip.Y + float32(index)*rowH, Width: strip.Width, Height: rowH}
		id := stickyScrollScope.At(pane*4 + index)
		if canvas.Hovered() == id {
			canvas.Fill(row, surface.navHover)
		}
		if state.showLineNumbers && numberLane > 0 {
			numStr := strconv.Itoa(scope.line)
			numW := canvas.TextWidth(numStr, editorFont*0.88)
			numRight := numberX + numberLane - cellW
			numDrawX := max(strip.X+4, numRight-numW)
			canvas.Label(numStr, gfx.Rect{X: numDrawX, Y: row.Y, Width: numW + 4, Height: rowH}, gfx.TextStyle{
				Size: editorFont * 0.88, Color: palette.gutterForeground, Mono: true,
			})
		}
		indentOffset := cellW + float32(min(scope.indent, 12))*cellW*0.55
		textX := contentX + indentOffset
		textRect := gfx.Rect{X: textX, Y: row.Y, Width: max(20, row.X+row.Width-textX-12), Height: rowH}
		label := canvas.FitLine(scope.label, editorFont*0.92, gfx.WeightMedium, textRect.Width)
		canvas.Label(label, textRect, gfx.TextStyle{Size: editorFont * 0.92, Weight: gfx.WeightMedium, Color: palette.text, Mono: true})
		canvas.HitWithOptions(id, row, scope.label, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
		if canvas.Clicked(id) {
			state.activatePane(pane)
			if doc.GoToLine(scope.line) {
				state.codeEditorForPane(pane).Reveal(doc.Editor.ByteOffset(doc.Editor.Caret()))
			}
			state.requestEditorCommandFocus()
			state.invalidator.Invalidate()
		}
	}
	canvas.PopLayer()
}
