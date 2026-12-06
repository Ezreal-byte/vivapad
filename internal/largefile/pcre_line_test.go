package largefile

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsLineScopedPCRE(t *testing.T) {
	for _, ok := range []string{
		`foo(?=bar)`, `foo(?=success)`, `bar(?!skip)`, `(?<status>\d+)`, `(?<=status=)\w+`,
		`(\w+)-\1`, `(?i)error`, `(?-s)foo.bar`, `(?im:warn)`,
	} {
		if !IsLineScopedPCRE(ok) {
			t.Fatalf("expected %q to be line-scoped", ok)
		}
	}
	for _, bad := range []string{`foo\nbar`, `a\rb`, "literal\nnewline", `foo\x0abar`, `foo\u000abar`, `(?s)foo.*bar`, `(?is:foo.*bar)`, `[\s\S]+`, `foo\Rbar`} {
		if IsLineScopedPCRE(bad) {
			t.Fatalf("expected %q NOT to be line-scoped", bad)
		}
	}
}

func TestSearchLinePCRELookaroundAndBackrefAcrossChunks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big.log")
	var b strings.Builder
	// Generate > 1.2 MiB so multiple chunks execute in parallel.
	filler := "2026-12-06T08:00:00Z INFO normal=ok payload=0123456789abcdef0123456789abcdef\n"
	b.WriteString("2026-12-06T08:00:00Z ERROR user=alice token=foo-foo ok\n")
	for b.Len() < 1_300_000 {
		b.WriteString(filler)
	}
	b.WriteString("2026-12-06T08:59:59Z ERROR user=bob token=bar-bar ok\n")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	lf, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lf.Close()

	// Positive lookbehind + backreference (true PCRE syntax rejected by RE2).
	res, err := lf.SearchLinePCRE(context.Background(), `(?<=token=)(\w+)-\1`, SearchOptions{Regex: true, MatchCase: true}, 10)
	if err != nil {
		t.Fatalf("SearchLinePCRE: %v", err)
	}
	if len(res.Matches) != 2 {
		t.Fatalf("got %d matches, want 2: %+v", len(res.Matches), res.Matches)
	}
	if res.Matches[0].Line != 1 || res.Matches[1].Line <= 10000 {
		t.Fatalf("unexpected line numbers: %+v", res.Matches)
	}

	// Multiline PCRE rejected cleanly without leaking input text.
	if _, err := lf.SearchLinePCRE(context.Background(), `(?s)alice.*bob`, SearchOptions{Regex: true}, 10); !errors.Is(err, ErrPCREMultilineUnsupported) {
		t.Fatalf("expected ErrPCREMultilineUnsupported, got %v", err)
	}

	// Cancelled caller context must return context.Canceled rather than partial nil-error results.
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := lf.SearchLinePCRE(cctx, `(?<=user=)\w+`, SearchOptions{Regex: true}, 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
