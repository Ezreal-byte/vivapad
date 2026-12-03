package main

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
)

const selectedFindLimit = 1024

func largeSelectedSearchTarget(view *largeView, expand bool) (string, int, int) {
	if view.selectAll {
		return "", 0, 0
	}
	if view.loadedTop != view.top || view.anchor < 0 || view.caret < 0 || view.anchor > len(view.value) || view.caret > len(view.value) {
		return "", 0, 0
	}
	start, end := min(view.anchor, view.caret), max(view.anchor, view.caret)
	if start == end && expand {
		isWord := func(character rune) bool {
			return character == '_' || unicode.IsLetter(character) || unicode.IsNumber(character) || unicode.IsMark(character)
		}
		count := 0
		for start > 0 && count <= selectedFindLimit {
			character, width := utf8.DecodeLastRuneInString(view.value[:start])
			if !isWord(character) {
				break
			}
			start -= width
			count++
		}
		for end < len(view.value) && count <= selectedFindLimit {
			character, width := utf8.DecodeRuneInString(view.value[end:])
			if !isWord(character) {
				break
			}
			end += width
			count++
		}
	}
	return view.value[start:end], start, end
}

func (state *model) selectedFind(backward, volatile bool) {
	doc := state.space.Current()
	if doc.LargeFile() != nil {
		view := state.largeView(doc, state.activePane)
		query, start, end := largeSelectedSearchTarget(view, !volatile)
		if query == "" {
			if view.loadedTop != view.top {
				state.notice = "Select text in the loaded large-file window first"
			}
			return
		}
		if !volatile {
			length := 0
			for range query {
				length++
				if length > selectedFindLimit {
					state.notice = "Selection exceeds 1024 characters"
					return
				}
			}
		}
		if strings.ContainsAny(query, "\r\n") {
			state.notice = "Selected search cannot span lines in large files"
			return
		}
		options := document.SearchOptions{}
		if !volatile {
			state.query = text.NewEditor(query)
			options = state.searchOptions
			options.Regex = false
			if view.anchor == view.caret {
				view.anchor, view.caret = start, end
			}
		}
		if !backward && view.caret == start && view.anchor != view.caret {
			view.anchor, view.caret = start, end
		}
		state.startLargeSearchWith(doc, query, options, false, backward)
		return
	}
	query, target := doc.SelectedSearchTarget(!volatile)
	if query == "" {
		return
	}
	if !volatile && target.End-target.Start > selectedFindLimit {
		state.notice = "Selection exceeds 1024 characters"
		return
	}
	options := document.SearchOptions{}
	if !volatile {
		state.query = text.NewEditor(query)
		options = state.searchOptions
		options.Regex = false
		if selection := doc.Editor.Selection(); selection.Start == selection.End {
			doc.Editor.SetSelection(target)
		}
	}
	found, err := doc.FindWith(query, options, backward)
	if err != nil {
		state.notice = err.Error()
	} else if found {
		state.notice = ""
	} else {
		state.notice = "Text not found"
	}
}
