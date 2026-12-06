package fastsearch

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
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

func TestSearchDirRespectsGitIgnoreAndSkipsBinary(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*.log\nignored_dir/\n"), 0o600)
	_ = os.MkdirAll(filepath.Join(dir, "ignored_dir"), 0o700)
	_ = os.WriteFile(filepath.Join(dir, "ignored_dir", "secret.txt"), []byte("NEEDLE\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "skip.log"), []byte("NEEDLE\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "bin.dat"), []byte("abc\x00NEEDLE\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "keep.go"), []byte("package p\n// NEEDLE here\n"), 0o600)

	res, err := SearchDir(context.Background(), dir, "NEEDLE", Options{
		MatchCase:     true,
		RespectIgnore: true,
		SkipBinary:    true,
		Workers:       4,
	}, nil)
	if err != nil {
		t.Fatalf("SearchDir: %v", err)
	}
	if len(res.Matches) != 1 || filepath.Base(res.Matches[0].Path) != "keep.go" || res.Matches[0].Line != 2 {
		t.Fatalf("unexpected dir search result: %+v", res)
	}
}
