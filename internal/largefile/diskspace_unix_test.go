//go:build darwin || linux

package largefile

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func createSparseOverlayFixture(t *testing.T, path string, size int64) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, size); err != nil {
		t.Skipf("filesystem does not support sparse truncate: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Blocks*512 >= size {
		t.Skip("filesystem did not create a sparse file (allocated blocks >= logical length)")
	}
}

func TestFreeBytes(t *testing.T) {
	if _, err := freeBytes(t.TempDir()); err != nil {
		t.Fatalf("query disk space: %v", err)
	}
	if _, err := freeBytes(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing directory should fail")
	}
}
