package largefile

import (
	"context"
	"errors"
	"os"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRegexAnchorsUseWholeFileBoundaries(t *testing.T) {
	for _, source := range []string{"foo\r\nfoo\nfoo", "foo\r\nfoo\nfoo\n"} {
		path := fixture(t, source)
		file, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, test := range []struct {
			query string
			lines []int
		}{
			{`^foo`, []int{1}},
			{`\Afoo`, []int{1}},
			{`foo$`, []int{3}},
			{`foo\z`, []int{3}},
			{`(?m:^foo$)`, []int{1, 2, 3}},
		} {
			if strings.HasSuffix(source, "\n") && (test.query == `foo$` || test.query == `foo\z`) {
				test.lines = nil
			}
			result, err := file.Search(context.Background(), test.query, SearchOptions{Regex: true}, MaxMatches)
			if err != nil || len(result.Matches) != len(test.lines) {
				t.Fatalf("%q in %q: %+v, %v", test.query, source, result.Matches, err)
			}
			for index, hit := range result.Matches {
				if hit.Line != test.lines[index] {
					t.Fatalf("%q in %q hit %d: %+v", test.query, source, index, hit)
				}
			}
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestZeroWidthAnchorsUseWholeFileBoundaries(t *testing.T) {
	for _, source := range []string{"foo\r\nbar", "foo\r\nbar\n", strings.Repeat("a", pageSize+1) + "\nbar"} {
		path := fixture(t, source)
		file, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, test := range []struct {
			query  string
			offset int64
		}{
			{`^`, 0},
			{`\A`, 0},
			{`$`, int64(len(source))},
			{`\z`, int64(len(source))},
		} {
			var raw []Match
			err := file.scanMatchesWithGroups(context.Background(), test.query, SearchOptions{Regex: true}, false, func(hit Match, _ []int, _ int64) bool {
				raw = append(raw, hit)
				return true
			})
			if err != nil || len(raw) != 1 || raw[0].Offset != test.offset || raw[0].End != test.offset {
				t.Fatalf("raw anchor %q in %d bytes: %+v, %v", test.query, len(source), raw, err)
			}
			result, err := file.Search(context.Background(), test.query, SearchOptions{Regex: true}, MaxMatches)
			if err != nil || len(result.Matches) != 0 {
				t.Fatalf("zero-width search should match ordinary documents: %+v, %v", result, err)
			}
			if hit, found, err := file.Find(context.Background(), test.query, SearchOptions{Regex: true}, 0, false); err != nil || found {
				t.Fatalf("zero-width find should be ignored: %+v, %t, %v", hit, found, err)
			}
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRegexAnchorsOnLongLinesAndReplacement(t *testing.T) {
	long := strings.Repeat("x", pageSize+23)
	path := fixture(t, long, "\n", long)
	file, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		query string
		lines []int
	}{
		{`^x`, []int{1}},
		{`\Ax`, []int{1}},
		{`x$`, []int{2}},
		{`x\z`, []int{2}},
		{`(?m:^x)`, []int{1, 2}},
		{`(?m:x$)`, []int{1, 2}},
	} {
		result, err := file.Search(context.Background(), test.query, SearchOptions{Regex: true}, MaxMatches)
		if err != nil || len(result.Matches) != len(test.lines) {
			t.Fatalf("%q in long lines: %+v, %v", test.query, result.Matches, err)
		}
		for index, hit := range result.Matches {
			if hit.Line != test.lines[index] {
				t.Fatalf("%q hit %d: %+v", test.query, index, hit)
			}
		}
	}
	count, err := file.ReplaceAll(context.Background(), `^x`, `Y`, SearchOptions{Regex: true})
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err != nil || count != 1 {
		t.Fatalf("long line replacement count = %d, %v", count, err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "Y"+long[1:]+"\n"+long {
		t.Fatalf("long line replacement changed an unexpected line: %v", err)
	}
}

func TestRegexAnchorsWithCapturesAcrossShortAndLongLines(t *testing.T) {
	long := "x" + strings.Repeat("a", pageSize+7)
	path := fixture(t, "x\r\n", long)
	file, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	count, err := file.ReplaceAll(context.Background(), `\A(z)|(?m:^(?<letter>x))`, `<${letter}>`, SearchOptions{Regex: true})
	if closeErr := file.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil || count != 2 {
		t.Fatalf("anchored capture replacement = %d, %v", count, err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "<x>\r\n<x>"+long[1:] {
		t.Fatalf("anchored capture output = %q, %v", string(got[:min(20, len(got))]), err)
	}
}

func TestFindPreviousSkipsMatchContainingCaret(t *testing.T) {
	path := fixture(t, "alpha alpha\n")
	file, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	hit, found, err := file.Find(context.Background(), "alpha", SearchOptions{}, 8, true)
	if err != nil || !found || hit.Offset != 0 {
		t.Fatalf("previous from inside second match = %+v, %t, %v", hit, found, err)
	}
}

func TestShortLineSearchStopsBeforeEnumeratingEveryCapture(t *testing.T) {
	path := fixture(t, strings.Repeat("a", pageSize))
	file, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	indexed(t, file)
	query := strings.Repeat("(z)?", 32) + "a"
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	result, err := file.Search(context.Background(), query, SearchOptions{Regex: true}, 1)
	runtime.ReadMemStats(&after)
	if err != nil || len(result.Matches) != 1 || !result.Truncated {
		t.Fatalf("bounded results = %+v, %v", result, err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 16<<20 {
		t.Fatalf("first short-line match allocated %.1f MiB before the limit", float64(allocated)/(1<<20))
	} else {
		t.Logf("first short-line match allocated %.2f MiB", float64(allocated)/(1<<20))
	}
}

func TestFindDenseLongLineWrapUsesBoundedAllocations(t *testing.T) {
	path := fixture(t, strings.Repeat("a", 1<<20))
	file, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	indexed(t, file)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	hit, found, err := file.Find(ctx, "a", SearchOptions{}, 0, true)
	runtime.ReadMemStats(&after)
	if err != nil || !found || hit.Offset != (1<<20)-1 || hit.Column != 1<<20 {
		t.Fatalf("dense previous = %+v found=%t err=%v", hit, found, err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 16<<20 {
		t.Fatalf("dense previous allocated %.1f MiB in %s", float64(allocated)/(1<<20), time.Since(start))
	}
	t.Logf("dense previous: %s, %.2f MiB allocated", time.Since(start), float64(after.TotalAlloc-before.TotalAlloc)/(1<<20))
}

func TestFindDenseShortLinesWrapUsesBoundedAllocations(t *testing.T) {
	source := strings.Repeat(strings.Repeat("a", pageSize-1)+"\n", 8)
	file, err := Open(fixture(t, source))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	indexed(t, file)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	hit, found, err := file.Find(ctx, "a", SearchOptions{}, 0, true)
	runtime.ReadMemStats(&after)
	if err != nil || !found || hit.Offset != int64(len(source)-2) || hit.Column != pageSize-1 {
		t.Fatalf("dense short-line previous = %+v found=%t err=%v", hit, found, err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 16<<20 {
		t.Fatalf("dense short-line previous allocated %.1f MiB in %s", float64(allocated)/(1<<20), time.Since(start))
	}
	t.Logf("dense short-line previous: %s, %.2f MiB allocated", time.Since(start), float64(after.TotalAlloc-before.TotalAlloc)/(1<<20))
}

func TestShortASCIILiteralPreservesPreviewCaseAndWordRules(t *testing.T) {
	file, err := Open(fixture(t, "xAbC AbC abcx abc\n"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	result, err := file.Search(context.Background(), "abc", SearchOptions{WholeWord: true}, MaxMatches)
	if err != nil || len(result.Matches) != 2 || result.Matches[0].Column != 6 || result.Matches[1].Column != 15 ||
		!strings.Contains(result.Matches[0].Preview, "AbC") {
		t.Fatalf("short ASCII preview/word matches = %+v, %v", result, err)
	}
}

func TestFindManyTinyASCIILinesReusesSearchBuffers(t *testing.T) {
	const lines = 1 << 16
	file, err := Open(fixture(t, strings.Repeat("a\n", lines)))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	indexed(t, file)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	hit, found, err := file.Find(context.Background(), "a", SearchOptions{}, 0, true)
	runtime.ReadMemStats(&after)
	if err != nil || !found || hit.Line != lines || hit.Column != 1 {
		t.Fatalf("tiny-line wrap = %+v found=%t err=%v", hit, found, err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 8<<20 {
		t.Fatalf("many tiny lines allocated %.1f MiB", float64(allocated)/(1<<20))
	}
}

func TestLongASCIILiteralPreservesPageBoundaryAndWordRules(t *testing.T) {
	prefix := strings.Repeat("X", pageSize-1)
	path := fixture(t, prefix, "AbC! abc\n")
	file, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	first, found, err := file.Find(context.Background(), "abc", SearchOptions{}, 0, false)
	if err != nil || !found || first.Offset != int64(len(prefix)) || first.Column != len(prefix)+1 {
		t.Fatalf("cross-page case-folded hit = %+v, %t, %v", first, found, err)
	}
	last, found, err := file.Find(context.Background(), "abc", SearchOptions{WholeWord: true}, 0, true)
	if err != nil || !found || last.Offset != int64(len(prefix)+len("AbC! ")) || last.Column != len(prefix)+len("AbC! ")+1 {
		t.Fatalf("whole-word wrap = %+v, %t, %v", last, found, err)
	}
	results, err := file.Search(context.Background(), "abc", SearchOptions{MatchCase: true}, MaxMatches)
	if err != nil || len(results.Matches) != 1 || results.Matches[0].Offset != last.Offset || results.Matches[0].Preview == "" {
		t.Fatalf("case-sensitive preview = %+v, %v", results, err)
	}
}

func TestLongASCIILiteralDoesNotOverlapAcrossPages(t *testing.T) {
	source := strings.Repeat("a", pageSize+11)
	file, err := Open(fixture(t, source))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	hit, found, err := file.Find(context.Background(), "aaa", SearchOptions{}, 0, true)
	want := int64((len(source)/3 - 1) * 3)
	if err != nil || !found || hit.Offset != want || hit.Column != int(want)+1 {
		t.Fatalf("non-overlapping wrap = %+v, %t, %v, want offset %d", hit, found, err, want)
	}
}

func TestLongLiteralUnicodeFallbackAndCancellation(t *testing.T) {
	if !regexp.MustCompile(`(?i:k)`).MatchString("K") {
		t.Fatal("Unicode fold fixture unsupported")
	}
	prefix := strings.Repeat("a", pageSize+1)
	file, err := Open(fixture(t, prefix, "K xyz"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	hit, found, err := file.Find(context.Background(), "k", SearchOptions{}, 0, false)
	if err != nil || !found || hit.Offset != int64(len(prefix)) || hit.Column != len(prefix)+1 {
		t.Fatalf("Unicode case-folded hit = %+v, %t, %v", hit, found, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	err = file.scanMatchesWithGroups(ctx, "a", SearchOptions{}, false, func(Match, []int, int64) bool {
		cancel()
		return true
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ASCII fast scan ignored cancellation: %v", err)
	}
}
