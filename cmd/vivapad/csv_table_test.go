package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
)

func TestCSVTableModeSortFilterStatsAndExport(t *testing.T) {
	state, driver := startDriver(t)
	doc := state.space.Current()
	doc.Name = "scores.csv"
	doc.Editor.Insert("name,score\nBob,80\nAlice,95\nCarol,85\n")
	state.languages[doc] = ".csv"

	state.command(csvTableCommand)
	if !state.isCSVTableActive(doc) {
		t.Fatal("expected CSV table view active")
	}
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	// Click column header 1 ("score") to sort ascending, then click again for descending.
	clickID(t, driver, csvColScope.At(1))
	st := state.csvTables[doc]
	if st.sortCol != 1 || !st.sortAsc || st.selectedCol != 1 {
		t.Fatalf("sort state after 1st click = %+v", st)
	}
	if got := st.table.Rows[st.filtered[0]][0]; got != "Bob" {
		t.Fatalf("first sorted row asc = %q, want Bob", got)
	}
	clickID(t, driver, csvColScope.At(1))
	if st.sortAsc || st.table.Rows[st.filtered[0]][0] != "Alice" {
		t.Fatalf("first sorted row desc unexpected: asc=%t first=%q", st.sortAsc, st.table.Rows[st.filtered[0]][0])
	}

	// Click Export Markdown and verify a new tab is opened with formatted Markdown table.
	clickID(t, driver, csvExportMDID)
	if len(state.space.Documents) != 2 {
		t.Fatalf("expected exported document tab, docs=%d", len(state.space.Documents))
	}
	exported := state.space.Current().Editor.String()
	if !strings.Contains(exported, "| name | score |") || !strings.Contains(exported, "| Alice | 95 |") {
		t.Fatalf("exported Markdown unexpected: %q", exported)
	}
}

func TestCSVTableCellEditFormulaBarAndUndo(t *testing.T) {
	state, driver := startDriver(t)
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	doc.Name = "team.csv"
	doc.Editor.Insert("name,role\nAlice,dev\nBob,qa\n")
	doc.Editor.ClearHistory()
	state.languages[doc] = ".csv"

	state.command(csvTableCommand)
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	// Click cell R1 C2 ("dev") -> index = 0*2 + 1 = 1
	clickID(t, driver, csvCellScope.At(1))
	st := state.csvTables[doc]
	if st.editRow != 0 || st.editCol != 1 || st.cellEditor.String() != "dev" {
		t.Fatalf("selected cell state = %+v", st)
	}
	st.cellEditor = text.NewEditor("staff-eng")
	clickID(t, driver, csvCellApplyID)
	if !strings.Contains(doc.Editor.String(), "Alice,staff-eng") {
		t.Fatalf("CSV edit did not update document: %q", doc.Editor.String())
	}

	// Single-step Undo restores original cell value.
	doc.Editor.Undo()
	if !strings.Contains(doc.Editor.String(), "Alice,dev") || strings.Contains(doc.Editor.String(), "staff-eng") {
		t.Fatalf("Undo did not restore original CSV: %q", doc.Editor.String())
	}
}

func TestLargeFileVirtualCSVTableFreezeResizeAndInspector(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.csv")
	var raw strings.Builder
	raw.WriteString("id,service,region,latency_ms,payload\n")
	for i := 1; i <= 500; i++ {
		fmt.Fprintf(&raw, "%d,svc-%d,ap-east-%d,%d,\"{\"\"trace\"\":\"\"t-%d\"\",\"\"ok\"\":true}\"\n", i, i%4, i%3, i*2, i)
	}
	if err := os.WriteFile(path, []byte(raw.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	large, err := document.OpenLarge(path)
	if err != nil {
		t.Fatal(err)
	}
	state, driver := startDriver(t)
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	state.space.Documents = append(state.space.Documents, large)
	state.space.Select(len(state.space.Documents) - 1)
	state.showInActivePane(large)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !large.LargeProgress().Done {
		_ = driver.Pump()
		time.Sleep(5 * time.Millisecond)
	}

	state.command(csvTableCommand)
	if !state.isCSVTableActive(large) {
		t.Fatal("expected CSV Table View to activate on LargeFile CSV")
	}
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	st := state.csvTables[large]
	if st == nil || !st.isVirtual() || st.totalRowCount() != 500 {
		t.Fatalf("expected virtual table with 500 rows, got st=%+v total=%d", st, st.totalRowCount())
	}

	// Toggle Freeze First Column & Record Inspector drawer.
	clickID(t, driver, csvFreezeColID)
	clickID(t, driver, csvInspectorToggleID)
	if !st.freezeFirstCol || !st.inspectorOpen {
		t.Fatalf("expected freezeFirstCol and inspectorOpen true, got freeze=%t inspector=%t", st.freezeFirstCol, st.inspectorOpen)
	}

	// Drag column 0 resize divider wider by +60px.
	var resBounds gfx.Rect
	foundResize := false
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID == csvColResizeScope.At(0) {
			resBounds = hit.Bounds
			foundResize = true
			break
		}
	}
	if !foundResize {
		t.Fatal("missing column 0 resize handle")
	}
	cx := resBounds.X + resBounds.Width/2
	cy := resBounds.Y + resBounds.Height/2
	beforeW := st.renderedWidths[0]
	if err := driver.Press(cx, cy, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(cx+60, cy); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(cx+60, cy, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if st.colWidths[0] < beforeW+50 {
		t.Fatalf("expected resized col 0 width >= %v, got %v", beforeW+50, st.colWidths[0])
	}

	// Verify nested JSON field formatting helper produces pretty JSON.
	lines, pretty, isJSON := formatInspectorFieldPreview(`{"trace":"t-1","ok":true}`)
	if !isJSON || len(lines) < 3 || !strings.Contains(pretty, "\n  \"trace\": \"t-1\"") {
		t.Fatalf("expected pretty JSON inspector preview, got isJSON=%t lines=%v pretty=%q", isJSON, lines, pretty)
	}
}
