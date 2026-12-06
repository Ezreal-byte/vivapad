package main

import (
	"path/filepath"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
)

var copyPathsCommands = [...]string{
	"Copy Current Full File path", "Copy Current Filename", "Copy Current Dir. Path",
	"Copy All Filenames", "Copy All File Paths",
}

func (state *model) copyDocumentPaths(command string) {
	doc := state.space.Current()
	value := ""
	switch command {
	case "Copy Current Full File path":
		value = doc.Path
		if value == "" {
			value = doc.Name
		}
	case "Copy Current Filename":
		value = doc.Name
	case "Copy Current Dir. Path":
		if doc.Path != "" {
			value = filepath.Dir(doc.Path)
		}
	case "Copy All Filenames", "Copy All File Paths":
		docs := state.space.Documents
		if state.splitEnabled {
			docs = append([]*document.Document(nil), state.paneTabs(0)...)
			docs = append(docs, state.paneTabs(1)...)
		}
		seen := make(map[*document.Document]bool, len(docs))
		var output strings.Builder
		for _, entry := range docs {
			if seen[entry] {
				continue
			}
			seen[entry] = true
			name := entry.Name
			if command == "Copy All File Paths" && entry.Path != "" {
				name = entry.Path
			}
			output.WriteString(name)
			output.WriteString("\r\n")
		}
		value = output.String()
	default:
		return
	}
	if err := app.SetClipboardText(value); err != nil {
		state.notice = "Copy failed: " + err.Error()
		return
	}
	state.notice = command
}

func (state *model) paintCopyPathsMenu(canvas *gfx.Canvas, size gfx.Size, parentRight float32) {
	state.paintCommandSubmenu(canvas, size, parentRight, submenuSpec{
		Scope: copyPathsScope, Commands: copyPathsCommands[:], MaxWidth: 320, AnchorY: menuHeight + 4 + 13*27,
	})
}
