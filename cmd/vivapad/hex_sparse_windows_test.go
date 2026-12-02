package main

import (
	"encoding/binary"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

func hexPrepareSparse(t *testing.T, path string) {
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

func hexDiskAllocation(t *testing.T, path string) int64 {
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
