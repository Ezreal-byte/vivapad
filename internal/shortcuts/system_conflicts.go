package shortcuts

// SystemConflict describes an OS-level shortcut that typically takes precedence over applications.
type SystemConflict struct {
	Platform string
	English  string
	Chinese  string
}

type systemShortcutEntry struct {
	binding Chord
	english string
	chinese string
}

var darwinSystemShortcuts = []systemShortcutEntry{
	{Chord{Primary, "Q"}, "Quit Application", "退出应用"},
	{Chord{Primary, "H"}, "Hide Application", "隐藏当前应用"},
	{Chord{Primary | Alt, "H"}, "Hide Other Applications", "隐藏其他应用"},
	{Chord{Primary, "M"}, "Minimize Window", "最小化窗口"},
	{Chord{Primary, "Space"}, "Spotlight Search", "聚焦搜索 Spotlight"},
	{Chord{Control, "Space"}, "Switch Input Source", "切换输入法"},
	{Chord{Control | Alt, "Space"}, "Next Input Source", "切换下一输入法"},
	{Chord{Primary, "Tab"}, "Switch Applications", "切换应用程序"},
	{Chord{Primary | Shift, "Tab"}, "Switch Applications Reverse", "反向切换应用程序"},
	{Chord{Primary | Alt, "Escape"}, "Force Quit Applications", "强制退出应用"},
	{Chord{Primary | Shift, "3"}, "System Screenshot (Full)", "系统全屏截图"},
	{Chord{Primary | Shift, "4"}, "System Screenshot (Region)", "系统区域截图"},
	{Chord{Primary | Shift, "5"}, "Screenshot & Recording Utility", "系统截屏与录屏工具"},
	{Chord{Primary, "`"}, "Cycle Application Windows", "切换同应用窗口"},
}

var windowsSystemShortcuts = []systemShortcutEntry{
	{Chord{Alt, "F4"}, "Close Window", "关闭窗口"},
	{Chord{Alt, "Tab"}, "Switch Windows", "切换窗口"},
	{Chord{Alt | Shift, "Tab"}, "Switch Windows Reverse", "反向切换窗口"},
	{Chord{Alt, "Space"}, "Window System Menu", "打开窗口系统菜单"},
	{Chord{Primary | Shift, "Escape"}, "Task Manager", "打开任务管理器"},
	{Chord{Control | Shift, "Escape"}, "Task Manager", "打开任务管理器"},
	{Chord{Primary, "Escape"}, "Start Menu", "打开开始菜单"},
	{Chord{Control, "Escape"}, "Start Menu", "打开开始菜单"},
	{Chord{Primary, "Space"}, "Toggle Input Method", "切换输入法"},
	{Chord{Control, "Space"}, "Toggle Input Method", "切换输入法"},
	{Chord{Primary | Alt, "Tab"}, "Persistent App Switcher", "应用切换视图"},
	{Chord{Control | Alt, "Tab"}, "Persistent App Switcher", "应用切换视图"},
	{Chord{0, "F10"}, "Activate Window Menu Bar", "激活窗口系统菜单栏"},
}

var linuxSystemShortcuts = []systemShortcutEntry{
	{Chord{Alt, "F4"}, "Close Window", "关闭窗口"},
	{Chord{Alt, "Tab"}, "Switch Windows", "切换窗口"},
	{Chord{Alt | Shift, "Tab"}, "Switch Windows Reverse", "反向切换窗口"},
	{Chord{Alt, "Space"}, "Window System Menu", "打开窗口系统菜单"},
	{Chord{Alt, "F2"}, "Run Application", "运行系统应用"},
	{Chord{Alt, "F10"}, "Toggle Maximize Window", "切换窗口最大化"},
	{Chord{Primary | Alt, "T"}, "Open System Terminal", "打开系统终端"},
	{Chord{Control | Alt, "T"}, "Open System Terminal", "打开系统终端"},
	{Chord{Primary | Alt, "L"}, "Lock Screen", "锁定屏幕"},
	{Chord{Control | Alt, "L"}, "Lock Screen", "锁定屏幕"},
	{Chord{Primary, "Space"}, "Switch Input Method", "切换输入法"},
	{Chord{Control, "Space"}, "Switch Input Method", "切换输入法"},
}

// SystemConflictFor reports whether binding collides with a standard OS shortcut on platform.
func SystemConflictFor(platform string, binding Chord) (SystemConflict, bool) {
	if binding.Empty() {
		return SystemConflict{}, false
	}
	var entries []systemShortcutEntry
	switch platform {
	case "darwin":
		entries = darwinSystemShortcuts
	case "windows":
		entries = windowsSystemShortcuts
	case "linux":
		entries = linuxSystemShortcuts
	default:
		return SystemConflict{}, false
	}
	for _, entry := range entries {
		for _, candidate := range physicalVariants(binding) {
			if entry.binding == candidate {
				return SystemConflict{Platform: platform, English: entry.english, Chinese: entry.chinese}, true
			}
		}
	}
	return SystemConflict{}, false
}

// PlatformDisplayName returns a human-readable OS label for platform.
func PlatformDisplayName(platform string) string {
	switch platform {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	default:
		return platform
	}
}

// ReservedBuiltinConflict checks built-in non-remappable window chords such as Primary+1..9.
func ReservedBuiltinConflict(binding Chord) (english, chinese string, ok bool) {
	if binding.Modifiers == Primary && len(binding.Key) == 1 && binding.Key[0] >= '1' && binding.Key[0] <= '9' {
		return "Switch to Tab " + binding.Key, "切换到第 " + binding.Key + " 个标签页", true
	}
	return "", "", false
}
