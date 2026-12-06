package extension

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// MenuEntry declares optional top-level menu placement for an extension command (API v1).
type MenuEntry struct {
	Menu  string `json:"menu"`
	Group string `json:"group,omitempty"`
	Order int    `json:"order,omitempty"`
}

// Decoration requests a line badge/highlight rendered via workbench.Registry (API v1).
type Decoration struct {
	Line  int    `json:"line"`
	Badge string `json:"badge,omitempty"`
	Color string `json:"color,omitempty"`
	Hover string `json:"hover,omitempty"`
}

// PanelOutput returns structured text or tabular results for display in a panel/tab (API v1).
type PanelOutput struct {
	ID      string     `json:"id"`
	Title   string     `json:"title"`
	Kind    string     `json:"kind"` // "text" or "table"
	Content string     `json:"content,omitempty"`
	Columns []string   `json:"columns,omitempty"`
	Rows    [][]string `json:"rows,omitempty"`
}

var envSecretRe = regexp.MustCompile(`(?i)^(\s*(?:export\s+)?[A-Z0-9_]*(?:KEY|SECRET|TOKEN|PASSWORD|PASS|PWD|CREDENTIAL|AUTH)[A-Z0-9_]*\s*=\s*)(.+)$`)

// RunOfficialExample executes one of the 3 official API v1 example extensions:
//   - "json-stats": analyzes JSON payload shape, key counts, max depth -> table panel
//   - "log-error-summary": groups ERROR/WARN lines & emits per-line decorations + summary panel
//   - "env-masker": masks secret values in .env files with single-step undo ReplaceAll
func RunOfficialExample(cmd, input string) (InvokeResult, bool) {
	switch cmd {
	case "json-stats":
		var parsed any
		if err := json.Unmarshal([]byte(input), &parsed); err != nil {
			return InvokeResult{Status: "error", Message: "invalid JSON: " + err.Error()}, true
		}
		var objects, arrays, scalars, maxDepth int
		var walk func(v any, depth int)
		walk = func(v any, depth int) {
			if depth > maxDepth {
				maxDepth = depth
			}
			switch tv := v.(type) {
			case map[string]any:
				objects++
				for _, child := range tv {
					walk(child, depth+1)
				}
			case []any:
				arrays++
				for _, child := range tv {
					walk(child, depth+1)
				}
			default:
				scalars++
			}
		}
		walk(parsed, 1)
		rows := [][]string{
			{"Bytes", fmt.Sprintf("%d", len(input))},
			{"Objects", fmt.Sprintf("%d", objects)},
			{"Arrays", fmt.Sprintf("%d", arrays)},
			{"Scalars", fmt.Sprintf("%d", scalars)},
			{"Max Depth", fmt.Sprintf("%d", maxDepth)},
		}
		return InvokeResult{
			Status:  "ok",
			Message: fmt.Sprintf("JSON stats: %d objects, %d arrays, depth %d", objects, arrays, maxDepth),
			Panel: &PanelOutput{
				ID:      "ext.json-stats",
				Title:   "JSON Stats",
				Kind:    "table",
				Columns: []string{"Metric", "Value"},
				Rows:    rows,
			},
		}, true

	case "log-error-summary":
		counts := make(map[string]int)
		var decs []Decoration
		for i, line := range strings.Split(input, "\n") {
			upper := strings.ToUpper(line)
			switch {
			case strings.Contains(upper, "ERROR") || strings.Contains(upper, "FATAL") || strings.Contains(upper, "PANIC"):
				key := normalizeLogBucket(line)
				counts[key]++
				if len(decs) < 200 {
					decs = append(decs, Decoration{Line: i + 1, Badge: "ERR", Color: "#ef4444", Hover: key})
				}
			case strings.Contains(upper, "WARN"):
				if len(decs) < 200 {
					decs = append(decs, Decoration{Line: i + 1, Badge: "WARN", Color: "#f59e0b"})
				}
			}
		}
		type kv struct {
			msg string
			n   int
		}
		var list []kv
		for k, v := range counts {
			list = append(list, kv{k, v})
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].n != list[j].n {
				return list[i].n > list[j].n
			}
			return list[i].msg < list[j].msg
		})
		rows := make([][]string, 0, min(len(list), 50))
		for i := 0; i < len(list) && i < 50; i++ {
			rows = append(rows, []string{fmt.Sprintf("%d", list[i].n), list[i].msg})
		}
		return InvokeResult{
			Status:      "ok",
			Message:     fmt.Sprintf("Found %d unique error group(s), %d decoration(s)", len(list), len(decs)),
			Decorations: decs,
			Panel: &PanelOutput{
				ID:      "ext.log-error-summary",
				Title:   "Log Error Summary",
				Kind:    "table",
				Columns: []string{"Count", "Error Pattern"},
				Rows:    rows,
			},
		}, true

	case "env-masker":
		lines := strings.Split(input, "\n")
		masked := 0
		for i, line := range lines {
			if m := envSecretRe.FindStringSubmatchIndex(line); m != nil {
				val := strings.TrimSpace(line[m[4]:m[5]])
				if val != "" && val != "****" && val != `""` {
					lines[i] = line[:m[4]] + "****"
					masked++
				}
			}
		}
		out := strings.Join(lines, "\n")
		return InvokeResult{
			Status:     "ok",
			ReplaceAll: &out,
			Message:    fmt.Sprintf("Masked %d sensitive env value(s)", masked),
		}, true
	}
	return InvokeResult{}, false
}

func normalizeLogBucket(line string) string {
	s := strings.TrimSpace(line)
	if len(s) > 96 {
		s = s[:95] + "…"
	}
	return s
}

// OfficialExampleSpecs describes the 3 official API v1 example extensions for docs & discovery.
func OfficialExampleSpecs() []string {
	return []string{"json-stats", "log-error-summary", "env-masker"}
}
