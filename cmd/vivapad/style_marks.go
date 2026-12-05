package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
)

type styleMarkState struct {
	tracking indicatorTracker
	styles   [tokenStyleCount][]text.Span
	labels   [tokenStyleCount]string
}

const tokenStyleCount = 5

func (state *model) styleSpans(doc *document.Document, style int) []text.Span {
	stored := state.styledMarks[doc]
	if stored == nil || style < 0 || style >= len(stored.styles) {
		return nil
	}
	if !stored.tracking.sync(doc.Editor, stored.styles[:]) {
		delete(state.styledMarks, doc)
		state.notice = "Styles cleared: edit history unavailable"
		return nil
	}
	return stored.styles[style]
}

func isTokenWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}

func isWholeWordToken(token string) bool {
	if token == "" {
		return false
	}
	first, _ := utf8.DecodeRuneInString(token)
	last, _ := utf8.DecodeLastRuneInString(token)
	return isTokenWordRune(first) && isTokenWordRune(last)
}

func findLargeViewportTokenSpans(value, token string) []text.Span {
	if value == "" || token == "" {
		return nil
	}
	whole := isWholeWordToken(token)
	var spans []text.Span
	offset := 0
	for offset <= len(value)-len(token) {
		rel := strings.Index(value[offset:], token)
		if rel < 0 {
			break
		}
		start := offset + rel
		end := start + len(token)
		ok := true
		if whole {
			if start > 0 {
				prev, _ := utf8.DecodeLastRuneInString(value[:start])
				if isTokenWordRune(prev) {
					ok = false
				}
			}
			if ok && end < len(value) {
				next, _ := utf8.DecodeRuneInString(value[end:])
				if isTokenWordRune(next) {
					ok = false
				}
			}
		}
		if ok {
			spans = append(spans, text.Span{Start: start, End: end})
			offset = end
		} else {
			_, w := utf8.DecodeRuneInString(value[start:])
			offset = start + max(1, w)
		}
	}
	return spans
}

func (state *model) hasActiveTokenStyles(doc *document.Document) bool {
	if doc == nil {
		return false
	}
	if doc.LargeFile() != nil {
		tokens, ok := state.largeStyledTokens[doc]
		if !ok {
			return false
		}
		for _, tok := range tokens {
			if tok != "" {
				return true
			}
		}
		return false
	}
	stored := state.styledMarks[doc]
	if stored == nil {
		return false
	}
	for i := range tokenStyleCount {
		if len(stored.styles[i]) > 0 {
			return true
		}
	}
	return false
}

func (state *model) styleToken(style int, all bool) {
	if style < 0 || style >= tokenStyleCount {
		return
	}
	doc := state.space.Current()
	if doc != nil && doc.LargeFile() != nil {
		view := state.largeView(doc, state.activePane)
		query, _, _ := largeSelectedSearchTarget(view, true)
		if query == "" {
			state.notice = "Select a token to style"
			return
		}
		if strings.ContainsAny(query, "\r\n") {
			state.notice = "Selected search cannot span lines in large files"
			return
		}
		if state.largeStyledTokens == nil {
			state.largeStyledTokens = make(map[*document.Document][tokenStyleCount]string)
		}
		tokens := state.largeStyledTokens[doc]
		tokens[style] = query
		state.largeStyledTokens[doc] = tokens
		spans := findLargeViewportTokenSpans(view.value, query)
		state.notice = fmt.Sprintf(state.tr("Styled %q (%d in viewport)", "已高亮 %q（视口内 %d 处）"), query, len(spans))
		return
	}
	multi, rectangle := state.multiSelections[state.activePane], state.rectangles[state.activePane]
	if multi.active && multi.doc == doc && len(multi.ranges) > 1 || rectangle.active && rectangle.doc == doc {
		state.notice = "Choose one ordinary selection to style"
		return
	}
	query, token := doc.SelectedSearchTarget(true)
	if query == "" {
		state.notice = "Select a token to style"
		return
	}
	spans := []text.Span{{Start: doc.Editor.ByteOffset(token.Start), End: doc.Editor.ByteOffset(token.End)}}
	if all {
		var err error
		spans, err = doc.MatchesWith(query, document.SearchOptions{WholeWord: true})
		if err != nil {
			state.notice = err.Error()
			return
		}
	}
	previous := append([]text.Span(nil), state.styleSpans(doc, style)...)
	if state.styledMarks == nil {
		state.styledMarks = make(map[*document.Document]*styleMarkState)
	}
	stored := state.styledMarks[doc]
	if stored == nil {
		stored = &styleMarkState{tracking: trackIndicators(doc.Editor)}
		state.styledMarks[doc] = stored
	}
	stored.styles[style] = mergeMarkSpans(append(previous, spans...))
	if len(previous) == 0 || stored.labels[style] == "" {
		stored.labels[style] = query
	} else if stored.labels[style] != query && !strings.HasSuffix(stored.labels[style], "+…") {
		stored.labels[style] += "+…"
	}
	state.notice = strconv.Itoa(len(spans)) + " occurrence(s) styled"
}

func (state *model) styleTokenAuto() {
	doc := state.space.Current()
	if doc == nil {
		return
	}
	if doc.LargeFile() != nil {
		view := state.largeView(doc, state.activePane)
		query, _, _ := largeSelectedSearchTarget(view, true)
		if query == "" {
			state.notice = "Select a token to style"
			return
		}
		if strings.ContainsAny(query, "\r\n") {
			state.notice = "Selected search cannot span lines in large files"
			return
		}
		if tokens, ok := state.largeStyledTokens[doc]; ok {
			for i := range tokenStyleCount {
				if tokens[i] == query {
					state.clearStyles(i)
					return
				}
			}
		}
		chosen := 0
		foundFree := false
		if tokens, ok := state.largeStyledTokens[doc]; ok {
			for i := range tokenStyleCount {
				if tokens[i] == "" {
					chosen = i
					foundFree = true
					break
				}
			}
		} else {
			foundFree = true
		}
		if !foundFree {
			chosen = state.nextAutoTokenStyle % tokenStyleCount
			state.nextAutoTokenStyle = (chosen + 1) % tokenStyleCount
		}
		state.styleToken(chosen, true)
		return
	}
	query, _ := doc.SelectedSearchTarget(true)
	if query == "" {
		state.notice = "Select a token to style"
		return
	}
	if stored := state.styledMarks[doc]; stored != nil {
		for i := range tokenStyleCount {
			if len(state.styleSpans(doc, i)) > 0 && stored.labels[i] == query {
				state.clearStyles(i)
				return
			}
		}
	}
	chosen := 0
	foundFree := false
	for i := range tokenStyleCount {
		if len(state.styleSpans(doc, i)) == 0 {
			chosen = i
			foundFree = true
			break
		}
	}
	if !foundFree {
		chosen = state.nextAutoTokenStyle % tokenStyleCount
		state.nextAutoTokenStyle = (chosen + 1) % tokenStyleCount
		state.clearStyles(chosen)
	}
	state.styleToken(chosen, true)
}

func (state *model) clearStyles(style int) {
	doc := state.space.Current()
	if doc != nil && doc.LargeFile() != nil {
		if style < 0 {
			delete(state.largeStyledTokens, doc)
		} else if tokens, ok := state.largeStyledTokens[doc]; ok && style < len(tokens) {
			tokens[style] = ""
			anyLeft := false
			for _, tok := range tokens {
				if tok != "" {
					anyLeft = true
					break
				}
			}
			if anyLeft {
				state.largeStyledTokens[doc] = tokens
			} else {
				delete(state.largeStyledTokens, doc)
			}
		}
		state.notice = "Styles cleared"
		return
	}
	if style < 0 {
		delete(state.styledMarks, doc)
	} else if stored := state.styledMarks[doc]; stored != nil && style < len(stored.styles) {
		stored.styles[style] = nil
		stored.labels[style] = ""
		anyLeft := false
		for i := range tokenStyleCount {
			if len(stored.styles[i]) > 0 {
				anyLeft = true
				break
			}
		}
		if !anyLeft {
			delete(state.styledMarks, doc)
		}
	}
	state.notice = "Styles cleared"
}

func (state *model) copyStyles(style int) {
	doc := state.space.Current()
	var spans []text.Span
	if style >= 0 {
		spans = state.styleSpans(doc, style)
	} else {
		for index := range tokenStyleCount {
			spans = append(spans, state.styleSpans(doc, index)...)
		}
		value := doc.Editor.String()
		slices.SortStableFunc(spans, func(left, right text.Span) int {
			if left.Start != right.Start {
				return left.Start - right.Start
			}
			return strings.Compare(value[left.Start:left.End], value[right.Start:right.End])
		})
	}
	if len(spans) == 0 {
		state.notice = "No styled text to copy"
		return
	}
	result, err := joinedMarkedText(doc.Editor.String(), spans)
	if err == nil {
		err = app.SetClipboardText(result)
	}
	if err != nil {
		state.notice = err.Error()
		return
	}
	state.notice = "Styled text copied"
}

func (state *model) navigateStyle(style int, previous bool) {
	doc := state.space.Current()
	if doc != nil && doc.LargeFile() != nil {
		tokens, ok := state.largeStyledTokens[doc]
		if !ok || style < 0 || style >= len(tokens) || tokens[style] == "" {
			state.notice = "No marks in this style"
			return
		}
		query := tokens[style]
		view := state.largeView(doc, state.activePane)
		if !previous && view.caret == min(view.anchor, view.caret) && view.anchor != view.caret {
			view.anchor, view.caret = min(view.anchor, view.caret), max(view.anchor, view.caret)
		}
		state.startLargeSearchWith(doc, query, document.SearchOptions{
			MatchCase: true,
			WholeWord: isWholeWordToken(query),
		}, false, previous)
		return
	}
	spans := state.styleSpans(doc, style)
	if len(spans) == 0 {
		state.notice = "No marks in this style"
		return
	}
	navigateMarkSpans(doc, spans, previous)
}
