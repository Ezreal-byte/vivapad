package themeimport

import (
	"encoding/json"
	"testing"
)

func TestParseVSCodeThemeJSONCAndCurated(t *testing.T) {
	sample := `{
		// Comment allowed in VS Code JSONC themes
		"name": "Midnight Demo",
		"type": "dark",
		"colors": {
			"editor.background": "#10141f",
			"editor.foreground": "#dce3f0",
			"focusBorder": "#5e81f4",
			"editor.selectionBackground": "#26385988",
		},
		"tokenColors": [
			{"scope": "comment.line", "settings": {"foreground": "#6c7a96"}},
			{"scope": ["keyword.control", "storage.type"], "settings": {"foreground": "#c792ea"}},
			{"scope": "string.quoted", "settings": {"foreground": "#c3e88d"}},
			{"scope": "entity.name.function", "settings": {"foreground": "#82aaff"}},
			{"scope": "entity.name.type", "settings": {"foreground": "#ffcb6b"}},
		],
	}`
	th, err := ParseVSCodeTheme([]byte(sample), "fallback")
	if err != nil {
		t.Fatalf("ParseVSCodeTheme: %v", err)
	}
	if th.Name != "Midnight Demo" || !th.IsDark() || th.EditorBG != "#10141f" || th.SelectionBG != "#263859" {
		t.Fatalf("unexpected theme: %+v", th)
	}
	if len(th.TokenColorMap()) < 5 {
		t.Fatalf("expected mapped token colors, got %+v", th.TokenColorMap())
	}

	// Round-trip exported VivaPad JSON directly.
	raw, _ := json.Marshal(th)
	rt, err := ParseVSCodeTheme(raw, "x")
	if err != nil || rt.Name != th.Name || rt.Keyword != "#c792ea" {
		t.Fatalf("round-trip failed: err=%v rt=%+v", err, rt)
	}

	curated := CuratedThemes()
	if len(curated) != 4 {
		t.Fatalf("expected 4 curated themes, got %d", len(curated))
	}
	for _, ct := range curated {
		if _, ok := ParseHex(ct.EditorBG); !ok {
			t.Fatalf("invalid EditorBG in %s", ct.Name)
		}
	}
}
