package themeimport

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
)

// Theme defines a portable VivaPad theme (either curated built-in or imported from VS Code JSON).
type Theme struct {
	Name   string `json:"name"`
	Type   string `json:"type"` // "light" or "dark"
	Source string `json:"source,omitempty"`

	// Workbench & editor chrome colors (hex "#RRGGBB").
	EditorBG    string `json:"editor_bg"`
	EditorFG    string `json:"editor_fg"`
	ChromeBG    string `json:"chrome_bg"`
	DockBG      string `json:"dock_bg"`
	TabBG       string `json:"tab_bg"`
	ActiveTabBG string `json:"active_tab_bg"`
	Border      string `json:"border"`
	GutterBG    string `json:"gutter_bg"`
	GutterFG    string `json:"gutter_fg"`
	SelectionBG string `json:"selection_bg"`
	Accent      string `json:"accent"`
	Muted       string `json:"muted"`
	HoverBG     string `json:"hover_bg"`

	// Semantic syntax token colors (hex "#RRGGBB").
	Comment   string `json:"comment,omitempty"`
	Keyword   string `json:"keyword,omitempty"`
	String    string `json:"string,omitempty"`
	Number    string `json:"number,omitempty"`
	Function  string `json:"function,omitempty"`
	TypeColor string `json:"type_color,omitempty"`
	Constant  string `json:"constant,omitempty"`
	Attribute string `json:"attribute,omitempty"`
	Builtin   string `json:"builtin,omitempty"`
}

// IsDark reports whether this theme uses a dark background.
func (t Theme) IsDark() bool {
	if strings.EqualFold(t.Type, "dark") {
		return true
	}
	if strings.EqualFold(t.Type, "light") {
		return false
	}
	if c, ok := ParseHex(t.EditorBG); ok {
		lum := 0.299*float64(c.Red) + 0.587*float64(c.Green) + 0.114*float64(c.Blue)
		return lum < 0.5
	}
	return false
}

// TokenColorMap maps VivaPad's canonical ClassicLight base syntax colors to this theme's token colors.
func (t Theme) TokenColorMap() map[gfx.Color]gfx.Color {
	out := make(map[gfx.Color]gfx.Color, 10)
	add := func(base gfx.Color, hex string) {
		if c, ok := ParseHex(hex); ok {
			out[base] = c
		}
	}
	add(gfx.RGB(92, 125, 87), t.Comment)
	add(gfx.RGB(94, 118, 126), t.Comment)
	add(gfx.RGB(49, 92, 167), t.Keyword)
	add(gfx.RGB(172, 77, 64), t.String)
	add(gfx.RGB(170, 85, 0), t.String)
	add(gfx.RGB(139, 75, 147), t.Number)
	add(gfx.RGB(113, 76, 144), t.Function)
	add(gfx.RGB(13, 115, 119), t.TypeColor)
	add(gfx.RGB(161, 82, 18), t.Constant)
	add(gfx.RGB(37, 99, 175), t.Attribute)
	add(gfx.RGB(67, 56, 202), t.Builtin)
	return out
}

// CuratedThemes returns 4 original built-in palette presets designed for long log/code reading sessions.
func CuratedThemes() []Theme {
	return []Theme{
		{
			Name: "Nordic Mist", Type: "light", Source: "builtin",
			EditorBG: "#f7f9fc", EditorFG: "#242c37", ChromeBG: "#edf1f7", DockBG: "#f1f4f9",
			TabBG: "#e3e9f2", ActiveTabBG: "#f7f9fc", Border: "#d1dae6", GutterBG: "#eef2f7",
			GutterFG: "#6b7b8f", SelectionBG: "#cfe0f5", Accent: "#3b6ea5", Muted: "#5c6d82", HoverBG: "#e2e8f2",
			Comment: "#6f8096", Keyword: "#2f5f94", String: "#2e7d5b", Number: "#8c4a82",
			Function: "#3c5a99", TypeColor: "#1b7a85", Constant: "#a65d28", Attribute: "#3d6b99", Builtin: "#5b4ca3",
		},
		{
			Name: "Solarized Atelier", Type: "light", Source: "builtin",
			EditorBG: "#fbf6ec", EditorFG: "#3c4c52", ChromeBG: "#f2eadb", DockBG: "#f6efe2",
			TabBG: "#e9dfc9", ActiveTabBG: "#fbf6ec", Border: "#dcd0b8", GutterBG: "#f3ebdc",
			GutterFG: "#7c8b8d", SelectionBG: "#e5d8bc", Accent: "#268bd2", Muted: "#6d7d80", HoverBG: "#ebe2cf",
			Comment: "#8b9794", Keyword: "#6c8a00", String: "#1d8c83", Number: "#b55082",
			Function: "#1f75b8", TypeColor: "#a67500", Constant: "#c44d1f", Attribute: "#268bd2", Builtin: "#5d62b5",
		},
		{
			Name: "Tokyo Twilight", Type: "dark", Source: "builtin",
			EditorBG: "#1a1b26", EditorFG: "#c8d0e8", ChromeBG: "#16161f", DockBG: "#171822",
			TabBG: "#1e202e", ActiveTabBG: "#1a1b26", Border: "#2b2f45", GutterBG: "#181924",
			GutterFG: "#646d8c", SelectionBG: "#2f3a5c", Accent: "#7aa2f7", Muted: "#7e87a6", HoverBG: "#26293d",
			Comment: "#6d7699", Keyword: "#bb9af7", String: "#9ece6a", Number: "#ff9e64",
			Function: "#7aa2f7", TypeColor: "#2ac3de", Constant: "#f7768e", Attribute: "#73daca", Builtin: "#89ddff",
		},
		{
			Name: "Catppuccin Slate", Type: "dark", Source: "builtin",
			EditorBG: "#1e1e2e", EditorFG: "#cdd6f4", ChromeBG: "#181825", DockBG: "#191927",
			TabBG: "#232336", ActiveTabBG: "#1e1e2e", Border: "#313244", GutterBG: "#1b1b2b",
			GutterFG: "#6c7086", SelectionBG: "#393b54", Accent: "#89b4fa", Muted: "#9399b2", HoverBG: "#2a2b3d",
			Comment: "#7f849c", Keyword: "#cba6f7", String: "#a6e3a1", Number: "#fab387",
			Function: "#89b4fa", TypeColor: "#94e2d5", Constant: "#f38ba8", Attribute: "#f9e2af", Builtin: "#74c7ec",
		},
	}
}

type vsCodeThemeFile struct {
	Name        string            `json:"name"`
	Type        string            `json:"type"`
	Colors      map[string]string `json:"colors"`
	TokenColors []struct {
		Name     string `json:"name"`
		Scope    any    `json:"scope"`
		Settings struct {
			Foreground string `json:"foreground"`
		} `json:"settings"`
	} `json:"tokenColors"`
}

// ParseVSCodeTheme parses a VS Code color theme JSON/JSONC file into a VivaPad Theme.
func ParseVSCodeTheme(raw []byte, fallbackName string) (Theme, error) {
	cleaned := stripJSONC(string(raw))
	// Also accept already-exported VivaPad Theme JSON files directly.
	var native Theme
	if err := json.Unmarshal([]byte(cleaned), &native); err == nil && native.EditorBG != "" && native.EditorFG != "" && native.Name != "" {
		if native.Type == "" {
			if native.IsDark() {
				native.Type = "dark"
			} else {
				native.Type = "light"
			}
		}
		return native, nil
	}

	var doc vsCodeThemeFile
	if err := json.Unmarshal([]byte(cleaned), &doc); err != nil {
		return Theme{}, fmt.Errorf("invalid theme JSON: %w", err)
	}
	if len(doc.Colors) == 0 && len(doc.TokenColors) == 0 {
		return Theme{}, fmt.Errorf("theme file contains neither colors nor tokenColors")
	}
	name := strings.TrimSpace(doc.Name)
	if name == "" {
		name = strings.TrimSpace(fallbackName)
	}
	if name == "" {
		name = "Imported Theme"
	}
	isDark := strings.EqualFold(doc.Type, "dark") || strings.EqualFold(doc.Type, "hc")
	if doc.Type == "" {
		if c, ok := ParseHex(doc.Colors["editor.background"]); ok {
			isDark = (0.299*float64(c.Red) + 0.587*float64(c.Green) + 0.114*float64(c.Blue)) < 0.5
		}
	}
	pick := func(fallback string, keys ...string) string {
		for _, k := range keys {
			if v, ok := doc.Colors[k]; ok {
				if norm, valid := normalizeHex(v); valid {
					return norm
				}
			}
		}
		return fallback
	}

	out := Theme{Name: name, Source: "vscode"}
	if isDark {
		out.Type = "dark"
		out.EditorBG = pick("#1e1f22", "editor.background")
		out.EditorFG = pick("#e5e7eb", "editor.foreground", "foreground")
		out.ChromeBG = pick("#181a1f", "titleBar.activeBackground", "statusBar.background", "activityBar.background", "sideBar.background")
		out.DockBG = pick("#191b21", "sideBar.background", "panel.background")
		out.TabBG = pick("#23262f", "tab.inactiveBackground", "editorGroupHeader.tabsBackground")
		out.ActiveTabBG = pick(out.EditorBG, "tab.activeBackground", "editor.background")
		out.Border = pick("#2e3340", "panel.border", "sideBar.border", "tab.border", "contrastBorder")
		out.GutterBG = pick(out.EditorBG, "editorGutter.background", "editor.background")
		out.GutterFG = pick("#7b8498", "editorLineNumber.foreground")
		out.SelectionBG = pick("#314570", "editor.selectionBackground", "list.activeSelectionBackground")
		out.Accent = pick("#818cf8", "focusBorder", "button.background", "textLink.foreground", "activityBarBadge.background")
		out.Muted = pick("#8b95a7", "descriptionForeground", "tab.inactiveForeground", "editorLineNumber.foreground")
		out.HoverBG = pick("#2a3142", "list.hoverBackground", "toolbar.hoverBackground")
	} else {
		out.Type = "light"
		out.EditorBG = pick("#ffffff", "editor.background")
		out.EditorFG = pick("#1f2430", "editor.foreground", "foreground")
		out.ChromeBG = pick("#f4f5f8", "titleBar.activeBackground", "statusBar.background", "activityBar.background", "sideBar.background")
		out.DockBG = pick("#f7f8fb", "sideBar.background", "panel.background")
		out.TabBG = pick("#e4e7ef", "tab.inactiveBackground", "editorGroupHeader.tabsBackground")
		out.ActiveTabBG = pick(out.EditorBG, "tab.activeBackground", "editor.background")
		out.Border = pick("#d5dae4", "panel.border", "sideBar.border", "tab.border", "contrastBorder")
		out.GutterBG = pick(out.ChromeBG, "editorGutter.background")
		out.GutterFG = pick("#6e7787", "editorLineNumber.foreground")
		out.SelectionBG = pick("#c7d7fe", "editor.selectionBackground", "list.activeSelectionBackground")
		out.Accent = pick("#4f46e5", "focusBorder", "button.background", "textLink.foreground", "activityBarBadge.background")
		out.Muted = pick("#64748b", "descriptionForeground", "tab.inactiveForeground", "editorLineNumber.foreground")
		out.HoverBG = pick("#eef1f8", "list.hoverBackground", "toolbar.hoverBackground")
	}

	for _, rule := range doc.TokenColors {
		fg, ok := normalizeHex(rule.Settings.Foreground)
		if !ok {
			continue
		}
		for _, scope := range expandScopes(rule.Scope) {
			switch {
			case out.Comment == "" && hasScopePrefix(scope, "comment"):
				out.Comment = fg
			case out.Keyword == "" && (hasScopePrefix(scope, "keyword") || hasScopePrefix(scope, "storage.type") || hasScopePrefix(scope, "storage.modifier")):
				out.Keyword = fg
			case out.String == "" && hasScopePrefix(scope, "string"):
				out.String = fg
			case out.Number == "" && hasScopePrefix(scope, "constant.numeric"):
				out.Number = fg
			case out.Function == "" && (hasScopePrefix(scope, "entity.name.function") || hasScopePrefix(scope, "meta.function-call")):
				out.Function = fg
			case out.TypeColor == "" && (hasScopePrefix(scope, "entity.name.type") || hasScopePrefix(scope, "entity.name.class") || hasScopePrefix(scope, "support.type") || hasScopePrefix(scope, "support.class")):
				out.TypeColor = fg
			case out.Constant == "" && (hasScopePrefix(scope, "constant.language") || hasScopePrefix(scope, "variable.other.constant")):
				out.Constant = fg
			case out.Attribute == "" && (hasScopePrefix(scope, "entity.other.attribute-name") || hasScopePrefix(scope, "variable.other.property") || hasScopePrefix(scope, "support.type.property-name")):
				out.Attribute = fg
			case out.Builtin == "" && hasScopePrefix(scope, "support.function"):
				out.Builtin = fg
			}
		}
	}
	return out, nil
}

// ImportFile reads and parses a VS Code or VivaPad theme file from path.
func ImportFile(path string) (Theme, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, err
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return ParseVSCodeTheme(raw, base)
}

// LoadCustomThemes loads all saved custom themes from dir/themes.json.
func LoadCustomThemes(path string) ([]Theme, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Theme
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SaveCustomThemes persists custom themes to path atomically.
func SaveCustomThemes(path string, themes []Theme) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(themes, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// ParseHex converts #RGB, #RRGGBB, or #RRGGBBAA into a gfx.Color.
func ParseHex(s string) (gfx.Color, bool) {
	norm, ok := normalizeHex(s)
	if !ok {
		return gfx.Color{}, false
	}
	v, err := strconv.ParseUint(norm[1:], 16, 32)
	if err != nil {
		return gfx.Color{}, false
	}
	return gfx.RGB24(uint32(v)), true
}

func normalizeHex(s string) (string, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "#"))
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	} else if len(s) == 8 {
		s = s[:6]
	} else if len(s) != 6 {
		return "", false
	}
	for i := 0; i < 6; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return "", false
		}
	}
	return "#" + strings.ToLower(s), true
}

func expandScopes(raw any) []string {
	switch v := raw.(type) {
	case string:
		parts := strings.Split(v, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if s := strings.TrimSpace(p); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					out = append(out, trimmed)
				}
			}
		}
		return out
	}
	return nil
}

func hasScopePrefix(scope, prefix string) bool {
	return scope == prefix || strings.HasPrefix(scope, prefix+".")
}

// stripJSONC strips // and /* */ comments and trailing commas outside string literals.
func stripJSONC(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	inStr := false
	escaped := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inStr {
			b.WriteByte(c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			b.WriteByte(c)
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '/' {
			for i < len(src) && src[i] != '\n' {
				i++
			}
			if i < len(src) {
				b.WriteByte('\n')
			}
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '*' {
			i += 2
			for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			i++
			continue
		}
		b.WriteByte(c)
	}
	noComments := b.String()
	// Remove trailing commas before } or ].
	var out strings.Builder
	out.Grow(len(noComments))
	inStr = false
	escaped = false
	for i := 0; i < len(noComments); i++ {
		c := noComments[i]
		if inStr {
			out.WriteByte(c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			out.WriteByte(c)
			continue
		}
		if c == ',' {
			j := i + 1
			for j < len(noComments) && (noComments[j] == ' ' || noComments[j] == '\t' || noComments[j] == '\n' || noComments[j] == '\r') {
				j++
			}
			if j < len(noComments) && (noComments[j] == '}' || noComments[j] == ']') {
				continue
			}
		}
		out.WriteByte(c)
	}
	return out.String()
}
