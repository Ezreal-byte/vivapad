//go:build darwin || linux

package largefile

import (
	"fmt"
	"os"
	"syscall"
)

func readChangeStamp(_ *os.File, info os.FileInfo) (changeStamp, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return changeStamp{}, fmt.Errorf("unsupported stat data for %s", info.Name())
	}
	stamp := unixChangeStamp(stat)
	if stamp == (changeStamp{}) {
		return changeStamp{}, fmt.Errorf("change time unavailable for %s", info.Name())
	}
	return stamp, nil
}
