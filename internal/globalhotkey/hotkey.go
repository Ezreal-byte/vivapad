package globalhotkey

import (
	"errors"
	"fmt"
	"strings"
)

// DefaultShortcut is the cross-platform default global scratchpad hotkey.
const DefaultShortcut = "Ctrl+Alt+Space"

// ErrUnsupported indicates the current desktop environment cannot register global hotkeys directly.
var ErrUnsupported = errors.New("global hotkey unsupported in current desktop session")

// Spec represents a parsed global hotkey combination.
type Spec struct {
	Ctrl  bool
	Alt   bool
	Shift bool
	Super bool
	Key   string // Uppercase ASCII letter/digit or "SPACE", "F1".."F12"
}

// String formats Spec canonically.
func (s Spec) String() string {
	var parts []string
	if s.Ctrl {
		parts = append(parts, "Ctrl")
	}
	if s.Alt {
		parts = append(parts, "Alt")
	}
	if s.Shift {
		parts = append(parts, "Shift")
	}
	if s.Super {
		parts = append(parts, "Super")
	}
	if s.Key != "" {
		k := s.Key
		if k == "SPACE" {
			k = "Space"
		}
		parts = append(parts, k)
	}
	return strings.Join(parts, "+")
}

// Parse parses strings like "Ctrl+Alt+Space", "Cmd+Shift+N", or "Ctrl+Shift+F9".
func Parse(raw string) (Spec, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return Spec{}, fmt.Errorf("empty hotkey")
	}
	var spec Spec
	for _, part := range strings.Split(trimmed, "+") {
		tok := strings.ToUpper(strings.TrimSpace(part))
		switch tok {
		case "":
			return Spec{}, fmt.Errorf("invalid hotkey %q", raw)
		case "CTRL", "CONTROL":
			spec.Ctrl = true
		case "ALT", "OPT", "OPTION":
			spec.Alt = true
		case "SHIFT":
			spec.Shift = true
		case "CMD", "COMMAND", "SUPER", "META", "WIN":
			spec.Super = true
		default:
			if spec.Key != "" {
				return Spec{}, fmt.Errorf("multiple trigger keys in %q", raw)
			}
			spec.Key = tok
		}
	}
	if spec.Key == "" {
		return Spec{}, fmt.Errorf("hotkey %q missing trigger key", raw)
	}
	if !spec.Ctrl && !spec.Alt && !spec.Shift && !spec.Super {
		return Spec{}, fmt.Errorf("hotkey %q requires at least one modifier", raw)
	}
	if len(spec.Key) == 1 {
		c := spec.Key[0]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			return spec, nil
		}
	}
	if spec.Key == "SPACE" || spec.Key == "RETURN" || spec.Key == "ENTER" || strings.HasPrefix(spec.Key, "F") {
		return spec, nil
	}
	return Spec{}, fmt.Errorf("unsupported trigger key %q", spec.Key)
}

// Handle represents an active global hotkey registration.
type Handle interface {
	Close() error
	Spec() Spec
}

// PlatformStatus returns whether global hotkeys are supported on this OS/session
// and a human-readable bilingual hint for the Preferences UI.
func PlatformStatus() (supported bool, hintEN, hintZH string) {
	return platformStatus()
}

// Register attempts to register raw hotkey and invoke onTrigger whenever pressed.
func Register(raw string, onTrigger func()) (Handle, error) {
	spec, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	if onTrigger == nil {
		return nil, fmt.Errorf("onTrigger callback is required")
	}
	return registerPlatform(spec, onTrigger)
}
