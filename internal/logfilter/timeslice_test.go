package logfilter

import (
	"context"
	"strings"
	"testing"
)

func TestDetectTimeRangeAndSlicePreservesStackTraces(t *testing.T) {
	sample := strings.Join([]string{
		"2026-12-05 14:00:01.100 INFO boot sequence started",
		"2026-12-05 14:05:12.450 WARN cache miss key=user:42",
		"2026-12-05 14:06:30.002 ERROR database timeout",
		"\tat service.OrderRepo.Query(OrderRepo.go:88)",
		"\tat service.Handler.ServeHTTP(Handler.go:41)",
		"2026-12-05 14:12:00.000 INFO recovery complete",
	}, "\n")

	bounds, ok := DetectTimeRangeString(sample)
	if !ok || !bounds.HasDate {
		t.Fatalf("DetectTimeRangeString failed: %+v, %v", bounds, ok)
	}
	if got := bounds.FormatEndpoint(bounds.First); got != "2026-12-05 14:00:01" {
		t.Fatalf("First = %q", got)
	}
	if got := bounds.FormatEndpoint(bounds.Last); got != "2026-12-05 14:12:00" {
		t.Fatalf("Last = %q", got)
	}

	from, err := ParseUserTimestamp("14:05", bounds.First)
	if err != nil {
		t.Fatal(err)
	}
	to, err := ParseUserTimestamp("14:07:00", bounds.First)
	if err != nil {
		t.Fatal(err)
	}

	res, err := SliceTimeWindow(context.Background(), strings.NewReader(sample), TimeSliceOptions{
		From:      from,
		To:        to,
		Reference: bounds.First,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.MatchedEntries != 2 || res.KeptLines != 4 {
		t.Fatalf("unexpected slice counts: %+v\ntext:\n%s", res, res.Text)
	}
	if !strings.Contains(res.Text, "OrderRepo.go:88") || strings.Contains(res.Text, "recovery complete") {
		t.Fatalf("stack trace continuation or boundary mismatch:\n%s", res.Text)
	}
}

func TestSliceTimeWindowRespectsTimezoneReference(t *testing.T) {
	sample := strings.Join([]string{
		`{"ts":"2026-12-05T21:10:00+08:00","level":"INFO","msg":"before"}`,
		`{"ts":"2026-12-05T21:15:30+08:00","level":"ERROR","msg":"target"}`,
		`{"ts":"2026-12-05T21:20:00+08:00","level":"INFO","msg":"after"}`,
	}, "\n")
	bounds, ok := DetectTimeRangeString(sample)
	if !ok {
		t.Fatal("expected bounds")
	}
	from, err := ParseUserTimestamp("2026-12-05 21:14:00", bounds.First)
	if err != nil {
		t.Fatal(err)
	}
	to, err := ParseUserTimestamp("2026-12-05 21:16:00", bounds.First)
	if err != nil {
		t.Fatal(err)
	}
	res, err := SliceTimeWindow(context.Background(), strings.NewReader(sample), TimeSliceOptions{
		From:      from,
		To:        to,
		Reference: bounds.First,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.KeptLines != 1 || !strings.Contains(res.Text, `"target"`) {
		t.Fatalf("got %+v: %q", res, res.Text)
	}
}
