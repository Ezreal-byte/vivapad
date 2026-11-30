//go:build darwin || linux

package privilegedsave

import (
	"os"
	"syscall"
)

func preserveOwnership(file *os.File, info os.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid == uint32(os.Geteuid()) {
		return nil
	}
	return file.Chown(int(stat.Uid), int(stat.Gid))
}
