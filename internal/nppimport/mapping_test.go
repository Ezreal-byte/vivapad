package nppimport

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"vivapad/internal/document"
	"vivapad/internal/macro"
	"vivapad/internal/preferences"
	"vivapad/internal/shortcuts"
	"vivapad/internal/syntax"
)

func TestSyntheticSets(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		udls, macros, runs, themes int
	}{
		{"windows", 1, 1, 1, 1}, {"minimal", 1, 0, 0, 0}, {"custom", 1, 1, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := LoadWithOptions(filepath.Join("testdata", tc.name), LoadOptions{Platform: "linux"})
			if err != nil {
				t.Fatal(err)
			}
			if len(p.UDLs) != tc.udls || len(p.Macros) != tc.macros || len(p.RunCommands) != tc.runs || len(p.Themes) != tc.themes {
				t.Fatalf("%+v", p)
			}
			total := 0
			for _, n := range p.Summary() {
				total += n
			}
			if total != len(p.Items) {
				t.Fatal("summary lost items")
			}
			if tc.name == "windows" {
				u := p.UDLs[0]
				if u.Name != "示例语言" || !reflect.DeepEqual(u.Extensions, []string{"demo", "演示"}) || u.LineComment != "//" || u.BlockStart != "/*" || u.BlockEnd != "*/" || !reflect.DeepEqual(u.Quotes, []string{`"`, "'"}) {
					t.Fatalf("%+v", u)
				}
				if !reflect.DeepEqual(u.Keywords, []string{"开始", "结束", "if", "else", "return"}) {
					t.Fatalf("%+v", u.Keywords)
				}
				if p.Session != nil || p.Summary()[Skipped] < 2 {
					t.Fatal("Windows paths leaked into Linux session")
				}
				colors := p.Themes[0].Colors
				if colors[0] != "#F0E0D0" || colors[1] != "#112233" || colors[2] != "#123456" || colors[3] != "#AA5500" || colors[4] != "#008833" || colors[5] != "#663399" {
					t.Fatalf("RGB mapping: %v", colors)
				}
				doc := document.New("synthetic")
				if err := macro.Play(doc, p.Macros[0].Steps, 1); err != nil {
					t.Fatal(err)
				}
				if doc.Editor.String() != "你好\n\n" {
					t.Fatalf("macro output %q", doc.Editor.String())
				}
			}
		})
	}
}

func TestUDLValidation(t *testing.T) {
	for _, tc := range []struct {
		name, attrs, lists string
		want               Status
	}{
		{"empty name", `name="" ext="x"`, "", Unsupported},
		{"long name", `name="` + strings.Repeat("x", 97) + `"`, "", Unsupported},
		{"control name", `name="bad&#10;name"`, "", Unsupported},
		{"invalid extension", `name="Demo" ext="*.demo"`, "", Unsupported},
		{"repeated extension", `name="Demo" ext="x .X"`, "", Unsupported},
		{"invalid keyword", `name="Demo"`, `<Keywords name="Keywords1">not-a-word</Keywords>`, Unsupported},
		{"partial block", `name="Demo"`, `<Keywords name="Comments">00 01 02 03/* 04</Keywords>`, Unsupported},
		{"same marker", `name="Demo"`, `<Keywords name="Comments">00# 01 02 03# 04!</Keywords>`, Unsupported},
		{"legacy version", `name="Demo" udlVersion="1.0"`, "", Unsupported},
		{"simple", `name="Demo" ext=".ABC"`, "", Importable},
		{"custom quote escape", `name="Demo"`, `<Keywords name="Delimiters">00&quot; 01! 02&quot;</Keywords>`, Degraded},
		{"asymmetric quote", `name="Demo"`, `<Keywords name="Delimiters">00[ 01 02]</Keywords>`, Degraded},
		{"line continuation", `name="Demo"`, `<Keywords name="Comments">00# 01\ 02((EOL)) 03 04</Keywords>`, Degraded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Load(source(t, "userDefineLang.xml", "<NotepadPlus><UserLang "+tc.attrs+"><KeywordLists>"+tc.lists+"</KeywordLists></UserLang></NotepadPlus>"))
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Items) != 1 || p.Items[0].Status != tc.want {
				t.Fatalf("%+v", p)
			}
			if tc.want == Unsupported && len(p.UDLs) != 0 {
				t.Fatal("invalid UDL payload retained")
			}
		})
	}
}

func TestUDLLimitsAndConflicts(t *testing.T) {
	var b strings.Builder
	b.WriteString("<NotepadPlus>")
	for i := 0; i < 65; i++ {
		fmt.Fprintf(&b, `<UserLang name="Language%d" ext="ext%d"/>`, i, i)
	}
	b.WriteString("</NotepadPlus>")
	p, err := Load(source(t, "userDefineLang.xml", b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.UDLs) != 64 || p.Items[64].Status != Unsupported {
		t.Fatal("UDL count limit not enforced")
	}
	p, err = Load(source(t, "userDefineLang.xml", `<NotepadPlus><UserLang name="Duplicate" ext="same"/><UserLang name="duplicate" ext="SAME"/></NotepadPlus>`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Items[1].Status != Degraded || !strings.Contains(p.Items[1].Reason, "name") || !strings.Contains(p.Items[1].Reason, "extension") {
		t.Fatalf("%+v", p.Items)
	}
}

func TestShortcutNamesAndModifiers(t *testing.T) {
	for _, tc := range []struct {
		name, attrs, id string
		status          Status
	}{
		{"Open", `Ctrl="yes" Key="79"`, "Open...", Importable},
		{"Go To", `Ctrl="yes" Key="71"`, "Go to Line...", Importable},
		{"Comment", `Ctrl="yes" Key="191"`, "Toggle Single Line Comment", Degraded},
		{"Save", `Ctrl="yes" Key="79"`, "Save", Degraded},
		{"Save", `Ctrl="yes" Win="yes" Key="83"`, "", Skipped},
		{"Save", `Cmd="yes" Key="83"`, "", Skipped},
		{"Save", `Ctrl="maybe" Key="83"`, "", Skipped},
		{"Save", `Key="0"`, "Save", Importable},
		{"Copy", `Ctrl="yes" Key="67"`, "", Unsupported},
		{"$(do-not-execute)", `Ctrl="yes" Key="83"`, "", Unsupported},
		{"Save", `Alt="yes" Shift="yes" Key="83"`, "Save", Importable},
	} {
		t.Run(tc.name+tc.attrs, func(t *testing.T) {
			p, err := Load(source(t, "shortcuts.xml", fmt.Sprintf(`<NotepadPlus><InternalCommands><Command name="%s" %s/></InternalCommands></NotepadPlus>`, tc.name, tc.attrs)))
			if err != nil {
				t.Fatal(err)
			}
			if p.Items[0].Status != tc.status {
				t.Fatalf("%+v", p.Items)
			}
			if tc.id != "" && (len(p.Shortcuts) != 1 || p.Shortcuts[0].CommandID != tc.id) {
				t.Fatalf("%+v", p.Shortcuts)
			}
			if tc.name == "Save" && strings.HasPrefix(tc.attrs, `Alt=`) && p.Shortcuts[0].Chord.Modifiers != shortcuts.Alt|shortcuts.Shift {
				t.Fatal("Alt/Shift lost")
			}
		})
	}
	t.Run("same batch", func(t *testing.T) {
		p, err := Load(source(t, "shortcuts.xml", `<NotepadPlus><InternalCommands><Command name="Save" Ctrl="yes" Key="81"/><Command name="Close" Ctrl="yes" Key="81"/></InternalCommands></NotepadPlus>`))
		if err != nil {
			t.Fatal(err)
		}
		if p.Items[1].Status != Degraded || !strings.Contains(p.Items[1].Reason, "batch") {
			t.Fatalf("%+v", p.Items)
		}
	})
}

func TestMacroWholeRejection(t *testing.T) {
	for _, tc := range []struct {
		name, action string
		want         Status
	}{
		{"text", `type="1" message="2170" wParam="0" lParam="0" sParam="hello"`, Importable},
		{"newline", `type="0" message="2329"`, Importable},
		{"backspace", `type="0" message="2326"`, Importable},
		{"left", `type="0" message="2304"`, Importable},
		{"line end", `type="0" message="2314"`, Importable},
		{"tab", `type="0" message="2327"`, Importable},
		{"outdent", `type="0" message="2328"`, Importable},
		{"delete line", `type="0" message="2338"`, Importable},
		{"duplicate", `type="0" message="2404"`, Importable},
		{"search", `type="3" message="1700"`, Unsupported},
		{"menu", `type="2" message="0" wParam="41006"`, Unsupported},
		{"undo", `type="0" message="2176"`, Unsupported},
		{"parameter", `type="0" message="2326" wParam="9"`, Unsupported},
		{"position insertion", `type="1" message="2003" wParam="22" sParam="x"`, Unsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Load(source(t, "shortcuts.xml", `<NotepadPlus><Macros><Macro name="Synthetic" Key="0"><Action type="1" message="2170" sParam="prefix"/><Action `+tc.action+`/></Macro></Macros></NotepadPlus>`))
			if err != nil {
				t.Fatal(err)
			}
			if p.Items[0].Status != tc.want {
				t.Fatalf("%+v", p.Items)
			}
			if tc.want == Unsupported && len(p.Macros) != 0 {
				t.Fatal("partially imported an unsupported macro")
			}
			if tc.name == "left" && p.Macros[0].Steps[1].Command != app.TextMoveLeft {
				t.Fatal("wrong Scintilla message mapping")
			}
		})
	}
}

func TestRunVariables(t *testing.T) {
	for _, variable := range []string{"FULL_CURRENT_PATH", "CURRENT_DIRECTORY", "FILE_NAME", "NAME_PART", "EXT_PART", "CURRENT_WORD", "CURRENT_LINE", "CURRENT_COLUMN", "CURRENT_LINESTR", "NPP_DIRECTORY", "NPP_FULL_FILE_PATH", "UNKNOWN"} {
		t.Run(variable, func(t *testing.T) {
			p, err := Load(source(t, "shortcuts.xml", `<NotepadPlus><UserDefinedCommands><Command name="Tool" Key="0">tool "$(`+variable+`)"</Command></UserDefinedCommands></NotepadPlus>`))
			if err != nil {
				t.Fatal(err)
			}
			want := Importable
			if strings.HasPrefix(variable, "NPP_") {
				want = Degraded
			}
			if variable == "UNKNOWN" {
				want = Unsupported
			}
			if p.Items[0].Status != want {
				t.Fatalf("%+v", p.Items)
			}
			if variable != "UNKNOWN" && p.RunCommands[0].Template != `tool "$(`+variable+`)"` {
				t.Fatal("variable text changed")
			}
		})
	}
}

func TestSessionPlatforms(t *testing.T) {
	for _, platform := range []string{"windows", "linux", "darwin"} {
		t.Run(platform, func(t *testing.T) {
			p, err := LoadWithOptions("testdata/windows", LoadOptions{Platform: platform, PathAccessible: func(string) bool { return true }})
			if err != nil {
				t.Fatal(err)
			}
			if platform == "windows" {
				if p.Session == nil || len(p.Session.Main) != 1 || p.Session.Main[0].Path != `C:\Synthetic\demo.txt` || p.Session.ActiveView != 1 || p.Session.Main[0].StartPos != 1 || !p.Session.Main[0].ReadOnly || p.Session.Main[0].Marks[0] != 2 || p.Session.FolderRoots[0].Path != `C:\Synthetic` {
					t.Fatalf("%+v", p.Session)
				}
			} else if p.Session != nil {
				t.Fatal("foreign paths imported")
			}
		})
	}
	for _, tc := range []struct {
		path, platform string
		want           bool
	}{
		{`C:\Synthetic\x.txt`, "windows", true}, {`C:/Synthetic/x.txt`, "windows", true}, {`\\server\share\x.txt`, "windows", true},
		{`C:x.txt`, "windows", false}, {`\rooted`, "windows", false}, {"/tmp/x", "windows", false}, {`C:\Synthetic\..\x`, "windows", false},
		{`C:\Synthetic\x.txt`, "linux", false}, {"/synthetic/x", "linux", true}, {"relative.txt", "linux", false}, {"/synthetic/../x", "linux", false},
	} {
		t.Run(tc.platform+tc.path, func(t *testing.T) {
			if got := portableAbsolute(tc.path, tc.platform); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestSessionRetainsAccessibleEntries(t *testing.T) {
	dir := tempDir(t)
	path := filepath.Join(dir, "exists.txt")
	if err := os.WriteFile(path, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	// XML-escape the generated path rather than embedding any real user path in a fixture.
	path = strings.ReplaceAll(path, "&", "&amp;")
	p, err := Load(source(t, "session.xml", `<NotepadPlus><Session activeView="1"><mainView activeIndex="1"><File filename="relative"/><File filename="`+path+`"/></mainView><subView activeIndex="0"><File filename="C:\Synthetic\missing.txt"/></subView></Session></NotepadPlus>`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Session == nil || p.Session.ActiveView != 0 || p.Session.ActiveMain != 0 || len(p.Session.Main) != 1 {
		t.Fatalf("%+v", p.Session)
	}
	if runtime.GOOS != "windows" && p.Summary()[Skipped] != 2 {
		t.Fatalf("%+v", p.Summary())
	}
}

func TestStylePatchPreservesOtherFields(t *testing.T) {
	base := preferences.Default()
	base.Styles.Dark[3] = "#ABCDEF"
	base.Styles.Light[2] = "#111111"
	p := PreferencesPatch{Styles: &StylePatch{preferences.ModernDark, preferences.StyleColors{2: "#123456"}}}
	got := p.Merge(base)
	if got.Styles.Dark[2] != "#123456" || got.Styles.Dark[3] != "#ABCDEF" || got.Styles.Light != base.Styles.Light {
		t.Fatalf("%+v", got)
	}
}

func TestUDLExtensionPolicy(t *testing.T) {
	for _, policy := range []ConflictPolicy{ConflictSkip, ConflictOverwrite, ConflictRename} {
		t.Run(fmt.Sprint(policy), func(t *testing.T) {
			w := &recordingWriter{}
			p := &Plan{UDLs: []syntax.UDL{{Name: "New", Extensions: []string{"same"}}}}
			old := Existing{UDLs: []syntax.UDL{{Name: "Old", Extensions: []string{"same"}}}}
			if _, err := Apply(p, w, ApplyOptions{Conflict: policy, Existing: old}); err != nil {
				t.Fatal(err)
			}
			owner := 0
			if policy == ConflictOverwrite {
				owner = 1
			}
			if len(w.udls[owner].Extensions) != 1 || len(w.udls[1-owner].Extensions) != 0 {
				t.Fatalf("%+v", w.udls)
			}
		})
	}
}
