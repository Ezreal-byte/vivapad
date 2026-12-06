//go:build !darwin && !windows

package globalhotkey

import (
	"fmt"
	"net"
	"os"
	"time"
)

func platformStatus() (bool, string, string) {
	if os.Getenv("WAYLAND_DISPLAY") != "" && os.Getenv("DISPLAY") == "" {
		return false,
			"Pure Wayland restricts direct global key grabs; bind a compositor shortcut running `vp`.",
			"纯 Wayland 会话限制直接抓取全局热键，请在桌面快捷键中绑定 `vp` 命令。"
	}
	display := os.Getenv("DISPLAY")
	if display == "" {
		return false,
			"No active X11 DISPLAY detected; global hotkey is unavailable in headless sessions.",
			"未检测到活动 X11 DISPLAY，无头会话下无法注册全局热键。"
	}
	if _, _, _, err := parseX11Display(display); err != nil {
		return false, err.Error(), err.Error()
	}
	return true,
		"Supported via pure-Go X11 GrabKey on RootWindow.",
		"已通过纯 Go X11 GrabKey 原生全局热键支持。"
}

func registerPlatform(spec Spec, onTrigger func()) (Handle, error) {
	display := os.Getenv("DISPLAY")
	if display == "" {
		_, hintEN, _ := platformStatus()
		return nil, fmt.Errorf("%w (%s): %s", ErrUnsupported, spec.String(), hintEN)
	}
	network, addr, dispNum, err := parseX11Display(display)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
	}
	conn, err := net.DialTimeout(network, addr, 1500*time.Millisecond)
	if err != nil {
		return nil, fmt.Errorf("%w: X11 dial %s: %v", ErrUnsupported, addr, err)
	}
	authName, authData := readXAuthorityCookie(dispNum)
	return x11ConnectAndGrab(conn, spec, authName, authData, onTrigger)
}
