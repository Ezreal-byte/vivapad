package nppimport

import (
	"testing"
	"vivapad/internal/runcommand"
	"vivapad/internal/shortcuts"
)

func TestApplyCustomShortcutCatalogConflicts(t *testing.T) {
	for _, policy := range []ConflictPolicy{ConflictSkip, ConflictOverwrite, ConflictRename} {
		key := shortcuts.Chord{Modifiers: shortcuts.Primary | shortcuts.Alt, Key: "J"}
		old := Existing{Shortcuts: map[string]shortcuts.Chord{"run:Inspect": key}, ShortcutCatalog: []shortcuts.Command{{ID: "run:Inspect"}, {ID: "Copy"}}}
		plan := &Plan{Shortcuts: []ShortcutOverride{{CommandID: "Save", Chord: key}}}
		writer := &recordingWriter{}
		if _, err := Apply(plan, writer, ApplyOptions{Existing: old, Conflict: policy}); err != nil {
			t.Fatal(err)
		}
		if policy == ConflictOverwrite {
			if writer.shortcuts["Save"] != key || !writer.shortcuts["run:Inspect"].Empty() {
				t.Fatal("custom conflict not overwritten")
			}
		} else if writer.shortcuts["run:Inspect"] != key {
			t.Fatal("custom command lost")
		}
	}
}

func TestCustomCatalogCannotOverrideFixedDefaults(t *testing.T) {
	catalog := importShortcutCatalog([]shortcuts.Command{{ID: "Copy", Fixed: false}})
	for _, command := range catalog {
		if command.ID == "Copy" && !command.Fixed {
			t.Fatal("application catalog weakened fixed binding")
		}
	}
}

func TestOverwriteKeepsExistingDynamicCommandSpelling(t *testing.T) {
	existing := []runcommand.Named{{Name: "Build", Template: "tool old"}}
	incoming := []runcommand.Named{{Name: "build", Template: "tool new"}}
	writer := &recordingWriter{}
	if _, err := Apply(&Plan{RunCommands: incoming}, writer, ApplyOptions{Existing: Existing{RunCommands: existing}, Conflict: ConflictOverwrite}); err != nil {
		t.Fatal(err)
	}
	if len(writer.runs) != 1 || writer.runs[0].Name != "Build" || writer.runs[0].Template != "tool new" {
		t.Fatalf("overwrite invalidated case-sensitive command ID: %+v", writer.runs)
	}
}
