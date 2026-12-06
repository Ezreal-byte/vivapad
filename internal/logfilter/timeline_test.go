package logfilter

import (
	"bytes"
	"strings"
	"testing"
)

func TestExtendedTimestampsTimelineAndRuleSets(t *testing.T) {
	sample := strings.Join([]string{
		`10.0.0.1 - - [06/Dec/2026:08:00:01 +0800] "GET /api/orders HTTP/1.1" 200 512`,
		`{"ts":"2026-12-06T08:00:02Z","level":"ERROR","msg":"db pool exhausted"}`,
		`2026-12-06 08:00:03,450 WARN retry attempt=2`,
		`Dec  6 08:00:04 prod-node kernel: INFO recovered`,
	}, "\n")
	for i, line := range strings.Split(sample, "\n") {
		if _, ok := ExtractTimestampExtended(line); !ok {
			t.Fatalf("line %d timestamp not detected: %s", i, line)
		}
	}
	tl := BuildTimelineString(sample, 4)
	if !tl.HasTime || tl.MaxCount == 0 {
		t.Fatalf("expected populated timeline: %+v", tl)
	}
	totalErr := 0
	for _, b := range tl.Buckets {
		totalErr += b.Error
	}
	if totalErr != 1 {
		t.Fatalf("totalErr = %d, want 1", totalErr)
	}
	tlR := BuildTimelineReaderAt(bytes.NewReader([]byte(sample)), int64(len(sample)), 4)
	if tlR.MaxCount == 0 {
		t.Fatalf("expected reader timeline counts > 0")
	}

	rs := BuiltinRuleSets()[0]
	raw, err := ExportRuleSetJSON(rs)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ImportRuleSetJSON(raw)
	if err != nil || len(parsed) != 1 || parsed[0].Name != rs.Name {
		t.Fatalf("round-trip failed: err=%v parsed=%+v", err, parsed)
	}
}
