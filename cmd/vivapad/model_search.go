package main

import (
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
	"vivapad/internal/searchfiles"
)

type searchMarkCache struct {
	doc     *document.Document
	value   string
	query   string
	options document.SearchOptions
	spans   []text.Span
}

type fileSearchResponse struct {
	kind       fileJobKind
	generation uint64
	query      string
	result     searchfiles.Result
	plan       *searchfiles.ReplacePlan
	applied    searchfiles.ApplyResult
	err        error
}

type fileJobKind uint8

const (
	fileJobFind fileJobKind = iota
	fileJobReplacePreview
	fileJobReplaceApply
)

func (state *model) find(backward bool) {
	if doc := state.space.Current(); doc.LargeFile() != nil {
		state.startLargeSearch(doc, false, backward)
		return
	}
	state.clearLargeSearchNotice()
	if state.query.String() == "" {
		state.notice = "Enter text to find"
		return
	}
	state.recordFindHistory(state.query.String())
	found, err := state.space.Current().FindWith(state.query.String(), state.searchOptions, backward)
	if err != nil {
		state.notice = err.Error()
	} else if found {
		state.notice = ""
	} else {
		state.notice = "Text not found"
	}
}

func (state *model) searchMarks() []text.Span {
	if !state.searchOpen || state.query.String() == "" {
		return nil
	}
	doc := state.space.Current()
	value, query := doc.Editor.String(), state.query.String()
	if state.marks.doc == doc && state.marks.value == value && state.marks.query == query && state.marks.options == state.searchOptions {
		return state.marks.spans
	}
	spans, err := doc.MatchesWith(query, state.searchOptions)
	if err != nil {
		return nil
	}
	state.marks = searchMarkCache{doc: doc, value: value, query: query, options: state.searchOptions, spans: spans}
	return spans
}

func (state *model) searchMatchCount() (current, total int, ok bool) {
	if !state.searchOpen || state.query.String() == "" {
		return 0, 0, false
	}
	doc := state.space.Current()
	if doc == nil || doc.LargeFile() != nil || doc.Lightweight() {
		return 0, 0, false
	}
	if state.searchOptions.Regex {
		if _, err := state.searchEngineInfo(); err != nil {
			return 0, 0, false
		}
	}
	spans := state.searchMarks()
	total = len(spans)
	sel := doc.Editor.Selection()
	selStart, selEnd := doc.Editor.ByteOffset(sel.Start), doc.Editor.ByteOffset(sel.End)
	if selStart > selEnd {
		selStart, selEnd = selEnd, selStart
	}
	caret := doc.Editor.ByteOffset(doc.Editor.Caret())
	for index, span := range spans {
		if selStart == span.Start && selEnd == span.End || selStart == selEnd && caret >= span.Start && caret <= span.End {
			current = index + 1
			break
		}
	}
	return current, total, true
}

func (state *model) livePreviewFindMatch() {
	state.liveSearchDoc = nil
	state.liveSearchMark = text.Span{}
	q := state.query.String()
	if q == "" {
		return
	}
	doc := state.space.Current()
	if doc == nil || doc.LargeFile() != nil || doc.Lightweight() || doc.Editor == nil {
		return
	}
	if len(doc.Editor.String()) > 4<<20 {
		return
	}
	spans := state.searchMarks()
	if len(spans) == 0 {
		return
	}
	caretByte := doc.Editor.ByteOffset(doc.Editor.Selection().Start)
	chosen := spans[0]
	for _, sp := range spans {
		if sp.Start >= caretByte {
			chosen = sp
			break
		}
	}
	state.liveSearchDoc = doc
	state.liveSearchMark = chosen
	state.codeEditor().Reveal(chosen.Start)
}

func (state *model) markAll() {
	state.markCurrentDocument()
}

func (state *model) clearMarks() {
	state.markedDocument, state.markedValue, state.markedSpans = nil, "", nil
	state.markedTracking = indicatorTracker{}
	state.notice = "Marks cleared"
}
