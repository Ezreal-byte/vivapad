package largefile

import "syscall"

func unixChangeStamp(stat *syscall.Stat_t) changeStamp {
	return changeStamp{seconds: stat.Ctimespec.Sec, nanoseconds: stat.Ctimespec.Nsec}
}
