//go:build !darwin && !windows

package globalhotkey

import (
	"fmt"
	"os"
)

func platformStatus() (bool, string, string) {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		return false,
			"Wayland restricts direct global hotkeys; configure a compositor shortcut running `vp` or enable xdg-desktop-portal GlobalShortcuts.",
			"Wayland 桌面限制应用直接注册全局热键，请在系统快捷键中绑定执行 `vp` 命令，或使用 xdg-desktop-portal GlobalShortcuts。"
	}
	if os.Getenv("DISPLAY") == "" {
		return false,
			"No active X11 DISPLAY detected; global hotkey is unavailable in headless sessions.",
			"未检测到活动 X11 DISPLAY，无头会话下无法注册全局热键。"
	}
	return false,
		"X11 direct XGrabKey helper unavailable without libX11; bind a desktop shortcut to `vp` for reliable focus.",
		"当前 Linux 环境未加载 X11 热键后端，建议在桌面环境快捷键中绑定 `vp` 命令一键呼出。"
}

func registerPlatform(spec Spec, _ func()) (Handle, error) {
	_, hintEN, _ := platformStatus()
	return nil, fmt.Errorf("%w (%s): %s", ErrUnsupported, spec.String(), hintEN)
}
