package regexengine

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Expand expands numbered/named captures and replacement escapes. Missing or
// unmatched captures expand to empty strings. Unknown backslash escapes remain
// literal. Case conversion uses Unicode simple case mapping on both literals
// and captures; \E ends persistent and pending single-rune conversion.
func (r *Regexp) Expand(text string, match []int, template string) string {
	var out strings.Builder
	var mode, next byte
	emit := func(s string) {
		if mode == 0 && next == 0 {
			out.WriteString(s)
			return
		}
		for _, c := range s {
			conversion := mode
			if next != 0 {
				conversion, next = next, 0
			}
			switch conversion {
			case 'U', 'u':
				c = unicode.ToUpper(c)
			case 'L', 'l':
				c = unicode.ToLower(c)
			}
			out.WriteRune(c)
		}
	}
	capture := func(name string) string {
		n, err := strconv.Atoi(name)
		if err != nil {
			var ok bool
			n, ok = r.names[name]
			if !ok {
				return ""
			}
		}
		if n < 0 || n >= len(match)/2 {
			return ""
		}
		lo, hi := match[2*n], match[2*n+1]
		if lo < 0 || hi < lo || hi > len(text) {
			return ""
		}
		return text[lo:hi]
	}
	for i := 0; i < len(template); {
		if template[i] == '\\' && i+1 < len(template) {
			c := template[i+1]
			i += 2
			switch c {
			case 'U', 'L':
				mode = c
			case 'u', 'l':
				next = c
			case 'E':
				mode, next = 0, 0
			case 'n':
				emit("\n")
			case 'r':
				emit("\r")
			case 't':
				emit("\t")
			case '\\':
				emit(`\`)
			default:
				if c >= '1' && c <= '9' {
					emit(capture(string(c)))
				} else {
					emit("\\" + string(c))
				}
			}
			continue
		}
		if template[i] == '$' && i+1 < len(template) {
			if template[i+1] == '$' {
				emit("$")
				i += 2
				continue
			}
			start, end := i+1, i+1
			if template[start] == '{' {
				if n := strings.IndexByte(template[start+1:], '}'); n >= 0 {
					end = start + 1 + n
					emit(capture(template[start+1 : end]))
					i = end + 1
					continue
				}
			} else {
				for end < len(template) {
					c, size := utf8.DecodeRuneInString(template[end:])
					if !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '_' {
						break
					}
					end += size
				}
				if end > start {
					emit(capture(template[start:end]))
					i = end
					continue
				}
			}
		}
		_, size := utf8.DecodeRuneInString(template[i:])
		emit(template[i : i+size])
		i += size
	}
	return out.String()
}
