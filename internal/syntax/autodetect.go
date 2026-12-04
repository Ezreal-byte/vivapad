package syntax

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	yamlKeyLinePattern  = regexp.MustCompile(`^[A-Za-z0-9_.-]+:\s+\S`)
	logLevelLinePattern = regexp.MustCompile(`\b(ERROR|WARN|WARNING|INFO|DEBUG|TRACE|FATAL)\b`)
	logTimePattern      = regexp.MustCompile(`(\d{4}[-/]\d{2}[-/]\d{2}|\d{2}:\d{2}:\d{2}|\[[A-Za-z0-9:._-]+\])`)
	xmlStartTagPattern  = regexp.MustCompile(`^<([A-Za-z_][A-Za-z0-9_.:-]*)[\s>/]`)
	mdHeadingPattern    = regexp.MustCompile(`^#{1,6}\s+\S`)
	mdChecklistPattern  = regexp.MustCompile(`^\s*[-*]\s+\[[ xX]\]\s+`)
	mdTableRowPattern   = regexp.MustCompile(`^\|.+\|.+\|$`)
)

// DetectContentLanguage inspects a bounded leading sample of an untitled
// scratchpad buffer and returns a syntax mode extension (such as ".json",
// ".xml", ".yaml", ".sql", ".md", ".log", ".csv", or ".sh") when structural
// signals are unambiguous. Plain prose returns "".
func DetectContentLanguage(sample string) string {
	const maxSampleBytes = 4096
	if len(sample) > maxSampleBytes {
		cut := maxSampleBytes
		for cut > 0 && !utf8.RuneStart(sample[cut]) {
			cut--
		}
		sample = sample[:cut]
	}
	trimmed := strings.TrimSpace(sample)
	if trimmed == "" {
		return ""
	}
	if mode := detectShebang(trimmed); mode != "" {
		return mode
	}
	if looksLikeJSON(trimmed) {
		return ".json"
	}
	if looksLikeHTML(trimmed) {
		return ".html"
	}
	if looksLikeXML(trimmed) {
		return ".xml"
	}
	if looksLikeSQL(trimmed) {
		return ".sql"
	}
	lines := sampledNonEmptyLines(trimmed, 24)
	if looksLikeLog(lines) {
		return ".log"
	}
	if looksLikeYAML(trimmed, lines) {
		return ".yaml"
	}
	if looksLikeMarkdown(lines) {
		return ".md"
	}
	if looksLikeCSV(lines) {
		return ".csv"
	}
	return ""
}

func detectShebang(trimmed string) string {
	if !strings.HasPrefix(trimmed, "#!") {
		return ""
	}
	line, _, _ := strings.Cut(trimmed, "\n")
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(lower, "python"):
		return ".py"
	case strings.Contains(lower, "node"):
		return ".js"
	case strings.Contains(lower, "sh"), strings.Contains(lower, "bash"), strings.Contains(lower, "zsh"):
		return ".sh"
	default:
		return ""
	}
}

func looksLikeJSON(trimmed string) bool {
	if trimmed[0] != '{' && trimmed[0] != '[' {
		return false
	}
	if json.Valid([]byte(trimmed)) {
		return true
	}
	if trimmed[0] == '{' {
		return strings.Contains(trimmed, `":`) || strings.Contains(trimmed, `" :`)
	}
	return len(trimmed) > 3 && strings.Contains(trimmed, `,`) && strings.Contains(trimmed, `"`)
}

func looksLikeHTML(trimmed string) bool {
	lower := strings.ToLower(trimmed)
	return strings.HasPrefix(lower, "<!doctype html") || strings.HasPrefix(lower, "<html")
}

func looksLikeXML(trimmed string) bool {
	if !strings.HasPrefix(trimmed, "<") {
		return false
	}
	if strings.HasPrefix(trimmed, "<?xml") {
		return true
	}
	match := xmlStartTagPattern.FindStringSubmatch(trimmed)
	if len(match) < 2 {
		return false
	}
	tag := match[1]
	return strings.Contains(trimmed, "</"+tag+">") || strings.Contains(trimmed, "/>")
}

func looksLikeSQL(trimmed string) bool {
	fields := strings.Fields(strings.ToUpper(trimmed))
	if len(fields) < 3 {
		return false
	}
	upper := " " + strings.Join(fields, " ") + " "
	switch fields[0] {
	case "SELECT":
		return strings.Contains(upper, " FROM ")
	case "WITH":
		return strings.Contains(upper, " SELECT ") && strings.Contains(upper, " FROM ")
	case "INSERT":
		return fields[1] == "INTO"
	case "UPDATE":
		return strings.Contains(upper, " SET ")
	case "DELETE":
		return fields[1] == "FROM"
	case "CREATE":
		return fields[1] == "TABLE" || fields[1] == "VIEW" || fields[1] == "INDEX"
	case "ALTER", "DROP":
		return fields[1] == "TABLE" || fields[1] == "INDEX"
	default:
		return false
	}
}

func sampledNonEmptyLines(text string, limit int) []string {
	lines := make([]string, 0, limit)
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, line)
		if len(lines) >= limit {
			break
		}
	}
	return lines
}

func looksLikeLog(lines []string) bool {
	hits := 0
	for _, line := range lines {
		if logLevelLinePattern.MatchString(line) && logTimePattern.MatchString(line) {
			hits++
			if hits >= 2 {
				return true
			}
		}
	}
	return false
}

func looksLikeYAML(trimmed string, lines []string) bool {
	if strings.HasPrefix(trimmed, "---\n") || strings.HasPrefix(trimmed, "---\r\n") {
		for _, line := range lines[1:] {
			if yamlKeyLinePattern.MatchString(strings.TrimSpace(line)) {
				return true
			}
		}
	}
	keyLines := 0
	for _, line := range lines {
		if yamlKeyLinePattern.MatchString(strings.TrimSpace(line)) {
			keyLines++
		}
	}
	return keyLines >= 3 && keyLines*2 >= len(lines)
}

func looksLikeMarkdown(lines []string) bool {
	signals := 0
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		switch {
		case mdHeadingPattern.MatchString(trim),
			strings.HasPrefix(trim, "```"),
			mdChecklistPattern.MatchString(trim),
			mdTableRowPattern.MatchString(trim):
			signals++
			if signals >= 2 {
				return true
			}
		}
	}
	return false
}

func looksLikeCSV(lines []string) bool {
	if len(lines) < 3 {
		return false
	}
	sample := strings.Join(lines[:min(len(lines), 8)], "\n")
	reader := csv.NewReader(strings.NewReader(sample))
	reader.FieldsPerRecord = -1
	cols := 0
	rows := 0
	for {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return false
		}
		if len(rec) < 3 {
			return false
		}
		if cols == 0 {
			cols = len(rec)
		} else if len(rec) != cols {
			return false
		}
		rows++
	}
	return rows >= 3
}
