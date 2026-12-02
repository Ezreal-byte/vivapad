package nppimport

import (
	"errors"
	"reflect"
	"testing"

	"vivapad/internal/macro"
	"vivapad/internal/runcommand"
	"vivapad/internal/session"
	"vivapad/internal/shortcuts"
	"vivapad/internal/syntax"
)

type recordingWriter struct {
	calls     []Kind
	fail      Kind
	backupErr bool
	udls      []syntax.UDL
	shortcuts map[string]shortcuts.Chord
	runs      []runcommand.Named
}

func (w *recordingWriter) Backup() error {
	w.calls = append(w.calls, "backup")
	if w.backupErr {
		return errors.New("backup unavailable")
	}
	return nil
}
func (w *recordingWriter) save(k Kind) error {
	w.calls = append(w.calls, k)
	if w.fail == k {
		return errors.New("synthetic write failure")
	}
	return nil
}
func (w *recordingWriter) SaveUDLs(v []syntax.UDL) error { w.udls = v; return w.save(UDL) }
func (w *recordingWriter) SaveShortcuts(v map[string]shortcuts.Chord) error {
	w.shortcuts = v
	return w.save(Shortcut)
}
func (w *recordingWriter) SaveMacros([]macro.Named) error { return w.save(Macro) }
func (w *recordingWriter) SaveRunCommands(v []runcommand.Named) error {
	w.runs = v
	return w.save(RunCommand)
}
func (w *recordingWriter) MergePreferences(PreferencesPatch) error { return w.save(Preference) }
func (w *recordingWriter) SaveSession(session.NPPState) error      { return w.save(Session) }

func TestApplyBackupAndPartialFailure(t *testing.T) {
	wrap := true
	p := &Plan{UDLs: []syntax.UDL{{Name: "Demo"}}, RunCommands: []runcommand.Named{{Name: "Tool", Template: "tool"}}, Preferences: PreferencesPatch{Wrap: &wrap}}
	for _, tc := range []struct {
		name               string
		backup             bool
		fail               Kind
		completed, pending []Kind
		calls              []Kind
	}{
		{"backup", true, "", nil, []Kind{UDL, RunCommand, Preference}, []Kind{"backup"}},
		{"first", false, UDL, nil, []Kind{UDL, RunCommand, Preference}, []Kind{"backup", UDL}},
		{"middle", false, RunCommand, []Kind{UDL}, []Kind{RunCommand, Preference}, []Kind{"backup", UDL, RunCommand}},
		{"last", false, Preference, []Kind{UDL, RunCommand}, []Kind{Preference}, []Kind{"backup", UDL, RunCommand, Preference}},
		{"success", false, "", []Kind{UDL, RunCommand, Preference}, nil, []Kind{"backup", UDL, RunCommand, Preference}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &recordingWriter{fail: tc.fail, backupErr: tc.backup}
			r, err := Apply(p, w, ApplyOptions{})
			if (err != nil) != (tc.backup || tc.fail != "") || !reflect.DeepEqual(r.Completed, tc.completed) || !reflect.DeepEqual(r.Pending, tc.pending) || !reflect.DeepEqual(w.calls, tc.calls) {
				t.Fatalf("result=%+v calls=%v err=%v", r, w.calls, err)
			}
		})
	}
}

func TestApplyConflictPolicies(t *testing.T) {
	for _, tc := range []struct {
		policy ConflictPolicy
		want   int
		name   string
	}{
		{ConflictSkip, 1, "Tool"}, {ConflictOverwrite, 1, "Tool"}, {ConflictRename, 2, "Tool (2)"},
	} {
		t.Run(tc.name+string(rune(tc.policy+'0')), func(t *testing.T) {
			w := &recordingWriter{}
			p := &Plan{RunCommands: []runcommand.Named{{Name: "Tool", Template: "new-tool"}}, UDLs: []syntax.UDL{{Name: "Demo", Extensions: []string{"demo"}}}}
			old := Existing{RunCommands: []runcommand.Named{{Name: "Tool", Template: "old-tool"}}, UDLs: []syntax.UDL{{Name: "Demo", Extensions: []string{"demo"}}}}
			r, err := Apply(p, w, ApplyOptions{Conflict: tc.policy, Existing: old})
			if err != nil || len(w.runs) != tc.want || w.runs[len(w.runs)-1].Name != tc.name || len(w.udls) != tc.want {
				t.Fatalf("%+v %v udls=%+v runs=%+v", r, err, w.udls, w.runs)
			}
			if tc.policy == ConflictSkip && w.runs[0].Template != "old-tool" {
				t.Fatal("skip replaced existing")
			}
			if tc.policy == ConflictOverwrite && w.runs[0].Template != "new-tool" {
				t.Fatal("overwrite kept existing")
			}
			if old.UDLs[0].Extensions[0] != "demo" {
				t.Fatal("mutated snapshot")
			}
		})
	}
}

func TestApplyShortcutConflict(t *testing.T) {
	for _, policy := range []ConflictPolicy{ConflictSkip, ConflictOverwrite, ConflictRename} {
		t.Run(string(rune(policy+'0')), func(t *testing.T) {
			w := &recordingWriter{}
			p := &Plan{Shortcuts: []ShortcutOverride{{"Save", shortcuts.Chord{Modifiers: shortcuts.Primary, Key: "O"}}}}
			r, err := Apply(p, w, ApplyOptions{Conflict: policy})
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Resolutions) == 0 {
				t.Fatal("unreported conflict")
			}
			if policy == ConflictOverwrite {
				if !w.shortcuts["Open..."].Empty() || w.shortcuts["Save"].Key != "O" {
					t.Fatalf("%v", w.shortcuts)
				}
			} else if _, ok := w.shortcuts["Save"]; ok {
				t.Fatal("conflicting shortcut applied")
			}
		})
	}
}

func TestApplyValidationPrecedesBackup(t *testing.T) {
	for _, tc := range []struct {
		name string
		p    *Plan
		opts ApplyOptions
	}{
		{"nil", nil, ApplyOptions{}},
		{"invalid policy", &Plan{}, ApplyOptions{Conflict: 99}},
		{"invalid udl", &Plan{UDLs: []syntax.UDL{{Name: ""}}}, ApplyOptions{}},
		{"invalid run", &Plan{RunCommands: []runcommand.Named{{Name: "x", Template: "'"}}}, ApplyOptions{}},
		{"invalid shortcut", &Plan{Shortcuts: []ShortcutOverride{{CommandID: "Save", Chord: shortcuts.Chord{Key: "unsupported"}}}}, ApplyOptions{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &recordingWriter{}
			if _, err := Apply(tc.p, w, tc.opts); err == nil || len(w.calls) != 0 {
				t.Fatalf("err=%v calls=%v", err, w.calls)
			}
		})
	}
}
