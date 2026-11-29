package largefile

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsBasicFileInfo struct {
	creationTime, lastAccessTime, lastWriteTime, changedTime int64
	fileAttributes, padding                                  uint32
}

func readChangeStamp(handle *os.File, info os.FileInfo) (changeStamp, error) {
	var basic windowsBasicFileInfo
	err := windows.GetFileInformationByHandleEx(windows.Handle(handle.Fd()), windows.FileBasicInfo,
		(*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic)))
	if err != nil {
		return changeStamp{}, err
	}
	if basic.changedTime == 0 {
		return changeStamp{}, fmt.Errorf("change time unavailable for %s", info.Name())
	}
	return changeStamp{seconds: basic.changedTime}, nil
}
