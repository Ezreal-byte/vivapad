package texttools

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type json5TokenKind uint8

const (
	j5EOF json5TokenKind = iota
	j5Punct
	j5String
	j5Word
	j5Comment
)

type json5Token struct {
	kind   json5TokenKind
	raw    string
	offset int
	line   bool // single-line // comment
}

type json5Comment struct {
	raw  string
	line bool
}

type json5Node struct {
	kind          byte // 0=scalar, '{'=object, '['=array
	raw           string
	fields        []json5Field
	items         []json5Item
	innerComments []json5Comment
}

type json5Field struct {
	leading       []json5Comment
	key           string
	keyComments   []json5Comment
	colonComments []json5Comment
	value         *json5Node
	trailing      string
	hasComma      bool
}

type json5Item struct {
	leading  []json5Comment
	value    *json5Node
	trailing string
	hasComma bool
}

// FormatJSON5 formats JSON5 and JSONC text while preserving comments, unquoted keys, and trailing commas.
func FormatJSON5(src, indent string) (string, error) {
	if len(src) > maxFormattedBytes {
		return "", fmt.Errorf("JSON5 exceeds the formatting size limit")
	}
	if !utf8.ValidString(src) {
		return "", positionError("JSON5", src, 0, "expected decoded UTF-8 text")
	}
	if indent == "" {
		indent = "  "
	}
	bom := ""
	if strings.HasPrefix(src, "\xef\xbb\xbf") {
		bom, src = src[:3], src[3:]
	}
	tokens, err := lexJSON5(src)
	if err != nil {
		return "", err
	}
	parser := &json5Parser{src: src, tokens: tokens}
	leading, err := parser.collectComments()
	if err != nil {
		return "", err
	}
	if parser.peek().kind == j5EOF {
		return "", positionError("JSON5", src, len(src), "unexpected end of JSON5 input")
	}
	root, err := parser.parseValue()
	if err != nil {
		return "", err
	}
	trailing, err := parser.collectComments()
	if err != nil {
		return "", err
	}
	if tok := parser.peek(); tok.kind != j5EOF {
		return "", positionError("JSON5", src, tok.offset, "unexpected trailing token "+tok.raw)
	}
	var out strings.Builder
	out.Grow(len(src) + len(bom))
	out.WriteString(bom)
	for _, c := range leading {
		out.WriteString(c.raw)
		out.WriteByte('\n')
	}
	if !writeJSON5Node(&out, root, indent, 0) {
		return "", fmt.Errorf("formatted JSON5 exceeds the size limit")
	}
	for _, c := range trailing {
		out.WriteByte('\n')
		out.WriteString(c.raw)
	}
	if out.Len() > maxFormattedBytes {
		return "", fmt.Errorf("formatted JSON5 exceeds the size limit")
	}
	return out.String(), nil
}

func lexJSON5(src string) ([]json5Token, error) {
	var tokens []json5Token
	for i := 0; i < len(src); {
		b := src[i]
		if b == ' ' || b == '\t' || b == '\r' || b == '\n' || b == '\v' || b == '\f' {
			i++
			continue
		}
		if b > 0x7f {
			r, w := utf8.DecodeRuneInString(src[i:])
			if unicode.IsSpace(r) || r == '\uFEFF' || r == '\u2028' || r == '\u2029' {
				i += w
				continue
			}
		}
		if b == '/' && i+1 < len(src) {
			if src[i+1] == '/' {
				start := i
				i += 2
				for i < len(src) {
					if src[i] == '\n' || src[i] == '\r' {
						break
					}
					if src[i] > 0x7f {
						r, _ := utf8.DecodeRuneInString(src[i:])
						if r == '\u2028' || r == '\u2029' {
							break
						}
					}
					i++
				}
				tokens = append(tokens, json5Token{kind: j5Comment, raw: src[start:i], offset: start, line: true})
				continue
			}
			if src[i+1] == '*' {
				start := i
				end := strings.Index(src[i+2:], "*/")
				if end < 0 {
					return nil, positionError("JSON5", src, start, "unterminated block comment")
				}
				i += 2 + end + 2
				tokens = append(tokens, json5Token{kind: j5Comment, raw: src[start:i], offset: start})
				continue
			}
		}
		if b == '"' || b == '\'' {
			start := i
			quote := b
			i++
			closed := false
			for i < len(src) {
				ch := src[i]
				if ch == '\\' {
					i++
					if i >= len(src) {
						return nil, positionError("JSON5", src, start, "unterminated string literal")
					}
					if src[i] == '\r' && i+1 < len(src) && src[i+1] == '\n' {
						i += 2
						continue
					}
					_, w := utf8.DecodeRuneInString(src[i:])
					i += w
					continue
				}
				if ch == quote {
					i++
					closed = true
					break
				}
				if ch == '\n' || ch == '\r' {
					return nil, positionError("JSON5", src, i, "unescaped newline in string literal")
				}
				_, w := utf8.DecodeRuneInString(src[i:])
				i += w
			}
			if !closed {
				return nil, positionError("JSON5", src, start, "unterminated string literal")
			}
			tokens = append(tokens, json5Token{kind: j5String, raw: src[start:i], offset: start})
			continue
		}
		if strings.IndexByte("{}[]:,", b) >= 0 {
			tokens = append(tokens, json5Token{kind: j5Punct, raw: src[i : i+1], offset: i})
			i++
			continue
		}
		start := i
		for i < len(src) {
			ch := src[i]
			if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == '\v' || ch == '\f' ||
				strings.IndexByte("{}[]:,\"'", ch) >= 0 ||
				(ch == '/' && i+1 < len(src) && (src[i+1] == '/' || src[i+1] == '*')) {
				break
			}
			if ch > 0x7f {
				r, w := utf8.DecodeRuneInString(src[i:])
				if unicode.IsSpace(r) || r == '\uFEFF' || r == '\u2028' || r == '\u2029' {
					break
				}
				i += w
				continue
			}
			i++
		}
		tokens = append(tokens, json5Token{kind: j5Word, raw: src[start:i], offset: start})
	}
	tokens = append(tokens, json5Token{kind: j5EOF, offset: len(src)})
	return tokens, nil
}

type json5Parser struct {
	src    string
	tokens []json5Token
	pos    int
	depth  int
}

func (p *json5Parser) peek() json5Token {
	if p.pos >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[p.pos]
}

func (p *json5Parser) next() json5Token {
	tok := p.peek()
	if p.pos < len(p.tokens)-1 {
		p.pos++
	}
	return tok
}

func (p *json5Parser) collectComments() ([]json5Comment, error) {
	var comments []json5Comment
	for p.peek().kind == j5Comment {
		tok := p.next()
		comments = append(comments, json5Comment{raw: tok.raw, line: tok.line})
	}
	return comments, nil
}

func (p *json5Parser) trailingLineComment(afterOffset int) string {
	tok := p.peek()
	if tok.kind != j5Comment {
		return ""
	}
	if strings.ContainsAny(p.src[afterOffset:tok.offset], "\r\n") {
		return ""
	}
	if !tok.line {
		if strings.ContainsAny(tok.raw, "\r\n") {
			return ""
		}
		if p.pos+1 < len(p.tokens) {
			next := p.tokens[p.pos+1]
			if next.kind != j5EOF && !strings.ContainsAny(p.src[tok.offset+len(tok.raw):next.offset], "\r\n") {
				return ""
			}
		}
	}
	p.next()
	return tok.raw
}

func (p *json5Parser) parseValue() (*json5Node, error) {
	p.depth++
	if p.depth > 512 {
		return nil, positionError("JSON5", p.src, p.peek().offset, "nesting exceeds formatting limit")
	}
	defer func() { p.depth-- }()

	tok := p.peek()
	switch {
	case tok.kind == j5Punct && tok.raw == "{":
		return p.parseObject()
	case tok.kind == j5Punct && tok.raw == "[":
		return p.parseArray()
	case tok.kind == j5String || tok.kind == j5Word:
		p.next()
		return &json5Node{raw: tok.raw}, nil
	case tok.kind == j5EOF:
		return nil, positionError("JSON5", p.src, tok.offset, "unexpected end of JSON5 input")
	default:
		return nil, positionError("JSON5", p.src, tok.offset, "unexpected token "+tok.raw)
	}
}

func (p *json5Parser) parseObject() (*json5Node, error) {
	p.next() // '{'
	node := &json5Node{kind: '{'}
	for {
		leading, err := p.collectComments()
		if err != nil {
			return nil, err
		}
		tok := p.peek()
		if tok.kind == j5Punct && tok.raw == "}" {
			p.next()
			node.innerComments = leading
			return node, nil
		}
		if tok.kind != j5String && tok.kind != j5Word {
			return nil, positionError("JSON5", p.src, tok.offset, "expected object key")
		}
		keyTok := p.next()
		keyComments, _ := p.collectComments()
		colon := p.peek()
		if colon.kind != j5Punct || colon.raw != ":" {
			return nil, positionError("JSON5", p.src, colon.offset, "expected ':' after object key")
		}
		p.next()
		colonComments, _ := p.collectComments()
		val, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		lastOffset := p.tokens[p.pos-1].offset + len(p.tokens[p.pos-1].raw)
		hasComma := false
		if next := p.peek(); next.kind == j5Punct && next.raw == "," {
			p.next()
			hasComma = true
			lastOffset = next.offset + len(next.raw)
		}
		trailing := p.trailingLineComment(lastOffset)
		node.fields = append(node.fields, json5Field{
			leading:       leading,
			key:           keyTok.raw,
			keyComments:   keyComments,
			colonComments: colonComments,
			value:         val,
			trailing:      trailing,
			hasComma:      hasComma,
		})
		if !hasComma {
			tailComments, _ := p.collectComments()
			endTok := p.peek()
			if endTok.kind != j5Punct || endTok.raw != "}" {
				return nil, positionError("JSON5", p.src, endTok.offset, "expected ',' or '}'")
			}
			p.next()
			node.innerComments = tailComments
			return node, nil
		}
	}
}

func (p *json5Parser) parseArray() (*json5Node, error) {
	p.next() // '['
	node := &json5Node{kind: '['}
	for {
		leading, err := p.collectComments()
		if err != nil {
			return nil, err
		}
		tok := p.peek()
		if tok.kind == j5Punct && tok.raw == "]" {
			p.next()
			node.innerComments = leading
			return node, nil
		}
		val, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		lastOffset := p.tokens[p.pos-1].offset + len(p.tokens[p.pos-1].raw)
		hasComma := false
		if next := p.peek(); next.kind == j5Punct && next.raw == "," {
			p.next()
			hasComma = true
			lastOffset = next.offset + len(next.raw)
		}
		trailing := p.trailingLineComment(lastOffset)
		node.items = append(node.items, json5Item{
			leading:  leading,
			value:    val,
			trailing: trailing,
			hasComma: hasComma,
		})
		if !hasComma {
			tailComments, _ := p.collectComments()
			endTok := p.peek()
			if endTok.kind != j5Punct || endTok.raw != "]" {
				return nil, positionError("JSON5", p.src, endTok.offset, "expected ',' or ']'")
			}
			p.next()
			node.innerComments = tailComments
			return node, nil
		}
	}
}

func writeJSON5Indent(out *strings.Builder, indent string, depth int) bool {
	if int64(out.Len())+int64(depth)*int64(len(indent)) > maxFormattedBytes {
		return false
	}
	for i := 0; i < depth; i++ {
		out.WriteString(indent)
	}
	return true
}

func writeJSON5Node(out *strings.Builder, node *json5Node, indent string, depth int) bool {
	if out.Len() > maxFormattedBytes {
		return false
	}
	switch node.kind {
	case 0:
		out.WriteString(node.raw)
		return out.Len() <= maxFormattedBytes
	case '{':
		if len(node.fields) == 0 && len(node.innerComments) == 0 {
			out.WriteString("{}")
			return out.Len() <= maxFormattedBytes
		}
		out.WriteString("{\n")
		for index, field := range node.fields {
			for _, c := range field.leading {
				if !writeJSON5Indent(out, indent, depth+1) {
					return false
				}
				out.WriteString(c.raw)
				out.WriteByte('\n')
			}
			if !writeJSON5Indent(out, indent, depth+1) {
				return false
			}
			out.WriteString(field.key)
			for _, c := range field.keyComments {
				out.WriteByte(' ')
				out.WriteString(c.raw)
			}
			out.WriteString(": ")
			for _, c := range field.colonComments {
				out.WriteString(c.raw)
				out.WriteByte(' ')
			}
			if !writeJSON5Node(out, field.value, indent, depth+1) {
				return false
			}
			if index < len(node.fields)-1 || field.hasComma {
				out.WriteByte(',')
			}
			if field.trailing != "" {
				out.WriteByte(' ')
				out.WriteString(field.trailing)
			}
			out.WriteByte('\n')
		}
		for _, c := range node.innerComments {
			if !writeJSON5Indent(out, indent, depth+1) {
				return false
			}
			out.WriteString(c.raw)
			out.WriteByte('\n')
		}
		if !writeJSON5Indent(out, indent, depth) {
			return false
		}
		out.WriteByte('}')
		return out.Len() <= maxFormattedBytes
	case '[':
		if len(node.items) == 0 && len(node.innerComments) == 0 {
			out.WriteString("[]")
			return out.Len() <= maxFormattedBytes
		}
		out.WriteString("[\n")
		for index, item := range node.items {
			for _, c := range item.leading {
				if !writeJSON5Indent(out, indent, depth+1) {
					return false
				}
				out.WriteString(c.raw)
				out.WriteByte('\n')
			}
			if !writeJSON5Indent(out, indent, depth+1) {
				return false
			}
			if !writeJSON5Node(out, item.value, indent, depth+1) {
				return false
			}
			if index < len(node.items)-1 || item.hasComma {
				out.WriteByte(',')
			}
			if item.trailing != "" {
				out.WriteByte(' ')
				out.WriteString(item.trailing)
			}
			out.WriteByte('\n')
		}
		for _, c := range node.innerComments {
			if !writeJSON5Indent(out, indent, depth+1) {
				return false
			}
			out.WriteString(c.raw)
			out.WriteByte('\n')
		}
		if !writeJSON5Indent(out, indent, depth) {
			return false
		}
		out.WriteByte(']')
		return out.Len() <= maxFormattedBytes
	default:
		return false
	}
}
