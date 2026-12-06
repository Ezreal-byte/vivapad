package main

import (
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
)

type tabContextMenu struct {
	state components.ContextMenuState
	point gfx.Point
	doc   *document.Document
	pane  int
}

func (state *model) openTabContextMenu(event gfx.PointerEvent, doc *document.Document, pane int) gfx.EventResult {
	state.menuOpen = -1
	state.menuOverflowOpen = false
	state.wordCompletion = nil
	state.editorContext.state = state.editorContext.state.Close()
	state.tabContext = tabContextMenu{
		state: components.ContextMenuState(false).Open(),
		point: gfx.Point{X: event.X, Y: event.Y},
		doc:   doc,
		pane:  pane,
	}
	return gfx.EventResult{Handled: true, Repaint: true, Focus: event.Target}
}

func (state *model) paintTabContextMenu(canvas *gfx.Canvas, size gfx.Size) {
	ctx := &state.tabContext
	if !ctx.state.IsOpen() {
		return
	}
	if ctx.doc == nil || state.documentIndex(ctx.doc) < 0 || state.editorDialogOpen() {
		ctx.state = ctx.state.Close()
		return
	}
	active := state.space.Current()
	canCompare := ctx.doc != active && canCompareDocument(ctx.doc) && canCompareDocument(active)
	canTearOff := state.canTearOffTab(ctx.doc)
	canCloseOthers := len(state.space.Documents) > 1

	const rowHeight = float32(26)
	const menuWidth = float32(238)
	menu := components.BeginContextMenu(canvas, state.uiTheme(), gfx.Rect{
		X: ctx.point.X, Y: ctx.point.Y,
		Width: menuWidth, Height: 4*rowHeight + 17,
	}, components.ContextMenuOptions{
		Layer: 6, Scope: tabContextScope, DismissID: tabContextDismissID,
		Viewport: gfx.Rect{Width: size.Width, Height: size.Height}, RowHeight: rowHeight,
	})

	compareItemID := tabContextItems.At(0)
	closeItemID := tabContextItems.At(1)
	closeOthersID := tabContextItems.At(2)
	moveNewWinID := tabContextItems.At(3)

	menu.AddItem(components.ContextMenuItem{
		ID:       compareItemID,
		Label:    state.tr("Compare with Active Tab", "与当前标签页对比"),
		Icon:     diffIcon,
		Disabled: !canCompare,
	})
	menu.AddItem(components.ContextMenuItem{
		ID:       moveNewWinID,
		Label:    state.preferenceText(moveTabNewWindowCommand),
		Icon:     windowIcon,
		Disabled: !canTearOff,
	})
	menu.AddSeparator()
	menu.AddItem(components.ContextMenuItem{
		ID:    closeItemID,
		Label: state.preferenceText("Close"),
		Icon:  closeIcon,
	})
	menu.AddItem(components.ContextMenuItem{
		ID:       closeOthersID,
		Label:    state.preferenceText("Close Other Tabs"),
		Disabled: !canCloseOthers,
	})
	menu.End()

	switch {
	case canCompare && canvas.Clicked(compareItemID):
		target := ctx.doc
		ctx.state = ctx.state.Dismiss()
		state.compareWithTab(target)
	case canTearOff && canvas.Clicked(moveNewWinID):
		target := ctx.doc
		ctx.state = ctx.state.Dismiss()
		state.cancelMacroForCommand()
		state.moveTabToNewWindow(target)
	case canvas.Clicked(closeItemID):
		target := ctx.doc
		pane := ctx.pane
		ctx.state = ctx.state.Dismiss()
		state.cancelMacroForCommand()
		if pane < 0 {
			if idx := state.documentIndex(target); idx >= 0 {
				state.closeTab(idx)
			}
		} else {
			state.closePaneTab(pane, target)
		}
	case canCloseOthers && canvas.Clicked(closeOthersID):
		target := ctx.doc
		ctx.state = ctx.state.Dismiss()
		if state.documentIndex(target) >= 0 {
			state.showInActivePane(target)
			state.command("Close Other Tabs")
		}
	case canvas.Clicked(tabContextDismissID):
		ctx.state = ctx.state.OutsidePress()
	}
}
