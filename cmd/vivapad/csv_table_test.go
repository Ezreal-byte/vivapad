package main

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/text"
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
