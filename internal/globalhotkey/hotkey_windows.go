//go:build windows

package globalhotkey

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	modAlt      = 0x0001
	modControl  = 0x0002
	modShift    = 0x0004
	modWin      = 0x0008
	modNoRepeat = 0x4000
	wmHotKey    = 0x0312
	wmQuit      = 0x0012
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	procRegisterHK   = user32.NewProc("RegisterHotKey")
	procUnregisterHK = user32.NewProc("UnregisterHotKey")
	procGetMessageW  = user32.NewProc("GetMessageW")
	procPostThreadW  = user32.NewProc("PostThreadMessageW")
	nextHotkeyID     atomic.Int32
)

type winMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	PtX     int32
	PtY     int32
}

type windowsHandle struct {
	spec     Spec
	threadID uint32
	done     chan struct{}
	once     sync.Once
}

func (h *windowsHandle) Spec() Spec { return h.spec }

func (h *windowsHandle) Close() error {
	h.once.Do(func() {
		if h.threadID != 0 {
			_, _, _ = procPostThreadW.Call(uintptr(h.threadID), wmQuit, 0, 0)
		}
		<-h.done
	})
	return nil
}

func platformStatus() (bool, string, string) {
	return true,
		"Supported via Win32 RegisterHotKey.",
		"已通过 Windows RegisterHotKey 原生支持。"
}

func registerPlatform(spec Spec, onTrigger func()) (Handle, error) {
	vk, ok := windowsVirtualKey(spec.Key)
	if !ok {
		return nil, fmt.Errorf("unsupported Windows virtual key %q", spec.Key)
	}
	var mods uint32 = modNoRepeat
	if spec.Ctrl {
		mods |= modControl
	}
	if spec.Alt {
		mods |= modAlt
	}
	if spec.Shift {
		mods |= modShift
	}
	if spec.Super {
		mods |= modWin
	}
	id := nextHotkeyID.Add(1)
	ready := make(chan error, 1)
	tidCh := make(chan uint32, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		tid := windows.GetCurrentThreadId()
		r1, _, callErr := procRegisterHK.Call(0, uintptr(id), uintptr(mods), uintptr(vk))
		if r1 == 0 {
			tidCh <- 0
			ready <- fmt.Errorf("RegisterHotKey failed: %w", callErr)
			return
		}
		defer procUnregisterHK.Call(0, uintptr(id))
		tidCh <- tid
		ready <- nil
		var msg winMsg
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(ret) <= 0 {
				return
			}
			if msg.Message == wmHotKey && int32(msg.WParam) == id {
				onTrigger()
			}
		}
	}()
	tid := <-tidCh
	if err := <-ready; err != nil {
		return nil, err
	}
	return &windowsHandle{spec: spec, threadID: tid, done: done}, nil
}

func windowsVirtualKey(key string) (uint32, bool) {
	if len(key) == 1 {
		c := key[0]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			return uint32(c), true
		}
	}
	switch key {
	case "SPACE":
		return 0x20, true
	case "RETURN", "ENTER":
		return 0x0D, true
	case "F1":
		return 0x70, true
	case "F2":
		return 0x71, true
	case "F3":
		return 0x72, true
	case "F4":
		return 0x73, true
	case "F5":
		return 0x74, true
	case "F6":
		return 0x75, true
	case "F7":
		return 0x76, true
	case "F8":
		return 0x77, true
	case "F9":
		return 0x78, true
	case "F10":
		return 0x79, true
	case "F11":
		return 0x7A, true
	case "F12":
		return 0x7B, true
	}
	return 0, false
}
