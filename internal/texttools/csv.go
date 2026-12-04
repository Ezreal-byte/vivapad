package texttools

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
	"unicode/utf8"
)

// DetectDelimitedRune chooses tab when the first non-empty line looks TSV-formatted,
// otherwise defaults to comma.
func DetectDelimitedRune(src string) rune {
	for _, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.ContainsRune(line, '\t') && !strings.ContainsRune(line, ',') {
			return '\t'
		}
		return ','
	}
	return ','
}

func formatCSVField(field string, delim rune) string {
	needsQuote := strings.ContainsRune(field, delim) || strings.ContainsRune(field, '"') || strings.ContainsAny(field, "\r\n")
	if !needsQuote {
		return field
	}
	return `"` + strings.ReplaceAll(field, `"`, `""`) + `"`
}

// AlignCSV pads columns in delimited text so delimiters align vertically.
func AlignCSV(src string, delim rune) (string, error) {
	if delim == 0 {
		delim = DetectDelimitedRune(src)
	}
	normalized := strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	trailingNL := strings.HasSuffix(normalized, "\n")
	if strings.TrimSpace(normalized) == "" {
		return src, nil
	}
	reader := csv.NewReader(strings.NewReader(normalized))
	reader.Comma = delim
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		return "", fmt.Errorf("CSV parse error: %w", err)
	}
	if len(records) == 0 {
		return src, nil
	}
	maxCols := 0
	for _, rec := range records {
		if len(rec) > maxCols {
			maxCols = len(rec)
		}
	}
	widths := make([]int, maxCols)
	formatted := make([][]string, len(records))
	for r, rec := range records {
		row := make([]string, len(rec))
		for c, raw := range rec {
			f := formatCSVField(strings.TrimSpace(raw), delim)
			row[c] = f
			if w := utf8.RuneCountInString(f); w > widths[c] {
				widths[c] = w
			}
		}
		formatted[r] = row
	}
	sep := string(delim)
	if delim == ',' {
		sep = ", "
	}
	var out strings.Builder
	for r, row := range formatted {
		if r > 0 {
			out.WriteByte('\n')
		}
		for c, val := range row {
			if c > 0 {
				out.WriteString(sep)
			}
			out.WriteString(val)
			if c < len(row)-1 {
				pad := widths[c] - utf8.RuneCountInString(val)
				if pad > 0 {
					out.WriteString(strings.Repeat(" ", pad))
				}
			}
		}
	}
	if trailingNL {
		out.WriteByte('\n')
	}
	return out.String(), nil
}

// DeduplicateCSV removes duplicate rows while preserving column header and order.
func DeduplicateCSV(src string, delim rune) (string, error) {
	if delim == 0 {
		delim = DetectDelimitedRune(src)
	}
	normalized := strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	trailingNL := strings.HasSuffix(normalized, "\n")
	if strings.TrimSpace(normalized) == "" {
		return src, nil
	}
	reader := csv.NewReader(strings.NewReader(normalized))
	reader.Comma = delim
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		return "", fmt.Errorf("CSV parse error: %w", err)
	}
	seen := make(map[string]struct{}, len(records))
	unique := make([][]string, 0, len(records))
	for _, rec := range records {
		var keyBuf bytes.Buffer
		for i, field := range rec {
			if i > 0 {
				keyBuf.WriteByte(0)
			}
			keyBuf.WriteString(field)
		}
		key := keyBuf.String()
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, rec)
	}
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	writer.Comma = delim
	if err := writer.WriteAll(unique); err != nil {
		return "", err
	}
	res := buf.String()
	if !trailingNL {
		res = strings.TrimSuffix(res, "\n")
	}
	return res, nil
}
