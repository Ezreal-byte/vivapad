package shortcuts

import (
	"path/filepath"
	"testing"
)

func TestPresetsApplyWithoutErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shortcuts.json")
	reg, err := Load(path, Defaults())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, p := range Presets() {
		applied, _, err := reg.ApplyPreset(p.ID)
		if err != nil {
			t.Fatalf("ApplyPreset(%s): %v", p.ID, err)
		}
		if p.ID != "notepad++" && applied == 0 {
			t.Fatalf("expected bindings applied for preset %s", p.ID)
		}
	}
	if _, _, err := reg.ApplyPreset("vscode"); err != nil {
		t.Fatal(err)
	}
	if got := reg.Binding(MultiSelectNext); got != (Chord{Primary, "D"}) {
		t.Fatalf("vscode MultiSelectNext = %+v, want Primary+D", got)
	}
	if _, _, err := reg.ApplyPreset("notepad++"); err != nil {
		t.Fatal(err)
	}
	if got := reg.Binding("Duplicate Line"); got != (Chord{Primary, "D"}) {
		t.Fatalf("notepad++ Duplicate Line = %+v, want Primary+D", got)
	}
}
