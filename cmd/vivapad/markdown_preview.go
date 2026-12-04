package main

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
	"vivapad/internal/markdown"
)

const markdownPreviewCommand = "Markdown Preview"

func (state *model) shouldShowMarkdownPreview(doc *document.Document) bool {
	if !state.markdownPreviewOpen || doc == nil || doc.Lightweight() || doc.LargeFile() != nil {
		return false
	}
	lang := state.languageFor(doc)
	return lang == ".md" || lang == ".markdown"
}

func (state *model) paintMarkdownSplit(canvas *gfx.Canvas, bounds gfx.Rect, doc *document.Document) {
	palette := state.palette()
	half := max(220, bounds.Width/2)
	left := gfx.Rect{X: bounds.X, Y: bounds.Y, Width: half - 1, Height: bounds.Height}
	divider := gfx.Rect{X: bounds.X + half - 1, Y: bounds.Y, Width: 2, Height: bounds.Height}
	right := gfx.Rect{X: bounds.X + half + 1, Y: bounds.Y, Width: max(120, bounds.Width-half-1), Height: bounds.Height}
	state.paintPane(canvas, left, 0, doc)
	canvas.Fill(divider, palette.border)
	state.paintMarkdownPreview(canvas, right, doc)
}

func (state *model) scrollMarkdownPreview(event gfx.ScrollEvent) gfx.EventResult {
	delta := event.StepY(36)
	state.markdownScrollY = min(max(0, state.markdownScrollY+delta), state.markdownMaxScroll)
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (state *model) paintMarkdownPreview(canvas *gfx.Canvas, bounds gfx.Rect, doc *document.Document) {
	palette := state.palette()
	header := gfx.Rect{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: 26}
	canvas.Fill(header, palette.tabs)
	canvas.Fill(gfx.Rect{X: header.X, Y: header.Y + header.Height - 1, Width: header.Width, Height: 1}, palette.border)
	smallLabel(canvas, state.tr("Markdown Preview", "Markdown 实时预览"), gfx.Rect{X: header.X + 10, Y: header.Y, Width: header.Width - 36, Height: header.Height}, palette.text, 11)

	closeBtn := gfx.Rect{X: header.X + header.Width - 22, Y: header.Y + 4, Width: 18, Height: 18}
	if canvas.Hovered() == markdownPreviewCloseID {
		canvas.Rounded(closeBtn, 4, palette.hover)
	}
	canvas.DrawIcon(closeIcon, closeBtn.Inset(gfx.All(3)), palette.muted)
	if hitButton(canvas, markdownPreviewCloseID, closeBtn, state.tr("Close Markdown preview", "关闭 Markdown 预览")) {
		state.markdownPreviewOpen = false
		return
	}

	body := gfx.Rect{X: bounds.X, Y: bounds.Y + header.Height, Width: bounds.Width, Height: max(0, bounds.Height-header.Height)}
	canvas.Fill(body, palette.editorBackground)
	canvas.HitWithOptions(markdownPreviewID, body, state.tr("Markdown preview", "Markdown 预览"), gfx.HitOptions{Role: gfx.RoleGroup})

	blocks := markdown.Parse(doc.Editor.String())
	if len(blocks) == 0 {
		smallLabel(canvas, state.tr("Empty Markdown document", "Markdown 文档为空"), body.Inset(gfx.All(16)), palette.muted, 12)
		state.markdownMaxScroll = 0
		return
	}

	const padX = float32(18)
	const padY = float32(14)
	contentW := max(80, body.Width-2*padX)
	curY := padY - state.markdownScrollY
	canvas.Clip(body)
	defer canvas.Unclip()

	totalH := padY
	for _, b := range blocks {
		switch b.Kind {
		case markdown.HeadingBlock:
			sz := float32(22 - min(b.Level-1, 5)*2)
			lines := wrapCanvasLines(canvas, b.Text, sz, gfx.WeightSemibold, contentW)
			lineH := sz * 1.45
			for _, ln := range lines {
				if curY+lineH >= body.Y && curY <= body.Y+body.Height {
					canvas.Label(ln, gfx.Rect{X: body.X + padX, Y: body.Y + curY, Width: contentW, Height: lineH}, gfx.TextStyle{Size: sz, Weight: gfx.WeightSemibold, Color: palette.text})
				}
				curY += lineH
				totalH += lineH
			}
			if b.Level <= 2 {
				if curY >= body.Y && curY <= body.Y+body.Height {
					canvas.Fill(gfx.Rect{X: body.X + padX, Y: body.Y + curY + 2, Width: contentW, Height: 1}, palette.border)
				}
				curY += 8
				totalH += 8
			}
			curY += 6
			totalH += 6
		case markdown.CodeBlock:
			codeLines := strings.Split(b.Text, "\n")
			lineH := float32(18)
			boxH := float32(len(codeLines))*lineH + 14
			if curY+boxH >= body.Y && curY <= body.Y+body.Height {
				box := gfx.Rect{X: body.X + padX, Y: body.Y + curY, Width: contentW, Height: boxH}
				canvas.RoundedBorder(box, 6, 1, palette.border, palette.dock)
				y := box.Y + 7
				for _, cl := range codeLines {
					canvas.Label(canvas.FitLine(cl, 12, gfx.WeightRegular, contentW-16), gfx.Rect{X: box.X + 8, Y: y, Width: contentW - 16, Height: lineH}, gfx.TextStyle{Size: 12, Color: palette.text, Mono: true, MonoFace: state.editorMonoFace()})
					y += lineH
				}
			}
			curY += boxH + 10
			totalH += boxH + 10
		case markdown.QuoteBlock:
			lines := wrapCanvasLines(canvas, b.Text, 12.5, gfx.WeightRegular, max(40, contentW-16))
			lineH := float32(20)
			boxH := float32(len(lines))*lineH + 8
			if curY+boxH >= body.Y && curY <= body.Y+body.Height {
				canvas.Rounded(gfx.Rect{X: body.X + padX, Y: body.Y + curY, Width: 3, Height: boxH}, 1.5, palette.accent)
				y := body.Y + curY + 4
				for _, ln := range lines {
					canvas.Label(ln, gfx.Rect{X: body.X + padX + 12, Y: y, Width: contentW - 14, Height: lineH}, gfx.TextStyle{Size: 12.5, Color: palette.muted})
					y += lineH
				}
			}
			curY += boxH + 8
			totalH += boxH + 8
		case markdown.ListItemBlock:
			lines := wrapCanvasLines(canvas, b.Text, 13, gfx.WeightRegular, max(40, contentW-22))
			lineH := float32(21)
			for i, ln := range lines {
				if curY+lineH >= body.Y && curY <= body.Y+body.Height {
					if i == 0 {
						canvas.Label(b.Language, gfx.Rect{X: body.X + padX + 2, Y: body.Y + curY, Width: 18, Height: lineH}, gfx.TextStyle{Size: 13, Weight: gfx.WeightSemibold, Color: palette.accent})
					}
					canvas.Label(ln, gfx.Rect{X: body.X + padX + 20, Y: body.Y + curY, Width: max(40, contentW-20), Height: lineH}, gfx.TextStyle{Size: 13, Color: palette.text})
				}
				curY += lineH
				totalH += lineH
			}
			curY += 3
			totalH += 3
		case markdown.RuleBlock:
			if curY+8 >= body.Y && curY <= body.Y+body.Height {
				canvas.Fill(gfx.Rect{X: body.X + padX, Y: body.Y + curY + 5, Width: contentW, Height: 1}, palette.border)
			}
			curY += 14
			totalH += 14
		case markdown.TableBlock:
			rowH := float32(24)
			boxH := float32(len(b.Rows)) * rowH
			if len(b.Rows) > 0 && curY+boxH >= body.Y && curY <= body.Y+body.Height {
				cols := max(1, len(b.Rows[0]))
				colW := contentW / float32(cols)
				for rIdx, row := range b.Rows {
					ry := body.Y + curY + float32(rIdx)*rowH
					bg := palette.editorBackground
					w := gfx.WeightRegular
					if rIdx == 0 {
						bg = palette.tabs
						w = gfx.WeightSemibold
					}
					canvas.Fill(gfx.Rect{X: body.X + padX, Y: ry, Width: contentW, Height: rowH}, bg)
					canvas.Fill(gfx.Rect{X: body.X + padX, Y: ry + rowH - 1, Width: contentW, Height: 1}, palette.border)
					for cIdx := 0; cIdx < cols && cIdx < len(row); cIdx++ {
						cellRect := gfx.Rect{X: body.X + padX + float32(cIdx)*colW + 6, Y: ry, Width: max(12, colW-10), Height: rowH}
						canvas.Label(canvas.FitLine(row[cIdx], 12, w, cellRect.Width), cellRect, gfx.TextStyle{Size: 12, Weight: w, Color: palette.text})
					}
				}
			}
			curY += boxH + 10
			totalH += boxH + 10
		default:
			lines := wrapCanvasLines(canvas, b.Text, 13, gfx.WeightRegular, contentW)
			lineH := float32(21)
			for _, ln := range lines {
				if curY+lineH >= body.Y && curY <= body.Y+body.Height {
					canvas.Label(ln, gfx.Rect{X: body.X + padX, Y: body.Y + curY, Width: contentW, Height: lineH}, gfx.TextStyle{Size: 13, Color: palette.text})
				}
				curY += lineH
				totalH += lineH
			}
			curY += 8
			totalH += 8
		}
	}
	totalH += padY
	state.markdownMaxScroll = max(0, totalH-body.Height)
	state.markdownScrollY = min(state.markdownScrollY, state.markdownMaxScroll)
}

func wrapCanvasLines(canvas *gfx.Canvas, text string, size float32, weight float32, maxW float32) []string {
	if text == "" {
		return []string{""}
	}
	if canvas.TextWidthWeight(text, size, weight) <= maxW || maxW < 24 {
		return []string{text}
	}
	words := strings.Fields(text)
	if len(words) <= 1 {
		return []string{canvas.FitLine(text, size, weight, maxW)}
	}
	var out []string
	cur := words[0]
	for _, w := range words[1:] {
		cand := cur + " " + w
		if canvas.TextWidthWeight(cand, size, weight) <= maxW {
			cur = cand
		} else {
			out = append(out, cur)
			cur = w
		}
	}
	out = append(out, cur)
	return out
}
