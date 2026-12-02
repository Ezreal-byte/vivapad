package largefile

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func createSparseOverlayFixture(t *testing.T, path string, size int64) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	var returned uint32
	err = windows.DeviceIoControl(windows.Handle(f.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &returned, nil)
	closeErr := f.Close()
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Skipf("filesystem does not support sparse files: %v", err)
	}
	if err := os.Truncate(path, size); err != nil {
		t.Skipf("filesystem does not support sparse truncate: %v", err)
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
