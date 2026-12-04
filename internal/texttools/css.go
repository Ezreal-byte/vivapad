package texttools

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type cssTokenKind uint8

const (
	cssWord cssTokenKind = iota
	cssString
	cssURL
	cssComment
	cssPunct
)

type cssToken struct {
	kind      cssTokenKind
	raw       string
	offset    int
	spacePrev bool
	linePrev  bool
}

// FormatCSS formats CSS stylesheets while preserving comments, strings, url() arguments, and selector pseudo-classes.
func FormatCSS(src, indent string) (string, error) {
	if len(src) > maxFormattedBytes {
		return "", fmt.Errorf("CSS exceeds the formatting size limit")
	}
	if !utf8.ValidString(src) {
		return "", positionError("CSS", src, 0, "expected decoded UTF-8 text")
	}
	if indent == "" {
		indent = "  "
	}
	bom := ""
	if strings.HasPrefix(src, "\xef\xbb\xbf") {
		bom, src = src[:3], src[3:]
	}
	tokens := lexCSS(src)
	if len(tokens) == 0 {
		return bom, nil
	}

	var out strings.Builder
	out.Grow(len(src) + len(bom))
	out.WriteString(bom)

	depth := 0
	writeIndent := func(level int) bool {
		if int64(out.Len())+int64(level)*int64(len(indent)) > maxFormattedBytes {
			return false
		}
		for i := 0; i < level; i++ {
			out.WriteString(indent)
		}
		return true
	}
	needLine := func(level int) bool {
		if out.Len() > len(bom) {
			out.WriteByte('\n')
		}
		return writeIndent(level)
	}

	for i := 0; i < len(tokens); {
		tok := tokens[i]
		if tok.kind == cssComment {
			if out.Len() > len(bom) && !tok.linePrev {
				out.WriteByte(' ')
				out.WriteString(tok.raw)
			} else {
				if !needLine(depth) {
					return "", fmt.Errorf("formatted CSS exceeds the size limit")
				}
				out.WriteString(tok.raw)
			}
			i++
			continue
		}
		if tok.kind == cssPunct && tok.raw == "}" {
			depth = max(0, depth-1)
			if !needLine(depth) {
				return "", fmt.Errorf("formatted CSS exceeds the size limit")
			}
			out.WriteByte('}')
			i++
			continue
		}

		// Collect statement tokens up to '{', ';', or '}' at parenDepth 0.
		end := i
		parenDepth := 0
		var term string
		for end < len(tokens) {
			cur := tokens[end]
			if cur.kind == cssPunct {
				switch cur.raw {
				case "(":
					parenDepth++
				case ")":
					parenDepth = max(0, parenDepth-1)
				case "{", ";", "}":
					if parenDepth == 0 {
						term = cur.raw
						goto foundEnd
					}
				}
			}
			end++
		}
	foundEnd:
		stmt := tokens[i:end]
		if term == "{" {
			// Empty rule header `{}`
			if end+1 < len(tokens) && tokens[end+1].kind == cssPunct && tokens[end+1].raw == "}" {
				if !needLine(depth) {
					return "", fmt.Errorf("formatted CSS exceeds the size limit")
				}
				writeCSSHeader(&out, stmt)
				if len(stmt) > 0 {
					out.WriteByte(' ')
				}
				out.WriteString("{}")
				i = end + 2
				continue
			}
			if !needLine(depth) {
				return "", fmt.Errorf("formatted CSS exceeds the size limit")
			}
			writeCSSHeader(&out, stmt)
			if len(stmt) > 0 {
				out.WriteByte(' ')
			}
			out.WriteByte('{')
			depth++
			i = end + 1
			continue
		}

		if !needLine(depth) {
			return "", fmt.Errorf("formatted CSS exceeds the size limit")
		}
		writeCSSDeclaration(&out, stmt)
		if term == ";" {
			out.WriteByte(';')
			i = end + 1
		} else if term == "}" {
			if len(stmt) > 0 && !strings.HasPrefix(stmt[0].raw, "@") {
				out.WriteByte(';')
			}
			i = end
		} else {
			i = end
		}
		if out.Len() > maxFormattedBytes {
			return "", fmt.Errorf("formatted CSS exceeds the size limit")
		}
	}
	if out.Len() > maxFormattedBytes {
		return "", fmt.Errorf("formatted CSS exceeds the size limit")
	}
	return out.String(), nil
}

func lexCSS(src string) []cssToken {
	var tokens []cssToken
	spacePrev := false
	linePrev := false
	for i := 0; i < len(src); {
		b := src[i]
		if b == ' ' || b == '\t' || b == '\r' || b == '\n' || b == '\v' || b == '\f' {
			spacePrev = true
			if b == '\r' || b == '\n' {
				linePrev = true
			}
			i++
			continue
		}
		if b == '/' && i+1 < len(src) && src[i+1] == '*' {
			start := i
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				i = len(src)
			} else {
				i += 2 + end + 2
			}
			tokens = append(tokens, cssToken{kind: cssComment, raw: src[start:i], offset: start, spacePrev: spacePrev, linePrev: linePrev})
			spacePrev, linePrev = false, false
			continue
		}
		if b == '"' || b == '\'' {
			start := i
			quote := b
			i++
			for i < len(src) {
				if src[i] == '\\' && i+1 < len(src) {
					i += 2
					continue
				}
				if src[i] == quote {
					i++
					break
				}
				i++
			}
			tokens = append(tokens, cssToken{kind: cssString, raw: src[start:i], offset: start, spacePrev: spacePrev, linePrev: linePrev})
			spacePrev, linePrev = false, false
			continue
		}
		if (b == 'u' || b == 'U') && i+4 <= len(src) && strings.EqualFold(src[i:i+4], "url(") {
			start := i
			i += 4
			var quote byte
			for i < len(src) {
				ch := src[i]
				if quote != 0 {
					if ch == '\\' && i+1 < len(src) {
						i += 2
						continue
					}
					if ch == quote {
						quote = 0
					}
					i++
					continue
				}
				if ch == '"' || ch == '\'' {
					quote = ch
					i++
					continue
				}
				if ch == ')' {
					i++
					break
				}
				i++
			}
			tokens = append(tokens, cssToken{kind: cssURL, raw: src[start:i], offset: start, spacePrev: spacePrev, linePrev: linePrev})
			spacePrev, linePrev = false, false
			continue
		}
		if strings.IndexByte("{};:,()", b) >= 0 {
			tokens = append(tokens, cssToken{kind: cssPunct, raw: src[i : i+1], offset: i, spacePrev: spacePrev, linePrev: linePrev})
			spacePrev, linePrev = false, false
			i++
			continue
		}
		start := i
		for i < len(src) {
			ch := src[i]
			if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == '\v' || ch == '\f' ||
				strings.IndexByte("{};:,()\"'", ch) >= 0 ||
				(ch == '/' && i+1 < len(src) && src[i+1] == '*') {
				break
			}
			if ch == '\\' && i+1 < len(src) {
				i += 2
				continue
			}
			i++
		}
		tokens = append(tokens, cssToken{kind: cssWord, raw: src[start:i], offset: start, spacePrev: spacePrev, linePrev: linePrev})
		spacePrev, linePrev = false, false
	}
	return tokens
}

func writeCSSHeader(out *strings.Builder, tokens []cssToken) {
	parenDepth := 0
	for index, tok := range tokens {
		if tok.kind == cssPunct {
			if tok.raw == "(" {
				if index > 0 && tok.spacePrev {
					out.WriteByte(' ')
				}
				out.WriteByte('(')
				parenDepth++
				continue
			}
			if tok.raw == ")" {
				out.WriteByte(')')
				parenDepth = max(0, parenDepth-1)
				continue
			}
			if tok.raw == "," {
				out.WriteString(", ")
				continue
			}
			if tok.raw == ":" {
				if index > 0 && tok.spacePrev && tokens[index-1].raw != ":" {
					out.WriteByte(' ')
				}
				out.WriteByte(':')
				if parenDepth > 0 {
					out.WriteByte(' ')
				}
				continue
			}
		}
		if index > 0 {
			prev := tokens[index-1]
			switch {
			case prev.kind == cssPunct && (prev.raw == "(" || prev.raw == "," || prev.raw == ":"):
				// spacing already handled by punctuation
			case tok.kind == cssComment || prev.kind == cssComment:
				out.WriteByte(' ')
			case tok.spacePrev:
				out.WriteByte(' ')
			}
		}
		out.WriteString(tok.raw)
	}
}

func writeCSSDeclaration(out *strings.Builder, tokens []cssToken) {
	colonIndex := -1
	parenDepth := 0
	isAtRule := len(tokens) > 0 && strings.HasPrefix(tokens[0].raw, "@")
	if !isAtRule {
		for index, tok := range tokens {
			if tok.kind == cssPunct {
				switch tok.raw {
				case "(":
					parenDepth++
				case ")":
					parenDepth = max(0, parenDepth-1)
				case ":":
					if parenDepth == 0 {
						colonIndex = index
						goto doneColon
					}
				}
			}
		}
	}
doneColon:
	if colonIndex > 0 {
		for i := 0; i < colonIndex; i++ {
			if i > 0 && tokens[i].spacePrev {
				out.WriteByte(' ')
			}
			out.WriteString(tokens[i].raw)
		}
		out.WriteString(": ")
		writeCSSValueTokens(out, tokens[colonIndex+1:])
		return
	}
	writeCSSValueTokens(out, tokens)
}

func writeCSSValueTokens(out *strings.Builder, tokens []cssToken) {
	for index, tok := range tokens {
		if tok.kind == cssPunct {
			switch tok.raw {
			case ",":
				out.WriteString(", ")
				continue
			case "(":
				if index > 0 && tok.spacePrev {
					out.WriteByte(' ')
				}
				out.WriteByte('(')
				continue
			case ")":
				out.WriteByte(')')
				continue
			case ":":
				out.WriteString(": ")
				continue
			}
		}
		if index > 0 {
			prev := tokens[index-1]
			switch {
			case prev.kind == cssPunct && (prev.raw == "(" || prev.raw == "," || prev.raw == ":"):
			case tok.kind == cssComment || prev.kind == cssComment:
				out.WriteByte(' ')
			case tok.spacePrev:
				out.WriteByte(' ')
			}
		}
		out.WriteString(tok.raw)
	}
}
