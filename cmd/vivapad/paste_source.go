package main

import (
	"bytes"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

const (
	pasteSpecialCommand    = "Paste Special"
	pasteHTMLCommand       = "Paste HTML Content"
	pasteRTFCommand        = "Paste RTF Content"
	maxClipboardSourceSize = 4 << 20
)

func isPasteSourceCommand(command string) bool {
	return command == pasteHTMLCommand || command == pasteRTFCommand
}

func (state *model) pasteClipboardSource(command string) {
	doc := state.paneDocument(state.activePane)
	if doc == nil || doc.Editor == nil {
		return
	}
	if state.isReadOnly(doc) {
		state.notice = "Read-only document"
		return
	}
	format := app.ClipboardHTMLSource
	if command == pasteRTFCommand {
		format = app.ClipboardRTFSource
	}
	source, err := app.ClipboardSource(format, maxClipboardSourceSize)
	if err != nil {
		state.notice = "Paste failed: " + err.Error()
		return
	}
	if len(source) == 0 || !utf8.Valid(source) || bytes.IndexByte(source, 0) >= 0 {
		state.notice = "Paste failed: clipboard source contains invalid text"
		return
	}
	state.cancelDocumentComposition(doc)
	input := state.documentTextInput(state.activePane)
	if input == nil || input.OnEvent == nil {
		return
	}
	if _, err := input.OnEvent(app.TextEvent{Kind: app.TextPaste, Text: string(source)}); err != nil {
		state.notice = "Paste failed: " + err.Error()
	}
}

func (state *model) paintPasteSpecial(canvas *gfx.Canvas, size gfx.Size, parentRight, parentY float32) {
	commands := [...]string{pasteHTMLCommand, pasteRTFCommand}
	state.paintCommandSubmenu(canvas, size, parentRight, submenuSpec{
		Scope: pasteSpecialScope, Commands: commands[:], MaxWidth: 220, AnchorY: max(menuHeight, parentY),
	})
}
