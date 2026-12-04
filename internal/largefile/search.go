package largefile

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode"
	"unicode/utf8"

	"vivapad/internal/regexengine"
)

const MaxMatches = 2000

type SearchOptions struct {
	MatchCase, WholeWord, Regex bool
}

type Match struct {
	Line, Column int
	Offset, End  int64
	Preview      string
	lineStart    int64
}

type SearchResult struct {
	Matches   []Match
	Truncated bool
}

func (file *File) Search(ctx context.Context, query string, options SearchOptions, limit int) (SearchResult, error) {
	if limit <= 0 || limit > MaxMatches {
		limit = MaxMatches
	}
	var result SearchResult
	err := file.scanMatches(ctx, query, options, func(hit Match) bool {
		if len(result.Matches) == limit {
			result.Truncated = true
			return false
		}
		result.Matches = append(result.Matches, hit)
		return true
	})
	return result, err
}

func (file *File) Find(ctx context.Context, query string, options SearchOptions, boundary int64, backward bool) (hit Match, found bool, err error) {
	return findInScan(query, options, boundary, backward,
		func(visit func(Match, []int, int64) bool) error {
			return file.scanMatchesWithGroups(ctx, query, options, false, visit)
		},
		func(start, end int64) (int, error) {
			return file.CountRunesContext(ctx, start, end)
		})
}

func findInScan(query string, options SearchOptions, boundary int64, backward bool, scan func(func(Match, []int, int64) bool) error, countRunes func(int64, int64) (int, error)) (hit Match, found bool, err error) {
	var wrap Match
	err = scan(func(candidate Match, _ []int, _ int64) bool {
		if candidate.Offset == candidate.End {
			return true
		}
		if backward {
			wrap = candidate
			if candidate.End > boundary && found {
				return false
			}
			if candidate.End <= boundary {
				hit, found = candidate, true
			}
		} else {
			if wrap.Line == 0 {
				wrap = candidate
			}
			if candidate.Offset >= boundary {
				hit, found = candidate, true
				return false
			}
		}
		return true
	})
	if !found && wrap.Line != 0 {
		hit, found = wrap, true
	}
	if err == nil && found {
		var count int
		count, err = countRunes(hit.lineStart, hit.Offset)
		hit.Column = count + 1
	}
	return
}

func (file *File) scanMatches(ctx context.Context, query string, options SearchOptions, visit func(Match) bool) error {
	return file.scanMatchesWithGroups(ctx, query, options, true, func(hit Match, _ []int, _ int64) bool {
		if hit.Offset == hit.End {
			return true
		}
		return visit(hit)
	})
}

func compileLargeExpression(query string, options SearchOptions) (*regexp.Regexp, error) {
	if query == "" {
		return nil, fmt.Errorf("enter text to find")
	}
	if len(query) > pageSize {
		return nil, fmt.Errorf("search pattern is too long")
	}
	if options.Regex && regexengine.RequiresPCRE(query) {
		return nil, regexengine.ErrRE2OnlySearch
	}
	pattern := query
	if !options.Regex {
		pattern = regexp.QuoteMeta(query)
	}
	if !options.MatchCase {
		pattern = "(?i:" + pattern + ")"
	}
	return regexp.Compile(pattern)
}

func hasFileBoundaryAnchor(expression *syntax.Regexp) bool {
	if expression.Op == syntax.OpBeginText || expression.Op == syntax.OpEndText {
		return true
	}
	for _, sub := range expression.Sub {
		if hasFileBoundaryAnchor(sub) {
			return true
		}
	}
	return false
}

func (file *File) scanMatchesWithGroups(ctx context.Context, query string, options SearchOptions, preview bool, visit func(Match, []int, int64) bool) error {
	if !file.begin() {
		return file.ctx.Err()
	}
	defer file.work.Done()
	check := func() error {
		if err := file.ctx.Err(); err != nil {
			return err
		}
		return ctx.Err()
	}
	return scanMatchesWithGroupsSource(check, file.handle, file.Progress().Size, query, options, preview, visit)
}

func scanMatchesWithGroupsSource(check func() error, source io.ReaderAt, size int64, query string, options SearchOptions, preview bool, visit func(Match, []int, int64) bool) error {
	if err := check(); err != nil {
		return err
	}
	expression, err := compileLargeExpression(query, options)
	if err != nil {
		return err
	}
	parsed, err := syntax.Parse(expression.String(), syntax.Perl)
	if err != nil {
		return err
	}
	fileAnchors := hasFileBoundaryAnchor(parsed)
	asciiLiteral := !options.Regex && asciiBytes([]byte(query))
	var asciiNeedle []byte
	if asciiLiteral {
		asciiNeedle = []byte(query)
		if !options.MatchCase {
			asciiNeedle = bytes.ToLower(asciiNeedle)
		}
	}
	reader := &searchReader{check: check, source: source, size: size, buffer: make([]byte, pageSize), base: -1}
	var scratch []byte
	var contextual []byte
	var shortFolded, longWindow, longFolded []byte
	var afterPrefix *regexp.Regexp
	for line, offset := 1, int64(0); ; line++ {
		end, next, err := lineBounds(reader.page, offset, reader.size)
		if err != nil {
			return err
		}
		length := end - offset
		prefix, suffix := 0, 0
		if fileAnchors && offset > 0 {
			prefix = 1
		}
		if fileAnchors && end < reader.size {
			suffix = 1
		}
		if length <= pageSize {
			var value []byte
			if length > 0 {
				chunk, err := reader.page(offset)
				if err != nil {
					return err
				}
				if length <= int64(len(chunk)) {
					value = chunk[:length]
				} else {
					if cap(scratch) < int(length) {
						scratch = make([]byte, pageSize)
					}
					value = scratch[:length]
					if _, err := reader.ReadAt(value, offset); err != nil {
						return err
					}
				}
			}
			if prefix != 0 || suffix != 0 {
				if cap(contextual) < len(value)+prefix+suffix {
					contextual = make([]byte, pageSize+2)
				}
				contextual = contextual[:len(value)+prefix+suffix]
				if prefix != 0 {
					contextual[0] = '\n'
				}
				copy(contextual[prefix:], value)
				if suffix != 0 {
					contextual[len(contextual)-1] = '\n'
				}
				value = contextual
			}
			var proceed bool
			if asciiLiteral && asciiBytes(value) {
				proceed, err = scanShortASCIILiteral(value, line, offset, asciiNeedle, options.MatchCase, options.WholeWord, preview, visit, check, &shortFolded)
			} else {
				proceed, err = scanShortLineWithGroups(value, line, prefix, len(value)-suffix, offset-int64(prefix), expression, &afterPrefix, options.WholeWord, preview, visit, check)
			}
			if err != nil || !proceed {
				return err
			}
		} else {
			if asciiLiteral {
				ascii, err := reader.asciiLine(offset, end)
				if err != nil {
					return err
				}
				if ascii {
					proceed, err := scanLongASCIILiteral(reader, line, offset, end, asciiNeedle, options.MatchCase, options.WholeWord, preview, visit, &longWindow, &longFolded)
					if err != nil || !proceed {
						return err
					}
					if err := check(); err != nil {
						return err
					}
					if end == reader.size {
						return nil
					}
					offset = next
					continue
				}
			}
			if err := ensureAfterPrefix(expression, &afterPrefix); err != nil {
				return err
			}
			lineReader := reader
			scanStart, scanEnd, contentStart, contentEnd, physicalBase := offset, end, offset, end, int64(0)
			if prefix != 0 || suffix != 0 {
				contextSource := &lineContextReader{source: source, offset: offset, end: end, prefix: int64(prefix), suffix: int64(suffix)}
				lineReader = &searchReader{source: contextSource, check: check, size: contextSource.size()}
				scanStart, scanEnd = 0, contextSource.size()
				contentStart, contentEnd, physicalBase = int64(prefix), int64(prefix)+length, offset-int64(prefix)
			}
			proceed, err := scanLongLineWithGroups(lineReader, line, scanStart, scanEnd, contentStart, contentEnd, physicalBase, expression, afterPrefix, options.WholeWord, preview, visit)
			if err != nil || !proceed {
				return err
			}
		}
		if err := check(); err != nil {
			return err
		}
		if end == reader.size {
			return nil
		}
		offset = next
	}
}

func ensureAfterPrefix(expression *regexp.Regexp, afterPrefix **regexp.Regexp) error {
	if *afterPrefix != nil {
		return nil
	}
	var err error
	*afterPrefix, err = regexp.Compile(`(?s:\A..*?)(` + expression.String() + `)`)
	return err
}

func scanShortLineWithGroups(value []byte, line, contentStart, contentEnd int, physicalBase int64, expression *regexp.Regexp, afterPrefix **regexp.Regexp, wholeWord, preview bool, visit func(Match, []int, int64) bool, check func() error) (bool, error) {
	last, column, previousEnd := contentStart, 1, -1
	for cursor := 0; cursor <= len(value); {
		if err := check(); err != nil {
			return false, err
		}
		base := cursor
		matcher := expression
		if cursor > 0 {
			if err := ensureAfterPrefix(expression, afterPrefix); err != nil {
				return false, err
			}
			_, width := utf8.DecodeLastRune(value[:cursor])
			base -= width
			matcher = *afterPrefix
		}
		span := matcher.FindSubmatchIndex(value[base:])
		if len(span) < 2 {
			return true, nil
		}
		if matcher == *afterPrefix {
			span = span[2:]
		}
		found, stop := base+span[0], base+span[1]
		accept := found >= contentStart && stop <= contentEnd && (found != stop || found != previousEnd)
		previousEnd = stop
		cursor = stop
		if found == stop {
			_, width := utf8.DecodeRune(value[stop:])
			cursor += max(1, width)
		}
		if accept && wholeWord {
			accept = wholeWordInLine(value[contentStart:contentEnd], found-contentStart, stop-contentStart)
		}
		if accept {
			var snippet string
			if preview {
				column += utf8.RuneCount(value[last:found])
				last = found
				snippet = previewAround(value[contentStart:contentEnd], found-contentStart)
			}
			if !visit(Match{Line: line, Column: column, Offset: physicalBase + int64(found), End: physicalBase + int64(stop), Preview: snippet, lineStart: physicalBase + int64(contentStart)}, span, physicalBase+int64(base)) {
				return false, check()
			}
		}
	}
	return true, nil
}

func scanShortASCIILiteral(value []byte, line int, offset int64, needle []byte, matchCase, wholeWord, preview bool, visit func(Match, []int, int64) bool, check func() error, folded *[]byte) (bool, error) {
	searchValue := value
	if !matchCase {
		if cap(*folded) < len(value) {
			*folded = make([]byte, len(value))
		}
		searchValue = (*folded)[:len(value)]
		for index, character := range value {
			if character >= 'A' && character <= 'Z' {
				character += 'a' - 'A'
			}
			searchValue[index] = character
		}
	}
	for cursor := 0; cursor < len(value); {
		if err := check(); err != nil {
			return false, err
		}
		at := bytes.Index(searchValue[cursor:], needle)
		if at < 0 {
			return true, nil
		}
		at += cursor
		cursor = at + len(needle)
		if wholeWord && !wholeWordInLine(value, at, cursor) {
			continue
		}
		var snippet string
		if preview {
			snippet = previewAround(value, at)
		}
		if !visit(Match{Line: line, Column: at + 1, Offset: offset + int64(at), End: offset + int64(cursor), Preview: snippet, lineStart: offset}, nil, 0) {
			return false, check()
		}
	}
	return true, nil
}

type matchCharacterClass uint8

const (
	matchOther matchCharacterClass = iota
	matchWord
	matchPunctuation
)

func matchClass(value rune) matchCharacterClass {
	switch {
	case value == '_' || unicode.IsLetter(value) || unicode.IsNumber(value) || unicode.IsMark(value):
		return matchWord
	case unicode.IsPunct(value) || unicode.IsSymbol(value):
		return matchPunctuation
	default:
		return matchOther
	}
}

func wholeWordInLine(value []byte, start, stop int) bool {
	first, _ := utf8.DecodeRune(value[start:stop])
	last, _ := utf8.DecodeLastRune(value[start:stop])
	firstClass, lastClass := matchClass(first), matchClass(last)
	if firstClass == matchOther || lastClass == matchOther {
		return false
	}
	before, beforeWidth := utf8.DecodeLastRune(value[:start])
	after, afterWidth := utf8.DecodeRune(value[stop:])
	return (beforeWidth == 0 || matchClass(before) != firstClass) &&
		(afterWidth == 0 || matchClass(after) != lastClass)
}

func previewAround(value []byte, at int) string {
	start := max(0, at-60)
	end := min(len(value), start+200)
	for start < at && !utf8.RuneStart(value[start]) {
		start++
	}
	for end > start && end < len(value) && !utf8.RuneStart(value[end]) {
		end--
	}
	return strings.ToValidUTF8(string(value[start:end]), "\uFFFD")
}

type searchReader struct {
	source io.ReaderAt
	check  func() error
	buffer []byte
	base   int64
	size   int64
	length int
}

type lineContextReader struct {
	source         io.ReaderAt
	offset, end    int64
	prefix, suffix int64
}

func (reader *lineContextReader) size() int64 {
	return reader.prefix + reader.end - reader.offset + reader.suffix
}

func (reader *lineContextReader) ReadAt(data []byte, offset int64) (int, error) {
	if offset < 0 || offset >= reader.size() {
		return 0, io.EOF
	}
	requested := len(data)
	for len(data) > 0 && offset < reader.size() {
		if offset < reader.prefix || offset >= reader.prefix+reader.end-reader.offset {
			data[0] = '\n'
			data, offset = data[1:], offset+1
			continue
		}
		length := int(min(int64(len(data)), reader.prefix+reader.end-reader.offset-offset))
		count, err := reader.source.ReadAt(data[:length], reader.offset+offset-reader.prefix)
		data, offset = data[count:], offset+int64(count)
		if err != nil || count != length {
			if err == nil {
				err = io.ErrUnexpectedEOF
			}
			return requested - len(data), err
		}
	}
	if len(data) > 0 {
		return requested - len(data), io.EOF
	}
	return requested, nil
}

func (reader *searchReader) ReadAt(data []byte, offset int64) (int, error) {
	if err := reader.check(); err != nil {
		return 0, err
	}
	return reader.source.ReadAt(data, offset)
}

func (reader *searchReader) page(offset int64) ([]byte, error) {
	if err := reader.check(); err != nil {
		return nil, err
	}
	base := offset / pageSize * pageSize
	if base != reader.base {
		length := int(min(int64(pageSize), reader.size-base))
		count, err := reader.ReadAt(reader.buffer[:length], base)
		if err != nil {
			return nil, err
		}
		reader.length, reader.base = count, base
	}
	return reader.buffer[int(offset-base):reader.length], nil
}

func asciiBytes(value []byte) bool {
	for _, character := range value {
		if character >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func (reader *searchReader) asciiLine(start, end int64) (bool, error) {
	for start < end {
		chunk, err := reader.page(start)
		if err != nil {
			return false, err
		}
		chunk = chunk[:min(int64(len(chunk)), end-start)]
		if !asciiBytes(chunk) {
			return false, nil
		}
		start += int64(len(chunk))
	}
	return true, nil
}

func scanLongASCIILiteral(reader *searchReader, line int, start, end int64, needle []byte, matchCase, wholeWord, preview bool, visit func(Match, []int, int64) bool, windowScratch, foldedScratch *[]byte) (bool, error) {
	windowSize := pageSize + len(needle) - 1
	if cap(*windowScratch) < windowSize {
		*windowScratch = make([]byte, windowSize)
	}
	window := (*windowScratch)[:windowSize]
	if !matchCase && cap(*foldedScratch) < windowSize {
		*foldedScratch = make([]byte, windowSize)
	}
	nextAllowed := start
	for base := start; base < end; base += pageSize {
		if err := reader.check(); err != nil {
			return false, err
		}
		length := int(min(int64(len(window)), end-base))
		if _, err := reader.ReadAt(window[:length], base); err != nil {
			return false, err
		}
		value := window[:length]
		if !matchCase {
			for index, character := range value {
				if character >= 'A' && character <= 'Z' {
					character += 'a' - 'A'
				}
				(*foldedScratch)[index] = character
			}
			value = (*foldedScratch)[:length]
		}
		limit := int(min(int64(pageSize), end-base))
		for cursor := int(max(0, nextAllowed-base)); cursor < limit; {
			if cursor&1023 == 0 {
				if err := reader.check(); err != nil {
					return false, err
				}
			}
			at := bytes.Index(value[cursor:], needle)
			if at < 0 || cursor+at >= limit {
				break
			}
			at += cursor
			found, stop := base+int64(at), base+int64(at+len(needle))
			cursor = at + len(needle)
			nextAllowed = stop
			if wholeWord {
				accept, err := wholeWordASCIILiteral(reader, window[:length], at, found, stop, start, end)
				if err != nil {
					return false, err
				}
				if !accept {
					continue
				}
			}
			var snippet string
			if preview {
				first := max(start, found-60)
				var buffer [200]byte
				part := buffer[:min(int64(len(buffer)), end-first)]
				if _, err := reader.ReadAt(part, first); err != nil {
					return false, err
				}
				snippet = string(part)
			}
			if !visit(Match{Line: line, Column: int(found-start) + 1, Offset: found, End: stop, Preview: snippet, lineStart: start}, nil, 0) {
				return false, reader.check()
			}
		}
	}
	return true, nil
}

func wholeWordASCIILiteral(reader *searchReader, window []byte, at int, found, stop, start, end int64) (bool, error) {
	firstClass, lastClass := matchClass(rune(window[at])), matchClass(rune(window[at+int(stop-found)-1]))
	if firstClass == matchOther || lastClass == matchOther {
		return false, nil
	}
	var neighbor [1]byte
	if found > start {
		before := byte(0)
		if at > 0 {
			before = window[at-1]
		} else if _, err := reader.ReadAt(neighbor[:], found-1); err != nil {
			return false, err
		} else {
			before = neighbor[0]
		}
		if matchClass(rune(before)) == firstClass {
			return false, nil
		}
	}
	if stop < end {
		after := byte(0)
		if at+int(stop-found) < len(window) {
			after = window[at+int(stop-found)]
		} else if _, err := reader.ReadAt(neighbor[:], stop); err != nil {
			return false, err
		} else {
			after = neighbor[0]
		}
		if matchClass(rune(after)) == lastClass {
			return false, nil
		}
	}
	return true, nil
}

func scanLongLineWithGroups(reader *searchReader, line int, start, end, contentStart, contentEnd, physicalBase int64, expression, afterPrefix *regexp.Regexp, wholeWord, preview bool, visit func(Match, []int, int64) bool) (bool, error) {
	var section io.SectionReader
	input := bufio.NewReaderSize(&section, 32<<10)
	last, column, previousEnd := contentStart, 1, int64(-1)
	for cursor := start; cursor <= end; {
		base := cursor
		matcher := expression
		if cursor > start {
			_, width, err := runeBefore(reader, start, cursor)
			if err != nil {
				return false, err
			}
			base -= int64(width)
			matcher = afterPrefix
		}
		section = *io.NewSectionReader(reader, base, end-base)
		input.Reset(&section)
		span := matcher.FindReaderSubmatchIndex(input)
		if err := reader.check(); err != nil {
			return false, err
		}
		if len(span) < 2 {
			return true, nil
		}
		if matcher == afterPrefix {
			span = span[2:]
		}
		found, stop := base+int64(span[0]), base+int64(span[1])
		accept := found >= contentStart && stop <= contentEnd && (found != stop || found != previousEnd)
		previousEnd = stop
		cursor = stop
		if found == stop {
			_, width, err := runeAfter(reader, stop, end)
			if err != nil {
				return false, err
			}
			cursor += int64(max(1, width))
		}
		if accept && wholeWord {
			first, _, err := runeAfter(reader, found, stop)
			if err != nil {
				return false, err
			}
			last, _, err := runeBefore(reader, found, stop)
			if err != nil {
				return false, err
			}
			firstClass, lastClass := matchClass(first), matchClass(last)
			if firstClass == matchOther || lastClass == matchOther {
				accept = false
			} else {
				before, beforeWidth, err := runeBefore(reader, contentStart, found)
				if err != nil {
					return false, err
				}
				after, afterWidth, err := runeAfter(reader, stop, contentEnd)
				if err != nil {
					return false, err
				}
				accept = accept && (beforeWidth == 0 || matchClass(before) != firstClass) &&
					(afterWidth == 0 || matchClass(after) != lastClass)
			}
		}
		if accept {
			var snippet string
			if preview {
				section = *io.NewSectionReader(reader, last, found-last)
				input.Reset(&section)
				for last < found {
					_, width, err := input.ReadRune()
					if err != nil {
						return false, err
					}
					column++
					last += int64(width)
				}
				window := max(contentStart, found-60)
				var snippetBuffer [200]byte
				value := snippetBuffer[:min(int64(len(snippetBuffer)), contentEnd-window)]
				if len(value) != 0 {
					if _, err := reader.ReadAt(value, window); err != nil {
						return false, err
					}
				}
				snippet = previewAround(value, int(found-window))
			}
			if !visit(Match{Line: line, Column: column, Offset: physicalBase + found, End: physicalBase + stop, Preview: snippet, lineStart: physicalBase + contentStart}, span, physicalBase+base) {
				return false, reader.check()
			}
		}
	}
	return true, nil
}

func runeBefore(reader *searchReader, start, offset int64) (rune, int, error) {
	var buffer [utf8.UTFMax]byte
	length := min(int64(len(buffer)), offset-start)
	if length == 0 {
		return utf8.RuneError, 0, nil
	}
	if _, err := reader.ReadAt(buffer[:length], offset-length); err != nil {
		return 0, 0, err
	}
	value, width := utf8.DecodeLastRune(buffer[:length])
	return value, width, nil
}

func runeAfter(reader *searchReader, offset, end int64) (rune, int, error) {
	var buffer [utf8.UTFMax]byte
	length := min(int64(len(buffer)), end-offset)
	if length == 0 {
		return utf8.RuneError, 0, nil
	}
	if _, err := reader.ReadAt(buffer[:length], offset); err != nil {
		return 0, 0, err
	}
	value, width := utf8.DecodeRune(buffer[:length])
	return value, width, nil
}
