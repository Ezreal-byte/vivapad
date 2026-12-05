package snippets

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Snippet defines a reusable code or text template with placeholder expansion.
type Snippet struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Prefix   string `json:"prefix"`
	Language string `json:"language,omitempty"`
	Body     string `json:"body"`
	Builtin  bool   `json:"builtin,omitempty"`
}

// Vars supplies dynamic variable values when expanding a snippet body.
type Vars struct {
	Now       time.Time
	Filename  string
	Selection string
	Clipboard string
}

type snippetStoreFile struct {
	Version  int       `json:"version"`
	Snippets []Snippet `json:"snippets"`
}

// BuiltinPresets returns curated, high-frequency developer and text templates.
func BuiltinPresets() []Snippet {
	return []Snippet{
		{
			ID:       "builtin-go-err",
			Name:     "Go Error Guard (if err != nil)",
			Prefix:   "iferr",
			Language: ".go",
			Body:     "if err != nil {\n\treturn $0fmt.Errorf(\"%w\", err)\n}\n",
			Builtin:  true,
		},
		{
			ID:       "builtin-json-api",
			Name:     "JSON API Response Envelope",
			Prefix:   "jres",
			Language: ".json",
			Body:     "{\n  \"code\": 0,\n  \"message\": \"ok\",\n  \"timestamp\": \"${DATETIME}\",\n  \"data\": $0{}\n}\n",
			Builtin:  true,
		},
		{
			ID:       "builtin-sql-group",
			Name:     "SQL Aggregation Query",
			Prefix:   "sqlgrp",
			Language: ".sql",
			Body:     "SELECT\n  $0,\n  COUNT(*) AS total\nFROM ${SELECTION}\nGROUP BY 1\nORDER BY total DESC\nLIMIT 50;\n",
			Builtin:  true,
		},
		{
			ID:       "builtin-md-note",
			Name:     "Markdown Daily Note Header",
			Prefix:   "mdnote",
			Language: ".md",
			Body:     "---\ntitle: ${FILENAME}\ndate: ${DATE}\n---\n\n# ${FILENAME}\n\n$0\n",
			Builtin:  true,
		},
		{
			ID:       "builtin-bash-strict",
			Name:     "Bash Strict Mode Header",
			Prefix:   "bashstrict",
			Language: ".sh",
			Body:     "#!/usr/bin/env bash\nset -euo pipefail\n\n$0\n",
			Builtin:  true,
		},
		{
			ID:      "builtin-curl-json",
			Name:    "cURL JSON POST Request",
			Prefix:  "curlpost",
			Body:    "curl -sS -X POST \"$0https://api.example.com/v1/resource\" \\\n  -H \"Content-Type: application/json\" \\\n  -d '{\"file\":\"${FILENAME}\"}'\n",
			Builtin: true,
		},
		{
			ID:      "builtin-docker-go",
			Name:    "Dockerfile Multi-stage Go Build",
			Prefix:  "dockergo",
			Body:    "FROM golang:1.25-alpine AS builder\nWORKDIR /src\nCOPY . .\nRUN CGO_ENABLED=0 go build -o /out/app ./...\n\nFROM scratch\nCOPY --from=builder /out/app /app\nENTRYPOINT [\"/app$0\"]\n",
			Builtin: true,
		},
		{
			ID:      "builtin-log-entry",
			Name:    "Timestamped Log / Debug Entry",
			Prefix:  "logline",
			Body:    "[${DATETIME}] [${FILENAME}] $0${SELECTION}\n",
			Builtin: true,
		},
	}
}

// Expand replaces supported variables (${DATE}, ${TIME}, ${DATETIME}, ${FILENAME},
// ${SELECTION}, ${CLIPBOARD}) and strips the $0 final caret marker, returning the
// expanded text and byte offset of $0 (or end of expanded text if $0 is absent).
func Expand(body string, vars Vars) (string, int) {
	now := vars.Now
	if now.IsZero() {
		now = time.Now()
	}
	replacer := strings.NewReplacer(
		"${DATE}", now.Format("2006-01-02"),
		"${TIME}", now.Format("15:04:05"),
		"${DATETIME}", now.Format("2006-01-02 15:04:05"),
		"${FILENAME}", vars.Filename,
		"${SELECTION}", vars.Selection,
		"${CLIPBOARD}", vars.Clipboard,
	)
	out := replacer.Replace(body)
	caret := len(out)
	if idx := strings.Index(out, "$0"); idx >= 0 {
		out = out[:idx] + out[idx+2:]
		caret = idx
	}
	return out, caret
}

// Load reads snippets from path, returning BuiltinPresets() on initial launch or
// merging custom snippets with built-in presets.
func Load(path string) ([]Snippet, error) {
	if path == "" {
		return BuiltinPresets(), nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return BuiltinPresets(), nil
		}
		return BuiltinPresets(), err
	}
	var sf snippetStoreFile
	if err := json.Unmarshal(raw, &sf); err != nil {
		return BuiltinPresets(), err
	}
	if len(sf.Snippets) == 0 {
		return BuiltinPresets(), nil
	}
	return sf.Snippets, nil
}

// Save writes snippets atomically to path.
func Save(path string, items []Snippet) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(snippetStoreFile{Version: 1, Snippets: items}, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
