package syntax

import "testing"

func TestHighlightCSVColumnsAndQuotes(t *testing.T) {
	line := `id,"name, with comma","escaped ""quote""",active`
	runs := HighlightCSV(line, ',', false, nil)
	if len(runs) != 4 {
		t.Fatalf("got %d runs, want 4: %+v", len(runs), runs)
	}
	if got := line[runs[0].Start:runs[0].End]; got != "id" {
		t.Fatalf("col 0 = %q, want id", got)
	}
	if got := line[runs[1].Start:runs[1].End]; got != `"name, with comma"` {
		t.Fatalf("col 1 = %q", got)
	}
	if got := line[runs[2].Start:runs[2].End]; got != `"escaped ""quote"""` {
		t.Fatalf("col 2 = %q", got)
	}
	if got := line[runs[3].Start:runs[3].End]; got != "active" {
		t.Fatalf("col 3 = %q", got)
	}
	if runs[0].Color == runs[1].Color || runs[1].Color == runs[2].Color {
		t.Fatalf("expected adjacent columns to have distinct colors: %+v", runs)
	}

	var h Highlighter
	tsvRuns := h.Highlight(".tsv:rainbow-dark", "a\tb\tc", nil)
	if len(tsvRuns) != 3 {
		t.Fatalf("tsv runs = %d, want 3", len(tsvRuns))
	}
}
