package sharepack

import (
	"path/filepath"
	"testing"

	"vivapad/internal/logfilter"
	"vivapad/internal/snippets"
	"vivapad/internal/themeimport"
)

func TestSharePackRoundTripAndSyncPointer(t *testing.T) {
	dir := t.TempDir()
	packPath := filepath.Join(dir, "team.vivapad-pack.json")
	in := Pack{
		Name:        "Ops Log Kit",
		Author:      "team-ops",
		Themes:      themeimport.CuratedThemes()[:1],
		LogRuleSets: logfilter.BuiltinRuleSets()[:2],
		Snippets: []snippets.Snippet{
			{Name: "Trace Query", Prefix: "tq", Body: "trace_id=$0"},
		},
	}
	if err := SaveFile(packPath, in); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	out, err := LoadFile(packPath)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	c := out.Count()
	if c.Themes != 1 || c.LogRuleSets != 2 || c.Snippets != 1 {
		t.Fatalf("unexpected counts: %+v", c)
	}

	if _, err := Marshal(Pack{Name: "empty"}); err == nil {
		t.Fatal("expected error for empty pack")
	}

	// Serverless sync pointer round-trip.
	t.Setenv("VIVAPAD_CONFIG_DIR", "")
	defDir := filepath.Join(dir, "default-cfg")
	syncDir := filepath.Join(dir, "icloud-sync")
	if got := ResolveConfigDir(defDir); got != defDir {
		t.Fatalf("default ResolveConfigDir = %q, want %q", got, defDir)
	}
	if err := SetSyncConfigDir(defDir, syncDir); err != nil {
		t.Fatalf("SetSyncConfigDir: %v", err)
	}
	if got := ResolveConfigDir(defDir); got != syncDir {
		t.Fatalf("synced ResolveConfigDir = %q, want %q", got, syncDir)
	}
	if err := SetSyncConfigDir(defDir, ""); err != nil {
		t.Fatalf("reset sync: %v", err)
	}
	if got := ResolveConfigDir(defDir); got != defDir {
		t.Fatalf("reset ResolveConfigDir = %q, want %q", got, defDir)
	}
}
