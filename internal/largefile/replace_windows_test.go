//go:build windows

package largefile

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsReplaceAllWithHeldSourceHandle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "held-源𐐷.log")
	if err := os.WriteFile(path, []byte("alpha\r\nalpha\n"), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	count, err := file.ReplaceAll(context.Background(), "alpha", "omega", SearchOptions{})
	if err != nil || count != 2 {
		t.Fatalf("replace open source: count=%d, err=%v", count, err)
	}
	if contents, err := os.ReadFile(path); err != nil || string(contents) != "omega\r\nomega\n" {
		t.Fatalf("replacement path: %q, err=%v", contents, err)
	}
	var original [5]byte
	if _, err := file.handle.ReadAt(original[:], 0); err != nil || string(original[:]) != "alpha" {
		t.Fatalf("open source handle changed unexpectedly: %q, err=%v", original, err)
	}
	assertNoReplaceTemp(t, filepath.Dir(path))
}
