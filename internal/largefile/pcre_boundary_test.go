package largefile

import (
	"context"
	"testing"
)

func TestLargeSearchRejectsPCRESyntax(t *testing.T) {
	file, err := Open(fixture(t, "aaa\n"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for _, pattern := range []string{`(?=a)a`, `(a)\1`, `a\K`, `(?P>name)`, `a++`} {
		t.Run(pattern, func(t *testing.T) {
			const want = "PCRE syntax is not supported in directory/large-file search; use RE2 syntax"
			found, err := file.Search(context.Background(), pattern, SearchOptions{Regex: true}, 10)
			if err == nil || err.Error() != want || len(found.Matches) != 0 {
				t.Fatalf("Search = %+v, %v", found, err)
			}
			if _, ok, err := file.Find(context.Background(), pattern, SearchOptions{Regex: true}, 0, false); ok || err == nil || err.Error() != want {
				t.Fatalf("Find = %t, %v", ok, err)
			}
			if count, err := file.ReplaceAll(context.Background(), pattern, "changed", SearchOptions{Regex: true}); count != 0 || err == nil || err.Error() != want {
				t.Fatalf("ReplaceAll = %d, %v", count, err)
			}
		})
	}
	if _, err := file.Search(context.Background(), `(?=a)`, SearchOptions{}, 10); err != nil {
		t.Fatalf("literal search rejected: %v", err)
	}
}
