package searchfiles

import (
	"context"
	"path/filepath"
	"testing"

	"vivapad/internal/document"
)

func TestDirectoryRejectsPCRESyntaxBeforeSearchingOrReplacing(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "test.txt"), []byte("aaa"))
	for _, pattern := range []string{`(?=a)a`, `(a)\1`, `a\K`, `(?R)`, `a++`} {
		t.Run(pattern, func(t *testing.T) {
			found, err := Find(context.Background(), root, pattern, document.SearchOptions{Regex: true}, Options{})
			const want = "PCRE syntax is not supported in directory/large-file search; use RE2 syntax"
			if err == nil || err.Error() != want || len(found.Matches) != 0 || found.FilesSearched != 0 {
				t.Fatalf("Find = %+v, %v", found, err)
			}
			plan, err := PreviewReplace(context.Background(), root, pattern, "x", document.SearchOptions{Regex: true}, Options{})
			if plan != nil || err == nil || err.Error() != want {
				t.Fatalf("PreviewReplace = %+v, %v", plan, err)
			}
			if _, err := Find(context.Background(), root, pattern, document.SearchOptions{}, Options{}); err != nil {
				t.Fatalf("literal search rejected: %v", err)
			}
		})
	}
	// Open documents retain the document engine's PCRE support.
	doc := document.New("test")
	doc.Editor.Insert("aaa")
	if found, err := FindDocument(doc, `(?=a)a`, document.SearchOptions{Regex: true}, 10); err != nil || len(found.Matches) != 3 {
		t.Fatalf("FindDocument = %+v, %v", found, err)
	}
}
