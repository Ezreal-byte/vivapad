package main

import (
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
)

var (
	editorContextScope     = tree.ID(page, "editor-context-menu")
	editorContextItems     = tree.Sub(page, tree.Name("editor-context-items"))
	editorContextDismissID = tree.ID(page, "editor-context-dismiss")
)

var editorContextCommands = [...]string{
	"Undo", "Redo", "Cut", "Copy", "Paste", "Delete", "Select All",
	"Select and Find Next", "Replace...", "Duplicate Line", formatDocumentCommand,
}

type editorContextMenu struct {
	state components.ContextMenuState
	point gfx.Point
	pane  int
	doc   *document.Document
}

func (state *model) openEditorContextMenu(event gfx.PointerEvent) gfx.EventResult {
	pane := paneForTarget(event.Target)
	state.activatePane(pane)
	state.menuOpen = -1
	state.menuOverflowOpen = false
	state.wordCompletion = nil
	state.editorContext = editorContextMenu{
		state: components.ContextMenuState(false).Open(),
		point: gfx.Point{X: event.X, Y: event.Y},
		pane:  pane,
		doc:   state.paneDocument(pane),
	}
	return gfx.EventResult{Handled: true, Repaint: true, Focus: event.Target}
}

func (state *model) editorContextSelection() (selected, rectangular, multiple bool) {
	doc := state.editorContext.doc
	selected = doc.Editor.Selection().Start != doc.Editor.Selection().End
	if doc.LargeFile() != nil {
		view := state.largeView(doc, state.editorContext.pane)
		selected = view.selectAll || view.anchor != view.caret
	} else if ranges := state.multiSelections[state.editorContext.pane]; ranges.active && ranges.doc == doc && ranges.value == doc.Editor.String() {
		multiple = true
		selected = false
		for _, selection := range ranges.ranges {
			selected = selected || selection.Start != selection.End
		}
	} else if rectangle := state.rectangles[state.editorContext.pane]; rectangle.active && rectangle.doc == doc && rectangle.value == doc.Editor.String() {
		rectangular = true
		value, err := doc.RectangleText(state.rectangleForPane(state.editorContext.pane))
		selected = err == nil && value != ""
	}
	return selected, rectangular, multiple
}

func (state *model) editorContextQuery(rectangular, multiple bool) string {
	if rectangular || multiple {
		return ""
	}
	doc := state.editorContext.doc
	if doc.LargeFile() != nil {
		value, _, _ := largeSelectedSearchTarget(state.largeView(doc, state.editorContext.pane), false)
		if len(value) > selectedFindLimit*4 || strings.ContainsAny(value, "\r\n") || utf8.RuneCountInString(value) > selectedFindLimit {
			return ""
		}
		return value
	}
	selection := doc.Editor.Selection()
	if selection.End <= selection.Start || selection.End-selection.Start > selectedFindLimit {
		return ""
	}
	value := doc.Editor.String()
	return value[doc.Editor.ByteOffset(selection.Start):doc.Editor.ByteOffset(selection.End)]
}

func (state *model) editorContextEnabled(command string, readonly, selected, rectangular, multiple bool, query string) bool {
	doc := state.editorContext.doc
	switch command {
	case "Undo":
		if doc.OverlayEditing() {
			if doc.OverlaySaving() {
				return false
			}
			_, ok := doc.Overlay().HistoryStart(false)
			return !readonly && ok
		}
		return !readonly && doc.CanUndo()
	case "Redo":
		if doc.OverlayEditing() {
			if doc.OverlaySaving() {
				return false
			}
			_, ok := doc.Overlay().HistoryStart(true)
			return !readonly && ok
		}
		return !readonly && doc.CanRedo()
	case "Cut":
		return !readonly && selected
	case "Delete":
		return !readonly && selected && !rectangular
	case "Copy":
		return selected
	case "Paste":
		return !readonly && !rectangular
	case "Select All":
		return doc.LargeFile() != nil || doc.Editor.RuneCount() != 0
	case "Select and Find Next":
		return query != ""
	case "Replace...":
		if doc.LargeFile() != nil {
			writable, _ := state.largeReplaceWritable(doc)
			return writable
		}
		return !readonly && !rectangular && !multiple
	case "Duplicate Line":
		return !readonly && !rectangular && !multiple && doc.Editor.RuneCount() != 0
	case formatDocumentCommand:
		return !readonly && !rectangular && !multiple && state.canFormatDocument(doc)
	}
	return false
}

func (state *model) editorContextLabel(command string) string {
	if command == "Select and Find Next" {
		return state.tr("Find Next for Selection", "查找下一处选中文本")
	}
	return state.preferenceText(command)
}

func (state *model) paintEditorContextMenu(canvas *gfx.Canvas, size gfx.Size) {
	context := &state.editorContext
	if !context.state.IsOpen() {
		return
	}
	if context.doc == nil || state.paneDocument(context.pane) != context.doc || state.editorDialogOpen() {
		context.state = context.state.Close()
		return
	}
	const rowHeight = float32(26)
	menu := components.BeginContextMenu(canvas, state.uiTheme(), gfx.Rect{
		X: context.point.X, Y: context.point.Y,
		Width: 200, Height: float32(len(editorContextCommands))*rowHeight + 2*9 + 8,
	}, components.ContextMenuOptions{
		Layer: 6, Scope: editorContextScope, DismissID: editorContextDismissID,
		Viewport: gfx.Rect{Width: size.Width, Height: size.Height}, RowHeight: rowHeight,
	})
	selected, rectangular, multiple := state.editorContextSelection()
	query := state.editorContextQuery(rectangular, multiple)
	readonly := state.isReadOnly(context.doc)
	action := ""
	for index, command := range editorContextCommands {
		if index == 2 || index == 7 {
			menu.AddSeparator()
		}
		id := editorContextItems.At(index)
		enabled := state.editorContextEnabled(command, readonly, selected, rectangular, multiple, query)
		menu.AddItem(components.ContextMenuItem{ID: id, Label: state.editorContextLabel(command), Disabled: !enabled})
		if enabled && canvas.Clicked(id) {
			action = command
		}
	}
	menu.End()
	if action != "" {
		context.state = context.state.Dismiss()
		state.activatePane(context.pane)
		if action == "Replace..." {
			if selected && (query == "" || strings.ContainsAny(query, "\r\n")) {
				state.query = text.NewEditor("")
			} else if query != "" {
				state.query = text.NewEditor(query)
				state.searchOptions.Regex = false
			}
		}
		state.command(action)
		if action == "Replace..." {
			if selected && (query == "" || strings.ContainsAny(query, "\r\n")) {
				state.notice = state.tr("Selection cannot be prefilled; enter search text", "选区无法填入查找框，请手动输入查找内容")
			}
			state.searchFocusPending = true
			state.invalidator.Invalidate()
		}
	} else if canvas.Clicked(editorContextDismissID) {
		context.state = context.state.OutsidePress()
	}
}
