package markdown

import (
	"strings"
	"unicode"
)

// BlockKind identifies a parsed Markdown block element.
type BlockKind uint8

const (
	HeadingBlock BlockKind = iota
	ParagraphBlock
	CodeBlock
	ListItemBlock
	QuoteBlock
	RuleBlock
	TableBlock
)

// SpanKind identifies inline rich formatting within a Markdown block.
type SpanKind uint8

const (
	SpanPlain SpanKind = iota
	SpanBold
	SpanItalic
	SpanCode
	SpanStrike
	SpanLink
)

// InlineSpan represents a styled inline text run inside a Markdown block.
type InlineSpan struct {
	Kind SpanKind
	Text string
	URL  string
}

// Block represents a single rendered block in a Markdown document.
type Block struct {
	Kind      BlockKind
	Level     int
	Text      string
	RawText   string
	Spans     []InlineSpan
	TaskState int8 // 0 = regular list item, 1 = unchecked [ ], 2 = checked [x]
	Language  string
	Rows      [][]string
	StartLine int
	EndLine   int
}

// Parse converts Markdown source text into structured display blocks with rich inline spans.
func Parse(src string) []Block {
	normalized := strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(normalized, "\n")
	var blocks []Block

	for i := 0; i < len(lines); {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			i++
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence := trimmed[:3]
			lang := strings.TrimSpace(trimmed[3:])
			start := i + 1
			i++
			var code []string
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence) {
				code = append(code, lines[i])
				i++
			}
			if i < len(lines) {
				i++
			}
			blocks = append(blocks, Block{
				Kind:      CodeBlock,
				Language:  lang,
				Text:      strings.Join(code, "\n"),
				StartLine: start,
				EndLine:   i,
			})
			continue
		}
		if lvl, rawHeading, cleanHeading, ok := parseHeadingRaw(trimmed); ok {
			blocks = append(blocks, Block{
				Kind:      HeadingBlock,
				Level:     lvl,
				Text:      cleanHeading,
				RawText:   rawHeading,
				Spans:     ParseInlineSpans(rawHeading),
				StartLine: i + 1,
				EndLine:   i + 1,
			})
			i++
			continue
		}
		if isHorizontalRule(trimmed) {
			blocks = append(blocks, Block{Kind: RuleBlock, StartLine: i + 1, EndLine: i + 1})
			i++
			continue
		}
		if strings.HasPrefix(trimmed, "|") && i+1 < len(lines) && isTableDivider(lines[i+1]) {
			start := i + 1
			var rows [][]string
			rows = append(rows, parseTableRow(trimmed))
			i += 2
			for i < len(lines) && strings.Contains(lines[i], "|") && strings.TrimSpace(lines[i]) != "" {
				rows = append(rows, parseTableRow(strings.TrimSpace(lines[i])))
				i++
			}
			blocks = append(blocks, Block{Kind: TableBlock, Rows: rows, StartLine: start, EndLine: i})
			continue
		}
		if strings.HasPrefix(trimmed, ">") {
			start := i + 1
			var q []string
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if !strings.HasPrefix(t, ">") {
					break
				}
				q = append(q, strings.TrimSpace(strings.TrimPrefix(t, ">")))
				i++
			}
			rawJoined := joinMarkdownLines(q)
			blocks = append(blocks, Block{
				Kind:      QuoteBlock,
				Text:      cleanInline(rawJoined),
				RawText:   rawJoined,
				Spans:     ParseInlineSpans(rawJoined),
				StartLine: start,
				EndLine:   i,
			})
			continue
		}
		if marker, body, taskState, ok := parseListItem(trimmed); ok {
			blocks = append(blocks, Block{
				Kind:      ListItemBlock,
				Language:  marker,
				TaskState: taskState,
				Text:      cleanInline(body),
				RawText:   body,
				Spans:     ParseInlineSpans(body),
				StartLine: i + 1,
				EndLine:   i + 1,
			})
			i++
			continue
		}
		start := i + 1
		var rawPara []string
		var cleanPara []string
		for i < len(lines) {
			t := strings.TrimSpace(lines[i])
			if t == "" || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") || strings.HasPrefix(t, ">") || isHorizontalRule(t) {
				break
			}
			if _, _, _, ok := parseHeadingRaw(t); ok {
				break
			}
			if _, _, _, ok := parseListItem(t); ok {
				break
			}
			rawPara = append(rawPara, t)
			cleanPara = append(cleanPara, cleanInline(t))
			i++
		}
		rawJoined := joinMarkdownLines(rawPara)
		blocks = append(blocks, Block{
			Kind:      ParagraphBlock,
			Text:      joinMarkdownLines(cleanPara),
			RawText:   rawJoined,
			Spans:     ParseInlineSpans(rawJoined),
			StartLine: start,
			EndLine:   i,
		})
	}
	return blocks
}

func joinMarkdownLines(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	if len(parts) == 1 {
		return parts[0]
	}
	var b strings.Builder
	for idx, p := range parts {
		if idx > 0 && p != "" && b.Len() > 0 {
			prev := parts[idx-1]
			var lastRune, nextRune rune
			for _, r := range prev {
				lastRune = r
			}
			for _, r := range p {
				nextRune = r
				break
			}
			if !isCJKRune(lastRune) || !isCJKRune(nextRune) {
				b.WriteByte(' ')
			}
		}
		b.WriteString(p)
	}
	return b.String()
}

func isCJKRune(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r) ||
		(r >= 0x3000 && r <= 0x303F) ||
		(r >= 0xFF00 && r <= 0xFFEF)
}

// ParseInlineSpans tokenizes Markdown inline formatting (**bold**, *italic*,
// `code`, ~~strike~~, and [label](url)) into non-empty spans.
func ParseInlineSpans(s string) []InlineSpan {
	if s == "" {
		return nil
	}
	var spans []InlineSpan
	var plain strings.Builder
	flushPlain := func() {
		if plain.Len() > 0 {
			spans = append(spans, InlineSpan{Kind: SpanPlain, Text: plain.String()})
			plain.Reset()
		}
	}

	for i := 0; i < len(s); {
		// Inline code `...`
		if s[i] == '`' {
			end := strings.IndexByte(s[i+1:], '`')
			if end > 0 {
				flushPlain()
				spans = append(spans, InlineSpan{Kind: SpanCode, Text: s[i+1 : i+1+end]})
				i += end + 2
				continue
			}
		}
		// Bold **...** or __...__
		if strings.HasPrefix(s[i:], "**") || strings.HasPrefix(s[i:], "__") {
			delim := s[i : i+2]
			end := strings.Index(s[i+2:], delim)
			if end > 0 {
				flushPlain()
				spans = append(spans, InlineSpan{Kind: SpanBold, Text: cleanInline(s[i+2 : i+2+end])})
				i += end + 4
				continue
			}
		}
		// Strikethrough ~~...~~
		if strings.HasPrefix(s[i:], "~~") {
			end := strings.Index(s[i+2:], "~~")
			if end > 0 {
				flushPlain()
				spans = append(spans, InlineSpan{Kind: SpanStrike, Text: cleanInline(s[i+2 : i+2+end])})
				i += end + 4
				continue
			}
		}
		// Link [label](url)
		if s[i] == '[' {
			closeBr := strings.IndexByte(s[i+1:], ']')
			if closeBr > 0 && i+1+closeBr+1 < len(s) && s[i+1+closeBr+1] == '(' {
				urlStart := i + 1 + closeBr + 2
				closeParen := strings.IndexByte(s[urlStart:], ')')
				if closeParen >= 0 {
					label := cleanInline(s[i+1 : i+1+closeBr])
					url := strings.TrimSpace(s[urlStart : urlStart+closeParen])
					flushPlain()
					spans = append(spans, InlineSpan{Kind: SpanLink, Text: label, URL: url})
					i = urlStart + closeParen + 1
					continue
				}
			}
		}
		// Italic *...* (single asterisk not followed by space)
		if s[i] == '*' && i+1 < len(s) && s[i+1] != ' ' && s[i+1] != '*' {
			end := strings.IndexByte(s[i+1:], '*')
			if end > 0 && s[i+end] != ' ' {
				flushPlain()
				spans = append(spans, InlineSpan{Kind: SpanItalic, Text: cleanInline(s[i+1 : i+1+end])})
				i += end + 2
				continue
			}
		}
		plain.WriteByte(s[i])
		i++
	}
	flushPlain()
	return spans
}

func parseHeadingRaw(line string) (int, string, string, bool) {
	lvl := 0
	for lvl < len(line) && lvl < 6 && line[lvl] == '#' {
		lvl++
	}
	if lvl == 0 || lvl >= len(line) || line[lvl] != ' ' {
		return 0, "", "", false
	}
	raw := strings.TrimRight(strings.TrimSpace(line[lvl+1:]), "# ")
	return lvl, raw, cleanInline(raw), true
}

func isHorizontalRule(line string) bool {
	if len(line) < 3 {
		return false
	}
	ch := line[0]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	count := 0
	for i := 0; i < len(line); i++ {
		if line[i] == ch {
			count++
		} else if line[i] != ' ' {
			return false
		}
	}
	return count >= 3
}

func isTableDivider(line string) bool {
	t := strings.TrimSpace(line)
	if !strings.Contains(t, "|") {
		return false
	}
	hasDash := false
	for _, r := range t {
		switch r {
		case '|', '-', ':', ' ':
			if r == '-' {
				hasDash = true
			}
		default:
			return false
		}
	}
	return hasDash
}

func parseTableRow(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	parts := strings.Split(t, "|")
	for i := range parts {
		parts[i] = cleanInline(strings.TrimSpace(parts[i]))
	}
	return parts
}

func parseListItem(line string) (string, string, int8, bool) {
	if len(line) >= 2 && (line[0] == '-' || line[0] == '*' || line[0] == '+') && line[1] == ' ' {
		rest := strings.TrimSpace(line[2:])
		if strings.HasPrefix(rest, "[ ] ") {
			return "•", strings.TrimSpace(rest[4:]), 1, true
		}
		if strings.HasPrefix(rest, "[x] ") || strings.HasPrefix(rest, "[X] ") {
			return "•", strings.TrimSpace(rest[4:]), 2, true
		}
		return "•", rest, 0, true
	}
	i := 0
	for i < len(line) && unicode.IsDigit(rune(line[i])) {
		i++
	}
	if i > 0 && i+1 < len(line) && (line[i] == '.' || line[i] == ')') && line[i+1] == ' ' {
		return line[:i+1], strings.TrimSpace(line[i+2:]), 0, true
	}
	return "", "", 0, false
}

func cleanInline(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "~~", "")
	s = strings.ReplaceAll(s, "`", "")
	return s
}
