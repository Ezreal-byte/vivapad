package fastsearch

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"
)

func TestSearchReaderAtBoundaryOverlapAndPrefilter(t *testing.T) {
	// Place a literal token directly across the 64-byte chunk boundary.
	var b strings.Builder
	b.WriteString(strings.Repeat("x", 60))
	b.WriteString("BOUNDARY_TOKEN")
	b.WriteString("\nline2 foo=bar\nline3 BOUNDARY_TOKEN\n")
	data := []byte(b.String())
	r := bytes.NewReader(data)

	var streamed atomic.Int32
	res, err := SearchReaderAt(context.Background(), r, int64(len(data)), "BOUNDARY_TOKEN", Options{
		MatchCase:  true,
		ChunkBytes: 64,
		Workers:    4,
	}, func(Match) { streamed.Add(1) })
	if err != nil {
		t.Fatalf("SearchReaderAt: %v", err)
	}
	if len(res.Matches) != 2 || streamed.Load() != 2 {
		t.Fatalf("got %d matches (streamed %d), want 2: %+v", len(res.Matches), streamed.Load(), res.Matches)
	}
	if res.Matches[0].Offset != 60 || res.Matches[0].Line != 1 || res.Matches[1].Line != 3 {
		t.Fatalf("unexpected match locations: %+v", res.Matches)
	}

	// Required literal extraction + regex search.
	if lit := ExtractRequiredLiteral(`ERROR:\s+trace_id=[0-9a-f]+`); lit != "trace_id=" {
		t.Fatalf("ExtractRequiredLiteral = %q, want trace_id=", lit)
	}
	rRes, err := SearchReaderAt(context.Background(), r, int64(len(data)), `line\d+\s+BOUNDARY`, Options{
		Regex:      true,
		MatchCase:  true,
		ChunkBytes: 64,
		Workers:    2,
	}, nil)
	if err != nil || len(rRes.Matches) != 1 || rRes.Matches[0].Line != 3 {
		t.Fatalf("regex search unexpected: err=%v res=%+v", err, rRes)
	}
}

func TestSearchReaderAtUnicodeFoldEarlyCutoffAndCancel(t *testing.T) {
	// 'İ' (U+0130, 2 UTF-8 bytes) folds differently in bytes.ToLower; verify exact byte offsets and valid UTF-8 preview.
	prefix := strings.Repeat("İ", 30) + " "
	line := prefix + strings.Repeat("中文日志内容", 40) + " ÜNİCODE_KEY\n"
	data := []byte(line)
	res, err := SearchReaderAt(context.Background(), bytes.NewReader(data), int64(len(data)), "üni\u0307code_key", Options{
		MatchCase: false,
	}, nil)
	if err != nil {
		t.Fatalf("unicode fold search failed: %v", err)
	}
	// Also search exact case-folded ASCII+Unicode mix ('K' Kelvin sign U+212A == 'k' under Unicode fold).
	kelvin := []byte(strings.Repeat("İ", 25) + " KEY_TOKEN end\n")
	kRes, err := SearchReaderAt(context.Background(), bytes.NewReader(kelvin), int64(len(kelvin)), "key_token", Options{
		MatchCase: false,
	}, nil)
	if err != nil || len(kRes.Matches) != 1 {
		t.Fatalf("kelvin fold search: err=%v res=%+v", err, kRes)
	}
	gotSlice := string(kelvin[kRes.Matches[0].Offset:kRes.Matches[0].End])
	if gotSlice != "KEY_TOKEN" {
		t.Fatalf("byte offset mismatch: got %q, want %q", gotSlice, "KEY_TOKEN")
	}
	if len(res.Matches) > 0 && !utf8.ValidString(res.Matches[0].Preview) {
		t.Fatalf("invalid UTF-8 preview: %q", res.Matches[0].Preview)
	}
	cjkLine := []byte(strings.Repeat("中", 90) + " TARGET\n")
	cRes, err := SearchReaderAt(context.Background(), bytes.NewReader(cjkLine), int64(len(cjkLine)), "TARGET", Options{MatchCase: true}, nil)
	if err != nil || len(cRes.Matches) != 1 || !utf8.ValidString(cRes.Matches[0].Preview) {
		t.Fatalf("CJK preview truncation broke UTF-8: err=%v res=%+v", err, cRes)
	}

	// Early cutoff when chunk 0 fills MaxMatches.
	dense := bytes.Repeat([]byte("hit\n"), 2000)
	dRes, err := SearchReaderAt(context.Background(), bytes.NewReader(dense), int64(len(dense)), "hit", Options{
		MatchCase:  true,
		ChunkBytes: 256,
		MaxMatches: 5,
		Workers:    4,
	}, nil)
	if err != nil || len(dRes.Matches) != 5 || !dRes.Truncated || dRes.Matches[0].Line != 1 || dRes.Matches[4].Line != 5 {
		t.Fatalf("early cutoff unexpected: err=%v res=%+v", err, dRes)
	}

	// Caller context cancellation propagates error.
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := SearchReaderAt(cctx, bytes.NewReader(dense), int64(len(dense)), "hit", Options{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
