package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
)

func TestFormatDocumentContextMenuJSONUndoRedoAndCRLF(t *testing.T) {
	for _, ending := range []string{"\n", "\r\n"} {
		t.Run(ending, func(t *testing.T) {
			state, driver := startDriver(t)
			state.chineseUI = false
			path := filepath.Join(t.TempDir(), "minified.json")
			const raw = `{"b":[1,2],"a":{"x":true}}`
			if err := os.WriteFile(path, []byte(raw+ending), 0600); err != nil {
				t.Fatal(err)
			}
			if err := state.space.Open(path); err != nil {
				t.Fatal(err)
			}
			doc := state.space.Current()
			state.showInActivePane(doc)
			if err := driver.Pump(); err != nil {
				t.Fatal(err)
			}
			rightClickEditor(t, driver, editorID)
			hit, ok := contextMenuHit(driver, formatDocumentCommand)
			if !ok || hit.Disabled {
				t.Fatalf("context Format Document unavailable for .json: ok=%v hit=%+v", ok, hit)
			}
			clickContextMenu(t, driver, formatDocumentCommand)
			want := strings.Join([]string{
				`{`,
				`  "b": [`,
				`    1,`,
				`    2`,
				`  ],`,
				`  "a": {`,
				`    "x": true`,
				`  }`,
				`}`,
				``,
			}, ending)
			if got, err := doc.TextRangeWithLineEndings(text.Range{End: doc.Editor.RuneCount()}); err != nil || got != want {
				t.Fatalf("formatted JSON = %q, %v; want %q (%s)", got, err, want, state.notice)
			}
			state.command("Undo")
			if got, err := doc.TextRangeWithLineEndings(text.Range{End: doc.Editor.RuneCount()}); err != nil || got != raw+ending || doc.Editor.CanUndo() || doc.Dirty() {
				t.Fatalf("single Undo = %q, %v, dirty=%v", got, err, doc.Dirty())
			}
			state.command("Redo")
			if got, err := doc.TextRangeWithLineEndings(text.Range{End: doc.Editor.RuneCount()}); err != nil || got != want || doc.Editor.CanRedo() {
				t.Fatalf("single Redo = %q, %v", got, err)
			}
		})
	}
}

func TestFormatDocumentShortcutPaletteToolsMenuAndLanguages(t *testing.T) {
	state, driver := startDriver(t)
	state.chineseUI = false

	// 1. Alt+Shift+F shortcut on .go
	goPath := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(goPath, []byte("package main\nfunc main(){println(1)}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := state.space.Open(goPath); err != nil {
		t.Fatal(err)
	}
	goDoc := state.space.Current()
	state.showInActivePane(goDoc)
	clickID(t, driver, editorID)
	if handled, err := driver.ShortcutChord(gfx.ModifierAlt|gfx.ModifierShift, 'f'); err != nil || !handled {
		t.Fatalf("Alt+Shift+F not handled: handled=%v err=%v", handled, err)
	}
	if got := goDoc.Editor.String(); got != "package main\n\nfunc main() { println(1) }\n" {
		t.Fatalf("Go format via shortcut = %q (%s)", got, state.notice)
	}

	// 2. Tools menu -> Format Document on .css with TabWidth=4 spaces
	state.indentMode = "spaces"
	state.tabWidth = 4
	cssPath := filepath.Join(t.TempDir(), "style.css")
	if err := os.WriteFile(cssPath, []byte("body{color:red}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := state.space.Open(cssPath); err != nil {
		t.Fatal(err)
	}
	cssDoc := state.space.Current()
	state.showInActivePane(cssDoc)
	clickID(t, driver, menuScope.At(7))
	clickMenuLabel(t, driver, formatDocumentCommand)
	if got := cssDoc.Editor.String(); got != "body {\n    color: red;\n}" {
		t.Fatalf("CSS format via Tools menu = %q (%s)", got, state.notice)
	}

	// 3. Command Palette (bilingual) on .sql
	state.indentMode = "language"
	state.chineseUI = true
	sqlPath := filepath.Join(t.TempDir(), "query.sql")
	if err := os.WriteFile(sqlPath, []byte("select id from users where active=1;"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := state.space.Open(sqlPath); err != nil {
		t.Fatal(err)
	}
	sqlDoc := state.space.Current()
	state.showInActivePane(sqlDoc)
	pressPaletteShortcut(t, driver, gfx.ModifierShift)
	if err := driver.Type("格式化文档"); err != nil {
		t.Fatal(err)
	}
	if len(state.commandPalette.matches) == 0 || state.commandPalette.matches[0].command != formatDocumentCommand {
		t.Fatalf("palette did not surface Format Document: %+v", state.commandPalette.matches)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if got := sqlDoc.Editor.String(); got != "SELECT id\nFROM users\nWHERE active = 1;" {
		t.Fatalf("SQL format via palette = %q (%s)", got, state.notice)
	}

	// 4. HTML, TypeScript, JSON5 via command dispatch
	for _, tc := range []struct {
		name, src, wantSub string
	}{
		{"index.html", "<div><p>hi</p></div>", "<div>\n  <p>hi</p>\n</div>"},
		{"app.ts", "function f(x:number){return x+1;}", "function f(x: number) {\n  return x + 1;\n}"},
		{"config.json5", "{// c\na:1}", "{\n  // c\n  a: 1\n}"},
	} {
		path := filepath.Join(t.TempDir(), tc.name)
		if err := os.WriteFile(path, []byte(tc.src), 0600); err != nil {
			t.Fatal(err)
		}
		if err := state.space.Open(path); err != nil {
			t.Fatal(err)
		}
		doc := state.space.Current()
		state.showInActivePane(doc)
		state.command(formatDocumentCommand)
		if got := doc.Editor.String(); got != tc.wantSub {
			t.Errorf("%s formatted = %q, want %q (notice=%q)", tc.name, got, tc.wantSub, state.notice)
		}
	}
}

func TestFormatDocumentUnsupportedReadOnlyLargeAndErrors(t *testing.T) {
	state, driver := startDriver(t)
	state.chineseUI = true
	state.autoDetectLanguage = false
	doc := state.space.Current()
	doc.Editor.Insert(`{"a":1}`)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	// Normal Text untitled doc: disabled in context menu, clear notice via command
	rightClickEditor(t, driver, editorID)
	if hit, ok := contextMenuHit(driver, "格式化文档"); !ok || !hit.Disabled {
		t.Fatalf("Normal Text context Format Document should be disabled: ok=%v hit=%+v", ok, hit)
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	state.command(formatDocumentCommand)
	if got := state.statusMessage(state.notice); !strings.Contains(got, "暂不支持格式化") || !strings.Contains(got, "纯文本") {
		t.Fatalf("unsupported language notice = %q (raw=%q)", got, state.notice)
	}

	// Switch language to JSON -> context menu enables and formats!
	state.command("JSON")
	rightClickEditor(t, driver, editorID)
	clickContextMenu(t, driver, "格式化文档")
	if doc.Editor.String() != "{\n  \"a\": 1\n}" {
		t.Fatalf("JSON after Language switch = %q", doc.Editor.String())
	}

	// Read-only protection
	state.readOnly[doc] = true
	before := doc.Editor.String()
	doc.Editor.Insert(" ")
	state.command(formatDocumentCommand)
	if doc.Editor.String() != " "+before || state.notice != "Read-only document" {
		t.Fatalf("read-only doc mutated or wrong notice: %q / %q", doc.Editor.String(), state.notice)
	}
	state.readOnly[doc] = false

	// Invalid syntax leaves document untouched and surfaces line/column error
	badJSON := "{\n  \"a\": ]\n}"
	doc.Editor.SetSelection(text.Range{End: doc.Editor.RuneCount()})
	doc.Editor.Insert(badJSON)
	doc.Editor.ClearHistory()
	state.command(formatDocumentCommand)
	if doc.Editor.String() != badJSON || doc.Editor.CanUndo() || !strings.Contains(state.notice, "line 2") {
		t.Fatalf("invalid JSON modified doc or lost error: %q / %q", doc.Editor.String(), state.notice)
	}

	// Large-document protection
	oldLight, oldLarge := document.LightweightThreshold, document.LargeFileThreshold
	document.LightweightThreshold, document.LargeFileThreshold = 64, 128
	t.Cleanup(func() { document.LightweightThreshold, document.LargeFileThreshold = oldLight, oldLarge })
	bigPath := filepath.Join(t.TempDir(), "big.json")
	if err := os.WriteFile(bigPath, []byte(`{"x":"`+strings.Repeat("a", 80)+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := state.space.Open(bigPath); err != nil {
		t.Fatal(err)
	}
	big := state.space.Current()
	state.showInActivePane(big)
	state.command(formatDocumentCommand)
	if big.Dirty() || big.Editor.CanUndo() || !strings.Contains(strings.ToLower(state.notice), "large") {
		t.Fatalf("large document was not blocked: notice=%q", state.notice)
	}
}
