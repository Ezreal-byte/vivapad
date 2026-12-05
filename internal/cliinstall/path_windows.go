//go:build windows

package cliinstall

import (
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32              = windows.NewLazySystemDLL("user32.dll")
	procSendMsgTimeoutW = user32.NewProc("SendMessageTimeoutW")
)

const (
	hwndBroadcast   uintptr = 0xffff
	wmSettingChange uintptr = 0x001a
	smtoAbortIfHung uintptr = 0x0002
)

func ensureWindowsUserPath(dir string) (bool, error) {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer key.Close()

	current, valType, err := key.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		current = ""
		valType = registry.EXPAND_SZ
		err = nil
	}
	if err != nil {
		return false, err
	}

	updated, added := mergeWindowsPath(current, dir)
	if !added {
		return false, nil
	}

	if valType == registry.EXPAND_SZ || strings.Contains(updated, "%") {
		err = key.SetExpandStringValue("Path", updated)
	} else {
		err = key.SetStringValue("Path", updated)
	}
	if err != nil {
		return false, err
	}

	broadcastEnvironmentChange()
	return true, nil
}

func broadcastEnvironmentChange() {
	envPtr, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	var result uintptr
	_, _, _ = procSendMsgTimeoutW.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(envPtr)),
		smtoAbortIfHung,
		2000,
		uintptr(unsafe.Pointer(&result)),
	)
}
