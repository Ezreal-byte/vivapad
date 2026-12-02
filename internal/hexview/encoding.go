package hexview

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/simplifiedchinese"
)

type Encoding uint8

const (
	ASCII Encoding = iota
	UTF8
	GB18030
	Latin1
)

func (e Encoding) String() string {
	switch e {
	case ASCII:
		return "ASCII"
	case UTF8:
		return "UTF-8"
	case GB18030:
		return "GB18030"
	case Latin1:
		return "Latin-1"
	default:
		return "Unknown"
	}
}

// ParseHexPattern ignores whitespace between hex digits. Each whitespace group
// may start with 0x/0X. An odd total digit count, punctuation and empty input are
// rejected rather than silently changing the intended search pattern.
func ParseHexPattern(s string) ([]byte, error) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return nil, ErrEmptyPattern
	}
	var digits strings.Builder
	for _, field := range fields {
		group := field
		if strings.HasPrefix(group, "0x") || strings.HasPrefix(group, "0X") {
			group = group[2:]
		}
		if len(group) == 0 {
			return nil, fmt.Errorf("hexview: %q has no hex digits after its prefix", field)
		}
		digits.WriteString(group)
	}
	if digits.Len()%2 != 0 {
		return nil, fmt.Errorf("hexview: odd number of hex digits; each byte needs two digits")
	}
	result, err := hex.DecodeString(digits.String())
	if err != nil {
		return nil, fmt.Errorf("hexview: invalid hex pattern: %w", err)
	}
	return result, nil
}

func TextPattern(s string, enc Encoding) ([]byte, error) {
	if !utf8.ValidString(s) {
		return nil, fmt.Errorf("hexview: text is not valid UTF-8")
	}
	switch enc {
	case UTF8:
		return []byte(s), nil
	case GB18030:
		return simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(s))
	case Latin1:
		return charmap.ISO8859_1.NewEncoder().Bytes([]byte(s))
	case ASCII:
		for _, r := range s {
			if r > 127 {
				return nil, fmt.Errorf("hexview: %U cannot be encoded as ASCII", r)
			}
		}
		return []byte(s), nil
	default:
		return nil, fmt.Errorf("hexview: unsupported encoding %d", enc)
	}
}

// Decode returns exactly len(row) Unicode scalar display cells. Printable
// multibyte characters occupy their first byte's cell; continuation cells use
// '·'. Invalid bytes and every byte of nonprinting characters use '.'. Combining
// marks and format/control characters are nonprinting here. Rows decode
// independently: a sequence split across rows is shown as invalid bytes.
// UI consumers MUST render each returned rune in one fixed-width clipped cell,
// including East Asian wide characters and emoji; terminal string width is not
// the cell contract. Unknown encodings produce dots for every byte.
func Decode(row []byte, enc Encoding) string {
	var out strings.Builder
	out.Grow(len(row))
	decoder := simplifiedchinese.GB18030.NewDecoder()
	for i := 0; i < len(row); {
		r, width := rune(row[i]), 1
		switch enc {
		case ASCII:
			if row[i] > 127 {
				r = -1
			}
		case Latin1:
		case UTF8:
			r, width = utf8.DecodeRune(row[i:])
			if r == utf8.RuneError && width == 1 {
				r = -1
			}
		case GB18030:
			if row[i] >= 128 {
				r = -1
				// Validate the byte structure before decoding so malformed input
				// consumes one byte, never an unrelated following ASCII byte.
				if row[i] >= 0x81 && row[i] <= 0xfe && i+1 < len(row) {
					b := row[i+1]
					if b >= 0x40 && b <= 0xfe && b != 0x7f {
						width = 2
					} else if b >= 0x30 && b <= 0x39 && i+3 < len(row) && row[i+2] >= 0x81 && row[i+2] <= 0xfe && row[i+3] >= 0x30 && row[i+3] <= 0x39 {
						width = 4
					}
				}
				if width > 1 {
					var dst [utf8.UTFMax]byte
					decoder.Reset()
					n, _, err := decoder.Transform(dst[:], row[i:i+width], true)
					if err == nil {
						r, _ = utf8.DecodeRune(dst[:n])
					}
					if r == utf8.RuneError {
						// U+FFFD also has a valid GB18030 representation. Distinguish
						// that literal character from the decoder's error fallback.
						literal, err := TextPattern(string(utf8.RuneError), GB18030)
						if err != nil || !bytes.Equal(literal, row[i:i+width]) {
							r = -1
						}
					}
				}
			}
		default:
			r = -1
		}
		printable := unicode.IsPrint(r) && !unicode.IsMark(r) && r != '\u00ad'
		if printable {
			out.WriteRune(r)
			for j := 1; j < width; j++ {
				out.WriteRune('·')
			}
		} else {
			for range width {
				out.WriteByte('.')
			}
		}
		i += width
	}
	return out.String()
}
