package csvtable

import (
	"strings"
	"testing"
)

func TestParseSortFilterStatsAndExports(t *testing.T) {
	raw := "id,name,score\n2,Bob,85.5\n1,Alice,95.0\n3,Bob,90\n"
	tbl, err := Parse(raw, 0)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	if tbl.Delimiter != ',' || len(tbl.Headers) != 3 || len(tbl.Rows) != 3 {
		t.Fatalf("unexpected table metadata: delim=%q headers=%v rows=%d", tbl.Delimiter, tbl.Headers, len(tbl.Rows))
	}

	filtered := tbl.FilterRows("bob")
	if len(filtered) != 2 {
		t.Fatalf("FilterRows(bob) = %v", filtered)
	}

	all := tbl.FilterRows("")
	tbl.SortRows(all, 2, false)
	if tbl.Rows[all[0]][1] != "Alice" || tbl.Rows[all[2]][1] != "Bob" {
		t.Fatalf("SortRows desc score order unexpected: %v", all)
	}

	st := tbl.ColumnStats(all, 2)
	if st.Count != 3 || st.Distinct != 3 || !st.HasNumeric || st.NumericCount != 3 || st.Sum != 270.5 {
		t.Fatalf("ColumnStats = %+v", st)
	}

	js, err := tbl.ExportJSON(all[:1])
	if err != nil || !strings.Contains(js, `"name": "Alice"`) {
		t.Fatalf("ExportJSON = %q, %v", js, err)
	}
	md := tbl.ExportMarkdown(all[:1])
	if !strings.Contains(md, "| id | name | score |") || !strings.Contains(md, "| 1 | Alice | 95.0 |") {
		t.Fatalf("ExportMarkdown = %q", md)
	}
	sql := tbl.ExportSQL("users", all[:1])
	if !strings.Contains(sql, "INSERT INTO users (id, name, score) VALUES (1, 'Alice', 95.0);") {
		t.Fatalf("ExportSQL = %q", sql)
	}
}
