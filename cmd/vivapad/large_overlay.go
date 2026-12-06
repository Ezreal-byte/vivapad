package main

import (
	"context"
	"errors"
	"vivapad/internal/crashguard"

	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
	"vivapad/internal/largefile"
)

const enableLargeEditCommand = "Enable Large File Editing"

var (
	overlayPanelID       = tree.ID(page, "large-overlay-panel")
	overlayHeaderCloseID = tree.ID(page, "large-overlay-header-close")
	overlayEnableID      = tree.ID(page, "large-overlay-enable")
	overlayCancelID      = tree.ID(page, "large-overlay-cancel")
	overlayBackdrop      = tree.ID(page, "large-overlay-backdrop")
)

type overlaySaveJob struct {
	doc        *document.Document
	work       *document.OverlaySave
	cancel     context.CancelFunc
	done       chan struct{}
	closeAfter bool
	saveAll    bool
}

func (state *model) overlayModal() bool {
	return state.overlayEnableDoc != nil || state.largeSave != nil || len(state.largeRecovery) > 0
}

func (state *model) canEnableOverlay(doc *document.Document) bool {
	return doc != nil && doc.LargeFile() != nil && !doc.OverlayEditing() &&
		!doc.OverlaySaving() && !state.readOnly[doc] && state.monitors[doc] == nil &&
		state.largeSave == nil && state.largeReplace == nil
}

func (state *model) requestOverlayEdit() {
	doc := state.space.Current()
	var progress largefile.Progress
	if doc.LargeFile() != nil {
		progress = doc.LargeFile().Progress()
	}
	state.requestOverlayEditIndexed(doc, progress)
}

// Accept a single index snapshot so the transition can be checked without
// racing the index worker. Confirmation takes a fresh snapshot independently.
func (state *model) requestOverlayEditIndexed(doc *document.Document, progress largefile.Progress) {
	if !state.canEnableOverlay(doc) {
		state.notice = state.tr("Large-file editing unavailable; stop monitoring and finish other operations first", "大文件编辑不可用；请先停止监控并完成其他操作")
		return
	}
	if !progress.Done {
		state.notice = state.tr("Index not complete; please try again later", "索引尚未完成，请稍候再试")
		return
	}
	state.overlayEnableDoc = doc
	state.invalidator.Invalidate()
}

func (state *model) confirmOverlayEdit() {
	var progress largefile.Progress
	if doc := state.overlayEnableDoc; doc != nil && doc.LargeFile() != nil {
		progress = doc.LargeFile().Progress()
	}
	state.confirmOverlayEditIndexed(progress)
}
func (state *model) confirmOverlayEditIndexed(progress largefile.Progress) {
	doc := state.overlayEnableDoc
	state.overlayEnableDoc = nil
	if state.documentIndex(doc) < 0 || !state.canEnableOverlay(doc) {
		state.notice = document.ErrLargeFileReadOnly.Error()
		return
	}
	if !progress.Done {
		state.notice = state.tr("Index not complete; please try again later", "索引尚未完成，请稍候再试")
		return
	}
	if err := state.enableOverlayJournal(doc); err != nil {
		state.notice = state.tr("Cannot enable editing: recovery unavailable: ", "无法启用编辑：恢复不可用：") + err.Error()
	} else {
		state.notice = "Large File (Overlay Edit)"
	}
	state.requestEditorCommandFocus()
}

func (state *model) startOverlaySave(doc *document.Document) {
	state.cancelLargeComposition(doc)
	if state.largeSave != nil {
		state.notice = document.ErrOverlaySaveInProgress.Error()
		return
	}
	if state.monitors[doc] != nil || state.readOnly[doc] || state.largeReplace != nil {
		state.notice = document.ErrLargeFileReadOnly.Error()
		return
	}
	work, err := doc.BeginOverlaySave()
	if err != nil {
		state.notice = err.Error()
		return
	}
	state.cancelLargeSearch()
	state.cancelLargeEnd()
	state.cancelLargeCopy()
	ctx, cancel := context.WithCancel(context.Background())
	job := &overlaySaveJob{doc: doc, work: work, cancel: cancel, done: make(chan struct{})}
	state.largeSave = job
	state.notice = state.tr("Saving large file...", "正在保存大文件…")
	wake := state.invalidator.Invalidate
	crashguard.Go(func() {
		work.Run(ctx)
		close(job.done)
		wake()
	})
	state.invalidator.Invalidate()
}

func (state *model) startOverlaySaveAs(doc *document.Document, targetPath string) {
	state.cancelLargeComposition(doc)
	if state.largeSave != nil {
		state.notice = document.ErrOverlaySaveInProgress.Error()
		return
	}
	if state.monitors[doc] != nil || state.readOnly[doc] || state.largeReplace != nil {
		state.notice = document.ErrLargeFileReadOnly.Error()
		return
	}
	work, err := doc.BeginOverlaySaveAs(targetPath)
	if err != nil {
		state.notice = err.Error()
		return
	}
	state.cancelLargeSearch()
	state.cancelLargeEnd()
	state.cancelLargeCopy()
	ctx, cancel := context.WithCancel(context.Background())
	job := &overlaySaveJob{doc: doc, work: work, cancel: cancel, done: make(chan struct{})}
	state.largeSave = job
	state.notice = state.tr("Saving large file as...", "正在另存为大文件…")
	wake := state.invalidator.Invalidate
	crashguard.Go(func() {
		work.Run(ctx)
		close(job.done)
		wake()
	})
	state.invalidator.Invalidate()
}

func (state *model) cancelOverlayDialog() {
	if len(state.largeRecovery) > 0 {
		state.keepLargeRecovery()
		return
	}
	state.overlayEnableDoc = nil
	if job := state.largeSave; job != nil {
		job.closeAfter, job.saveAll = false, false
		job.cancel()
		state.notice = state.tr("Canceling large-file save...", "正在取消大文件保存…")
	}
	state.requestEditorCommandFocus()
}

func (state *model) overlaySaveError(err error) string {
	switch {
	case errors.Is(err, largefile.ErrChanged):
		return state.tr("File changed on disk; save refused", "文件已在磁盘上变化，保存被拒绝")
	case errors.Is(err, largefile.ErrInsufficientSpace):
		// The engine includes the exact needed/available byte counts.
		return state.tr("Not enough disk space (needed/available): ", "磁盘空间不足（需要/可用）：") + err.Error()
	case errors.Is(err, context.Canceled):
		return state.tr("Save canceled; changes remain unsaved", "已取消保存；修改仍未保存")
	default:
		return state.tr("Save failed: ", "保存失败：") + err.Error()
	}
}

func (state *model) consumeOverlaySave() {
	job := state.largeSave
	if job == nil {
		return
	}
	select {
	case <-job.done:
		job.cancel()
		err := job.doc.FinishOverlaySave(job.work)
		state.largeSave = nil
		if err != nil {
			state.notice = state.overlaySaveError(err)
			state.invalidator.Invalidate()
			return
		}
		// Both panes must invalidate their windows even when the new index has
		// the same revision/size as the old one.
		delete(state.largeViews, job.doc)
		job.doc.LargeFile().SetWake(state.invalidator.Invalidate)
		state.discardFileResults()
		state.notice = state.tr("Saved ", "已保存 ") + job.doc.Name + state.tr("; save cannot be undone", "；无法撤销保存")
		state.showToast(state.notice)
		state.rememberRecent(job.doc)
		if job.closeAfter && state.pendingClose >= 0 && state.pendingClose < len(state.space.Documents) && state.space.Documents[state.pendingClose] == job.doc {
			state.finishClose(true) // clean and rebased; continue the original gate
		} else if job.saveAll {
			state.command("Save All")
		} else {
			state.requestEditorCommandFocus()
		}
		state.invalidator.Invalidate()
	default:
	}
}

func (state *model) paintOverlayDialog(canvas *gfx.Canvas, size gfx.Size) {
	if len(state.largeRecovery) > 0 {
		state.paintLargeRecovery(canvas, size)
		return
	}
	if !state.overlayModal() {
		return
	}
	colors := state.palette()
	surface := state.settingsColors()
	canvas.PushFocusScope(overlayPanelID)
	canvas.TrapFocus(overlayPanelID)
	canvas.SetEscapeTarget(overlayCancelID)
	canvas.PushLayer(9)
	canvas.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, gfx.RGBA(0, 0, 0, .28))
	canvas.HitWithOptions(overlayBackdrop, gfx.Rect{Width: size.Width, Height: size.Height}, state.tr("Large file operation", "大文件操作"), gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})
	canvas.PushLayer(10)
	width, height := min(float32(600), size.Width-24), min(float32(356), size.Height-24)
	if state.largeSave != nil {
		height = min(float32(210), size.Height-24)
	}
	x, y := (size.Width-width)/2, (size.Height-height)/2
	shell := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	canvas.Elevate(shell, 12, gfx.ShadowLG)
	canvas.RoundedBorder(shell, 12, 1, surface.border, surface.canvas)
	title := state.tr("Enable Large File Editing", "启用大文件编辑")
	lines := []string{
		state.tr("• Supports direct viewport typing, CJK/Unicode IME preedit, paste, cut, and undo/redo.", "• 支持视口直接键入、中文/多语种输入法预编辑与候选框精准跟随、粘贴剪切及撤销重做。"),
		state.tr("• The piece overlay holds up to 64 MiB of added data (including undo history).", "• 覆盖层最多容纳 64 MiB 新增数据（含撤销历史）。"),
		state.tr("• Crash recovery journal up to 256 MiB protects committed edits across restarts.", "• 崩溃恢复日志上限 256 MiB，异常退出重启后可自动恢复已提交修改。"),
		state.tr("• Saving streams and verifies the entire file in background, then clears undo history.", "• 保存将在后台流式重写并校验整个文件，完成后清空撤销历史。"),
		state.tr("• External file modifications on disk refuse overwrite to prevent data loss.", "• 若文件在磁盘上被外部程序修改，将拒绝覆盖保存以防数据丢失。"),
		state.tr("• Streaming Replace All and Save As require saving or discarding unsaved overlay edits first.", "• 执行全文件流式替换或另存为前，请先保存或放弃当前未保存的覆盖层修改。"),
		state.tr("• Each committed keystroke or IME phrase is recorded as one atomic undo step.", "• 每次按键或输入法上屏词组均记录为一步独立原子撤销。"),
	}
	if job := state.largeSave; job != nil {
		title = state.tr("Saving large file", "正在保存大文件")
		lines = []string{job.doc.Name,
			state.tr("Writing and verifying the whole file in the background...", "正在后台流式写入并校验整个文件…"),
			state.tr("Cancel keeps your edits. A completed save cannot be undone.", "取消将保留修改；已经完成的保存无法撤销。")}
	}
	state.settingsLabel(canvas, title, gfx.Rect{X: x + 20, Y: y + 14, Width: width - 72, Height: 26}, colors.text, 15.5, gfx.WeightSemibold)
	if state.paintDialogHeaderClose(canvas, overlayHeaderCloseID, gfx.Rect{X: x + width - 44, Y: y + 13, Width: 26, Height: 26}, state.tr("Close", "关闭")) {
		state.cancelOverlayDialog()
		canvas.PopLayer()
		canvas.PopLayer()
		canvas.PopFocusScope()
		return
	}
	rowStep := min(float32(31), max(22, (height-106)/float32(max(1, len(lines)))))
	for i, line := range lines {
		state.interfaceLabel(canvas, line, gfx.Rect{X: x + 20, Y: y + 50 + float32(i)*rowStep, Width: width - 40, Height: rowStep}, colors.muted, 11.5)
	}
	cancelLabel := state.tr("Cancel", "取消")
	enableLabel := state.tr("Enable", "启用")
	cancelW := state.settingsButtonWidth(canvas, cancelLabel)
	enableW := state.settingsButtonWidth(canvas, enableLabel)
	footerY := y + height - 42
	cancelRect := gfx.Rect{X: x + width - 20 - cancelW, Y: footerY, Width: cancelW, Height: 28}
	if state.largeSave == nil {
		enableRect := gfx.Rect{X: cancelRect.X - 8 - enableW, Y: footerY, Width: enableW, Height: 28}
		if state.settingsButton(canvas, overlayEnableID, enableRect, enableLabel, true) {
			state.confirmOverlayEdit()
			canvas.PopLayer()
			canvas.PopLayer()
			canvas.PopFocusScope()
			return
		}
	}
	if state.settingsButton(canvas, overlayCancelID, cancelRect, cancelLabel, false) {
		state.cancelOverlayDialog()
		canvas.PopLayer()
		canvas.PopLayer()
		canvas.PopFocusScope()
		return
	}
	canvas.PopLayer()
	canvas.PopLayer()
	canvas.PopFocusScope()
}
