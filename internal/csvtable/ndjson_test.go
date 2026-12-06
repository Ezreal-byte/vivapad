package csvtable

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseNDJSONAndStreamColumnStatsHLL(t *testing.T) {
	nd := strings.Join([]string{
		`{"ts":"2026-12-06T08:00:01Z","level":"INFO","latency":12,"meta":{"pod":"a"}}`,
		`{"ts":"2026-12-06T08:00:02Z","level":"ERROR","latency":240,"err":"timeout"}`,
		`{"ts":"2026-12-06T08:00:03Z","level":"INFO","latency":8}`,
	}, "\n")
	if !LooksLikeNDJSON(nd) {
		t.Fatal("expected LooksLikeNDJSON == true")
	}
	tbl, trunc := ParseNDJSON(nd, 0)
	if tbl == nil || trunc || len(tbl.Rows) != 3 || len(tbl.Headers) != 5 {
		t.Fatalf("unexpected NDJSON table: trunc=%v headers=%v rows=%d", trunc, tbl.Headers, len(tbl.Rows))
	}

	var csvBuf strings.Builder
	csvBuf.WriteString("id,service,latency\n")
	for i := 0; i < 200; i++ {
		lat := fmt.Sprintf("%d", (i%50)+1)
		if i%10 == 0 {
			lat = ""
		}
		fmt.Fprintf(&csvBuf, "%d,svc-%d,%s\n", i, i%4, lat)
	}
	stats, err := StreamColumnStats(strings.NewReader(csvBuf.String()), ',')
	if err != nil {
		t.Fatalf("StreamColumnStats: %v", err)
	}
	if len(stats) != 3 {
		t.Fatalf("len(stats) = %d, want 3", len(stats))
	}
	if stats[0].Count != 200 || stats[0].ApproxDistinct < 170 || stats[0].ApproxDistinct > 230 {
		t.Fatalf("id HLL distinct out of range: %+v", stats[0])
	}
	if stats[1].ApproxDistinct < 3 || stats[1].ApproxDistinct > 6 {
		t.Fatalf("service HLL distinct out of range: %+v", stats[1])
	}
	if stats[2].NonEmpty != 180 || stats[2].NullRate < 0.09 || stats[2].NullRate > 0.11 {
		t.Fatalf("latency null rate wrong: %+v", stats[2])
	}
	md := FormatStreamStatsMarkdown(stats)
	if !strings.Contains(md, "Approx") && !strings.Contains(md, "HLL") {
		t.Fatalf("unexpected markdown:\n%s", md)
	}
}
