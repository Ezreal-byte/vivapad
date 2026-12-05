package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
	"vivapad/internal/snippets"
)

var snippetClipboardRead = app.ClipboardText

const snippetsCommand = "Insert Snippet..."

var (
	snippetsPanelID     = tree.ID(page, "snippets-panel")
	snippetsFilterID    = tree.ID(page, "snippets-filter")
	snippetsListID      = tree.ID(page, "snippets-list")
	snippetsInsertID    = tree.ID(page, "snippets-insert")
	snippetsNewBtnID    = tree.ID(page, "snippets-new")
	snippetsDeleteID    = tree.ID(page, "snippets-delete")
	snippetsCloseID     = tree.ID(page, "snippets-close")
	snippetsNameID      = tree.ID(page, "snippets-name")
	snippetsPrefixID    = tree.ID(page, "snippets-prefix")
	snippetsBodyID      = tree.ID(page, "snippets-body")
	snippetsSaveNewID   = tree.ID(page, "snippets-save-new")
	snippetsCancelNewID = tree.ID(page, "snippets-cancel-new")
	snippetsRowScope    = tree.Sub(page, tree.Name("snippets-rows"))
)

type snippetsUIState struct {
	open           bool
	items          []snippets.Snippet
	filtered       []int
	selected       int
	offset         int
	visible        int
	creating       bool
	filter         *text.Editor
	newName        *text.Editor
	newPrefix      *text.Editor
	newBody        *text.Editor
	filterFocus    bool
	lastFilter     string
	clipboardCache string
}

func (state *model) snippetsStorePath() string {
	if state.sessionPath != "" {
		return filepath.Join(filepath.Dir(state.sessionPath), "snippets.json")
	}
	if state.preferencesPath != "" {
		return filepath.Join(filepath.Dir(state.preferencesPath), "snippets.json")
	}
	return ""
}

func (state *model) openSnippetsDialog() {
	ui := state.snippetsUI
	if ui == nil {
		ui = &snippetsUIState{
			filter:    text.NewEditor(""),
			newName:   text.NewEditor(""),
			newPrefix: text.NewEditor(""),
			newBody:   text.NewEditor(""),
		}
		state.snippetsUI = ui
	}
	items, _ := snippets.Load(state.snippetsStorePath())
	ui.items = items
	ui.open = true
	ui.creating = false
	ui.filterFocus = true
	ui.lastFilter = "\x00"
	ui.syncFilter()
	state.invalidator.Invalidate()
}

func (state *model) closeSnippetsDialog() {
	if state.snippetsUI != nil {
		state.snippetsUI.open = false
		state.snippetsUI.creating = false
	}
	state.requestEditorCommandFocus()
	state.invalidator.Invalidate()
}

func (ui *snippetsUIState) syncFilter() {
	q := ""
	if ui.filter != nil {
		q = strings.ToLower(strings.TrimSpace(ui.filter.String()))
	}
	if q == ui.lastFilter && len(ui.filtered) > 0 {
		return
	}
	ui.lastFilter = q
	ui.filtered = ui.filtered[:0]
	for i, s := range ui.items {
		if q == "" || strings.Contains(strings.ToLower(s.Name), q) ||
			strings.Contains(strings.ToLower(s.Prefix), q) ||
			strings.Contains(strings.ToLower(s.Language), q) {
			ui.filtered = append(ui.filtered, i)
		}
	}
	if len(ui.filtered) == 0 {
		ui.selected = -1
	} else if ui.selected < 0 || ui.selected >= len(ui.filtered) {
		ui.selected = 0
	}
	ui.offset = 0
}

func (state *model) activeSnippetDoc() *document.Document {
	doc := state.space.Current()
	if state.splitEnabled {
		doc = state.paneDocument(state.activePane)
	}
	return doc
}

func (state *model) snippetVarsForDoc(doc *document.Document, preview, needClipboard bool) snippets.Vars {
	vars := snippets.Vars{Now: time.Now()}
	if doc != nil {
		vars.Filename = doc.Name
		if doc.Editor != nil {
			sel := doc.Editor.Selection()
			if sel.Start != sel.End {
				s := doc.Editor.String()
				a, b := doc.Editor.ByteOffset(sel.Start), doc.Editor.ByteOffset(sel.End)
				if a >= 0 && b <= len(s) && a <= b {
					vars.Selection = s[a:b]
				}
			}
		}
	}
	if !preview && needClipboard && snippetClipboardRead != nil {
		if clip, err := snippetClipboardRead(); err == nil {
			vars.Clipboard = clip
		}
	}
	return vars
}

func (state *model) insertSelectedSnippet() {
	ui := state.snippetsUI
	if ui == nil || ui.selected < 0 || ui.selected >= len(ui.filtered) {
		return
	}
	doc := state.activeSnippetDoc()
	if doc == nil || doc.Editor == nil || doc.LargeFile() != nil || state.isReadOnly(doc) {
		state.notice = state.tr("Active document is read-only or unavailable", "当前文档只读或不可编辑")
		return
	}
	s := ui.items[ui.filtered[ui.selected]]
	expanded, relCaret := snippets.Expand(s.Body, state.snippetVarsForDoc(doc, false, strings.Contains(s.Body, "${CLIPBOARD}")))
	sel := doc.Editor.Selection()
	start := doc.Editor.ByteOffset(sel.Start)
	end := doc.Editor.ByteOffset(sel.End)
	batch, err := doc.PrepareTargetEdits([]document.ReplacementEdit{{Start: start, End: end, Text: expanded}})
	if err != nil {
		state.notice = err.Error()
		return
	}
	if err := batch.Apply(); err != nil {
		state.notice = err.Error()
		return
	}
	targetByte := min(start+relCaret, len(doc.Editor.String()))
	doc.Editor.MoveTo(doc.Editor.RuneIndex(targetByte), false)
	state.codeEditor().Reveal(targetByte)
	state.notice = fmt.Sprintf(state.tr("Inserted snippet: %s", "已插入代码片段：%s"), s.Name)
	state.showToast(state.notice)
	state.closeSnippetsDialog()
}

func (state *model) snippetFieldTarget(id gfx.ID) *text.Editor {
	if state.snippetsUI == nil || !state.snippetsUI.open {
		return nil
	}
	switch id {
	case snippetsFilterID:
		return state.snippetsUI.filter
	case snippetsNameID:
		return state.snippetsUI.newName
	case snippetsPrefixID:
		return state.snippetsUI.newPrefix
	case snippetsBodyID:
		return state.snippetsUI.newBody
	}
	return nil
}

func (state *model) paintSnippetsDialog(canvas *gfx.Canvas, size gfx.Size) {
	ui := state.snippetsUI
	if ui == nil || !ui.open {
		return
	}
	ui.syncFilter()
	palette := state.palette()
	surface := state.settingsColors()
	canvas.SetEscapeTarget(snippetsCloseID)
	canvas.PushLayer(3)
	viewport := gfx.Rect{Width: size.Width, Height: size.Height}
	canvas.Fill(viewport, gfx.RGBA(10, 12, 18, 0.36))
	canvas.HitWithOptions(dialogBackdropID, viewport, state.tr("Snippets", "代码片段库"), gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	canvas.PushLayer(4)
	canvas.PushFocusScope(snippetsPanelID)
	canvas.TrapFocus(snippetsPanelID)

	width, height := min(float32(820), max(0, size.Width-28)), min(float32(520), max(0, size.Height-36))
	x, y := (size.Width-width)/2, (size.Height-height)/2
	shell := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	canvas.Elevate(shell, 14, gfx.ShadowLG)
	canvas.RoundedBorder(shell, 14, 1, surface.border, surface.canvas)
	canvas.HitWithOptions(snippetsPanelID, shell, state.tr("Snippets", "代码片段库"), gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})

	// Header
	badge := gfx.Rect{X: x + 18, Y: y + 14, Width: 30, Height: 30}
	canvas.Rounded(badge, 8, surface.accentSoft)
	canvas.DrawIcon(sparklesIcon, badge.Inset(gfx.All(7)), surface.accent)
	closeBtn := gfx.Rect{X: x + width - 46, Y: y + 14, Width: 28, Height: 28}
	state.settingsLabel(canvas, state.tr("Code Snippets & Templates", "代码片段与模板库"), gfx.Rect{X: x + 56, Y: y + 12, Width: closeBtn.X - x - 68, Height: 20}, palette.text, 15, gfx.WeightSemibold)
	state.interfaceLabel(canvas, state.tr("Supports ${DATE}, ${FILENAME}, ${SELECTION}, ${CLIPBOARD}, and $0 caret marker", "支持 ${DATE}、${FILENAME}、${SELECTION}、${CLIPBOARD} 变量及 $0 光标落点"), gfx.Rect{X: x + 56, Y: y + 32, Width: closeBtn.X - x - 68, Height: 15}, palette.muted, 10.5)
	canvas.RoundedBorder(closeBtn, 8, 1, surface.border, surface.tile)
	canvas.DrawIcon(closeIcon, closeBtn.Inset(gfx.All(7)), palette.muted)
	if hitButton(canvas, snippetsCloseID, closeBtn, state.tr("Close", "关闭")) {
		state.closeSnippetsDialog()
		canvas.PopFocusScope()
		canvas.PopLayer()
		canvas.PopLayer()
		return
	}

	bodyTop := y + 54
	bodyH := max(120, height-68)
	leftW := min(float32(272), max(180, width*0.35))
	leftX := x + 16

	// Left filter + New button
	newBtnW := state.settingsButtonWidth(canvas, state.tr("New", "新建"))
	newBtnRect := gfx.Rect{X: leftX + leftW - newBtnW, Y: bodyTop, Width: newBtnW, Height: 28}
	filterRect := gfx.Rect{X: leftX, Y: bodyTop, Width: leftW - newBtnW - 6, Height: 28}
	theme := state.uiTheme()
	theme.Metrics.ControlHeight, theme.Metrics.FontSizeM, theme.Metrics.RadiusControl = 28, state.interfaceSize(11), 7
	theme.Border, theme.Ring = surface.border, surface.accent
	theme.Background, theme.Foreground = surface.card, palette.text
	components.PaintInput(canvas, theme, filterRect, components.InputSnapshot{
		ID: snippetsFilterID, Label: state.tr("Filter snippets", "搜索片段"), Placeholder: state.tr("Search name or prefix…", "搜索名称或触发词…"), Value: ui.filter.String(), PlatformEditing: canvas.Focused() == snippetsFilterID,
	})
	if ui.filterFocus {
		canvas.RequestFocus(snippetsFilterID)
		ui.filterFocus = false
	}
	if state.settingsButton(canvas, snippetsNewBtnID, newBtnRect, state.tr("New", "新建"), false) {
		ui.creating = !ui.creating
	}

	listBox := gfx.Rect{X: leftX, Y: bodyTop + 36, Width: leftW, Height: max(60, bodyH-36)}
	canvas.RoundedBorder(listBox, 10, 1, surface.border, surface.card)
	canvas.HitWithOptions(snippetsListID, listBox, state.tr("Snippet list", "代码片段列表"), gfx.HitOptions{Role: gfx.RoleGroup})

	if len(ui.filtered) == 0 {
		state.interfaceLabel(canvas, state.tr("No matching snippets", "未找到匹配的代码片段"), listBox.Inset(gfx.All(12)), palette.muted, 11)
	} else {
		rowH := float32(44)
		ui.visible = max(1, int((listBox.Height-8)/rowH))
		ui.offset = min(ui.offset, max(0, len(ui.filtered)-ui.visible))
		canvas.Clip(listBox.Inset(gfx.All(4)))
		for i := 0; i < ui.visible && ui.offset+i < len(ui.filtered); i++ {
			idx := ui.offset + i
			s := ui.items[ui.filtered[idx]]
			id := snippetsRowScope.At(idx)
			row := gfx.Rect{X: listBox.X + 4, Y: listBox.Y + 4 + float32(i)*rowH, Width: listBox.Width - 8, Height: rowH - 2}
			selected := idx == ui.selected && !ui.creating
			if selected {
				canvas.RoundedBorder(row, 7, 1, surface.accentBorder, surface.accentSoft)
			} else if canvas.Hovered() == id {
				canvas.Rounded(row, 7, surface.tile)
			}
			prefixW := float32(0)
			if s.Prefix != "" {
				pw := min(float32(78), canvas.TextWidthWeight(s.Prefix, 10, gfx.WeightMedium)+12)
				pRect := gfx.Rect{X: row.X + row.Width - pw - 8, Y: row.Y + 11, Width: pw, Height: 20}
				canvas.Rounded(pRect, 5, surface.tile)
				canvas.LabelCenter(canvas.FitLine(s.Prefix, 10, gfx.WeightMedium, pw-6), pRect, gfx.TextStyle{Size: 10, Color: surface.accent, Mono: true})
				prefixW = pw + 12
			}
			state.settingsLabel(canvas, s.Name, gfx.Rect{X: row.X + 10, Y: row.Y + 5, Width: max(20, row.Width-16-prefixW), Height: 17}, palette.text, 12, gfx.WeightMedium)
			langLabel := s.Language
			if langLabel == "" {
				langLabel = state.tr("All languages", "通用模板")
			}
			if !s.Builtin {
				langLabel += " · " + state.tr("Custom", "自定义")
			}
			state.interfaceLabel(canvas, langLabel, gfx.Rect{X: row.X + 10, Y: row.Y + 23, Width: max(20, row.Width-16-prefixW), Height: 14}, palette.muted, 10)
			canvas.HitWithOptions(id, row, s.Name, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected})
			if canvas.Clicked(id) {
				ui.selected = idx
				ui.creating = false
			}
		}
		canvas.Unclip()
	}

	// Right column: Create form or Live Variable-Expanded Preview
	rightX := leftX + leftW + 12
	rightW := max(140, width-32-leftW-12)
	rightBox := gfx.Rect{X: rightX, Y: bodyTop, Width: rightW, Height: bodyH}
	canvas.RoundedBorder(rightBox, 10, 1, surface.border, surface.card)

	if ui.creating {
		state.settingsLabel(canvas, state.tr("Create Custom Snippet", "新建自定义代码片段"), gfx.Rect{X: rightBox.X + 14, Y: rightBox.Y + 12, Width: rightBox.Width - 28, Height: 20}, palette.text, 13.5, gfx.WeightSemibold)
		state.interfaceLabel(canvas, state.tr("Name", "片段名称"), gfx.Rect{X: rightBox.X + 14, Y: rightBox.Y + 42, Width: 120, Height: 16}, palette.muted, 11)
		components.PaintInput(canvas, theme, gfx.Rect{X: rightBox.X + 14, Y: rightBox.Y + 60, Width: rightBox.Width - 28, Height: 28}, components.InputSnapshot{
			ID: snippetsNameID, Label: state.tr("Snippet name", "片段名称"), Placeholder: state.tr("e.g. HTTP Error Guard", "例如：接口错误处理"), Value: ui.newName.String(), PlatformEditing: canvas.Focused() == snippetsNameID,
		})
		state.interfaceLabel(canvas, state.tr("Prefix", "触发词"), gfx.Rect{X: rightBox.X + 14, Y: rightBox.Y + 96, Width: 120, Height: 16}, palette.muted, 11)
		components.PaintInput(canvas, theme, gfx.Rect{X: rightBox.X + 14, Y: rightBox.Y + 114, Width: rightBox.Width - 28, Height: 28}, components.InputSnapshot{
			ID: snippetsPrefixID, Label: state.tr("Snippet prefix", "触发词"), Placeholder: state.tr("e.g. herr", "例如：herr"), Value: ui.newPrefix.String(), PlatformEditing: canvas.Focused() == snippetsPrefixID,
		})
		state.interfaceLabel(canvas, state.tr("Body (supports ${DATE}, ${SELECTION}, $0)", "模板内容（支持 ${DATE}、${SELECTION}、$0）"), gfx.Rect{X: rightBox.X + 14, Y: rightBox.Y + 150, Width: rightBox.Width - 28, Height: 16}, palette.muted, 11)
		components.PaintInput(canvas, theme, gfx.Rect{X: rightBox.X + 14, Y: rightBox.Y + 168, Width: rightBox.Width - 28, Height: max(60, rightBox.Height-226)}, components.InputSnapshot{
			ID: snippetsBodyID, Label: state.tr("Snippet body", "片段内容"), Placeholder: state.tr("Enter template body…", "输入片段正文…"), Value: ui.newBody.String(), PlatformEditing: canvas.Focused() == snippetsBodyID,
		})
		saveLabel := state.tr("Save Snippet", "保存片段")
		cancelLabel := state.tr("Cancel", "取消")
		saveW := state.settingsButtonWidth(canvas, saveLabel)
		cancelW := state.settingsButtonWidth(canvas, cancelLabel)
		saveRect := gfx.Rect{X: rightBox.X + rightBox.Width - 14 - saveW, Y: rightBox.Y + rightBox.Height - 40, Width: saveW, Height: 28}
		cancelRect := gfx.Rect{X: saveRect.X - 8 - cancelW, Y: saveRect.Y, Width: cancelW, Height: 28}
		if state.settingsButton(canvas, snippetsCancelNewID, cancelRect, cancelLabel, false) {
			ui.creating = false
		}
		if state.settingsButton(canvas, snippetsSaveNewID, saveRect, saveLabel, true) {
			name := strings.TrimSpace(ui.newName.String())
			body := ui.newBody.String()
			if name == "" || strings.TrimSpace(body) == "" {
				state.notice = state.tr("Name and body are required", "请填写片段名称和内容")
			} else {
				created := snippets.Snippet{
					ID:     fmt.Sprintf("custom-%d", time.Now().UnixNano()),
					Name:   name,
					Prefix: strings.TrimSpace(ui.newPrefix.String()),
					Body:   body,
				}
				ui.items = append([]snippets.Snippet{created}, ui.items...)
				_ = snippets.Save(state.snippetsStorePath(), ui.items)
				ui.newName, ui.newPrefix, ui.newBody = text.NewEditor(""), text.NewEditor(""), text.NewEditor("")
				ui.creating = false
				ui.lastFilter = "\x00"
				ui.syncFilter()
				ui.selected = 0
			}
		}
	} else if ui.selected >= 0 && ui.selected < len(ui.filtered) {
		s := ui.items[ui.filtered[ui.selected]]
		state.settingsLabel(canvas, s.Name, gfx.Rect{X: rightBox.X + 16, Y: rightBox.Y + 14, Width: rightBox.Width - 32, Height: 20}, palette.text, 14, gfx.WeightSemibold)
		expanded, _ := snippets.Expand(s.Body, state.snippetVarsForDoc(state.activeSnippetDoc(), true, false))
		previewArea := gfx.Rect{X: rightBox.X + 14, Y: rightBox.Y + 44, Width: rightBox.Width - 28, Height: max(60, rightBox.Height-102)}
		canvas.RoundedBorder(previewArea, 8, 1, surface.border, palette.editorBackground)
		canvas.Clip(previewArea.Inset(gfx.All(8)))
		lines := strings.Split(strings.ReplaceAll(expanded, "\r\n", "\n"), "\n")
		maxLines := min(len(lines), max(1, int((previewArea.Height-14)/17)))
		for i := 0; i < maxLines; i++ {
			lr := gfx.Rect{X: previewArea.X + 10, Y: previewArea.Y + 8 + float32(i)*17, Width: previewArea.Width - 20, Height: 17}
			canvas.Label(canvas.FitLine(lines[i], 11.5, gfx.WeightRegular, lr.Width), lr, gfx.TextStyle{Size: 11.5, Color: palette.editorForeground, Mono: true})
		}
		canvas.Unclip()

		insLabel := state.tr("Insert Snippet", "插入片段")
		insW := state.settingsButtonWidth(canvas, insLabel)
		insRect := gfx.Rect{X: rightBox.X + rightBox.Width - 14 - insW, Y: rightBox.Y + rightBox.Height - 40, Width: insW, Height: 28}
		if !s.Builtin {
			delLabel := state.tr("Delete", "删除")
			delW := state.settingsButtonWidth(canvas, delLabel)
			delRect := gfx.Rect{X: insRect.X - 8 - delW, Y: insRect.Y, Width: delW, Height: 28}
			if state.settingsButton(canvas, snippetsDeleteID, delRect, delLabel, false) {
				targetIdx := ui.filtered[ui.selected]
				ui.items = append(ui.items[:targetIdx], ui.items[targetIdx+1:]...)
				_ = snippets.Save(state.snippetsStorePath(), ui.items)
				ui.lastFilter = "\x00"
				ui.syncFilter()
			}
		}
		if state.settingsButton(canvas, snippetsInsertID, insRect, insLabel, true) {
			state.insertSelectedSnippet()
		}
	}

	canvas.PopFocusScope()
	canvas.PopLayer()
	canvas.PopLayer()
}
