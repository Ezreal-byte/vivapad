package hexview

import (
	"encoding/binary"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

func prepareSparse(t *testing.T, path string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var returned uint32
	if err := windows.DeviceIoControl(windows.Handle(f.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &returned, nil); err != nil {
		t.Skipf("filesystem does not support sparse files: %v", err)
	}
}

func diskAllocation(t *testing.T, path string) int64 {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	// FILE_STANDARD_INFO: the leading LARGE_INTEGER is AllocationSize.
	var info [24]byte
	if err := windows.GetFileInformationByHandleEx(windows.Handle(f.Fd()), windows.FileStandardInfo, &info[0], uint32(len(info))); err != nil {
		t.Skipf("cannot query sparse allocation: %v", err)
	}
	return int64(binary.LittleEndian.Uint64(info[:8]))
}

func TestWindowsOccupiedDestination(t *testing.T) {
	b, path := buffer(t, []byte("original"))
	_ = b.Overwrite(0, 'X')
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if err := b.Save(); err == nil {
		t.Fatal("must return sharing error")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "original" || !b.Dirty() {
		t.Fatal(string(got), err)
	}
}
