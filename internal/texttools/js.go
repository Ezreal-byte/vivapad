package texttools

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type jsTokenKind uint8

const (
	jsWord jsTokenKind = iota
	jsNumber
	jsString
	jsTemplate
	jsRegex
	jsLineComment
	jsBlockComment
	jsPunct
	jsOp
)

type jsToken struct {
	kind      jsTokenKind
	raw       string
	spacePrev bool
	linePrev  bool
}

type jsBraceKind uint8

const (
	jsBraceBlock jsBraceKind = iota
	jsBraceObject
	jsBraceImport
)

type jsFrame struct {
	delim byte
	kind  jsBraceKind
	empty bool
}

// FormatJS formats JavaScript and TypeScript source code while preserving strings, template literals, regex literals, comments, and ASI newlines.
func FormatJS(src, indent string) (string, error) {
	if len(src) > maxFormattedBytes {
		return "", fmt.Errorf("JavaScript/TypeScript exceeds the formatting size limit")
	}
	if !utf8.ValidString(src) {
		return "", positionError("JavaScript/TypeScript", src, 0, "expected decoded UTF-8 text")
	}
	if indent == "" {
		indent = "  "
	}
	bom := ""
	if strings.HasPrefix(src, "\xef\xbb\xbf") {
		bom, src = src[:3], src[3:]
	}
	tokens := lexJS(src)
	if len(tokens) == 0 {
		return bom, nil
	}

	var out strings.Builder
	out.Grow(len(src) + len(bom))
	out.WriteString(bom)

	var stack []jsFrame
	braceDepth := 0
	parenDepth := 0
	lineStart := true
	var prev *jsToken
	var prevNonComment *jsToken

	writeIndent := func(level int) bool {
		if int64(out.Len())+int64(level)*int64(len(indent)) > maxFormattedBytes {
			return false
		}
		for i := 0; i < level; i++ {
			out.WriteString(indent)
		}
		return true
	}
	emitNewline := func(level int) bool {
		if out.Len() > len(bom) {
			out.WriteByte('\n')
		}
		lineStart = true
		return writeIndent(level)
	}
	inBraceKind := func() jsBraceKind {
		for i := len(stack) - 1; i >= 0; i-- {
			if stack[i].delim == '{' {
				return stack[i].kind
			}
		}
		return jsBraceBlock
	}

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]

		// Comments
		if tok.kind == jsLineComment || tok.kind == jsBlockComment {
			if !lineStart && !tok.linePrev {
				out.WriteByte(' ')
				out.WriteString(tok.raw)
			} else {
				if !lineStart {
					if !emitNewline(braceDepth) {
						return "", fmt.Errorf("formatted code exceeds the size limit")
					}
				}
				out.WriteString(tok.raw)
				lineStart = false
			}
			prevTok := tok
			prev = &prevTok
			if tok.kind == jsLineComment && i+1 < len(tokens) {
				if !emitNewline(braceDepth) {
					return "", fmt.Errorf("formatted code exceeds the size limit")
				}
			}
			continue
		}

		// Preserve ASI-sensitive newlines when the source already had a line break
		if !lineStart && tok.linePrev && shouldPreserveJSNewline(prevNonComment, tok) {
			if !emitNewline(braceDepth) {
				return "", fmt.Errorf("formatted code exceeds the size limit")
			}
		}

		if tok.kind == jsPunct {
			switch tok.raw {
			case "{":
				empty := i+1 < len(tokens) && tokens[i+1].kind == jsPunct && tokens[i+1].raw == "}"
				kind := classifyJSBrace(tokens, i, prevNonComment)
				if !lineStart && needsSpaceBeforeJSBrace(prevNonComment) {
					out.WriteByte(' ')
				}
				out.WriteByte('{')
				if empty {
					out.WriteByte('}')
					lineStart = false
					endTok := tokens[i+1]
					prev = &endTok
					prevNonComment = &endTok
					i++
					continue
				}
				stack = append(stack, jsFrame{delim: '{', kind: kind, empty: false})
				braceDepth++
				prevTok := tok
				prev = &prevTok
				prevNonComment = &prevTok
				if kind == jsBraceImport {
					out.WriteByte(' ')
					lineStart = false
				} else {
					if !emitNewline(braceDepth) {
						return "", fmt.Errorf("formatted code exceeds the size limit")
					}
				}
				continue

			case "}":
				kind := jsBraceBlock
				if len(stack) > 0 && stack[len(stack)-1].delim == '{' {
					kind = stack[len(stack)-1].kind
					stack = stack[:len(stack)-1]
				}
				braceDepth = max(0, braceDepth-1)
				if kind == jsBraceImport {
					if !lineStart {
						out.WriteByte(' ')
					}
					out.WriteByte('}')
					lineStart = false
				} else {
					if !lineStart {
						if !emitNewline(braceDepth) {
							return "", fmt.Errorf("formatted code exceeds the size limit")
						}
					}
					out.WriteByte('}')
					lineStart = false
				}
				prevTok := tok
				prev = &prevTok
				prevNonComment = &prevTok
				if i+1 < len(tokens) && shouldNewlineAfterJSCloseBrace(tokens[i+1], kind) {
					if !emitNewline(braceDepth) {
						return "", fmt.Errorf("formatted code exceeds the size limit")
					}
				}
				continue

			case "(":
				if !lineStart && needsSpaceBeforeJSParen(prevNonComment) {
					out.WriteByte(' ')
				}
				out.WriteByte('(')
				parenDepth++
				stack = append(stack, jsFrame{delim: '('})
				lineStart = false
				prevTok := tok
				prev = &prevTok
				prevNonComment = &prevTok
				continue

			case ")":
				if len(stack) > 0 && stack[len(stack)-1].delim == '(' {
					stack = stack[:len(stack)-1]
				}
				parenDepth = max(0, parenDepth-1)
				out.WriteByte(')')
				lineStart = false
				prevTok := tok
				prev = &prevTok
				prevNonComment = &prevTok
				continue

			case "[":
				if !lineStart && needsSpaceBeforeJSBracket(prevNonComment) {
					out.WriteByte(' ')
				}
				out.WriteByte('[')
				stack = append(stack, jsFrame{delim: '['})
				lineStart = false
				prevTok := tok
				prev = &prevTok
				prevNonComment = &prevTok
				continue

			case "]":
				if len(stack) > 0 && stack[len(stack)-1].delim == '[' {
					stack = stack[:len(stack)-1]
				}
				out.WriteByte(']')
				lineStart = false
				prevTok := tok
				prev = &prevTok
				prevNonComment = &prevTok
				continue

			case ";":
				out.WriteByte(';')
				lineStart = false
				prevTok := tok
				prev = &prevTok
				prevNonComment = &prevTok
				if parenDepth == 0 && i+1 < len(tokens) && !(tokens[i+1].kind == jsPunct && tokens[i+1].raw == "}") &&
					!((tokens[i+1].kind == jsLineComment || tokens[i+1].kind == jsBlockComment) && !tokens[i+1].linePrev) {
					if !emitNewline(braceDepth) {
						return "", fmt.Errorf("formatted code exceeds the size limit")
					}
				}
				continue

			case ",":
				out.WriteByte(',')
				lineStart = false
				prevTok := tok
				prev = &prevTok
				prevNonComment = &prevTok
				if len(stack) > 0 && stack[len(stack)-1].delim == '{' && inBraceKind() == jsBraceObject &&
					i+1 < len(tokens) && !(tokens[i+1].kind == jsPunct && tokens[i+1].raw == "}") &&
					!((tokens[i+1].kind == jsLineComment || tokens[i+1].kind == jsBlockComment) && !tokens[i+1].linePrev) {
					if !emitNewline(braceDepth) {
						return "", fmt.Errorf("formatted code exceeds the size limit")
					}
				}
				continue
			}
		}

		// Generic spacing before non-special tokens
		if !lineStart && needsJSSpace(tokens, i, prev, prevNonComment) {
			out.WriteByte(' ')
		}
		out.WriteString(tok.raw)
		lineStart = false
		prevTok := tok
		prev = &prevTok
		prevNonComment = &prevTok
		if out.Len() > maxFormattedBytes {
			return "", fmt.Errorf("formatted code exceeds the size limit")
		}
	}
	if out.Len() > maxFormattedBytes {
		return "", fmt.Errorf("formatted code exceeds the size limit")
	}
	return out.String(), nil
}

func classifyJSBrace(tokens []jsToken, idx int, prev *jsToken) jsBraceKind {
	// Look backward on current statement for import/export { ... }
	for k := idx - 1; k >= 0; k-- {
		t := tokens[k]
		if t.kind == jsPunct && (t.raw == ";" || t.raw == "{" || t.raw == "}") {
			break
		}
		if t.kind == jsWord && (t.raw == "import" || t.raw == "export") {
			// Check if `{` is preceded by `from`? No, in `import { a } from "x"`, `import` is right before `{`.
			if k == idx-1 || (k+1 == idx-1 && tokens[k+1].raw == "type") {
				return jsBraceImport
			}
			break
		}
	}
	if prev != nil {
		if prev.kind == jsPunct && (prev.raw == "=" || prev.raw == ":" || prev.raw == "(" || prev.raw == "[" || prev.raw == "," || prev.raw == "?") {
			return jsBraceObject
		}
		if prev.kind == jsOp && (prev.raw == "=" || prev.raw == "=>" || strings.HasSuffix(prev.raw, "=")) {
			// Arrow function body `() => { ... }` is a block, unless parenthesized `() => ({ a: 1 })` which hits `(` above!
			if prev.raw == "=>" {
				return jsBraceBlock
			}
			return jsBraceObject
		}
		if prev.kind == jsWord && (prev.raw == "return" || prev.raw == "throw" || prev.raw == "yield" || prev.raw == "await") {
			return jsBraceObject
		}
	}
	return jsBraceBlock
}

func needsSpaceBeforeJSBrace(prev *jsToken) bool {
	if prev == nil {
		return false
	}
	if prev.kind == jsPunct && (prev.raw == "(" || prev.raw == "[" || prev.raw == "{") {
		return false
	}
	return true
}

func needsSpaceBeforeJSParen(prev *jsToken) bool {
	if prev == nil {
		return false
	}
	if prev.kind == jsWord {
		switch prev.raw {
		case "if", "for", "while", "switch", "catch", "with", "return", "throw", "typeof", "delete", "void", "await", "yield", "new", "case", "else", "import", "export", "in", "of", "instanceof":
			return true
		default:
			return false
		}
	}
	if prev.kind == jsOp || prev.kind == jsPunct && (prev.raw == "," || prev.raw == ";" || prev.raw == ":" || prev.raw == "?") {
		return true
	}
	return false
}

func needsSpaceBeforeJSBracket(prev *jsToken) bool {
	if prev == nil {
		return false
	}
	if prev.kind == jsOp || prev.kind == jsPunct && (prev.raw == "," || prev.raw == ";" || prev.raw == ":" || prev.raw == "?") {
		return true
	}
	if prev.kind == jsWord {
		switch prev.raw {
		case "return", "throw", "yield", "await", "typeof", "delete", "void", "case", "in", "of", "else":
			return true
		}
	}
	return false
}

func shouldNewlineAfterJSCloseBrace(next jsToken, kind jsBraceKind) bool {
	if next.kind == jsLineComment || next.kind == jsBlockComment {
		return false
	}
	if next.kind == jsPunct {
		switch next.raw {
		case ",", ";", ")", "]", ".", "}":
			return false
		}
	}
	if next.kind == jsOp && (next.raw == "?." || next.raw == ".") {
		return false
	}
	if next.kind == jsWord {
		switch next.raw {
		case "else", "catch", "finally", "while", "from", "as":
			return false
		}
	}
	if kind == jsBraceObject {
		return true
	}
	return true
}

func shouldPreserveJSNewline(prev *jsToken, curr jsToken) bool {
	if prev == nil {
		return false
	}
	if prev.kind == jsWord && (prev.raw == "return" || prev.raw == "throw" || prev.raw == "break" || prev.raw == "continue" || prev.raw == "yield") {
		return true
	}
	if prev.kind == jsPunct && (prev.raw == "{" || prev.raw == ";" || prev.raw == ",") {
		return false
	}
	if prev.kind == jsOp || (prev.kind == jsPunct && (prev.raw == "(" || prev.raw == "[" || prev.raw == ":" || prev.raw == "?" || prev.raw == ".")) {
		return false
	}
	if curr.kind == jsPunct && (curr.raw == "." || curr.raw == "," || curr.raw == ";" || curr.raw == ":" || curr.raw == ")" || curr.raw == "]" || curr.raw == "}" || curr.raw == "?") {
		return false
	}
	if curr.kind == jsOp && curr.raw != "++" && curr.raw != "--" && curr.raw != "!" && curr.raw != "~" && curr.raw != "..." {
		return false
	}
	if curr.kind == jsWord && (curr.raw == "else" || curr.raw == "catch" || curr.raw == "finally") {
		return false
	}
	return true
}

func needsJSSpace(tokens []jsToken, idx int, prev *jsToken, prevNonComment *jsToken) bool {
	if prev == nil {
		return false
	}
	curr := tokens[idx]
	if prev.kind == jsPunct {
		switch prev.raw {
		case "(", "[", "{", ".", "?":
			if prev.raw == "?" && curr.kind == jsPunct && curr.raw == ":" {
				return false // TypeScript optional property x?: T
			}
			if prev.raw == "?" {
				return true
			}
			return false
		case ",", ";", ":":
			return true
		}
	}
	if curr.kind == jsPunct {
		switch curr.raw {
		case ",", ";", ")", "]", ".":
			return false
		case ":":
			// Only space before ':' in ternary `a ? b : c`, not object/TS `key: val`
			return false
		case "?":
			// TS optional `x?: T` keeps `?` attached to `x`, ternary `a ? b : c` keeps space if spacePrev
			if idx+1 < len(tokens) && tokens[idx+1].kind == jsPunct && tokens[idx+1].raw == ":" {
				return false
			}
			return true
		}
	}
	if prev.kind == jsOp {
		if prev.raw == "?." || prev.raw == "..." {
			return false
		}
		if prev.raw == "!" || prev.raw == "~" {
			return false
		}
		if (prev.raw == "+" || prev.raw == "-") && isJSUnaryPrev(tokens, idx-1) {
			return false
		}
		if (prev.raw == "++" || prev.raw == "--") && !isJSPostfix(tokens, idx-1) {
			return false
		}
		if (prev.raw == "<" || prev.raw == ">") && !curr.spacePrev && isJSTypeAngleBracket(tokens, idx-1) {
			return false
		}
		return true
	}
	if curr.kind == jsOp {
		if curr.raw == "?." {
			return false
		}
		if (curr.raw == "++" || curr.raw == "--") && isJSPostfix(tokens, idx) {
			return false
		}
		if (curr.raw == "<" || curr.raw == ">") && !curr.spacePrev && isJSTypeAngleBracket(tokens, idx) {
			return false
		}
		return true
	}
	if prev.kind == jsBlockComment {
		return true
	}
	// Word/number/string/template/regex/)/] adjacent to word/number/string/template/regex
	_ = prevNonComment
	return true
}

func isJSUnaryPrev(tokens []jsToken, opIdx int) bool {
	if opIdx == 0 {
		return true
	}
	for k := opIdx - 1; k >= 0; k-- {
		t := tokens[k]
		if t.kind == jsLineComment || t.kind == jsBlockComment {
			continue
		}
		if t.kind == jsOp {
			return t.raw != "++" && t.raw != "--"
		}
		if t.kind == jsPunct {
			return t.raw == "(" || t.raw == "[" || t.raw == "{" || t.raw == "," || t.raw == ";" || t.raw == ":" || t.raw == "?"
		}
		if t.kind == jsWord {
			switch t.raw {
			case "return", "throw", "case", "delete", "void", "typeof", "in", "instanceof", "new", "yield", "await", "else", "of":
				return true
			}
		}
		return false
	}
	return true
}

func isJSPostfix(tokens []jsToken, opIdx int) bool {
	if opIdx == 0 {
		return false
	}
	prev := tokens[opIdx-1]
	return prev.kind == jsWord || prev.kind == jsPunct && (prev.raw == ")" || prev.raw == "]")
}

func isJSTypeAngleBracket(tokens []jsToken, idx int) bool {
	tok := tokens[idx]
	if tok.kind != jsOp {
		return false
	}
	if tok.raw == "<" {
		if idx == 0 || tokens[idx-1].kind != jsWord {
			return false
		}
		depth := 0
		for k := idx; k < len(tokens) && k < idx+32; k++ {
			if tokens[k].kind == jsPunct && (tokens[k].raw == ";" || tokens[k].raw == "{") {
				return false
			}
			if tokens[k].kind == jsOp && tokens[k].raw == "<" {
				depth++
			} else if tokens[k].kind == jsOp && tokens[k].raw == ">" {
				depth--
				if depth == 0 {
					return true
				}
			}
		}
		return false
	}
	if tok.raw == ">" {
		depth := 0
		for k := idx; k >= 0 && idx-k < 32; k-- {
			if tokens[k].kind == jsPunct && (tokens[k].raw == ";" || tokens[k].raw == "{") {
				return false
			}
			if tokens[k].kind == jsOp && tokens[k].raw == ">" {
				depth++
			} else if tokens[k].kind == jsOp && tokens[k].raw == "<" {
				depth--
				if depth == 0 {
					return k > 0 && tokens[k-1].kind == jsWord
				}
			}
		}
	}
	return false
}

func lexJS(src string) []jsToken {
	var tokens []jsToken
	spacePrev := false
	linePrev := false
	var lastSig *jsToken

	record := func(tok jsToken) {
		tokens = append(tokens, tok)
		if tok.kind != jsLineComment && tok.kind != jsBlockComment {
			lastSig = &tokens[len(tokens)-1]
		}
		spacePrev, linePrev = false, false
	}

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
		if b == '/' && i+1 < len(src) {
			if src[i+1] == '/' {
				start := i
				i += 2
				for i < len(src) && src[i] != '\n' && src[i] != '\r' {
					i++
				}
				record(jsToken{kind: jsLineComment, raw: src[start:i], spacePrev: spacePrev, linePrev: linePrev})
				continue
			}
			if src[i+1] == '*' {
				start := i
				end := strings.Index(src[i+2:], "*/")
				if end < 0 {
					i = len(src)
				} else {
					i += 2 + end + 2
				}
				record(jsToken{kind: jsBlockComment, raw: src[start:i], spacePrev: spacePrev, linePrev: linePrev})
				continue
			}
			if canStartJSRegex(lastSig) {
				start := i
				i++
				inClass := false
				for i < len(src) {
					ch := src[i]
					if ch == '\\' && i+1 < len(src) {
						i += 2
						continue
					}
					if ch == '[' {
						inClass = true
					} else if ch == ']' {
						inClass = false
					} else if ch == '/' && !inClass {
						i++
						for i < len(src) && (src[i] >= 'a' && src[i] <= 'z' || src[i] >= 'A' && src[i] <= 'Z') {
							i++
						}
						break
					} else if ch == '\n' || ch == '\r' {
						break
					}
					i++
				}
				record(jsToken{kind: jsRegex, raw: src[start:i], spacePrev: spacePrev, linePrev: linePrev})
				continue
			}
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
				if src[i] == quote || src[i] == '\n' || src[i] == '\r' {
					if src[i] == quote {
						i++
					}
					break
				}
				i++
			}
			record(jsToken{kind: jsString, raw: src[start:i], spacePrev: spacePrev, linePrev: linePrev})
			continue
		}
		if b == '`' {
			start := i
			i = scanJSTemplate(src, i)
			record(jsToken{kind: jsTemplate, raw: src[start:i], spacePrev: spacePrev, linePrev: linePrev})
			continue
		}
		if b >= '0' && b <= '9' {
			start := i
			for i < len(src) && (src[i] >= '0' && src[i] <= '9' || src[i] >= 'a' && src[i] <= 'z' || src[i] >= 'A' && src[i] <= 'Z' || src[i] == '_' || src[i] == '.') {
				if (src[i] == 'e' || src[i] == 'E') && i+1 < len(src) && (src[i+1] == '+' || src[i+1] == '-') {
					i += 2
					continue
				}
				i++
			}
			record(jsToken{kind: jsNumber, raw: src[start:i], spacePrev: spacePrev, linePrev: linePrev})
			continue
		}
		if b == '#' || b == '$' || b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b > 0x7f {
			start := i
			if b == '#' {
				i++
			}
			for i < len(src) {
				if src[i] <= 0x7f {
					if !(src[i] == '$' || src[i] == '_' || src[i] >= 'a' && src[i] <= 'z' || src[i] >= 'A' && src[i] <= 'Z' || src[i] >= '0' && src[i] <= '9') {
						break
					}
					i++
				} else {
					r, w := utf8.DecodeRuneInString(src[i:])
					if unicode.IsSpace(r) {
						break
					}
					i += w
				}
			}
			record(jsToken{kind: jsWord, raw: src[start:i], spacePrev: spacePrev, linePrev: linePrev})
			continue
		}
		// Multi-char operators & punctuation
		if strings.HasPrefix(src[i:], "...") || strings.HasPrefix(src[i:], "===") || strings.HasPrefix(src[i:], "!==") ||
			strings.HasPrefix(src[i:], ">>>") || strings.HasPrefix(src[i:], "&&=") || strings.HasPrefix(src[i:], "||=") ||
			strings.HasPrefix(src[i:], "??=") || strings.HasPrefix(src[i:], "<<=") || strings.HasPrefix(src[i:], ">>=") ||
			strings.HasPrefix(src[i:], "**=") {
			op := src[i : i+3]
			if strings.HasPrefix(src[i:], ">>>=") {
				op = src[i : i+4]
			}
			i += len(op)
			record(jsToken{kind: jsOp, raw: op, spacePrev: spacePrev, linePrev: linePrev})
			continue
		}
		if i+1 < len(src) {
			two := src[i : i+2]
			switch two {
			case "=>", "?.", "??", "&&", "||", "==", "!=", "<=", ">=", "++", "--", "<<", ">>", "**", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=":
				i += 2
				record(jsToken{kind: jsOp, raw: two, spacePrev: spacePrev, linePrev: linePrev})
				continue
			}
		}
		if strings.IndexByte("{}()[];,:.?", b) >= 0 {
			i++
			record(jsToken{kind: jsPunct, raw: src[i-1 : i], spacePrev: spacePrev, linePrev: linePrev})
			continue
		}
		i++
		record(jsToken{kind: jsOp, raw: src[i-1 : i], spacePrev: spacePrev, linePrev: linePrev})
	}
	return tokens
}

func scanJSTemplate(src string, start int) int {
	i := start + 1
	for i < len(src) {
		ch := src[i]
		if ch == '\\' && i+1 < len(src) {
			i += 2
			continue
		}
		if ch == '`' {
			return i + 1
		}
		if ch == '$' && i+1 < len(src) && src[i+1] == '{' {
			i += 2
			depth := 1
			for i < len(src) && depth > 0 {
				c := src[i]
				if c == '\\' && i+1 < len(src) {
					i += 2
					continue
				}
				switch c {
				case '{':
					depth++
					i++
				case '}':
					depth--
					i++
				case '"', '\'':
					q := c
					i++
					for i < len(src) {
						if src[i] == '\\' && i+1 < len(src) {
							i += 2
							continue
						}
						if src[i] == q {
							i++
							break
						}
						i++
					}
				case '`':
					i = scanJSTemplate(src, i)
				default:
					i++
				}
			}
			continue
		}
		i++
	}
	return len(src)
}

func canStartJSRegex(prev *jsToken) bool {
	if prev == nil {
		return true
	}
	if prev.kind == jsPunct {
		switch prev.raw {
		case "(", "[", "{", ",", ";", ":", "?":
			return true
		}
		return false
	}
	if prev.kind == jsOp {
		return prev.raw != "++" && prev.raw != "--"
	}
	if prev.kind == jsWord {
		switch prev.raw {
		case "return", "throw", "case", "default", "delete", "void", "typeof", "in", "instanceof", "new", "yield", "await", "else", "do", "of", "export":
			return true
		}
	}
	return false
}
