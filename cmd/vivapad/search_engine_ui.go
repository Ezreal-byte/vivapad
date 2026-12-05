package main

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
)

type searchEngineCache struct {
	doc      *document.Document
	editor   *text.Editor
	value    string
	revision uint64
	query    string
	options  document.SearchOptions
	light    bool
	large    bool
	engine   string
	err      error
}

func (state *model) searchPanelHeight() float32 {
	if state.searchOptions.Regex || strings.HasPrefix(state.notice, "error parsing regexp:") || strings.HasPrefix(state.notice, "PCRE syntax is not supported") || state.notice == document.ErrPCREUnavailable.Error() {
		return searchHeight + 56
	}
	return searchHeight
}

// The editor's immutable text snapshot and LF revision form the document
// version, including edits, Undo/Redo and provisional IME text. Also include
// source identity and file mode so tab switches and reloads invalidate it.
func (state *model) searchEngineInfo() (string, error) {
	doc := state.space.Current()
	value, query := doc.Editor.String(), state.query.String()
	revision, _ := doc.Editor.LFLabelRevision()
	light, large := doc.Lightweight(), doc.LargeFile() != nil
	previous := &state.searchEngineCache
	if previous.doc == doc && previous.editor == doc.Editor && previous.value == value && previous.revision == revision && previous.query == query && previous.options == state.searchOptions && previous.light == light && previous.large == large {
		return previous.engine, previous.err
	}
	engine, err := doc.SearchEngine(query, state.searchOptions)
	state.searchEngineCache = searchEngineCache{doc: doc, editor: doc.Editor, value: value, revision: revision, query: query, options: state.searchOptions, light: light, large: large, engine: engine, err: err}
	return engine, err
}

func (state *model) paintSearchGuidance(canvas *gfx.Canvas, width, y float32) {
	palette := state.palette()
	message := state.notice
	if state.searchOptions.Regex {
		hint := state.preferenceText(`Templates: $1 \1 ${name} \U \L \E \u \l`)
		if state.query.String() != "" {
			engine, err := state.searchEngineInfo()
			if err != nil && !strings.HasPrefix(message, "PCRE syntax is not supported") {
				message = err.Error()
			}
			if engine != "" {
				surface := state.settingsColors()
				bounds := gfx.Rect{X: 408, Y: y + 64, Width: 76, Height: 19}
				canvas.Rounded(bounds, 9.5, surface.accentSoft)
				canvas.LabelCenter(engine, bounds, gfx.TextStyle{Size: 10, Weight: gfx.WeightSemibold, Color: surface.accent})
				badgeHint := engine
				if engine == "RE2 Only" {
					badgeHint = state.preferenceText("Document too large; RE2 only")
					hint = badgeHint + "   |   " + hint
				}
				canvas.HitWithOptions(searchEngineBadgeID, bounds, engine, gfx.HitOptions{SkipFocus: true, Hint: badgeHint})
			}
		}
		presetReserve := state.paintRegexPresetButton(canvas, width, y)
		bounds := gfx.Rect{X: 12, Y: y + 88, Width: max(60, width-24-presetReserve), Height: 19}
		state.interfaceLabel(canvas, hint, bounds, palette.muted, 11)
		canvas.HitWithOptions(replacementHintID, bounds, hint, gfx.HitOptions{SkipFocus: true, Hint: hint})
	}
	// Keep complete details available beside the query, including parser
	// positions. The status bar continues to use the same notice/translation.
	if strings.HasPrefix(message, "error parsing regexp:") || message == document.ErrPCREUnavailable.Error() || strings.HasPrefix(message, "PCRE syntax is not supported") {
		message = state.statusMessage(message)
		bounds := gfx.Rect{X: 12, Y: y + 110, Width: width - 24, Height: 34}
		fontSize := state.interfaceSize(11)
		for index, line := range canvas.WrapLines(nil, message, fontSize, gfx.WeightRegular, bounds.Width, 2) {
			smallLabel(canvas, line, gfx.Rect{X: bounds.X, Y: bounds.Y + float32(index)*19, Width: bounds.Width, Height: 19}, palette.danger, fontSize)
		}
		canvas.HitWithOptions(searchErrorHintID, bounds, message, gfx.HitOptions{SkipFocus: true, Hint: message})
	}
}
