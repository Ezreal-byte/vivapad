//go:build darwin || linux

package hexview

import (
	"os"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func prepareSparse(t *testing.T, path string) { t.Helper() }

func diskAllocation(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Sys().(*syscall.Stat_t).Blocks * 512
}

func TestUnixNonblockingReadOnly(t *testing.T) {
	s := source(t, []byte{1})
	flags, err := unix.FcntlInt(s.file.Fd(), unix.F_GETFL, 0)
	if err != nil || flags&unix.O_NONBLOCK == 0 || flags&unix.O_ACCMODE != unix.O_RDONLY {
		t.Fatal(flags, err)
	}
}
