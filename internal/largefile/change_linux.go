package largefile

import "syscall"

func unixChangeStamp(stat *syscall.Stat_t) changeStamp {
	return changeStamp{seconds: stat.Ctim.Sec, nanoseconds: stat.Ctim.Nsec}
}
