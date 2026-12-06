package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/macro"
	"vivapad/internal/nppimport"
	"vivapad/internal/preferences"
	"vivapad/internal/runcommand"
	"vivapad/internal/session"
	"vivapad/internal/syntax"
)

func startNPPDriver(t *testing.T) (*model, *app.Driver) {
	t.Helper()
	state := nppWriterModel(t)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return state, driver
}

// Wait on the worker's actual completion, not a short wall-clock deadline.
func finishNPPJob(t *testing.T, state *model, driver *app.Driver) {
	t.Helper()
	if state.nppImport.job != nil {
		<-state.nppImport.job.done
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if state.nppImport.job != nil {
		t.Fatal("reply not consumed")
	}
}
func loadNPPFixture(t *testing.T, state *model, driver *app.Driver) {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "internal", "nppimport", "testdata", "windows"))
	if err != nil {
		t.Fatal(err)
	}
	state.nppImport.root = text.NewEditor(path)
	clickID(t, driver, nppLoadID)
	finishNPPJob(t, state, driver)
	if state.nppImport.plan == nil {
		t.Fatalf("load failed: %s", state.nppImport.message)
	}
}

func TestNPPImportDialogEndToEnd(t *testing.T) {
	state, driver := startNPPDriver(t)
	clickID(t, driver, menuScope.At(6))
	clickID(t, driver, menuItemScope.At(slices.Index(menuCommands[6], nppImportCommand)))
	if state.nppImport == nil || !batchConvertHit(t, driver, nppApplyID).Disabled {
		t.Fatal("dialog not opened safely")
	}
	state.nppImport.platform = "linux"
	loadNPPFixture(t, state, driver)
	counts := state.nppImport.plan.Summary()
	if counts[nppimport.Importable] != 7 || counts[nppimport.Degraded] != 3 || counts[nppimport.Skipped] != 4 || counts[nppimport.Unsupported] != 4 {
		t.Fatalf("preview counts: %+v", counts)
	}

	if _, err := os.Stat(state.udlPath); !os.IsNotExist(err) {
		t.Fatal("preview wrote UDLs")
	}
	clickID(t, driver, nppApplyID)
	finishNPPJob(t, state, driver)
	if state.nppImport.err != nil {
		t.Fatalf("apply: %s", state.nppImport.message)
	}
	if !state.wrap || state.indentMode != "spaces" || len(state.udls) != 1 || len(state.namedMacros) != 1 || len(state.namedRuns) != 1 {
		t.Fatalf("live state not reloaded: %s", state.nppImport.message)
	}
	udls, e := syntax.LoadUDLs(state.udlPath)
	if e != nil || len(udls) != 1 {
		t.Fatalf("udls: %v %v", udls, e)
	}
	macros, e := macro.LoadNamed(state.namedMacroPath)
	if e != nil || len(macros) != 1 {
		t.Fatalf("macros: %v %v", macros, e)
	}
	runs, e := runcommand.Load(state.runPath)
	if e != nil || len(runs) != 1 {
		t.Fatalf("runs: %v %v", runs, e)
	}
	if state.shortcuts.Binding("Save").Key != "S" || state.nppImport.backupDir == "" || !batchConvertHit(t, driver, nppApplyID).Disabled {
		t.Fatal("final state missing")
	}
	// Imported Run commands remain data: no launch/confirmation dialog is opened.
	if state.m5 != nil {
		t.Fatal("import executed a command")
	}
	clickID(t, driver, nppCloseID)
	if state.nppImport != nil {
		t.Fatal("close failed")
	}
}

func TestNPPImportDialogChineseDarkAndBackupFailure(t *testing.T) {
	state, driver := startNPPDriver(t)
	state.language = "zh-CN"
	state.resolveInterfaceLanguage()
	state.themeChoice = preferences.ModernDark
	if err := os.WriteFile(filepath.Join(filepath.Dir(state.sessionPath), "backups"), []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	state.openNPPImportDialog()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if batchConvertHit(t, driver, nppApplyID).Label != "导入" {
		t.Fatal("Chinese label missing")
	}
	loadNPPFixture(t, state, driver)
	clickID(t, driver, nppApplyID)
	finishNPPJob(t, state, driver)
	if state.nppImport.err == nil || !strings.Contains(state.nppImport.message, "备份失败") || len(state.udls) != 0 {
		t.Fatalf("failure not shown: %s", state.nppImport.message)
	}
	if _, err := os.Stat(state.udlPath); !os.IsNotExist(err) {
		t.Fatal("configuration written after failed backup")
	}
}

func TestNPPImportDuplicateClickProtection(t *testing.T) {
	state, driver := startNPPDriver(t)
	state.openNPPImportDialog()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	loadNPPFixture(t, state, driver)
	state.applyNPPImport()
	job := state.nppImport.job
	state.applyNPPImport()
	state.loadNPPImport()
	if state.nppImport.job != job || state.closeNPPImportDialog() {
		t.Fatal("busy job replaced or closed")
	}
	finishNPPJob(t, state, driver)
	backup := state.nppImport.backupDir
	state.applyNPPImport()
	if state.nppImport.job != nil || backup != state.nppImport.backupDir {
		t.Fatal("completed plan applied twice")
	}
}

func TestNPPImportRedactedLoadErrorAndExternalText(t *testing.T) {
	state, driver := startNPPDriver(t)
	state.openNPPImportDialog()
	state.nppImport.root = text.NewEditor(filepath.Join(t.TempDir(), "private-person-name"))
	state.loadNPPImport()
	finishNPPJob(t, state, driver)
	if state.nppImport.err == nil || strings.Contains(state.nppImport.message, "private-person-name") {
		t.Fatal("source path exposed")
	}
	value := nppImportText(strings.Repeat("界", 300) + "\n\x1b\u202e")
	if utf8.RuneCountInString(value) > 200 || strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		t.Fatal("unsafe external text")
	}
}

func TestNPPImportForeignSessionPreview(t *testing.T) {
	for _, platform := range []string{"linux", "darwin"} {
		t.Run(platform, func(t *testing.T) {
			state, driver := startNPPDriver(t)
			state.openNPPImportDialog()
			state.nppImport.platform = platform
			if err := driver.Pump(); err != nil {
				t.Fatal(err)
			}
			loadNPPFixture(t, state, driver)
			if state.nppImport.plan.Session != nil || state.nppImport.plan.Summary()[nppimport.Skipped] < 3 {
				t.Fatalf("foreign paths not skipped: %+v", state.nppImport.plan)
			}
		})
	}
}

func TestNPPImportPolicies(t *testing.T) {
	for _, policy := range []nppimport.ConflictPolicy{nppimport.ConflictSkip, nppimport.ConflictOverwrite, nppimport.ConflictRename} {
		t.Run(string(rune('0'+policy)), func(t *testing.T) {
			state := nppWriterModel(t)
			if err := syntax.SaveUDLs(state.udlPath, []syntax.UDL{{Name: "Same", Keywords: []string{"old"}}}); err != nil {
				t.Fatal(err)
			}
			oldMacro := macro.Named{Name: "Same", Steps: []macro.Step{{Kind: macro.TextStep, TextKind: app.TextInsert, Text: "old"}}}
			if err := macro.SaveNamed(state.namedMacroPath, []macro.Named{oldMacro}); err != nil {
				t.Fatal(err)
			}
			if err := runcommand.Save(state.runPath, []runcommand.Named{{Name: "Same", Template: "tool old"}}); err != nil {
				t.Fatal(err)
			}
			plan := &nppimport.Plan{UDLs: []syntax.UDL{{Name: "Same", Keywords: []string{"new"}}}, Macros: []macro.Named{{Name: "Same", Steps: []macro.Step{{Kind: macro.TextStep, TextKind: app.TextInsert, Text: "new"}}}}, RunCommands: []runcommand.Named{{Name: "Same", Template: "tool new"}}}
			writer := newNPPImportWriter(state, plan)
			defer writer.close()
			existing, err := writer.existing()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := nppimport.Apply(plan, writer, nppimport.ApplyOptions{Existing: existing, Conflict: policy}); err != nil {
				t.Fatal(err)
			}
			saved, err := syntax.LoadUDLs(state.udlPath)
			if err != nil {
				t.Fatal(err)
			}
			macros, err := macro.LoadNamed(state.namedMacroPath)
			if err != nil {
				t.Fatal(err)
			}
			runs, err := runcommand.Load(state.runPath)
			if err != nil {
				t.Fatal(err)
			}
			switch policy {
			case nppimport.ConflictSkip:
				if len(macros) != 1 || macros[0].Steps[0].Text != "old" || len(runs) != 1 || runs[0].Template != "tool old" {
					t.Fatal("macro/run skip")
				}
			case nppimport.ConflictOverwrite:
				if len(macros) != 1 || macros[0].Steps[0].Text != "new" || len(runs) != 1 || runs[0].Template != "tool new" {
					t.Fatal("macro/run overwrite")
				}
			case nppimport.ConflictRename:
				if len(macros) != 2 || macros[1].Name != "Same (2)" || len(runs) != 2 || runs[1].Name != "Same (2)" {
					t.Fatal("macro/run rename")
				}
			}
			switch policy {
			case nppimport.ConflictSkip:
				if saved[0].Keywords[0] != "old" {
					t.Fatal("skip")
				}
			case nppimport.ConflictOverwrite:
				if saved[0].Keywords[0] != "new" {
					t.Fatal("overwrite")
				}
			case nppimport.ConflictRename:
				if len(saved) != 2 || saved[1].Name != "Same (2)" {
					t.Fatal("rename")
				}
			}
		})
	}
}

func TestNPPImportModalTextProvider(t *testing.T) {
	state, driver := startNPPDriver(t)
	state.openNPPImportDialog()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	input := state.resolveTextInput(app.TextInputContext{ID: nppRootID})
	if input == nil || input.Editor != state.nppImport.root {
		t.Fatal("path not editable")
	}
	if state.resolveTextInput(app.TextInputContext{ID: gfx.ID{}}) != nil {
		t.Fatal("modal leaked text input")
	}
}

func TestNPPImportThemeSelectionPreservesOtherStyleTokens(t *testing.T) {
	state, driver := startNPPDriver(t)
	before := preferences.Default()
	before.Styles.Light[1] = "#102030"
	before.Styles.Light[2] = "#405060"
	if err := preferences.Save(state.preferencesPath, before); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for name, color := range map[string]string{"a.xml": "112233", "b.xml": "AABBCC"} {
		xml := `<NotepadPlus><GlobalStyles><WidgetStyle name="Default Style" bgColor="` + color + `"/></GlobalStyles></NotepadPlus>`
		if err := os.WriteFile(filepath.Join(root, name), []byte(xml), 0600); err != nil {
			t.Fatal(err)
		}
	}
	state.openNPPImportDialog()
	state.nppImport.root = text.NewEditor(root)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	clickID(t, driver, nppLoadID)
	finishNPPJob(t, state, driver)
	if state.nppImport.plan == nil || len(state.nppImport.plan.Themes) != 2 {
		t.Fatalf("missing candidates: %s", state.nppImport.message)
	}
	clickID(t, driver, nppThemeNextID)
	clickID(t, driver, nppApplyID)
	finishNPPJob(t, state, driver)
	saved, err := preferences.Load(state.preferencesPath)
	if err != nil || saved.Styles.Light[0] != "#AABBCC" || saved.Styles.Light[1] != "#102030" || saved.Styles.Light[2] != "#405060" {
		t.Fatalf("theme patch: %+v %v", saved.Styles, err)
	}
	if state.styles.Light != saved.Styles.Light {
		t.Fatal("theme not applied live")
	}
}

func TestNPPImportPartialFailureShowsBackupAndPendingSteps(t *testing.T) {
	state, driver := startNPPDriver(t)
	state.language = "zh-CN"
	state.resolveInterfaceLanguage()
	state.openNPPImportDialog()
	state.nppImport.plan = &nppimport.Plan{Items: []nppimport.Item{{Kind: nppimport.UDL, Name: "New", Status: nppimport.Importable}}, UDLs: []syntax.UDL{{Name: "New"}}, Session: &session.NPPState{Main: []session.NPPFile{{Path: filepath.Join(t.TempDir(), "missing.txt"), Encoding: 65001}}}}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	clickID(t, driver, nppApplyID)
	finishNPPJob(t, state, driver)
	dialog := state.nppImport
	if dialog.err == nil || dialog.backupDir == "" || dialog.result.Failed != nppimport.Session || !strings.Contains(dialog.message, "已备份，未完成的步骤：会话") {
		t.Fatalf("partial failure: %+v", dialog)
	}
	if len(state.udls) != 1 || len(dialog.result.Completed) != 1 || len(dialog.result.Pending) != 1 {
		t.Fatal("completed destinations not reloaded")
	}
	if !strings.Contains(state.nppImportSummary(dialog), "失败 1") {
		t.Fatal("result counts missing")
	}
}

func TestNPPImportPaletteEntryIsBilingual(t *testing.T) {
	state, driver := startNPPDriver(t)
	found := false
	for _, entry := range paletteCommands {
		if entry.command == nppImportCommand {
			found = entry.english == "Import from Notepad++" && entry.chinese == "从 Notepad++ 导入"
		}
	}
	if !found {
		t.Fatal("bilingual palette entry missing")
	}
	pressPaletteShortcut(t, driver, gfx.ModifierShift)
	if err := driver.Type("notepad"); err != nil {
		t.Fatal(err)
	}
	if len(state.commandPalette.matches) == 0 || state.commandPalette.matches[0].command != nppImportCommand {
		t.Fatalf("import palette search: %+v", state.commandPalette.matches)
	}
	clickID(t, driver, paletteRowScope.At(state.commandPalette.matches[0].position))
	if state.nppImport == nil {
		t.Fatal("palette command cannot open dialog")
	}
}

func TestNPPImportPreviewExplainsTransientSessionMetadata(t *testing.T) {
	plan := &nppimport.Plan{Session: &session.NPPState{Main: []session.NPPFile{{Path: "file", Marks: []int{1}}}, FolderRoots: []session.NPPFolderRoot{{Path: "folder", Expanded: []string{"folder/sub"}}}}, Items: []nppimport.Item{{Kind: nppimport.Session, Name: "file", Status: nppimport.Importable}, {Kind: nppimport.Session, Name: "folder", Status: nppimport.Importable}}}
	explainNPPSessionPersistence(plan)
	for _, item := range plan.Items {
		if item.Status != nppimport.Degraded || !strings.Contains(item.Reason, "after restart") {
			t.Fatalf("silent metadata loss: %+v", item)
		}
	}
	state := newModel()
	state.chineseUI = true
	if !strings.Contains(state.nppImportReason(plan.Items[0].Reason), "重启") {
		t.Fatal("missing localized session explanation")
	}
}

func TestNPPImportOtherWindowLockShowsLocalizedFailure(t *testing.T) {
	state, driver := startNPPDriver(t)
	state.language = "zh-CN"
	state.resolveInterfaceLanguage()
	lock, err := acquireNPPImportLock(filepath.Dir(state.sessionPath))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	state.openNPPImportDialog()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	loadNPPFixture(t, state, driver)
	clickID(t, driver, nppApplyID)
	finishNPPJob(t, state, driver)
	if !errors.Is(state.nppImport.err, errNPPImportBusy) || !strings.Contains(state.nppImport.message, "另一个窗口") {
		t.Fatalf("lock failure not explained: %s", state.nppImport.message)
	}
	if _, err := os.Stat(state.udlPath); !os.IsNotExist(err) {
		t.Fatal("competing import wrote a config")
	}
}
