package texttools

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DecodeJWT decodes an unverified 3-segment JWT (header.payload.signature) and
// formats its header, payload, and readable claim timestamps (iat/nbf/exp).
func DecodeJWT(src string) (string, error) {
	token := strings.TrimSpace(src)
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" {
		return "", errors.New("invalid JWT: expected header.payload.signature")
	}
	headerRaw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[0], "="))
	if err != nil {
		return "", fmt.Errorf("invalid JWT header: %w", err)
	}
	payloadRaw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return "", fmt.Errorf("invalid JWT payload: %w", err)
	}
	header, err := decodeJSONValue(headerRaw)
	if err != nil {
		return "", fmt.Errorf("invalid JWT header JSON: %w", err)
	}
	payload, err := decodeJSONValue(payloadRaw)
	if err != nil {
		return "", fmt.Errorf("invalid JWT payload JSON: %w", err)
	}
	out := map[string]any{
		"header":  header,
		"payload": payload,
	}
	if pMap, ok := payload.(map[string]any); ok {
		ts := make(map[string]string)
		for _, claim := range []string{"iat", "nbf", "exp"} {
			if rawVal, exists := pMap[claim]; exists {
				if sec, ok := numericUnixSeconds(rawVal); ok {
					ts[claim] = time.Unix(sec, 0).UTC().Format(time.RFC3339)
				}
			}
		}
		if len(ts) > 0 {
			out["timestamps_utc"] = ts
		}
	}
	formatted, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", err
	}
	return string(formatted), nil
}

func decodeJSONValue(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var trailing any
	if err := dec.Decode(&trailing); err == nil {
		return nil, errors.New("unexpected trailing JSON data")
	}
	return v, nil
}

func numericUnixSeconds(v any) (int64, bool) {
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i, true
		}
		if f, err := n.Float64(); err == nil {
			return int64(f), true
		}
	case float64:
		return int64(n), true
	}
	return 0, false
}

// LineFrequency counts non-empty lines, sorts by count descending then text ascending,
// and formats each entry as "count\tline".
func LineFrequency(src string) string {
	unified := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(src)
	counts := make(map[string]int)
	for _, line := range strings.Split(unified, "\n") {
		if line == "" {
			continue
		}
		counts[line]++
	}
	if len(counts) == 0 {
		return ""
	}
	type entry struct {
		line  string
		count int
	}
	rows := make([]entry, 0, len(counts))
	for k, c := range counts {
		rows = append(rows, entry{line: k, count: c})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].count != rows[j].count {
			return rows[i].count > rows[j].count
		}
		return rows[i].line < rows[j].line
	})
	var b strings.Builder
	for i, row := range rows {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(strconv.Itoa(row.count))
		b.WriteByte('\t')
		b.WriteString(row.line)
	}
	return b.String()
}

// ExtractRegexMatches returns all matches of pattern across src separated by newlines.
// If pattern defines at least one capturing group, group 1 is extracted; otherwise full matches.
func ExtractRegexMatches(src, pattern string) (string, error) {
	if pattern == "" {
		return "", errors.New("enter a regular expression pattern")
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return "", err
	}
	all := re.FindAllStringSubmatch(src, -1)
	if len(all) == 0 {
		return "", errors.New("no regex matches found")
	}
	group := 0
	if re.NumSubexp() > 0 {
		group = 1
	}
	var b strings.Builder
	for i, match := range all {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(match[group])
	}
	return b.String(), nil
}

// JSONToYAML converts valid JSON input into clean 2-space indented YAML.
func JSONToYAML(src string) (string, error) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return "", errors.New("empty JSON input")
	}
	v, err := decodeJSONValue([]byte(trimmed))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	writeYAMLValue(&b, v, 0, false)
	return strings.TrimRight(b.String(), "\n"), nil
}

func writeYAMLValue(b *strings.Builder, v any, indent int, inline bool) {
	pad := strings.Repeat("  ", indent)
	switch val := v.(type) {
	case map[string]any:
		if len(val) == 0 {
			if inline {
				b.WriteString(" {}")
			} else {
				b.WriteString(pad)
				b.WriteString("{}")
			}
			return
		}
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for i, k := range keys {
			child := val[k]
			if i > 0 || !inline {
				if i > 0 {
					b.WriteByte('\n')
				}
				b.WriteString(pad)
			} else {
				b.WriteByte('\n')
				b.WriteString(pad)
			}
			b.WriteString(formatYAMLKey(k))
			b.WriteByte(':')
			switch typed := child.(type) {
			case map[string]any:
				if len(typed) == 0 {
					b.WriteString(" {}")
				} else {
					writeYAMLValue(b, typed, indent+1, true)
				}
			case []any:
				if len(typed) == 0 {
					b.WriteString(" []")
				} else {
					writeYAMLValue(b, typed, indent+1, true)
				}
			default:
				b.WriteByte(' ')
				b.WriteString(formatYAMLScalar(typed))
			}
		}
	case []any:
		if len(val) == 0 {
			if inline {
				b.WriteString(" []")
			} else {
				b.WriteString(pad)
				b.WriteString("[]")
			}
			return
		}
		for i, item := range val {
			if i > 0 || inline {
				b.WriteByte('\n')
			}
			b.WriteString(pad)
			b.WriteByte('-')
			switch typed := item.(type) {
			case map[string]any:
				if len(typed) == 0 {
					b.WriteString(" {}")
				} else {
					writeYAMLValue(b, typed, indent+1, true)
				}
			case []any:
				if len(typed) == 0 {
					b.WriteString(" []")
				} else {
					writeYAMLValue(b, typed, indent+1, true)
				}
			default:
				b.WriteByte(' ')
				b.WriteString(formatYAMLScalar(typed))
			}
		}
	default:
		if !inline {
			b.WriteString(pad)
		}
		b.WriteString(formatYAMLScalar(val))
	}
}

func formatYAMLKey(k string) string {
	if k == "" || needsYAMLQuotes(k) || strings.ContainsRune(k, ':') {
		return strconv.Quote(k)
	}
	return k
}

func formatYAMLScalar(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case string:
		if needsYAMLQuotes(x) {
			return strconv.Quote(x)
		}
		return x
	default:
		return strconv.Quote(fmt.Sprint(v))
	}
}

func needsYAMLQuotes(s string) bool {
	if s == "" {
		return true
	}
	lower := strings.ToLower(s)
	switch lower {
	case "true", "false", "null", "~", "yes", "no", "on", "off":
		return true
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return true
	}
	if strings.ContainsAny(s, "\r\n\t:#{}[],&*!|>'\"%@`") {
		return true
	}
	return strings.HasPrefix(s, "- ") || strings.HasPrefix(s, "? ") || strings.TrimSpace(s) != s
}

// YAMLToJSON converts common YAML mappings, lists, and scalars into indented JSON.
func YAMLToJSON(src string) (string, error) {
	unified := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(src)
	if strings.TrimSpace(unified) == "" {
		return "", errors.New("empty YAML input")
	}
	// If already valid JSON, pretty-print directly.
	if v, err := decodeJSONValue([]byte(strings.TrimSpace(unified))); err == nil {
		b, err := json.MarshalIndent(v, "", "  ")
		return string(b), err
	}

	type yamlLine struct {
		indent int
		text   string
	}
	var lines []yamlLine
	for _, raw := range strings.Split(unified, "\n") {
		clean := stripYAMLComment(raw)
		trimmed := strings.TrimSpace(clean)
		if trimmed == "" || trimmed == "---" || trimmed == "..." {
			continue
		}
		indent := 0
		for indent < len(clean) && clean[indent] == ' ' {
			indent++
		}
		if indent < len(clean) && clean[indent] == '\t' {
			return "", errors.New("tabs are not allowed for YAML indentation")
		}
		lines = append(lines, yamlLine{indent: indent, text: trimmed})
	}
	if len(lines) == 0 {
		return "", errors.New("empty YAML document")
	}

	pos := 0
	var parseBlock func(expectedIndent int) (any, error)
	var parseMap func(baseIndent int, firstInlineKey, firstInlineVal string, hasFirst bool) (map[string]any, error)
	var parseSeq func(baseIndent int) ([]any, error)

	parseSeq = func(baseIndent int) ([]any, error) {
		var list []any
		for pos < len(lines) {
			ln := lines[pos]
			if ln.indent < baseIndent || !strings.HasPrefix(ln.text, "-") {
				break
			}
			if ln.indent > baseIndent {
				return nil, fmt.Errorf("unexpected indentation near %q", ln.text)
			}
			rest := strings.TrimSpace(strings.TrimPrefix(ln.text, "-"))
			pos++
			if rest == "" {
				if pos < len(lines) && lines[pos].indent > baseIndent {
					v, err := parseBlock(lines[pos].indent)
					if err != nil {
						return nil, err
					}
					list = append(list, v)
				} else {
					list = append(list, nil)
				}
				continue
			}
			if k, v, ok := splitYAMLKeyValue(rest); ok {
				itemMap, err := parseMap(baseIndent+2, k, v, true)
				if err != nil {
					return nil, err
				}
				list = append(list, itemMap)
				continue
			}
			list = append(list, parseYAMLScalar(rest))
		}
		return list, nil
	}

	parseMap = func(baseIndent int, firstKey, firstVal string, hasFirst bool) (map[string]any, error) {
		m := make(map[string]any)
		applyEntry := func(k, valStr string, entryIndent int) error {
			if valStr != "" {
				m[k] = parseYAMLScalar(valStr)
				return nil
			}
			if pos < len(lines) && (lines[pos].indent > entryIndent || (lines[pos].indent == entryIndent && strings.HasPrefix(lines[pos].text, "-"))) {
				nested, err := parseBlock(lines[pos].indent)
				if err != nil {
					return err
				}
				m[k] = nested
				return nil
			}
			m[k] = nil
			return nil
		}
		if hasFirst {
			if err := applyEntry(firstKey, firstVal, baseIndent); err != nil {
				return nil, err
			}
		}
		for pos < len(lines) {
			ln := lines[pos]
			if ln.indent < baseIndent || strings.HasPrefix(ln.text, "-") {
				break
			}
			if ln.indent > baseIndent {
				return nil, fmt.Errorf("unexpected indentation near %q", ln.text)
			}
			k, v, ok := splitYAMLKeyValue(ln.text)
			if !ok {
				return nil, fmt.Errorf("expected key: value near %q", ln.text)
			}
			pos++
			if err := applyEntry(k, v, baseIndent); err != nil {
				return nil, err
			}
		}
		return m, nil
	}

	parseBlock = func(expectedIndent int) (any, error) {
		if pos >= len(lines) {
			return nil, nil
		}
		if strings.HasPrefix(lines[pos].text, "-") && (lines[pos].text == "-" || strings.HasPrefix(lines[pos].text, "- ")) {
			return parseSeq(expectedIndent)
		}
		if _, _, ok := splitYAMLKeyValue(lines[pos].text); ok {
			return parseMap(expectedIndent, "", "", false)
		}
		val := parseYAMLScalar(lines[pos].text)
		pos++
		return val, nil
	}

	root, err := parseBlock(lines[0].indent)
	if err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(root, "", "  ")
	return string(b), err
}

func stripYAMLComment(raw string) string {
	var quote byte
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if quote != 0 {
			if c == '\\' && quote == '"' {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '#' && (i == 0 || raw[i-1] == ' ' || raw[i-1] == '\t') {
			return raw[:i]
		}
	}
	return raw
}

func splitYAMLKeyValue(line string) (string, string, bool) {
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if c == '\\' && quote == '"' {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == ':' && (i+1 == len(line) || line[i+1] == ' ') {
			rawKey := strings.TrimSpace(line[:i])
			key := unquoteYAML(rawKey)
			val := ""
			if i+1 < len(line) {
				val = strings.TrimSpace(line[i+1:])
			}
			return key, val, true
		}
	}
	return "", "", false
}

func unquoteYAML(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}

func parseYAMLScalar(s string) any {
	if s == "" || s == "null" || s == "~" {
		return nil
	}
	if s == "{}" {
		return map[string]any{}
	}
	if s == "[]" {
		return []any{}
	}
	if (strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")) || (strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]")) {
		if v, err := decodeJSONValue([]byte(s)); err == nil {
			return v
		}
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			inner := strings.TrimSpace(s[1 : len(s)-1])
			if inner == "" {
				return []any{}
			}
			parts := strings.Split(inner, ",")
			out := make([]any, 0, len(parts))
			for _, p := range parts {
				out = append(out, parseYAMLScalar(strings.TrimSpace(p)))
			}
			return out
		}
	}
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return unquoteYAML(s)
	}
	switch s {
	case "true":
		return true
	case "false":
		return false
	}
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		return i
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f
	}
	return s
}
