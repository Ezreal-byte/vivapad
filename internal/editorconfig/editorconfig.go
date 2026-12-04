package editorconfig

import (
	"bufio"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// Properties holds resolved EditorConfig values for a single target file.
type Properties struct {
	IndentStyle    string // "tab" | "space" | ""
	IndentSize     int
	IndentSizeSet  bool
	TabWidth       int
	TabWidthSet    bool
	EndOfLine      string // "lf" | "crlf" | "cr" | ""
	InsertFinalNL  *bool
	TrimTrailingWS *bool
	Charset        string
}

type section struct {
	glob  string
	pairs [][2]string
}

type parsedFile struct {
	dir      string
	root     bool
	sections []section
}

// Resolve walks upward from targetPath's parent directory until root = true or
// the filesystem root, merging matching .editorconfig sections top-down.
func Resolve(targetPath string) (Properties, error) {
	if strings.TrimSpace(targetPath) == "" {
		return Properties{}, nil
	}
	abs, err := filepath.Abs(targetPath)
	if err != nil {
		return Properties{}, err
	}
	var chain []parsedFile
	dir := filepath.Dir(abs)
	for {
		cfgPath := filepath.Join(dir, ".editorconfig")
		if raw, err := os.ReadFile(cfgPath); err == nil {
			pf := parseConfig(dir, string(raw))
			chain = append(chain, pf)
			if pf.root {
				break
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	var props Properties
	for i := len(chain) - 1; i >= 0; i-- {
		pf := chain[i]
		rel, err := filepath.Rel(pf.dir, abs)
		if err != nil {
			continue
		}
		relSlash := filepath.ToSlash(rel)
		for _, sec := range pf.sections {
			if matchSectionGlob(sec.glob, relSlash) {
				applyPairs(&props, sec.pairs)
			}
		}
	}
	// Apply EditorConfig spec inheritance between indent_size and tab_width.
	if props.IndentSizeSet && props.IndentSize > 0 && !props.TabWidthSet {
		props.TabWidth = props.IndentSize
		props.TabWidthSet = true
	}
	if props.IndentStyle == "tab" && !props.IndentSizeSet && props.TabWidthSet && props.TabWidth > 0 {
		props.IndentSize = props.TabWidth
		props.IndentSizeSet = true
	}
	return props, nil
}

func parseConfig(dir, raw string) parsedFile {
	pf := parsedFile{dir: dir}
	scanner := bufio.NewScanner(strings.NewReader(raw))
	inPreamble := true
	curIdx := -1
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\xef\xbb\xbf"))
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if line[0] == '[' && line[len(line)-1] == ']' {
			inPreamble = false
			pf.sections = append(pf.sections, section{glob: line[1 : len(line)-1]})
			curIdx = len(pf.sections) - 1
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		val := strings.TrimSpace(line[eq+1:])
		if inPreamble {
			if key == "root" && strings.EqualFold(val, "true") {
				pf.root = true
			}
			continue
		}
		if curIdx >= 0 {
			pf.sections[curIdx].pairs = append(pf.sections[curIdx].pairs, [2]string{key, val})
		}
	}
	return pf
}

func applyPairs(props *Properties, pairs [][2]string) {
	for _, kv := range pairs {
		key, val := kv[0], strings.ToLower(kv[1])
		switch key {
		case "indent_style":
			if val == "tab" || val == "space" {
				props.IndentStyle = val
			} else if val == "unset" {
				props.IndentStyle = ""
			}
		case "indent_size":
			if val == "tab" {
				props.IndentSizeSet = false
			} else if val == "unset" {
				props.IndentSize = 0
				props.IndentSizeSet = false
			} else if n, err := strconv.Atoi(val); err == nil && n > 0 && n <= 16 {
				props.IndentSize = n
				props.IndentSizeSet = true
			}
		case "tab_width":
			if val == "unset" {
				props.TabWidth = 0
				props.TabWidthSet = false
			} else if n, err := strconv.Atoi(val); err == nil && n > 0 && n <= 16 {
				props.TabWidth = n
				props.TabWidthSet = true
			}
		case "end_of_line":
			switch val {
			case "lf", "crlf", "cr":
				props.EndOfLine = val
			case "unset":
				props.EndOfLine = ""
			}
		case "insert_final_newline":
			if val == "true" || val == "false" {
				b := val == "true"
				props.InsertFinalNL = &b
			} else if val == "unset" {
				props.InsertFinalNL = nil
			}
		case "trim_trailing_whitespace":
			if val == "true" || val == "false" {
				b := val == "true"
				props.TrimTrailingWS = &b
			} else if val == "unset" {
				props.TrimTrailingWS = nil
			}
		case "charset":
			if val == "unset" {
				props.Charset = ""
			} else {
				props.Charset = val
			}
		}
	}
}

func matchSectionGlob(pattern, relPath string) bool {
	if pattern == "" {
		return false
	}
	candidates := expandBraces(pattern)
	for _, pat := range candidates {
		target := relPath
		if !strings.ContainsRune(pat, '/') {
			target = path.Base(relPath)
		}
		if matchGlobSegments(pat, target) {
			return true
		}
	}
	return false
}

func expandBraces(pattern string) []string {
	open := strings.IndexByte(pattern, '{')
	if open < 0 {
		return []string{pattern}
	}
	depth := 0
	closeIdx := -1
	var parts []string
	last := open + 1
	for i := open; i < len(pattern); i++ {
		switch pattern[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				closeIdx = i
				parts = append(parts, pattern[last:i])
			}
		case ',':
			if depth == 1 {
				parts = append(parts, pattern[last:i])
				last = i + 1
			}
		}
		if closeIdx >= 0 {
			break
		}
	}
	if closeIdx < 0 {
		return []string{pattern}
	}
	prefix := pattern[:open]
	suffix := pattern[closeIdx+1:]
	if len(parts) == 1 {
		if dots := strings.Index(parts[0], ".."); dots >= 0 {
			lo, errLo := strconv.Atoi(parts[0][:dots])
			hi, errHi := strconv.Atoi(parts[0][dots+2:])
			if errLo == nil && errHi == nil && absInt(hi-lo) <= 64 {
				var out []string
				step := 1
				if hi < lo {
					step = -1
				}
				for n := lo; ; n += step {
					for _, tail := range expandBraces(suffix) {
						out = append(out, prefix+strconv.Itoa(n)+tail)
					}
					if n == hi {
						break
					}
				}
				return out
			}
		}
	}
	var out []string
	for _, part := range parts {
		for _, expandedPart := range expandBraces(part) {
			for _, tail := range expandBraces(suffix) {
				out = append(out, prefix+expandedPart+tail)
			}
		}
	}
	return out
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func matchGlobSegments(pat, target string) bool {
	if !strings.Contains(pat, "**") {
		matched, _ := path.Match(pat, target)
		return matched
	}
	patParts := strings.Split(pat, "/")
	tgtParts := strings.Split(target, "/")
	return matchParts(patParts, tgtParts)
}

func matchParts(pat, tgt []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			pat = pat[1:]
			if len(pat) == 0 {
				return true
			}
			for i := 0; i <= len(tgt); i++ {
				if matchParts(pat, tgt[i:]) {
					return true
				}
			}
			return false
		}
		if len(tgt) == 0 {
			return false
		}
		if ok, _ := path.Match(pat[0], tgt[0]); !ok {
			return false
		}
		pat = pat[1:]
		tgt = tgt[1:]
	}
	return len(tgt) == 0
}
