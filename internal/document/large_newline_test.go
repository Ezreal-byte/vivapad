package document

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLargeNewlineCachedBase(t *testing.T) {
	for _, tc := range []struct{ value, want string }{
		{"a\r\nb\n", "\r\n"}, {"a\nb\r\n", "\n"}, {"a\rb\r\n", "\r\n"}, {"no endings", "\n"}, {"", "\n"},
		{strings.Repeat("a", 64<<10) + "\r\n", "\n"},
	} {
		t.Run(fmt.Sprintf("%q/%d", tc.want, len(tc.value)), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "base.txt")
			if err := os.WriteFile(path, []byte(tc.value), 0600); err != nil {
				t.Fatal(err)
			}
			doc, err := OpenLarge(path)
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()
			if err = doc.LargeFile().WaitInitialIndex(context.Background()); err != nil {
				t.Fatal(err)
			}
			if err = doc.EnableOverlayEdit(); err != nil {
				t.Fatal(err)
			}
			if got := doc.LargeNewline(); got != tc.want {
				t.Fatalf("%q want %q", got, tc.want)
			}
			if err = doc.Overlay().Insert(0, []byte("changed\n")); err != nil {
				t.Fatal(err)
			}
			if got := doc.LargeNewline(); got != tc.want {
				t.Fatalf("cache changed: %q", got)
			}
			if err = doc.Save(""); err != nil {
				t.Fatal(err)
			}
			if got := doc.LargeNewline(); got != tc.want {
				t.Fatalf("rebase changed cache: %q", got)
			}
			if doc.Editor.String() != "" {
				t.Fatal("Editor polluted")
			}
		})
	}
}
