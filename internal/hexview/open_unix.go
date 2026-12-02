//go:build unix

package hexview

import (
	"golang.org/x/sys/unix"
	"os"
)

func openShared(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK, 0)
}
