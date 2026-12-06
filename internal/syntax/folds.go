package syntax

import (
	"sort"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

type FoldRegion struct {
	Header   int
	LastLine int
	Level    int
}

type foldStart struct {
	line   int
	level  int
	closer rune
}

func FoldRegions(mode, value string) []FoldRegion {
	if len(value) > 8<<20 {
		return nil
	}
	if strings.EqualFold(mode, ".hex") {
		return intelHEXFoldRegions(value)
	}
	if strings.EqualFold(mode, ".iss") {
		return innoFoldRegions(value)
	}
	if csoundMode(mode) {
		return csoundFoldRegions(value)
	}
	switch strings.ToLower(mode) {
	case ".reb", ".r2", ".r3":
		return rebolFoldRegions(value)
	case ".avs", ".avsi":
		return avsFoldRegions(value)
	case ".bas", ".bi":
		return freeBasicFoldRegions(value)
	case ".osx":
		return oscriptFoldRegions(value)
	case ".pb":
		return pureBasicFoldRegions(value)
	case ".gui":
		return gui4CliFoldRegions(value)
	case ".hws":
		return hollywoodFoldRegions(value)
	case ".src", ".em":
		return escriptFoldRegions(value)
	}
	if mode == ".py" || mode == ".yaml" || mode == ".yml" {
		return indentFoldRegions(value, mode == ".py")
	}
	if !braceFoldMode(mode) {
		return nil
	}
	if useFastBraceFold(mode, len(value)) {
		return fastBraceFoldRegions(mode, value)
	}
	spec, ok := LanguageByMode(mode)
	if !ok {
		return nil
	}
	lexer := lexers.Get(spec.Lexer)
	if lexer == nil {
		return nil
	}
	iterator, err := lexer.Tokenise(&chroma.TokeniseOptions{State: "root"}, value)
	if err != nil {
		return nil
	}
	var starts []foldStart
	var regions []FoldRegion
	line := 0
	for token := iterator(); token != chroma.EOF; token = iterator() {
		skip := token.Type.InCategory(chroma.Comment) || token.Type.InCategory(chroma.LiteralString)
		for _, character := range token.Value {
			if !skip {
				closer := rune(0)
				switch character {
				case '{':
					closer = '}'
				case '[':
					if mode == ".json" {
						closer = ']'
					}
				}
				if closer != 0 {
					starts = append(starts, foldStart{line: line, level: len(starts) + 1, closer: closer})
				} else if len(starts) != 0 && character == starts[len(starts)-1].closer {
					start := starts[len(starts)-1]
					starts = starts[:len(starts)-1]
					if line > start.line {
						regions = append(regions, FoldRegion{Header: start.line, LastLine: line, Level: start.level})
					}
				}
			}
			if character == '\n' {
				line++
			}
		}
	}
	return sortedFoldRegions(regions)
}

func innoFoldRegions(value string) []FoldRegion {
	var regions []FoldRegion
	var state innoState
	header, line := -1, 0
	finish := func() {
		if header >= 0 && header < line-1 {
			regions = append(regions, FoldRegion{Header: header, LastLine: line - 1, Level: 1})
		}
	}
	for value != "" {
		end, next := syntaxLineBounds(value)
		var isHeader bool
		state, isHeader = scanInnoLine(value[:end], state, nil)
		if isHeader {
			finish()
			header = line
		}
		value = value[next:]
		line++
	}
	finish()
	return regions
}

func intelHEXFoldRegions(value string) []FoldRegion {
	var regions []FoldRegion
	header, last := -1, -1
	finish := func() {
		if header >= 0 && last > header {
			regions = append(regions, FoldRegion{Header: header, LastLine: last, Level: 1})
		}
		header = -1
	}
	lineNumber := 0
	for line := range strings.SplitSeq(strings.TrimSuffix(value, "\n"), "\n") {
		line = strings.TrimLeft(line, " \t")
		if strings.HasPrefix(line, ":") {
			kind, valid := hexByte(line, 7)
			if !valid || kind != 0 {
				finish()
				// A header must match its declared width, including the checksum
				// digits. Highlighting handles checksum mismatches.
				count, known := hexByte(line, 1)
				if valid && (kind == 2 || kind == 4) && known && count == 2 &&
					len(line) == 15 && hexDigits(line, 3, len(line)) {
					header = lineNumber
				}
			}
		}
		last = lineNumber
		lineNumber++
	}
	finish()
	return regions
}

func braceFoldMode(mode string) bool {
	switch mode {
	case ".go", ".js", ".ts", ".json", ".rs", ".c", ".cpp", ".cs", ".java", ".css", ".php", ".swift", ".m":
		return true
	}
	return false
}

const fastBraceFoldFallbackBytes = 64 << 10

func useFastBraceFold(mode string, size int) bool {
	switch mode {
	case ".go", ".json", ".c", ".java", ".css", ".m":
		return true
	case ".js", ".ts", ".cpp", ".cs", ".rs", ".swift", ".php":
		return size > fastBraceFoldFallbackBytes
	}
	return false
}

// fastBraceFoldRegions scans brace-delimited fold regions in a single linear
// byte pass, skipping comments and string literals without invoking regexp2.
func fastBraceFoldRegions(mode, value string) []FoldRegion {
	isJSON := mode == ".json"
	isCSS := mode == ".css"
	isGo := mode == ".go"
	isRust := mode == ".rs"
	isSwift := mode == ".swift"
	isPHP := mode == ".php"
	isCS := mode == ".cs"
	hasSlashLineComment := !isJSON && !isCSS
	hasBlockComment := !isJSON
	nestedBlockComment := isRust || isSwift
	hasSingleQuote := !isJSON
	hasBacktick := isGo || mode == ".js" || mode == ".ts"
	backtickEscapes := mode == ".js" || mode == ".ts"

	var starts []foldStart
	var regions []FoldRegion
	line := 0
	n := len(value)
	for i := 0; i < n; i++ {
		c := value[i]
		switch c {
		case '\n':
			line++
		case '/':
			if i+1 < n {
				next := value[i+1]
				if hasSlashLineComment && next == '/' {
					i += 2
					if nl := strings.IndexByte(value[i:], '\n'); nl >= 0 {
						i += nl
						line++
					} else {
						i = n
					}
					continue
				}
				if hasBlockComment && next == '*' {
					i += 2
					depth := 1
					for i < n && depth > 0 {
						if value[i] == '\n' {
							line++
							i++
						} else if nestedBlockComment && value[i] == '/' && i+1 < n && value[i+1] == '*' {
							depth++
							i += 2
						} else if value[i] == '*' && i+1 < n && value[i+1] == '/' {
							depth--
							i += 2
						} else {
							i++
						}
					}
					i--
					continue
				}
			}
		case '#':
			if isPHP {
				i++
				if nl := strings.IndexByte(value[i:], '\n'); nl >= 0 {
					i += nl
					line++
				} else {
					i = n
				}
				continue
			}
		case '@':
			if isCS && i+1 < n && value[i+1] == '"' {
				i += 2
				for i < n {
					if value[i] == '\n' {
						line++
					} else if value[i] == '"' {
						if i+1 < n && value[i+1] == '"' {
							i += 2
							continue
						}
						break
					}
					i++
				}
				continue
			}
		case 'r':
			if isRust && i+1 < n && (value[i+1] == '#' || value[i+1] == '"') {
				hashes := 0
				j := i + 1
				for j < n && value[j] == '#' {
					hashes++
					j++
				}
				if j < n && value[j] == '"' {
					i = j + 1
					for i < n {
						if value[i] == '\n' {
							line++
							i++
							continue
						}
						if value[i] == '"' {
							k := 0
							for k < hashes && i+1+k < n && value[i+1+k] == '#' {
								k++
							}
							if k == hashes {
								i += hashes
								break
							}
						}
						i++
					}
					continue
				}
			}
		case '"':
			if (mode == ".java" || isCS || isSwift) && i+2 < n && value[i+1] == '"' && value[i+2] == '"' {
				i += 3
				for i < n {
					if value[i] == '\n' {
						line++
						i++
					} else if value[i] == '\\' {
						i += 2
					} else if value[i] == '"' && i+2 < n && value[i+1] == '"' && value[i+2] == '"' {
						i += 2
						break
					} else {
						i++
					}
				}
				continue
			}
			i++
			for i < n {
				ch := value[i]
				if ch == '\\' {
					if i+1 < n && value[i+1] == '\n' {
						line++
					}
					i += 2
					continue
				}
				if ch == '"' {
					break
				}
				if ch == '\n' {
					line++
				}
				i++
			}
		case '\'':
			if !hasSingleQuote {
				continue
			}
			// Ignore Rust lifetime annotations like 'a or 'static.
			if isRust && !(i+1 < n && (value[i+1] == '\\' || (i+2 < n && value[i+2] == '\''))) {
				continue
			}
			i++
			for i < n {
				ch := value[i]
				if ch == '\\' {
					if i+1 < n && value[i+1] == '\n' {
						line++
					}
					i += 2
					continue
				}
				if ch == '\'' {
					break
				}
				if ch == '\n' {
					line++
					if isGo || mode == ".c" || mode == ".cpp" || mode == ".java" || isCS || isRust || isSwift || mode == ".m" {
						break
					}
				}
				i++
			}
		case '`':
			if !hasBacktick {
				continue
			}
			i++
			for i < n {
				ch := value[i]
				if backtickEscapes && ch == '\\' {
					if i+1 < n && value[i+1] == '\n' {
						line++
					}
					i += 2
					continue
				}
				if ch == '`' {
					break
				}
				if ch == '\n' {
					line++
				}
				i++
			}
		case '{':
			starts = append(starts, foldStart{line: line, level: len(starts) + 1, closer: '}'})
		case '[':
			if isJSON {
				starts = append(starts, foldStart{line: line, level: len(starts) + 1, closer: ']'})
			}
		case '}', ']':
			if len(starts) != 0 && rune(c) == starts[len(starts)-1].closer {
				start := starts[len(starts)-1]
				starts = starts[:len(starts)-1]
				if line > start.line {
					regions = append(regions, FoldRegion{Header: start.line, LastLine: line, Level: start.level})
				}
			}
		}
	}
	return sortedFoldRegions(regions)
}

type indentStart struct {
	line   int
	indent int
	level  int
}

func indentFoldRegions(value string, python bool) []FoldRegion {
	lines := strings.Split(value, "\n")
	var starts []indentStart
	var regions []FoldRegion
	var pythonColons map[int]bool
	multilineString := python && (strings.Contains(value, `"""`) || strings.Contains(value, `'''`) || strings.Contains(value, "\\\n"))
	previousLine, previousIndent := -1, 0
	for line, content := range lines {
		trimmed := strings.TrimSpace(content)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := 0
		for _, character := range content {
			switch character {
			case ' ':
				indent++
			case '\t':
				indent += 4 - indent%4
			default:
				goto measured
			}
		}
	measured:
		for len(starts) != 0 && indent <= starts[len(starts)-1].indent {
			start := starts[len(starts)-1]
			starts = starts[:len(starts)-1]
			if line-1 > start.line {
				regions = append(regions, FoldRegion{Header: start.line, LastLine: line - 1, Level: start.level})
			}
		}
		if previousLine >= 0 && indent > previousIndent {
			header := !python
			if python {
				text := lines[previousLine]
				if strings.Contains(text, ":") {
					if multilineString {
						if pythonColons == nil {
							pythonColons = pythonCodeColonLines(value)
						}
						header = pythonColons[previousLine]
					} else {
						code, _, _ := strings.Cut(text, "#")
						if strings.ContainsAny(code, `"'`) {
							header = pythonCodeColonLines(text)[0]
						} else {
							header = strings.HasSuffix(strings.TrimSpace(code), ":")
						}
					}
				}
			}
			if header {
				starts = append(starts, indentStart{line: previousLine, indent: previousIndent, level: len(starts) + 1})
			}
		}
		previousLine, previousIndent = line, indent
	}
	for len(starts) != 0 {
		start := starts[len(starts)-1]
		starts = starts[:len(starts)-1]
		if previousLine > start.line {
			regions = append(regions, FoldRegion{Header: start.line, LastLine: previousLine, Level: start.level})
		}
	}
	return sortedFoldRegions(regions)
}

// Keep lexer state across lines so a colon in a multiline string is not a header.
func pythonCodeColonLines(value string) map[int]bool {
	result := make(map[int]bool)
	iterator, err := lexers.Get("python").Tokenise(nil, value)
	if err != nil {
		return result
	}
	line, colon := 0, false
	for token := iterator(); token != chroma.EOF; token = iterator() {
		for remaining := token.Value; ; {
			part, rest, newline := strings.Cut(remaining, "\n")
			if part = strings.TrimSpace(part); part != "" && !token.Type.InCategory(chroma.Comment) {
				colon = token.Type == chroma.Punctuation && strings.HasSuffix(part, ":")
			}
			if !newline {
				break
			}
			if colon {
				result[line] = true
			}
			line++
			colon = false
			remaining = rest
		}
	}
	if colon {
		result[line] = true
	}
	return result
}

func sortedFoldRegions(regions []FoldRegion) []FoldRegion {
	sort.Slice(regions, func(i, j int) bool {
		if regions[i].Header == regions[j].Header {
			return regions[i].LastLine > regions[j].LastLine
		}
		return regions[i].Header < regions[j].Header
	})
	result := regions[:0]
	for _, region := range regions {
		if len(result) == 0 || result[len(result)-1].Header != region.Header {
			result = append(result, region)
		}
	}
	return result
}
