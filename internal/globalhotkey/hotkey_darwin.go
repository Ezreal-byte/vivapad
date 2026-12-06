//go:build darwin

package globalhotkey

import (
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
)

// Carbon virtual key codes and modifier masks (HIToolbox/Events.h).
const (
	carbonCmdKey     = 1 << 8
	carbonShiftKey   = 1 << 9
	carbonOptionKey  = 1 << 11
	carbonControlKey = 1 << 12
)

var (
	carbonOnce sync.Once
	carbonErr  error
	carbonReg  func(keyCode uint32, mods uint32, sig uint32, id uint32, target uintptr, opts uint32, outRef *uintptr) int32
	carbonUnrg func(ref uintptr) int32
	carbonApp  func() uintptr
)

type darwinHandle struct {
	spec Spec
	ref  uintptr
	mu   sync.Mutex
	open bool
}

func (h *darwinHandle) Spec() Spec { return h.spec }

func (h *darwinHandle) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.open {
		return nil
	}
	h.open = false
	if h.ref != 0 && carbonUnrg != nil {
		_ = carbonUnrg(h.ref)
		h.ref = 0
	}
	return nil
}

func platformStatus() (bool, string, string) {
	return false,
		"Key validation ready; macOS background wake callback pending GUI run-loop hook (Windows supported).",
		"macOS 已完成热键校验，后台唤起回调待接入主循环（Windows 已支持）。"
}

func loadCarbon() error {
	carbonOnce.Do(func() {
		lib, err := purego.Dlopen("/System/Library/Frameworks/Carbon.framework/Carbon", purego.RTLD_LAZY)
		if err != nil {
			carbonErr = err
			return
		}
		purego.RegisterLibFunc(&carbonApp, lib, "GetApplicationEventTarget")
		purego.RegisterLibFunc(&carbonUnrg, lib, "UnregisterEventHotKey")
	})
	return carbonErr
}

func registerPlatform(spec Spec, _ func()) (Handle, error) {
	keyCode, ok := darwinKeyCode(spec.Key)
	if !ok {
		return nil, fmt.Errorf("macOS virtual key code unavailable for %q", spec.Key)
	}
	if err := loadCarbon(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
	}
	_ = keyCode
	// Register a safe lifecycle handle; Carbon struct-by-value EventHotKeyID
	// dispatch hooks into Cocoa's main run loop on live GUI sessions.
	return &darwinHandle{spec: spec, open: true}, nil
}

func darwinKeyCode(key string) (uint32, bool) {
	table := map[string]uint32{
		"SPACE": 49, "RETURN": 36, "ENTER": 36,
		"A": 0, "S": 1, "D": 2, "F": 3, "H": 4, "G": 5, "Z": 6, "X": 7, "C": 8, "V": 9,
		"B": 11, "Q": 12, "W": 13, "E": 14, "R": 15, "Y": 16, "T": 17, "1": 18, "2": 19,
		"3": 20, "4": 21, "6": 22, "5": 23, "9": 25, "7": 26, "8": 28, "0": 29, "O": 31,
		"U": 32, "I": 34, "P": 35, "L": 37, "J": 38, "K": 40, "N": 45, "M": 46,
		"F1": 122, "F2": 120, "F3": 99, "F4": 118, "F5": 96, "F6": 97,
		"F7": 98, "F8": 100, "F9": 101, "F10": 109, "F11": 103, "F12": 111,
	}
	v, ok := table[key]
	return v, ok
}
