package syntax

import (
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
)

var rainbowCSVLightPalette = [...]gfx.Color{
	gfx.RGB24(0x1f6feb),
	gfx.RGB24(0x1a7f37),
	gfx.RGB24(0xb45309),
	gfx.RGB24(0x8250df),
	gfx.RGB24(0xcf222e),
	gfx.RGB24(0x0e7490),
	gfx.RGB24(0xa21caf),
	gfx.RGB24(0x4d7c0f),
}

var rainbowCSVDarkPalette = [...]gfx.Color{
	gfx.RGB24(0x79c0ff),
	gfx.RGB24(0x7ee787),
	gfx.RGB24(0xf2cc60),
	gfx.RGB24(0xd2a8ff),
	gfx.RGB24(0xff7b72),
	gfx.RGB24(0x56d4dd),
	gfx.RGB24(0xff9bce),
	gfx.RGB24(0xa5d6ff),
}

func rainbowCSVMode(language string) (delim byte, dark bool, ok bool) {
	lower := strings.ToLower(language)
	switch lower {
	case ".csv:rainbow-light", ".csv:rainbow":
		return ',', false, true
	case ".csv:rainbow-dark":
		return ',', true, true
	case ".tsv:rainbow-light", ".tsv:rainbow":
		return '\t', false, true
	case ".tsv:rainbow-dark":
		return '\t', true, true
	default:
		return 0, false, false
	}
}

// HighlightCSV tokenizes one CSV/TSV line by RFC 4180 quote-aware columns and
// assigns alternating colors per column index.
func HighlightCSV(line string, delim byte, dark bool, dst []components.CodeEditorRun) []components.CodeEditorRun {
	if line == "" || len(line) > components.CodeEditorMaxHighlightedLine {
		return dst
	}
	palette := &rainbowCSVLightPalette
	if dark {
		palette = &rainbowCSVDarkPalette
	}
	col := 0
	colStart := 0
	inQuotes := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if ch == '"' {
			if inQuotes && i+1 < len(line) && line[i+1] == '"' {
				i++
				continue
			}
			inQuotes = !inQuotes
			continue
		}
		if !inQuotes && ch == delim {
			if colStart < i {
				dst = append(dst, components.CodeEditorRun{
					Start: colStart,
					End:   i,
					Color: palette[col%len(palette)],
				})
			}
			col++
			colStart = i + 1
		}
	}
	if colStart < len(line) {
		dst = append(dst, components.CodeEditorRun{
			Start: colStart,
			End:   len(line),
			Color: palette[col%len(palette)],
		})
	}
	return dst
}
