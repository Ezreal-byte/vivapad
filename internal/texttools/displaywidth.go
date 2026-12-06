package texttools

import "unicode"

// RuneDisplayWidth returns the monospace terminal/editor cell width of r:
// 2 for East-Asian Wide & Fullwidth characters (CJK, Hangul, Kana, Fullwidth),
// 0 for control/combining/zero-width runes, and 1 for standard narrow characters.
func RuneDisplayWidth(r rune) int {
	if r <= 0 || r < 0x20 || (r >= 0x7f && r < 0xa0) {
		return 0
	}
	if r == '\u200b' || r == '\u200c' || r == '\u200d' || r == '\ufeff' {
		return 0
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	if isEastAsianWideRune(r) {
		return 2
	}
	return 1
}

func isEastAsianWideRune(r rune) bool {
	return (r >= 0x1100 && r <= 0x115f) ||
		r == 0x2329 || r == 0x232a ||
		(r >= 0x2e80 && r <= 0x303e) ||
		(r >= 0x3040 && r <= 0x3247) ||
		(r >= 0x3250 && r <= 0x4dbf) ||
		(r >= 0x4e00 && r <= 0xa4cf) ||
		(r >= 0xa960 && r <= 0xa97c) ||
		(r >= 0xac00 && r <= 0xd7a3) ||
		(r >= 0xf900 && r <= 0xfaff) ||
		(r >= 0xfe10 && r <= 0xfe19) ||
		(r >= 0xfe30 && r <= 0xfe6f) ||
		(r >= 0xff01 && r <= 0xff60) ||
		(r >= 0xffe0 && r <= 0xffe6) ||
		(r >= 0x1b000 && r <= 0x1b0ff) ||
		(r >= 0x1f200 && r <= 0x1f9ff) ||
		(r >= 0x20000 && r <= 0x3fffd)
}

// DisplayWidth returns the visual cell width of s in monospace layout.
func DisplayWidth(s string) int {
	w := 0
	for _, r := range s {
		if r == '\t' {
			w += 4 - (w % 4)
			continue
		}
		w += RuneDisplayWidth(r)
	}
	return w
}
