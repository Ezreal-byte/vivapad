package logmerge

import (
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMergeKWayWithGzipAndMultilineStackTrace(t *testing.T) {
	dir := t.TempDir()
	podA := filepath.Join(dir, "pod-a.log")
	podB := filepath.Join(dir, "pod-b.log.gz")

	err := os.WriteFile(podA, []byte(strings.Join([]string{
		"2026-12-06T08:00:01Z INFO start pod-a",
		"2026-12-06T08:00:03Z ERROR panic in handler",
		"  goroutine 1 [running]:",
		"  main.handle()",
		"2026-12-06T08:00:05Z INFO recovered pod-a",
	}, "\n")+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	_, _ = gw.Write([]byte(strings.Join([]string{
		"2026-12-06T08:00:02Z INFO start pod-b",
		"2026-12-06T08:00:04Z WARN retrying upstream",
	}, "\n") + "\n"))
	_ = gw.Close()
	if err := os.WriteFile(podB, gzBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	stats, err := MergeToWriter(context.Background(), []Source{
		{Path: podA},
		{Path: podB},
	}, &out, 0)
	if err != nil {
		t.Fatalf("MergeToWriter: %v", err)
	}
	if stats.EntryCount != 5 || stats.LineCount != 7 || !stats.HasTime {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	wantOrder := []string{
		"start pod-a",
		"start pod-b",
		"panic in handler",
		"│   goroutine 1 [running]:",
		"│   main.handle()",
		"retrying upstream",
		"recovered pod-a",
	}
	if len(lines) != len(wantOrder) {
		t.Fatalf("got %d lines:\n%s", len(lines), out.String())
	}
	for i, w := range wantOrder {
		if !strings.Contains(lines[i], w) {
			t.Fatalf("line %d = %q, want substring %q", i, lines[i], w)
		}
	}
}
