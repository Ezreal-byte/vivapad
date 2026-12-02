package nppimport

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"vivapad/internal/macro"
	"vivapad/internal/preferences"
	"vivapad/internal/runcommand"
	"vivapad/internal/shortcuts"
	"vivapad/internal/syntax"
)

func TestStylesEdgeCases(t *testing.T) {
	for _, tc := range []struct {
		name, styles string
		want         preferences.StyleColors
		status       Status
	}{
		{"rgb", `<WidgetStyle name="Default Style" fgColor="123456" bgColor="abcdef"/>`, preferences.StyleColors{"#ABCDEF", "#123456"}, Importable},
		{"invalid", `<WidgetStyle name="Default Style" fgColor="GG0000" bgColor="12345"/>`, preferences.StyleColors{}, Unsupported},
		{"unknown", `<WidgetStyle name="Unmapped" fgColor="123456"/>`, preferences.StyleColors{}, Unsupported},
		{"foreground only", `<WidgetStyle name="Default Style" fgColor="123456" bgColor="FFFFFF" colorStyle="1"/>`, preferences.StyleColors{1: "#123456"}, Importable},
		{"background only", `<WidgetStyle name="Default Style" fgColor="123456" bgColor="ABCDEF" colorStyle="2"/>`, preferences.StyleColors{0: "#ABCDEF"}, Importable},
		{"duplicate token", `<WidgetStyle name="KEYWORD" fgColor="123456"/><WidgetStyle name="KEYWORDS" fgColor="654321"/>`, preferences.StyleColors{2: "#123456"}, Degraded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Load(source(t, "stylers.xml", "<NotepadPlus><GlobalStyles>"+tc.styles+"</GlobalStyles></NotepadPlus>"))
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Items) != 1 || p.Items[0].Status != tc.status {
				t.Fatalf("%+v", p.Items)
			}
			if tc.status != Unsupported && (len(p.Themes) != 1 || p.Themes[0].Colors != tc.want) {
				t.Fatalf("%+v", p.Themes)
			}
		})
	}
}

func TestThemeSelection(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts ApplyOptions
		want string
		fail bool
	}{
		{"default", ApplyOptions{}, "#111111", false},
		{"select", ApplyOptions{ThemeName: "themes/dark.xml", TargetTheme: preferences.ModernDark}, "#222222", false},
		{"missing", ApplyOptions{ThemeName: "missing"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &Plan{Themes: []ThemeColors{{"stylers.xml", preferences.StyleColors{0: "#111111"}}, {"themes/dark.xml", preferences.StyleColors{0: "#222222"}}}}
			w := &patchWriter{}
			_, err := Apply(p, w, tc.opts)
			if (err != nil) != tc.fail {
				t.Fatal(err)
			}
			if !tc.fail && (w.patch.Styles == nil || w.patch.Styles.Colors[0] != tc.want) {
				t.Fatalf("%+v", w.patch)
			}
			if tc.fail && len(w.calls) != 0 {
				t.Fatal("invalid selection wrote")
			}
		})
	}
}

type patchWriter struct {
	recordingWriter
	patch PreferencesPatch
}

func (w *patchWriter) MergePreferences(p PreferencesPatch) error {
	w.patch = p
	return w.save(Preference)
}

func TestNoCommandsExecute(t *testing.T) {
	marker := filepath.Join(tempDir(t), "not-created")
	data := `<NotepadPlus><UserDefinedCommands><Command name="$(touch data)" Key="0">touch '` + filepath.ToSlash(marker) + `'</Command></UserDefinedCommands></NotepadPlus>`
	p, err := Load(source(t, "shortcuts.xml", data))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.RunCommands) != 1 {
		t.Fatalf("%+v", p.Items)
	}
	if _, err := Apply(p, &recordingWriter{}, ApplyOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("command was executed")
	}
}

func TestRunNonPortableAndInvalid(t *testing.T) {
	for _, tc := range []struct {
		name, template string
		platform       string
	}{
		{"unknown", "tool $(UNKNOWN)", "windows"},
		{"unterminated", "tool $(BAD", "linux"},
		{"windows environment", "tool %TEMP%", "linux"},
		{"windows executable", "cmd.exe /c echo synthetic", "darwin"},
		{"backslash", `"C:\Synthetic\tool.exe"`, "windows"},
		{"shell", "tool | tool", "windows"},
		{"bad quote", `tool "unterminated`, "linux"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := validateRun(runcommand.Named{Name: "Tool", Template: tc.template}, tc.platform); err == nil {
				t.Fatal("invalid/nonportable template accepted")
			}
		})
	}
}

func TestDetectPlatform(t *testing.T) {
	base := tempDir(t)
	if err := os.Mkdir(filepath.Join(base, "Notepad++"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		platform, base string
		want           int
	}{{"windows", base, 1}, {"windows", "", 0}, {"windows", filepath.Join(base, "missing"), 0}, {"darwin", base, 0}, {"linux", base, 0}} {
		t.Run(tc.platform+tc.base, func(t *testing.T) {
			if got := detect(tc.platform, tc.base); len(got) != tc.want {
				t.Fatal(got)
			}
		})
	}
}

func TestSourceSymlinksAndAllOrNothing(t *testing.T) {
	for _, kind := range []string{"root", "ancestor", "theme directory", "theme file", "inside symlink"} {
		t.Run(kind, func(t *testing.T) {
			base := tempDir(t)
			realDir := filepath.Join(base, "real")
			if err := os.Mkdir(realDir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(realDir, "config.xml"), []byte("<NotepadPlus/>"), 0600); err != nil {
				t.Fatal(err)
			}
			link, target, loadDir := filepath.Join(base, "link"), realDir, ""
			switch kind {
			case "root":
				loadDir = link
			case "ancestor":
				if err := os.Mkdir(filepath.Join(realDir, "child"), 0700); err != nil {
					t.Fatal(err)
				}
				loadDir = filepath.Join(link, "child")
			case "theme directory":
				link = filepath.Join(base, "themes")
				loadDir = base
			case "theme file":
				link = filepath.Join(base, "theme.xml")
				target = filepath.Join(realDir, "config.xml")
				loadDir = base
			case "inside symlink":
				link = filepath.Join(realDir, "stylers.xml")
				target = filepath.Join(realDir, "config.xml")
				loadDir = realDir
			}
			if err := os.Symlink(target, link); err != nil {
				t.Skip(err)
			}
			if p, err := Load(loadDir); err == nil || p != nil {
				t.Fatalf("%+v %v", p, err)
			}
		})
	}
	t.Run("later malformed file", func(t *testing.T) {
		dir := source(t, "userDefineLang.xml", `<NotepadPlus><UserLang name="Valid"/></NotepadPlus>`)
		if err := os.WriteFile(filepath.Join(dir, "config.xml"), []byte("<NotepadPlus>"), 0600); err != nil {
			t.Fatal(err)
		}
		if p, err := Load(dir); err == nil || p != nil {
			t.Fatal("partial plan escaped")
		}
	})
}

func TestApplyFixedAndPhysicalConflicts(t *testing.T) {
	for _, key := range []string{"C", "Tab"} {
		t.Run(key, func(t *testing.T) {
			w := &recordingWriter{}
			_, err := Apply(&Plan{Shortcuts: []ShortcutOverride{{"Save", shortcuts.Chord{Modifiers: shortcuts.Primary, Key: key}}}}, w, ApplyOptions{Conflict: ConflictOverwrite})
			if err != nil {
				t.Fatal(err)
			}
			if key == "C" {
				if _, ok := w.shortcuts["Save"]; ok {
					t.Fatal("displaced fixed Copy")
				}
			} else if !w.shortcuts["Next Tab"].Empty() || w.shortcuts["Save"].Key != "Tab" {
				t.Fatal("missed Primary/Control physical conflict")
			}
		})
	}
}

func TestApplyAllDestinations(t *testing.T) {
	p, err := LoadWithOptions("testdata/windows", LoadOptions{Platform: "windows", PathAccessible: func(string) bool { return true }})
	if err != nil {
		t.Fatal(err)
	}
	w := &recordingWriter{}
	r, err := Apply(p, w, ApplyOptions{Conflict: ConflictSkip})
	if err != nil || len(r.Completed) != 6 || len(r.Pending) != 0 || len(w.calls) != 7 {
		t.Fatalf("%+v %v %v", r, err, w.calls)
	}
}

func TestApplyAggregateStorageLimits(t *testing.T) {
	// Each candidate is valid; the combined target must be rejected before Backup.
	macros := []macro.Named{}
	for i := 0; i < 3; i++ {
		macros = append(macros, macro.Named{Name: fmt.Sprintf("Macro%d", i), Steps: []macro.Step{{Kind: macro.TextStep, TextKind: app.TextInsert, Text: strings.Repeat("x", 400<<10)}}})
	}
	w := &recordingWriter{}
	if _, err := Apply(&Plan{Macros: macros}, w, ApplyOptions{}); err == nil || len(w.calls) != 0 {
		t.Fatal("oversized merged macros reached writer")
	}
}

func TestUDLRenameReservesIncomingNames(t *testing.T) {
	w := &recordingWriter{}
	p := &Plan{UDLs: []syntax.UDL{{Name: "Demo"}, {Name: "Demo (2)"}}}
	_, err := Apply(p, w, ApplyOptions{Conflict: ConflictRename, Existing: Existing{UDLs: []syntax.UDL{{Name: "Demo"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(w.udls) != 3 || w.udls[1].Name != "Demo (3)" || w.udls[2].Name != "Demo (2)" {
		t.Fatalf("%+v", w.udls)
	}
}

func TestMacroNumericEntitiesFollowNPP(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"&#x03C0;", "&#x03C0;"}, {"&#960;", "&#960;"}, {"&#x41;", "A"}, {"&amp;#x41;", "&#x41;"}, {"&#x0D;&#x0A;", "\n"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			p, err := Load(source(t, "shortcuts.xml", `<NotepadPlus><Macros><Macro name="Synthetic"><Action type="1" message="2170" sParam="`+tc.source+`"/></Macro></Macros></NotepadPlus>`))
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Macros) != 1 || p.Macros[0].Steps[0].Text != tc.want {
				t.Fatalf("%+v", p.Macros)
			}
		})
	}
}

func TestSessionPreservesExistingValidation(t *testing.T) {
	t.Run("unclean native folder", func(t *testing.T) {
		path := tempDir(t) + string(os.PathSeparator) + "."
		data := `<NotepadPlus><Session><mainView/><subView/><FileBrowser><root foldername="` + path + `"/></FileBrowser></Session></NotepadPlus>`
		if p, err := LoadWithOptions(source(t, "session.xml", data), LoadOptions{PathAccessible: func(string) bool { return true }}); err == nil || p != nil {
			t.Fatal("sanitization bypassed LoadNPP folder validation")
		}
	})
	t.Run("unknown view element", func(t *testing.T) {
		path := filepath.Join(tempDir(t), "synthetic.txt")
		data := `<NotepadPlus><Session><mainView activeIndex="0"><Ignored/><File filename="` + path + `"/></mainView><subView/></Session></NotepadPlus>`
		p, err := LoadWithOptions(source(t, "session.xml", data), LoadOptions{PathAccessible: func(string) bool { return true }})
		if err != nil || p.Session == nil || len(p.Session.Main) != 1 || p.Session.ActiveMain != 0 {
			t.Fatalf("%+v %v", p, err)
		}
	})
}

func TestPublishedConfigAttributes(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		wrap       *bool
		tabs       int
		lines      *bool
	}{
		{"wrap off", `<GUIConfig name="ScintillaPrimaryView" Wrap="no" lineWrapMethod="aligned" lineNumberMargin="hide"/>`, new(false), 0, new(false)},
		{"wrap on", `<GUIConfig name="ScintillaPrimaryView" Wrap="yes" lineWrapMethod="indent" lineNumberMargin="show"/>`, new(true), 0, new(true)},
		{"wrap method alone", `<GUIConfig name="ScintillaPrimaryView" lineWrapMethod="aligned"/>`, nil, 0, nil},
		{"singular tab setting", `<GUIConfig name="TabSetting" size="6" replaceBySpace="yes"/>`, nil, 6, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Load(source(t, "config.xml", "<NotepadPlus><GUIConfigs>"+tc.text+"</GUIConfigs></NotepadPlus>"))
			if err != nil {
				t.Fatal(err)
			}
			if (p.Preferences.Wrap == nil) != (tc.wrap == nil) || tc.wrap != nil && *p.Preferences.Wrap != *tc.wrap {
				t.Fatalf("wrap=%v", p.Preferences.Wrap)
			}
			if (p.Preferences.LineNumbers == nil) != (tc.lines == nil) || tc.lines != nil && *p.Preferences.LineNumbers != *tc.lines {
				t.Fatal("line numbers missing")
			}
			if tc.tabs > 0 && (p.Preferences.TabWidth == nil || *p.Preferences.TabWidth != tc.tabs || *p.Preferences.IndentMode != "spaces") {
				t.Fatal("TabSetting was ignored")
			}
		})
	}
}

func TestOSProvidedTempDirectory(t *testing.T) {
	// On macOS the OS exposes /var/folders through its own /var alias.
	// A normal directory returned by the OS must work without caller cleanup.
	if p, err := Load(t.TempDir()); err != nil || p == nil {
		t.Fatalf("%+v %v", p, err)
	}
}
