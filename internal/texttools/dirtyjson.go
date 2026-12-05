package texttools

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// UnescapeAndFormatJSON unescapes string-escaped JSON payloads (such as \"...\"
// or raw log lines containing embedded JSON payloads) and pretty-prints them.
func UnescapeAndFormatJSON(src, indent string) (string, error) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return "", errors.New("empty JSON input")
	}
	if indent == "" {
		indent = "  "
	}

	// Case 1: Already valid JSON; check if it's a JSON string containing inner JSON.
	if json.Valid([]byte(trimmed)) {
		if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
			var inner string
			if err := json.Unmarshal([]byte(trimmed), &inner); err == nil {
				if formatted, err := UnescapeAndFormatJSON(inner, indent); err == nil {
					return formatted, nil
				}
			}
		}
		return FormatJSON(trimmed, indent)
	}

	// Case 2: Unquoted string-escaped JSON like {\"code\":200,\"msg\":\"ok\\n\"}
	if strings.Contains(trimmed, `\"`) || strings.Contains(trimmed, `\\`) {
		candidate := unescapeJSONLikeFragment(trimmed)
		for depth := 0; depth < 3; depth++ {
			candTrim := strings.TrimSpace(candidate)
			if json.Valid([]byte(candTrim)) {
				return FormatJSON(candTrim, indent)
			}
			if embedded, ok := findValidOrRepairableEmbeddedJSON(candTrim, indent); ok {
				return embedded, nil
			}
			next := unescapeJSONLikeFragment(candTrim)
			if next == candTrim {
				break
			}
			candidate = next
		}
	}

	// Case 3: Log line prefix wrapping an embedded JSON object or array (skipping [INFO]/[svc-name] log tags).
	if formatted, ok := findValidOrRepairableEmbeddedJSON(trimmed, indent); ok {
		return formatted, nil
	}

	return RepairAndFormatJSON(trimmed, indent)
}

func findValidOrRepairableEmbeddedJSON(s, indent string) (string, bool) {
	for offset := 0; offset < len(s); {
		cand, nextIdx, ok := nextBalancedJSONCandidate(s, offset)
		if !ok {
			break
		}
		trailing := strings.TrimSpace(s[nextIdx:])
		if strings.Contains(trailing, "\n") && (strings.Contains(trailing, "{") || strings.Contains(trailing, "[")) {
			// Do not truncate multi-line JSONL or multi-block documents to their first object.
			return "", false
		}
		if json.Valid([]byte(cand)) {
			if out, err := FormatJSON(cand, indent); err == nil {
				return out, true
			}
		}
		repaired := sanitizeDirtyJSON(cand)
		if json.Valid([]byte(repaired)) {
			if out, err := FormatJSON(repaired, indent); err == nil {
				return out, true
			}
		}
		offset = nextIdx
	}
	return "", false
}

func unescapeJSONLikeFragment(s string) string {
	wrapped := `"` + strings.ReplaceAll(s, "\r\n", `\n`) + `"`
	var out string
	if err := json.Unmarshal([]byte(wrapped), &out); err == nil {
		return out
	}
	r := strings.NewReplacer(
		`\\\"`, `\"`,
		`\"`, `"`,
		`\\n`, "\n",
		`\n`, "\n",
		`\\r`, "\r",
		`\r`, "\r",
		`\\t`, "\t",
		`\t`, "\t",
		`\/`, `/`,
		`\\`, `\`,
	)
	return r.Replace(s)
}

func extractBalancedJSON(s string) (string, bool) {
	cand, _, ok := nextBalancedJSONCandidate(s, 0)
	return cand, ok
}

func nextBalancedJSONCandidate(s string, from int) (string, int, bool) {
	start := -1
	var openCh, closeCh byte
	for i := from; i < len(s); i++ {
		if s[i] == '{' || s[i] == '[' {
			start = i
			openCh = s[i]
			if openCh == '{' {
				closeCh = '}'
			} else {
				closeCh = ']'
			}
			break
		}
	}
	if start < 0 {
		return "", len(s), false
	}
	depth := 0
	inStr := false
	var quote byte
	for i := start; i < len(s); i++ {
		b := s[i]
		if inStr {
			if b == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if b == quote {
				inStr = false
			}
			continue
		}
		if b == '"' || b == '\'' {
			inStr = true
			quote = b
			continue
		}
		if b == openCh {
			depth++
		} else if b == closeCh {
			depth--
			if depth == 0 {
				return s[start : i+1], i + 1, true
			}
		}
	}
	return "", start + 1, false
}

// RepairAndFormatJSON repairs common non-standard JSON idioms (comments,
// single-quoted strings, unquoted keys, trailing commas, Python True/False/None)
// into valid formatted RFC 8259 JSON.
func RepairAndFormatJSON(src, indent string) (string, error) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return "", errors.New("empty JSON input")
	}
	if indent == "" {
		indent = "  "
	}
	if json.Valid([]byte(trimmed)) {
		return FormatJSON(trimmed, indent)
	}

	repaired := sanitizeDirtyJSON(trimmed)
	if !json.Valid([]byte(repaired)) {
		if trimmed[0] != '{' && trimmed[0] != '[' {
			if formatted, ok := findValidOrRepairableEmbeddedJSON(trimmed, indent); ok {
				return formatted, nil
			}
		}
		var syntaxErr error
		var probe any
		syntaxErr = json.Unmarshal([]byte(repaired), &probe)
		if syntaxErr != nil {
			return "", syntaxErr
		}
	}
	return FormatJSON(repaired, indent)
}

func sanitizeDirtyJSON(src string) string {
	var out bytes.Buffer
	out.Grow(len(src) + 32)

	expectKey := false
	var stack []byte // '{' or '['

	for i := 0; i < len(src); {
		b := src[i]
		// Whitespace
		if b == ' ' || b == '\t' || b == '\r' || b == '\n' {
			out.WriteByte(b)
			i++
			continue
		}
		// Single-line // or # comments
		if strings.HasPrefix(src[i:], "//") || b == '#' {
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		}
		// Multi-line /* ... */ comments
		if strings.HasPrefix(src[i:], "/*") {
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				break
			}
			i += 2 + end + 2
			continue
		}
		// Double-quoted string
		if b == '"' {
			start := i
			i++
			for i < len(src) {
				if src[i] == '\\' && i+1 < len(src) {
					i += 2
					continue
				}
				if src[i] == '"' {
					i++
					break
				}
				i++
			}
			out.WriteString(src[start:i])
			expectKey = false
			continue
		}
		// Single-quoted string -> convert to JSON double-quoted string
		if b == '\'' {
			i++
			var sb strings.Builder
			sb.WriteByte('"')
			for i < len(src) {
				ch := src[i]
				if ch == '\\' && i+1 < len(src) {
					next := src[i+1]
					if next == '\'' {
						sb.WriteByte('\'')
					} else {
						sb.WriteByte('\\')
						sb.WriteByte(next)
					}
					i += 2
					continue
				}
				if ch == '\'' {
					i++
					break
				}
				if ch == '"' {
					sb.WriteString(`\"`)
				} else if ch == '\n' {
					sb.WriteString(`\n`)
				} else if ch == '\r' {
					sb.WriteString(`\r`)
				} else if ch == '\t' {
					sb.WriteString(`\t`)
				} else {
					sb.WriteByte(ch)
				}
				i++
			}
			sb.WriteByte('"')
			out.WriteString(sb.String())
			expectKey = false
			continue
		}
		switch b {
		case '{':
			stack = append(stack, '{')
			expectKey = true
			out.WriteByte('{')
			i++
			continue
		case '[':
			stack = append(stack, '[')
			expectKey = false
			out.WriteByte('[')
			i++
			continue
		case '}', ']':
			trimTrailingComma(&out)
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			expectKey = false
			out.WriteByte(b)
			i++
			continue
		case ',':
			out.WriteByte(',')
			expectKey = len(stack) > 0 && stack[len(stack)-1] == '{'
			i++
			continue
		case ':':
			out.WriteByte(':')
			expectKey = false
			i++
			continue
		}
		// Identifier or unquoted key or Python keyword (True / False / None)
		if isIdentStart(b) {
			start := i
			for i < len(src) && isIdentPart(src[i]) {
				i++
			}
			word := src[start:i]
			// Look ahead past spaces/comments for ':'
			j := skipSpacesAndComments(src, i)
			if expectKey && j < len(src) && src[j] == ':' {
				out.WriteByte('"')
				out.WriteString(word)
				out.WriteByte('"')
				expectKey = false
				continue
			}
			switch word {
			case "True":
				out.WriteString("true")
			case "False":
				out.WriteString("false")
			case "None", "undefined":
				out.WriteString("null")
			default:
				out.WriteString(word)
			}
			expectKey = false
			continue
		}
		out.WriteByte(b)
		i++
	}
	return out.String()
}

func skipSpacesAndComments(s string, i int) int {
	for i < len(s) {
		if s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n' {
			i++
			continue
		}
		if strings.HasPrefix(s[i:], "/*") {
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return len(s)
			}
			i += 4 + end
			continue
		}
		break
	}
	return i
}

func trimTrailingComma(buf *bytes.Buffer) {
	b := buf.Bytes()
	idx := len(b) - 1
	for idx >= 0 && (b[idx] == ' ' || b[idx] == '\t' || b[idx] == '\r' || b[idx] == '\n') {
		idx--
	}
	if idx >= 0 && b[idx] == ',' {
		tail := append([]byte(nil), b[idx+1:]...)
		buf.Truncate(idx)
		buf.Write(tail)
	}
}

func isIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == '$'
}

func isIdentPart(b byte) bool {
	return isIdentStart(b) || (b >= '0' && b <= '9') || b == '-' || b == '.'
}

// UnescapeUnicode decodes \uXXXX (including UTF-16 surrogate pairs) and \xHH
// escape sequences in s when at least one valid escape is present.
func UnescapeUnicode(s string) (string, bool) {
	if !strings.Contains(s, `\u`) && !strings.Contains(s, `\U`) && !strings.Contains(s, `\x`) {
		return "", false
	}
	var b strings.Builder
	b.Grow(len(s))
	changed := false
	for i := 0; i < len(s); {
		if s[i] == '\\' && i+5 < len(s) && s[i+1] == 'u' {
			if v1, err := strconv.ParseUint(s[i+2:i+6], 16, 16); err == nil {
				r1 := rune(v1)
				if utf16.IsSurrogate(r1) && i+11 < len(s) && s[i+6] == '\\' && s[i+7] == 'u' {
					if v2, err2 := strconv.ParseUint(s[i+8:i+12], 16, 16); err2 == nil {
						dec := utf16.DecodeRune(r1, rune(v2))
						if dec != unicode.ReplacementChar {
							b.WriteRune(dec)
							changed = true
							i += 12
							continue
						}
					}
				}
				b.WriteRune(r1)
				changed = true
				i += 6
				continue
			}
		}
		if s[i] == '\\' && i+3 < len(s) && s[i+1] == 'x' {
			if v, err := strconv.ParseUint(s[i+2:i+4], 16, 8); err == nil {
				b.WriteByte(byte(v))
				changed = true
				i += 4
				continue
			}
		}
		r, w := utf8.DecodeRuneInString(s[i:])
		b.WriteRune(r)
		i += w
	}
	out := b.String()
	if !changed || !utf8.ValidString(out) {
		return "", false
	}
	return out, true
}
