package document

import (
	"errors"
	"testing"

	"vivapad/internal/regexengine"
)

func TestUnsupportedSearchPreservesTypedErrorAndDocument(t *testing.T) {
	doc := New("test")
	doc.Editor.Insert("aaa")
	for _, query := range []string{`a\K`, `(?R)`, `a++`} {
		t.Run(query, func(t *testing.T) {
			var unsupported *regexengine.UnsupportedFeatureError
			if matches, err := doc.MatchesWith(query, SearchOptions{Regex: true}); len(matches) != 0 || !errors.As(err, &unsupported) {
				t.Fatalf("MatchesWith = %+v, %v", matches, err)
			}
			if engine, err := doc.SearchEngine(query, SearchOptions{Regex: true}); engine != "" || !errors.As(err, &unsupported) {
				t.Fatalf("SearchEngine = %q, %v", engine, err)
			}
			if count, err := doc.ReplaceAllInSelectionWith(query, "x", SearchOptions{Regex: true}); count != 0 || !errors.As(err, &unsupported) || doc.Editor.String() != "aaa" {
				t.Fatalf("ReplaceAllInSelectionWith = %d, %v", count, err)
			}
		})
	}
}
