package csvtable

import (
	"encoding/csv"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

const (
	// MaxVirtualFilterScanLines caps how many lines a synchronous filter pass scans on huge streams.
	MaxVirtualFilterScanLines = 100_000
	// MaxVirtualFilterMatches caps stored matching line numbers in virtual filter mode.
	MaxVirtualFilterMatches = 20_000
	// MaxVirtualSortRows caps in-memory sort keys for streaming virtual tables.
	MaxVirtualSortRows = 50_000
	// MaxVirtualExportRows caps one-click JSON/Markdown/SQL export on huge streaming tables.
	MaxVirtualExportRows = 5_000
)

// LineWindowFunc returns up to count logical lines starting at 1-based firstLine,
// along with the current known total line count.
type LineWindowFunc func(firstLine, count int) (lines []string, totalLines int, err error)

// VirtualRow represents one materialized row inside the active viewport window.
type VirtualRow struct {
	RowIndex   int
	SourceLine int
	Cells      []string
}

// VirtualTable streams CSV/TSV or NDJSON rows on demand in O(viewport) memory.
type VirtualTable struct {
	Headers       []string
	Delimiter     rune
	IsNDJSON      bool
	FilterPartial bool

	window              LineWindowFunc
	firstDataLine       int
	rawTotalLines       int
	effectiveTotalLines int

	filter        string
	filteredLines []int

	sortCol     int
	sortAsc     bool
	sortedLines []int

	winStart  int
	winCount  int
	winTotal  int
	winFilter string
	winSortC  int
	winSortA  bool
	winRows   []VirtualRow
}

// NewStringLineSource builds a compact checkpointed line reader over an in-memory string
// (used for 16-64 MiB Lightweight buffers without splitting all lines into slices).
func NewStringLineSource(src string) LineWindowFunc {
	const stride = 256
	checkpoints := []int{0}
	lineCount := 1
	pos := 0
	for {
		nl := strings.IndexByte(src[pos:], '\n')
		if nl < 0 {
			break
		}
		pos += nl + 1
		lineCount++
		if (lineCount-1)%stride == 0 {
			checkpoints = append(checkpoints, pos)
		}
	}
	return func(firstLine, count int) ([]string, int, error) {
		if count <= 0 || firstLine > lineCount {
			return nil, lineCount, nil
		}
		if firstLine < 1 {
			firstLine = 1
		}
		cpIdx := (firstLine - 1) / stride
		if cpIdx >= len(checkpoints) {
			cpIdx = len(checkpoints) - 1
		}
		curLine := cpIdx*stride + 1
		off := checkpoints[cpIdx]
		for curLine < firstLine && off <= len(src) {
			nl := strings.IndexByte(src[off:], '\n')
			if nl < 0 {
				return nil, lineCount, nil
			}
			off += nl + 1
			curLine++
		}
		endLine := min(lineCount, firstLine+count-1)
		out := make([]string, 0, endLine-firstLine+1)
		for l := firstLine; l <= endLine; l++ {
			if off > len(src) {
				break
			}
			var seg string
			if nl := strings.IndexByte(src[off:], '\n'); nl >= 0 {
				seg = src[off : off+nl]
				off += nl + 1
			} else {
				seg = src[off:]
				off = len(src) + 1
			}
			seg = strings.TrimSuffix(seg, "\r")
			out = append(out, seg)
		}
		return out, lineCount, nil
	}
}

// LooksLikeNDJSONLines reports whether initial lines look like JSON Lines / NDJSON objects.
func LooksLikeNDJSONLines(lines []string) bool {
	checked := 0
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if len(line) < 2 || line[0] != '{' || line[len(line)-1] != '}' || !json.Valid([]byte(line)) {
			return false
		}
		checked++
		if checked >= 3 {
			return true
		}
	}
	return checked >= 2
}

// NewVirtualTable inspects only the initial header/schema window of window and prepares
// O(viewport) row streaming for arbitrarily large CSV/TSV/NDJSON datasets.
func NewVirtualTable(window LineWindowFunc, hintDelimiter rune, forceNDJSON bool) (*VirtualTable, error) {
	sample, totalLines, err := window(1, 256)
	if err != nil {
		return nil, err
	}
	vt := &VirtualTable{
		window:    window,
		Delimiter: hintDelimiter,
		sortCol:   -1,
		sortAsc:   true,
		winStart:  -1,
		winSortC:  -2,
	}
	isNDJSON := forceNDJSON || LooksLikeNDJSONLines(sample)
	if isNDJSON {
		inferSample := sample
		if totalLines > len(sample) && DefaultNDJSONInferLines > len(sample) {
			if more, tot, merr := window(1, DefaultNDJSONInferLines); merr == nil && len(more) > 0 {
				inferSample = more
				totalLines = tot
			}
		}
		headers := inferNDJSONHeaders(inferSample)
		if len(headers) > 0 {
			vt.IsNDJSON = true
			vt.Headers = headers
			vt.Delimiter = ','
			vt.firstDataLine = 1
			vt.syncTotalLines(totalLines)
			return vt, nil
		}
	}

	headerLine := 0
	headerText := ""
	for i, raw := range sample {
		if strings.TrimSpace(raw) != "" {
			headerLine = i + 1
			headerText = raw
			break
		}
	}
	if headerLine == 0 {
		return vt, nil
	}
	if vt.Delimiter == 0 {
		vt.Delimiter = DetectDelimiter(headerText)
	}
	headers, err := ParseCSVLine(headerText, vt.Delimiter)
	if err != nil {
		return nil, err
	}
	vt.Headers = headers
	vt.firstDataLine = headerLine + 1
	vt.syncTotalLines(totalLines)
	return vt, nil
}

func inferNDJSONHeaders(lines []string) []string {
	colSet := make(map[string]int)
	var headers []string
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil || obj == nil {
			continue
		}
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if _, exists := colSet[k]; !exists {
				colSet[k] = len(headers)
				headers = append(headers, k)
			}
		}
	}
	return headers
}

// ParseCSVLine parses a single logical CSV/TSV record using delimiter.
func ParseCSVLine(line string, delimiter rune) ([]string, error) {
	if delimiter == 0 {
		delimiter = ','
	}
	r := csv.NewReader(strings.NewReader(line))
	r.Comma = delimiter
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	rec, err := r.Read()
	if err != nil {
		return strings.Split(line, string(delimiter)), nil
	}
	return rec, nil
}

// ParseNDJSONLine extracts fields from a single JSON object line aligned to headers.
func ParseNDJSONLine(line string, headers []string) []string {
	cells := make([]string, len(headers))
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return cells
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil || obj == nil {
		if len(cells) > 0 {
			cells[0] = trimmed
		}
		return cells
	}
	for i, h := range headers {
		if v, ok := obj[h]; ok && v != nil {
			cells[i] = formatNDJSONCell(v)
		}
	}
	return cells
}

func (vt *VirtualTable) syncTotalLines(totalLines int) {
	if totalLines == vt.rawTotalLines {
		return
	}
	vt.rawTotalLines = totalLines
	eff := totalLines
	if eff >= vt.firstDataLine {
		if tail, _, err := vt.window(eff, 1); err == nil && len(tail) == 1 && strings.TrimSpace(tail[0]) == "" {
			eff--
		}
	}
	vt.effectiveTotalLines = max(0, eff)
	vt.winStart = -1
}

// RefreshTotal polls the underlying line source for updated progressive line counts.
func (vt *VirtualTable) RefreshTotal() {
	if vt == nil || vt.window == nil {
		return
	}
	if _, total, err := vt.window(1, 1); err == nil {
		vt.syncTotalLines(total)
	}
}

// TotalRows returns the total unfiltered data rows currently indexed.
func (vt *VirtualTable) TotalRows() int {
	if vt == nil || len(vt.Headers) == 0 || vt.effectiveTotalLines < vt.firstDataLine {
		return 0
	}
	return vt.effectiveTotalLines - vt.firstDataLine + 1
}

// ActiveRows returns the number of rows in the current view (filtered or full).
func (vt *VirtualTable) ActiveRows() int {
	if vt == nil {
		return 0
	}
	if vt.sortedLines != nil {
		return len(vt.sortedLines)
	}
	if vt.filter != "" {
		return len(vt.filteredLines)
	}
	return vt.TotalRows()
}

// SetFilter applies a case-insensitive substring filter over the virtual stream.
func (vt *VirtualTable) SetFilter(query string) {
	if vt == nil {
		return
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == vt.filter {
		return
	}
	vt.filter = q
	vt.FilterPartial = false
	vt.filteredLines = nil
	vt.sortedLines = nil
	vt.winStart = -1

	if q == "" {
		if vt.sortCol >= 0 {
			_ = vt.applySortIfBounded()
		}
		return
	}

	const batch = 2048
	total := vt.TotalRows()
	limit := min(total, MaxVirtualFilterScanLines)
	if total > MaxVirtualFilterScanLines {
		vt.FilterPartial = true
	}
	scanned := 0
	for scanned < limit && len(vt.filteredLines) < MaxVirtualFilterMatches {
		take := min(batch, limit-scanned)
		startLine := vt.firstDataLine + scanned
		lines, _, err := vt.window(startLine, take)
		if err != nil || len(lines) == 0 {
			break
		}
		for i, line := range lines {
			if strings.Contains(strings.ToLower(line), q) {
				vt.filteredLines = append(vt.filteredLines, startLine+i)
				if len(vt.filteredLines) >= MaxVirtualFilterMatches {
					if scanned+i+1 < total {
						vt.FilterPartial = true
					}
					break
				}
			}
		}
		scanned += len(lines)
	}
	if vt.sortCol >= 0 {
		_ = vt.applySortIfBounded()
	}
}

// SetSort sorts the active virtual view if its row count is within MaxVirtualSortRows.
// Returns false when the active view exceeds MaxVirtualSortRows so callers can notify the user.
func (vt *VirtualTable) SetSort(col int, asc bool) bool {
	if vt == nil || col < 0 || col >= len(vt.Headers) {
		vt.sortCol, vt.sortAsc = -1, true
		vt.sortedLines = nil
		vt.winStart = -1
		return true
	}
	vt.sortCol, vt.sortAsc = col, asc
	vt.winStart = -1
	return vt.applySortIfBounded()
}

func (vt *VirtualTable) applySortIfBounded() bool {
	var baseLines []int
	if vt.filter != "" {
		if len(vt.filteredLines) > MaxVirtualSortRows {
			vt.sortedLines = nil
			return false
		}
		baseLines = append([]int(nil), vt.filteredLines...)
	} else {
		total := vt.TotalRows()
		if total > MaxVirtualSortRows {
			vt.sortedLines = nil
			return false
		}
		baseLines = make([]int, total)
		for i := 0; i < total; i++ {
			baseLines[i] = vt.firstDataLine + i
		}
	}
	type sortEntry struct {
		line int
		val  string
		num  float64
		isN  bool
	}
	entries := make([]sortEntry, len(baseLines))
	if vt.filter == "" && len(baseLines) > 0 {
		const batch = 2048
		for off := 0; off < len(baseLines); {
			take := min(batch, len(baseLines)-off)
			lines, _, _ := vt.window(vt.firstDataLine+off, take)
			if len(lines) == 0 {
				break
			}
			for i, raw := range lines {
				val := vt.extractCol(raw, vt.sortCol)
				f, nerr := strconv.ParseFloat(strings.TrimSpace(val), 64)
				entries[off+i] = sortEntry{line: vt.firstDataLine + off + i, val: val, num: f, isN: nerr == nil}
			}
			off += len(lines)
		}
	} else {
		for i, srcLine := range baseLines {
			lines, _, _ := vt.window(srcLine, 1)
			raw := ""
			if len(lines) > 0 {
				raw = lines[0]
			}
			val := vt.extractCol(raw, vt.sortCol)
			f, nerr := strconv.ParseFloat(strings.TrimSpace(val), 64)
			entries[i] = sortEntry{line: srcLine, val: val, num: f, isN: nerr == nil}
		}
	}
	asc := vt.sortAsc
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		var less bool
		if a.isN && b.isN {
			less = a.num < b.num
		} else {
			al, bl := strings.ToLower(a.val), strings.ToLower(b.val)
			if al != bl {
				less = al < bl
			} else {
				less = a.val < b.val
			}
		}
		if asc {
			return less
		}
		return !less
	})
	vt.sortedLines = make([]int, len(entries))
	for i, e := range entries {
		vt.sortedLines[i] = e.line
	}
	return true
}

func (vt *VirtualTable) extractCol(raw string, col int) string {
	cells := vt.parseLineCells(raw)
	if col >= 0 && col < len(cells) {
		return cells[col]
	}
	return ""
}

func (vt *VirtualTable) parseLineCells(raw string) []string {
	if vt.IsNDJSON {
		return ParseNDJSONLine(raw, vt.Headers)
	}
	rec, _ := ParseCSVLine(raw, vt.Delimiter)
	if len(rec) < len(vt.Headers) {
		padded := make([]string, len(vt.Headers))
		copy(padded, rec)
		return padded
	}
	return rec
}

// Window returns up to count materialized rows starting at 0-based active position startRow.
func (vt *VirtualTable) Window(startRow, count int) ([]VirtualRow, error) {
	if vt == nil || count <= 0 {
		return nil, nil
	}
	active := vt.ActiveRows()
	if startRow < 0 {
		startRow = 0
	}
	if startRow >= active {
		return nil, nil
	}
	count = min(count, active-startRow)
	if vt.winStart == startRow && vt.winCount == count && vt.winTotal == vt.rawTotalLines &&
		vt.winFilter == vt.filter && vt.winSortC == vt.sortCol && vt.winSortA == vt.sortAsc {
		return vt.winRows, nil
	}

	rows := make([]VirtualRow, 0, count)
	if vt.sortedLines == nil && vt.filter == "" {
		firstLine := vt.firstDataLine + startRow
		lines, _, err := vt.window(firstLine, count)
		if err != nil {
			return nil, err
		}
		for i, raw := range lines {
			srcLine := firstLine + i
			rows = append(rows, VirtualRow{
				RowIndex:   srcLine - vt.firstDataLine,
				SourceLine: srcLine,
				Cells:      vt.parseLineCells(raw),
			})
		}
	} else {
		lineList := vt.filteredLines
		if vt.sortedLines != nil {
			lineList = vt.sortedLines
		}
		for i := 0; i < count && startRow+i < len(lineList); i++ {
			srcLine := lineList[startRow+i]
			lines, _, err := vt.window(srcLine, 1)
			if err != nil {
				return nil, err
			}
			raw := ""
			if len(lines) > 0 {
				raw = lines[0]
			}
			rows = append(rows, VirtualRow{
				RowIndex:   max(0, srcLine-vt.firstDataLine),
				SourceLine: srcLine,
				Cells:      vt.parseLineCells(raw),
			})
		}
	}

	vt.winStart = startRow
	vt.winCount = count
	vt.winTotal = vt.rawTotalLines
	vt.winFilter = vt.filter
	vt.winSortC = vt.sortCol
	vt.winSortA = vt.sortAsc
	vt.winRows = rows
	return rows, nil
}

// RowAt fetches a single active row by 0-based active index, reusing the cached viewport window when possible.
func (vt *VirtualTable) RowAt(activePos int) (VirtualRow, bool) {
	if vt == nil || activePos < 0 || activePos >= vt.ActiveRows() {
		return VirtualRow{}, false
	}
	if vt.winStart >= 0 && activePos >= vt.winStart && activePos < vt.winStart+len(vt.winRows) {
		return vt.winRows[activePos-vt.winStart], true
	}
	rows, err := vt.Window(activePos, 1)
	if err != nil || len(rows) == 0 {
		return VirtualRow{}, false
	}
	return rows[0], true
}

// ExportSampleTable materializes up to maxRows active rows into a Table for JSON/Markdown/SQL export.
func (vt *VirtualTable) ExportSampleTable(maxRows int) (*Table, bool) {
	if vt == nil || len(vt.Headers) == 0 {
		return &Table{}, false
	}
	if maxRows <= 0 {
		maxRows = MaxVirtualExportRows
	}
	active := vt.ActiveRows()
	take := min(active, maxRows)
	truncated := active > take
	rows, _ := vt.Window(0, take)
	data := make([][]string, len(rows))
	for i, r := range rows {
		data[i] = r.Cells
	}
	return &Table{
		Headers:    append([]string(nil), vt.Headers...),
		Rows:       data,
		Delimiter:  vt.Delimiter,
		LineEnding: "\n",
	}, truncated
}
