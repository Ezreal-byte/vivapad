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

// Block represents a single rendered block in a Markdown document.
type Block struct {
	Kind      BlockKind
	Level     int
	Text      string
	Language  string
	Rows      [][]string
	StartLine int
	EndLine   int
}

// Parse converts Markdown source text into structured display blocks.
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
		if lvl, text, ok := parseHeading(trimmed); ok {
			blocks = append(blocks, Block{
				Kind:      HeadingBlock,
				Level:     lvl,
				Text:      text,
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
			blocks = append(blocks, Block{Kind: QuoteBlock, Text: strings.Join(q, " "), StartLine: start, EndLine: i})
			continue
		}
		if marker, body, ok := parseListItem(trimmed); ok {
			blocks = append(blocks, Block{Kind: ListItemBlock, Language: marker, Text: cleanInline(body), StartLine: i + 1, EndLine: i + 1})
			i++
			continue
		}
		start := i + 1
		var para []string
		for i < len(lines) {
			t := strings.TrimSpace(lines[i])
			if t == "" || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") || strings.HasPrefix(t, ">") || isHorizontalRule(t) {
				break
			}
			if _, _, ok := parseHeading(t); ok {
				break
			}
			if _, _, ok := parseListItem(t); ok {
				break
			}
			para = append(para, cleanInline(t))
			i++
		}
		blocks = append(blocks, Block{Kind: ParagraphBlock, Text: strings.Join(para, " "), StartLine: start, EndLine: i})
	}
	return blocks
}

func parseHeading(line string) (int, string, bool) {
	lvl := 0
	for lvl < len(line) && lvl < 6 && line[lvl] == '#' {
		lvl++
	}
	if lvl == 0 || lvl >= len(line) || line[lvl] != ' ' {
		return 0, "", false
	}
	return lvl, cleanInline(strings.TrimRight(strings.TrimSpace(line[lvl+1:]), "# ")), true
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

func parseListItem(line string) (string, string, bool) {
	if len(line) >= 2 && (line[0] == '-' || line[0] == '*' || line[0] == '+') && line[1] == ' ' {
		return "•", strings.TrimSpace(line[2:]), true
	}
	i := 0
	for i < len(line) && unicode.IsDigit(rune(line[i])) {
		i++
	}
	if i > 0 && i+1 < len(line) && (line[i] == '.' || line[i] == ')') && line[i+1] == ' ' {
		return line[:i+1], strings.TrimSpace(line[i+2:]), true
	}
	return "", "", false
}

func cleanInline(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "`", "")
	return s
}
