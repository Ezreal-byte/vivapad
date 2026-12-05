package pipeline

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"vivapad/internal/texttools"
)

// Result holds the transformed output and execution metrics of a text pipeline.
type Result struct {
	Output      string
	InputLines  int
	OutputLines int
	Stages      int
	Elapsed     time.Duration
}

// Execute runs a pipe-separated sequence of pure-Go stream transformation stages
// (e.g. `grep ERROR | jq .msg | uniq -c | sort -rn`) over src.
func Execute(src, spec string) (Result, error) {
	started := time.Now()
	normalized := strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	trimmedHasTrailingNL := strings.HasSuffix(normalized, "\n")
	lines := splitStreamLines(normalized)
	inCount := len(lines)

	rawStages, err := splitPipeStages(spec)
	if err != nil {
		return Result{}, err
	}
	if len(rawStages) == 0 {
		return Result{
			Output:      normalized,
			InputLines:  inCount,
			OutputLines: inCount,
			Stages:      0,
			Elapsed:     time.Since(started),
		}, nil
	}

	cur := lines
	for idx, raw := range rawStages {
		args, err := splitStageArgs(raw)
		if err != nil {
			return Result{}, fmt.Errorf("stage %d: %w", idx+1, err)
		}
		if len(args) == 0 {
			continue
		}
		cur, err = runStage(cur, args)
		if err != nil {
			return Result{}, fmt.Errorf("stage %d (%s): %w", idx+1, args[0], err)
		}
	}

	out := strings.Join(cur, "\n")
	if trimmedHasTrailingNL && len(cur) > 0 && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return Result{
		Output:      out,
		InputLines:  inCount,
		OutputLines: len(cur),
		Stages:      len(rawStages),
		Elapsed:     time.Since(started),
	}, nil
}

func splitStreamLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return []string{""}
	}
	return strings.Split(s, "\n")
}

func splitPipeStages(spec string) ([]string, error) {
	var stages []string
	var cur strings.Builder
	var quote byte
	for i := 0; i < len(spec); i++ {
		b := spec[i]
		if quote != 0 {
			if b == '\\' && i+1 < len(spec) {
				cur.WriteByte(b)
				cur.WriteByte(spec[i+1])
				i++
				continue
			}
			if b == quote {
				quote = 0
			}
			cur.WriteByte(b)
			continue
		}
		if b == '"' || b == '\'' {
			quote = b
			cur.WriteByte(b)
			continue
		}
		if b == '|' {
			part := strings.TrimSpace(cur.String())
			if part != "" {
				stages = append(stages, part)
			}
			cur.Reset()
			continue
		}
		cur.WriteByte(b)
	}
	if quote != 0 {
		return nil, errors.New("unclosed quote in pipeline")
	}
	if part := strings.TrimSpace(cur.String()); part != "" {
		stages = append(stages, part)
	}
	return stages, nil
}

func splitStageArgs(stage string) ([]string, error) {
	var args []string
	var cur strings.Builder
	var quote byte
	inToken := false
	for i := 0; i < len(stage); i++ {
		b := stage[i]
		if quote != 0 {
			if b == '\\' && i+1 < len(stage) {
				next := stage[i+1]
				switch next {
				case 'n':
					cur.WriteByte('\n')
				case 't':
					cur.WriteByte('\t')
				case '"', '\'', '\\':
					cur.WriteByte(next)
				default:
					cur.WriteByte('\\')
					cur.WriteByte(next)
				}
				i++
				continue
			}
			if b == quote {
				quote = 0
				continue
			}
			cur.WriteByte(b)
			continue
		}
		if b == '"' || b == '\'' {
			quote = b
			inToken = true
			continue
		}
		if b == ' ' || b == '\t' {
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
			continue
		}
		inToken = true
		cur.WriteByte(b)
	}
	if quote != 0 {
		return nil, errors.New("unclosed quote")
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args, nil
}

func runStage(lines []string, args []string) ([]string, error) {
	cmd := strings.ToLower(args[0])
	rest := args[1:]

	switch cmd {
	case "grep", "filter":
		return stageGrep(lines, rest)
	case "jq", "json":
		return stageJQ(lines, rest)
	case "col", "fields", "cut":
		return stageColumns(lines, cmd, rest)
	case "extract":
		return stageExtract(lines, rest)
	case "replace", "sub":
		return stageReplace(lines, rest)
	case "sort":
		return stageSort(lines, rest), nil
	case "uniq", "dedup":
		return stageUniq(lines, rest), nil
	case "trim":
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = strings.TrimSpace(l)
		}
		return out, nil
	case "nonempty", "compact":
		var out []string
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				out = append(out, l)
			}
		}
		return out, nil
	case "upper":
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = strings.ToUpper(l)
		}
		return out, nil
	case "lower":
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = strings.ToLower(l)
		}
		return out, nil
	case "head", "top":
		n := 10
		if len(rest) > 0 {
			v, err := strconv.Atoi(strings.TrimPrefix(rest[0], "-n"))
			if err != nil || v < 0 {
				return nil, errors.New("head expects a non-negative count")
			}
			n = v
		}
		return lines[:min(n, len(lines))], nil
	case "tail":
		n := 10
		if len(rest) > 0 {
			v, err := strconv.Atoi(strings.TrimPrefix(rest[0], "-n"))
			if err != nil || v < 0 {
				return nil, errors.New("tail expects a non-negative count")
			}
			n = v
		}
		if n >= len(lines) {
			return lines, nil
		}
		return lines[len(lines)-n:], nil
	case "unescape":
		joined := strings.Join(lines, "\n")
		if formatted, err := texttools.UnescapeAndFormatJSON(joined, "  "); err == nil {
			return splitStreamLines(formatted), nil
		}
		if uni, ok := texttools.UnescapeUnicode(joined); ok {
			return splitStreamLines(uni), nil
		}
		return lines, nil
	case "pretty":
		joined := strings.Join(lines, "\n")
		formatted, err := texttools.RepairAndFormatJSON(joined, "  ")
		if err != nil {
			return nil, err
		}
		return splitStreamLines(formatted), nil
	default:
		return nil, fmt.Errorf("unknown stage %q (supported: grep, jq, col, cut, extract, replace, sort, uniq, trim, nonempty, head, tail, upper, lower, unescape, pretty)", cmd)
	}
}

func stageGrep(lines []string, args []string) ([]string, error) {
	invert, ignoreCase := false, false
	var patternParts []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") && len(a) > 1 && len(patternParts) == 0 {
			for _, f := range a[1:] {
				switch f {
				case 'v':
					invert = true
				case 'i':
					ignoreCase = true
				default:
					patternParts = append(patternParts, a)
				}
			}
			continue
		}
		patternParts = append(patternParts, a)
	}
	pat := strings.Join(patternParts, " ")
	if pat == "" {
		return nil, errors.New("grep expects a pattern")
	}
	expr := pat
	if ignoreCase && !strings.HasPrefix(expr, "(?i)") {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	var out []string
	for _, l := range lines {
		var matched bool
		if err == nil {
			matched = re.MatchString(l)
		} else if ignoreCase {
			matched = strings.Contains(strings.ToLower(l), strings.ToLower(pat))
		} else {
			matched = strings.Contains(l, pat)
		}
		if invert {
			matched = !matched
		}
		if matched {
			out = append(out, l)
		}
	}
	return out, nil
}

func stageExtract(lines []string, args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, errors.New("extract expects a regex pattern")
	}
	re, err := regexp.Compile(strings.Join(args, " "))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range lines {
		sub := re.FindStringSubmatch(l)
		if len(sub) == 0 {
			continue
		}
		if len(sub) > 1 {
			out = append(out, sub[1])
		} else {
			out = append(out, sub[0])
		}
	}
	return out, nil
}

func stageReplace(lines []string, args []string) ([]string, error) {
	if len(args) < 1 {
		return nil, errors.New("replace expects <pattern> [replacement]")
	}
	pat := args[0]
	repl := ""
	if len(args) >= 2 {
		repl = strings.Join(args[1:], " ")
	}
	re, err := regexp.Compile(pat)
	out := make([]string, len(lines))
	for i, l := range lines {
		if err == nil {
			out[i] = re.ReplaceAllString(l, repl)
		} else {
			out[i] = strings.ReplaceAll(l, pat, repl)
		}
	}
	return out, nil
}

func stageSort(lines []string, args []string) []string {
	reverse, numeric := false, false
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			for _, f := range a[1:] {
				if f == 'r' {
					reverse = true
				} else if f == 'n' {
					numeric = true
				}
			}
		}
	}
	out := slices.Clone(lines)
	slices.SortStableFunc(out, func(a, b string) int {
		cmp := 0
		if numeric {
			na, oka := parseLeadingFloat(a)
			nb, okb := parseLeadingFloat(b)
			if oka && okb && na != nb {
				if na < nb {
					cmp = -1
				} else {
					cmp = 1
				}
			} else {
				cmp = strings.Compare(a, b)
			}
		} else {
			cmp = strings.Compare(a, b)
		}
		if reverse {
			return -cmp
		}
		return cmp
	})
	return out
}

func parseLeadingFloat(s string) (float64, bool) {
	t := strings.TrimLeftFunc(s, unicode.IsSpace)
	end := 0
	for end < len(t) && ((t[end] >= '0' && t[end] <= '9') || t[end] == '.' || (end == 0 && (t[end] == '-' || t[end] == '+'))) {
		end++
	}
	if end == 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(t[:end], 64)
	return v, err == nil
}

func stageUniq(lines []string, args []string) []string {
	withCount := false
	for _, a := range args {
		if a == "-c" || a == "--count" {
			withCount = true
		}
	}
	var order []string
	counts := make(map[string]int, len(lines))
	for _, l := range lines {
		if _, seen := counts[l]; !seen {
			order = append(order, l)
		}
		counts[l]++
	}
	if !withCount {
		return order
	}
	slices.SortStableFunc(order, func(a, b string) int {
		if counts[a] != counts[b] {
			return counts[b] - counts[a]
		}
		return strings.Compare(a, b)
	})
	out := make([]string, len(order))
	for i, k := range order {
		out[i] = fmt.Sprintf("%6d  %s", counts[k], k)
	}
	return out
}

func stageColumns(lines []string, cmd string, args []string) ([]string, error) {
	delim := ""
	specStr := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case strings.HasPrefix(a, "-d"):
			if len(a) > 2 {
				delim = a[2:]
			} else if i+1 < len(args) {
				delim = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "-f"):
			if len(a) > 2 {
				specStr = a[2:]
			} else if i+1 < len(args) {
				specStr = args[i+1]
				i++
			}
		default:
			if specStr == "" {
				specStr = a
			} else {
				specStr += "," + a
			}
		}
	}
	if specStr == "" {
		return nil, fmt.Errorf("%s expects 1-based column indices (e.g. 'col 1,3' or 'cut -d, -f2')", cmd)
	}
	var cols []int
	for _, part := range strings.Split(specStr, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		idx, err := strconv.Atoi(part)
		if err != nil || idx < 1 {
			return nil, fmt.Errorf("invalid 1-based column index %q", part)
		}
		cols = append(cols, idx-1)
	}
	if len(cols) == 0 {
		return nil, errors.New("no columns specified")
	}

	out := make([]string, 0, len(lines))
	for _, l := range lines {
		fields := splitColumnsLine(l, delim)
		var picked []string
		for _, c := range cols {
			if c < len(fields) {
				picked = append(picked, fields[c])
			} else {
				picked = append(picked, "")
			}
		}
		sep := "\t"
		if delim != "" {
			sep = delim
		}
		out = append(out, strings.Join(picked, sep))
	}
	return out, nil
}

func splitColumnsLine(line, delim string) []string {
	if delim == "," {
		r := csv.NewReader(strings.NewReader(line))
		if rec, err := r.Read(); err == nil {
			return rec
		}
	}
	if delim != "" {
		return strings.Split(line, delim)
	}
	if strings.Contains(line, "\t") {
		return strings.Split(line, "\t")
	}
	if strings.Contains(line, ",") && !strings.Contains(line, " ") {
		r := csv.NewReader(strings.NewReader(line))
		if rec, err := r.Read(); err == nil {
			return rec
		}
	}
	return strings.Fields(line)
}

func stageJQ(lines []string, args []string) ([]string, error) {
	path := "."
	if len(args) > 0 {
		path = strings.TrimSpace(args[0])
	}
	joined := strings.TrimSpace(strings.Join(lines, "\n"))
	if joined == "" {
		return nil, nil
	}

	// Single multi-line JSON document check first.
	var docVal any
	if json.Unmarshal([]byte(joined), &docVal) == nil {
		vals := evalJSONPath(docVal, path)
		return formatJQValues(vals), nil
	}

	// Otherwise evaluate line-by-line (JSONL or log lines with embedded JSON objects).
	var out []string
	for _, l := range lines {
		trimmed := strings.TrimSpace(l)
		if trimmed == "" {
			continue
		}
		var v any
		if json.Unmarshal([]byte(trimmed), &v) != nil {
			if start := strings.IndexByte(trimmed, '{'); start >= 0 {
				if end := strings.LastIndexByte(trimmed, '}'); end > start {
					_ = json.Unmarshal([]byte(trimmed[start:end+1]), &v)
				}
			}
		}
		if v == nil {
			continue
		}
		out = append(out, formatJQValues(evalJSONPath(v, path))...)
	}
	return out, nil
}

func evalJSONPath(root any, expr string) []any {
	expr = strings.TrimSpace(expr)
	if expr == "" || expr == "." {
		return []any{root}
	}
	expr = strings.TrimPrefix(expr, "$")
	expr = strings.TrimPrefix(expr, ".")
	if expr == "" {
		return []any{root}
	}
	segments := strings.Split(expr, ".")
	current := []any{root}
	for _, seg := range segments {
		if seg == "" {
			continue
		}
		expandAll := false
		idxPick := -1
		if strings.HasSuffix(seg, "[]") {
			expandAll = true
			seg = strings.TrimSuffix(seg, "[]")
		} else if br := strings.IndexByte(seg, '['); br >= 0 && strings.HasSuffix(seg, "]") {
			if idx, err := strconv.Atoi(seg[br+1 : len(seg)-1]); err == nil && idx >= 0 {
				idxPick = idx
				seg = seg[:br]
			}
		}
		var next []any
		for _, item := range current {
			target := item
			if seg != "" {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				val, exists := m[seg]
				if !exists {
					continue
				}
				target = val
			}
			if expandAll {
				if arr, ok := target.([]any); ok {
					next = append(next, arr...)
				}
			} else if idxPick >= 0 {
				if arr, ok := target.([]any); ok && idxPick < len(arr) {
					next = append(next, arr[idxPick])
				}
			} else {
				next = append(next, target)
			}
		}
		current = next
		if len(current) == 0 {
			break
		}
	}
	return current
}

func formatJQValues(vals []any) []string {
	var out []string
	for _, v := range vals {
		switch tv := v.(type) {
		case nil:
			out = append(out, "null")
		case string:
			out = append(out, tv)
		case bool:
			out = append(out, strconv.FormatBool(tv))
		case float64:
			out = append(out, strconv.FormatFloat(tv, 'f', -1, 64))
		default:
			if b, err := json.Marshal(tv); err == nil {
				out = append(out, string(b))
			}
		}
	}
	return out
}
