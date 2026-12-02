package nppimport

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vivapad/internal/preferences"
	"vivapad/internal/shortcuts"
)

func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func source(t *testing.T, name, content string) string {
	t.Helper()
	dir := tempDir(t)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadMissing(t *testing.T) {
	p, err := Load(tempDir(t))
	if err != nil || p == nil || len(p.Items) != 0 {
		t.Fatalf("plan=%+v err=%v", p, err)
	}
}

func TestUnsafeXML(t *testing.T) {
	for _, name := range []string{"config.xml", "shortcuts.xml", "userDefineLang.xml", "stylers.xml", "session.xml"} {
		for _, value := range []string{"", "<NotepadPlus>", "<NotepadPlus/>garbage", "<NotepadPlus/><NotepadPlus/>", "<!DOCTYPE x [<!ENTITY ext SYSTEM 'file:///synthetic-secret'>]><NotepadPlus>&ext;</NotepadPlus>", "<wrong/>"} {
			t.Run(name+fmt.Sprint(len(value)), func(t *testing.T) {
				p, err := Load(source(t, name, value))
				if err == nil || p != nil || !strings.Contains(err.Error(), name) {
					t.Fatalf("plan=%+v err=%v", p, err)
				}
			})
		}
	}
}

func TestFileSecurity(t *testing.T) {
	t.Run("oversize", func(t *testing.T) {
		p, err := Load(source(t, "config.xml", strings.Repeat(" ", MaxFileBytes+1)))
		if err == nil || p != nil {
			t.Fatal("oversize accepted")
		}
	})
	t.Run("symlink", func(t *testing.T) {
		dir := tempDir(t)
		if err := os.Symlink(filepath.Join(dir, "missing"), filepath.Join(dir, "config.xml")); err != nil {
			t.Skip(err)
		}
		if _, err := Load(dir); err == nil {
			t.Fatal("symlink accepted")
		}
	})
	t.Run("parent traversal", func(t *testing.T) {
		if _, err := Load(filepath.Join(tempDir(t), "child") + string(os.PathSeparator) + ".."); err == nil {
			t.Fatal("traversal accepted")
		}
	})
	t.Run("directory file", func(t *testing.T) {
		dir := tempDir(t)
		if err := os.Mkdir(filepath.Join(dir, "config.xml"), 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil {
			t.Fatal("directory accepted")
		}
	})
}

func TestPreferencePatch(t *testing.T) {
	for _, tc := range []struct {
		name, xml string
		check     func(PreferencesPatch) bool
	}{
		{"wrap on", `<GUIConfig name="Wrap">yes</GUIConfig>`, func(p PreferencesPatch) bool { return p.Wrap != nil && *p.Wrap }},
		{"wrap off", `<GUIConfig name="Wrap">no</GUIConfig>`, func(p PreferencesPatch) bool { return p.Wrap != nil && !*p.Wrap }},
		{"wrap method", `<GUIConfig name="lineWrapMethod">2</GUIConfig>`, func(p PreferencesPatch) bool { return p.Wrap != nil && *p.Wrap }},
		{"tabs", `<GUIConfig name="TabSettings" size="8" replaceBySpace="no"/>`, func(p PreferencesPatch) bool {
			return p.TabWidth != nil && *p.TabWidth == 8 && p.IndentMode != nil && *p.IndentMode == "tabs"
		}},
		{"spaces", `<GUIConfig name="TabSettings" replaceBySpace="yes"/>`, func(p PreferencesPatch) bool {
			return p.TabWidth == nil && p.IndentMode != nil && *p.IndentMode == "spaces"
		}},
		{"numbers", `<GUIConfig name="Margins" lineNumber="no"/>`, func(p PreferencesPatch) bool { return p.LineNumbers != nil && !*p.LineNumbers }},
		{"encoding unsupported", `<GUIConfig name="NewDocDefaultSettings" format="0" encoding="4"/>`, func(p PreferencesPatch) bool { return p.Empty() }},
		{"invalid width", `<GUIConfig name="TabSettings" size="33"/>`, func(p PreferencesPatch) bool { return p.TabWidth == nil }},
		{"invalid bool", `<GUIConfig name="Wrap">maybe</GUIConfig>`, func(p PreferencesPatch) bool { return p.Wrap == nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Load(source(t, "config.xml", "<NotepadPlus><GUIConfigs>"+tc.xml+"</GUIConfigs></NotepadPlus>"))
			if err != nil || !tc.check(p.Preferences) {
				t.Fatalf("%+v %v", p, err)
			}
			base := preferences.Default()
			base.FontSize = 20
			if got := p.Preferences.Merge(base); got.FontSize != 20 || got.Theme != base.Theme {
				t.Fatal("patch reset unrelated fields")
			}
		})
	}
}

func TestVirtualKeys(t *testing.T) {
	for _, tc := range []struct {
		vk    int
		key   string
		valid bool
	}{
		{65, "A", true}, {90, "Z", true}, {48, "0", true}, {57, "9", true},
		{112, "F1", true}, {123, "F12", true}, {38, "Up", true}, {40, "Down", true},
		{37, "Left", false}, {39, "Right", false}, {36, "Home", false}, {35, "End", false},
		{33, "PageUp", false}, {34, "PageDown", false}, {45, "Insert", false}, {46, "Delete", false},
		{9, "Tab", true}, {13, "Enter", true}, {27, "Escape", false}, {32, "Space", true},
		{186, ";", true}, {187, "=", true}, {188, ",", true}, {189, "-", true}, {190, ".", true},
		{191, "/", true}, {192, "`", true}, {219, "[", true}, {220, "\\", true}, {221, "]", true}, {222, "'", true},
		{255, "", false}, {91, "", false},
	} {
		t.Run(fmt.Sprint(tc.vk), func(t *testing.T) {
			p, err := Load(source(t, "shortcuts.xml", fmt.Sprintf(`<NotepadPlus><InternalCommands><Command name="Save" Ctrl="yes" Key="%d"/></InternalCommands></NotepadPlus>`, tc.vk)))
			if err != nil {
				t.Fatal(err)
			}
			if tc.valid {
				if len(p.Shortcuts) != 1 || p.Shortcuts[0].Chord.Key != tc.key || p.Shortcuts[0].Chord.Modifiers != shortcuts.Primary {
					t.Fatalf("%+v", p)
				}
			} else if len(p.Shortcuts) != 0 || p.Items[0].Status != Skipped {
				t.Fatalf("%+v", p)
			}
		})
	}
}
