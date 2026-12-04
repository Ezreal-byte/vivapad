package largefile

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestOverlayFindAndSearchIncludesUnsavedEdits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.log")
	if err := os.WriteFile(path, []byte("alpha one\nbeta two\ngamma three\n"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	o := NewOverlay(f)
	if err := o.EnableLineIndex(); err != nil {
		t.Fatal(err)
	}
	// Replace "beta" at offset 10..14 with unsaved "needle_token".
	if err := o.Replace(10, 14, []byte("needle_token")); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	res, err := o.Search(ctx, "needle_token", SearchOptions{}, MaxMatches)
	if err != nil {
		t.Fatalf("Overlay Search error: %v", err)
	}
	if len(res.Matches) != 1 || res.Matches[0].Line != 2 || res.Matches[0].Offset != 10 {
		t.Fatalf("unexpected overlay search matches: %+v", res.Matches)
	}

	// Verify old deleted word "beta" is no longer found, while "gamma" still is at shifted offset.
	if _, found, err := o.Find(ctx, "beta", SearchOptions{}, 0, false); err != nil || found {
		t.Fatalf("deleted token still matched: found=%t err=%v", found, err)
	}
	hit, found, err := o.Find(ctx, "gamma", SearchOptions{}, 0, false)
	if err != nil || !found || hit.Line != 3 {
		t.Fatalf("Find gamma = %+v, found=%t, err=%v", hit, found, err)
	}
}
