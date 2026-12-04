package logfilter

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectLevelAndFileNames(t *testing.T) {
	cases := []struct {
		line string
		want Level
	}{
		{"2026-12-04 [ERROR] connection refused", LevelError},
		{`{"ts":1,"level":"warn","msg":"retrying"}`, LevelWarn},
		{"ts=1 level=info worker started", LevelInfo},
		{"2026-12-04 DEBUG cache miss", LevelDebug},
		{"[ERR] failed to bind port", LevelError},
		{"INFO initializing errorHandler with information", LevelInfo},
		{"plain text error_count=0", LevelNone},
		{"ordinary log line", LevelNone},
	}
	for _, tc := range cases {
		if got := DetectLevel(tc.line); got != tc.want {
			t.Errorf("DetectLevel(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
	if !IsLogFileName("gateway.log") || !IsLogFileName("catalina.out") || IsLogFileName("notes.txt") {
		t.Fatal("unexpected IsLogFileName classification")
	}
}

func TestFilterModesTruncationAndCancel(t *testing.T) {
	input := "2026 INFO startup\r\n2026 WARN slow query\r\n2026 ERROR boom\n2026 debug trace\n"

	res, err := FilterString(context.Background(), input, Options{Pattern: "error"})
	if err != nil || len(res.Matches) != 1 || res.Matches[0].Line != 3 || res.Matches[0].Level != LevelError {
		t.Fatalf("case-insensitive include: res=%+v err=%v", res, err)
	}

	// Empty pattern error
	if _, err := FilterString(context.Background(), input, Options{}); err == nil {
		t.Fatal("expected empty pattern error")
	}

	// Case-sensitive miss vs Invert exclude
	resCase, err := FilterString(context.Background(), input, Options{Pattern: "error", MatchCase: true})
	if err != nil || len(resCase.Matches) != 0 {
		t.Fatalf("case-sensitive should miss lowercase error: %+v %v", resCase, err)
	}
	resInvert, err := FilterString(context.Background(), input, Options{Pattern: "WARN|DEBUG", Regex: true, Invert: true})
	if err != nil || len(resInvert.Matches) != 2 || resInvert.Matches[0].Line != 1 || resInvert.Matches[1].Line != 3 {
		t.Fatalf("invert regex failed: %+v %v", resInvert, err)
	}

	// Truncation
	many := strings.Repeat("INFO line\n", 15)
	resTrunc, err := FilterString(context.Background(), many, Options{Pattern: "INFO", MaxLines: 5})
	if err != nil || !resTrunc.Truncated || len(resTrunc.Matches) != 5 {
		t.Fatalf("expected truncated at 5: %+v %v", resTrunc, err)
	}

	// Canceled context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := FilterString(ctx, many, Options{Pattern: "INFO"}); err == nil {
		t.Fatal("expected canceled context error")
	}

	// File and ReadAt + FormatLines + UTF-8 clipping
	longUTF8 := "ERROR " + strings.Repeat("汉", 1000) + "\n"
	path := filepath.Join(t.TempDir(), "app.log")
	if err := os.WriteFile(path, []byte(longUTF8), 0600); err != nil {
		t.Fatal(err)
	}
	resFile, err := FilterFilePath(context.Background(), path, Options{Pattern: "ERROR"})
	if err != nil || len(resFile.Matches) != 1 || len(resFile.Matches[0].Text) > maxPreviewBytes {
		t.Fatalf("file filter failed: %+v %v", resFile, err)
	}
	resReaderAt, err := FilterReadAt(context.Background(), strings.NewReader("INFO ok\n"), 8, Options{Pattern: "INFO"})
	if err != nil || FormatLines(resReaderAt.Matches, true) != "L1: INFO ok" || FormatLines(resReaderAt.Matches, false) != "INFO ok" {
		t.Fatalf("FormatLines / ReaderAt failed: %+v %v", resReaderAt, err)
	}
}
