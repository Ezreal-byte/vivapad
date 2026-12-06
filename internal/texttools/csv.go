package texttools

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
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

func parseDelimitedRecords(src string, delim rune) ([][]string, rune, bool, error) {
	if delim == 0 {
		delim = DetectDelimitedRune(src)
	}
	normalized := strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	trailingNL := strings.HasSuffix(normalized, "\n")
	if strings.TrimSpace(normalized) == "" {
		return nil, delim, trailingNL, nil
	}
	reader := csv.NewReader(strings.NewReader(normalized))
	reader.Comma = delim
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, delim, trailingNL, fmt.Errorf("CSV parse error: %w", err)
	}
	return records, delim, trailingNL, nil
}

// AlignCSV pads columns in delimited text so delimiters align vertically.
func AlignCSV(src string, delim rune) (string, error) {
	records, delim, trailingNL, err := parseDelimitedRecords(src, delim)
	if err != nil || len(records) == 0 {
		return src, err
	}
	maxCols := 0
	for _, rec := range records {
		maxCols = max(maxCols, len(rec))
	}
	widths := make([]int, maxCols)
	formatted := make([][]string, len(records))
	for r, rec := range records {
		row := make([]string, len(rec))
		for c, raw := range rec {
			f := formatCSVField(strings.TrimSpace(raw), delim)
			row[c] = f
			widths[c] = max(widths[c], DisplayWidth(f))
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
				if pad := widths[c] - DisplayWidth(val); pad > 0 {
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
	records, delim, trailingNL, err := parseDelimitedRecords(src, delim)
	if err != nil || len(records) == 0 {
		return src, err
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
