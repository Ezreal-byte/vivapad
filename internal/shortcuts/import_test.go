package shortcuts

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceOverridesSwapsBindingsAndOwnsSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shortcuts.json")
	registry, err := Load(path, Defaults())
	if err != nil {
		t.Fatal(err)
	}
	candidate := map[string]Chord{"Save": {Primary, "O"}, "Open...": {Primary, "S"}}
	if err := registry.ReplaceOverrides(candidate); err != nil {
		t.Fatal(err)
	}
	candidate["Save"] = Chord{}
	snapshot := registry.Overrides()
	snapshot["Save"] = Chord{}
	if registry.Path() != path || registry.Binding("Save") != (Chord{Primary, "O"}) {
		t.Fatal("snapshot aliases registry")
	}
	reloaded, err := Load(path, Defaults())
	if err != nil || reloaded.Binding("Open...") != (Chord{Primary, "S"}) {
		t.Fatalf("swap not durable: %v", err)
	}
}

func TestReplaceOverridesRejectsInvalidBatchWithoutWriting(t *testing.T) {
	for _, candidate := range []map[string]Chord{
		{"Save": {Primary, "O"}},
		{"Copy": {}},
		{"Unknown": {Primary, "J"}},
		{"Save": {0, "unrecognized-key"}},
	} {
		path := filepath.Join(t.TempDir(), "shortcuts.json")
		registry, err := Load(path, Defaults())
		if err != nil {
			t.Fatal(err)
		}
		if err := registry.ReplaceOverrides(candidate); err == nil {
			t.Fatalf("accepted invalid batch: %+v", candidate)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("invalid batch was saved")
		}
		if registry.Binding("Save") != (Chord{Primary, "S"}) {
			t.Fatal("invalid batch changed live keys")
		}
	}
}

func TestReplaceOverridesSaveFailureKeepsLiveBindings(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "shortcuts.json")
	registry, err := Load(path, Defaults())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := registry.ReplaceOverrides(map[string]Chord{"Save": {Primary | Alt, "S"}}); err == nil {
		t.Fatal("save unexpectedly succeeded")
	}
	if registry.Binding("Save") != (Chord{Primary, "S"}) || len(registry.Overrides()) != 0 {
		t.Fatal("save failure changed live keys")
	}
}
