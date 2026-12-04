package main

import (
	"testing"

	"vivapad/internal/shortcuts"
)

// Technical names that are intentionally shown as-is in every language.
var untranslatedByDesign = map[string]bool{
	"MD5": true, "SHA-1": true, "SHA-256": true, "SHA-512": true,
	"UTF-8": true, "UTF-8 BOM": true, "UTF-16 LE": true, "UTF-16 BE": true,
	"GB18030": true, "Windows-1252": true,
	"CSS": true, "HTML": true, "JSON": true, "JavaScript": true, "Markdown": true,
	"Python": true, "SQL": true, "TypeScript": true, "Go": true,
	"Unix (LF)": true, "Windows (CR LF)": true,
}

// The read-only attribute command is named differently per platform and is given
// its own Chinese text in preferenceText, so it is not looked up in the table.
func untranslatedLabel(label string) bool {
	return untranslatedByDesign[label] || label == fileReadOnlyLabel()
}

// Every command in the Tools sub-menus must have a Chinese label. They used to
// be painted from the English command name without any translation.
func TestToolsSubMenusAreTranslated(t *testing.T) {
	for _, parent := range []string{structuredToolsMenu, encodingToolsMenu, compareMenu} {
		for _, label := range productivityCommands(parent) {
			if untranslatedLabel(label) {
				continue
			}
			if _, ok := preferenceChinese[label]; !ok {
				t.Errorf("sub-menu %q: %q has no Chinese translation", parent, label)
			}
		}
	}
}

func TestEveryMenuCommandIsTranslated(t *testing.T) {
	for i, items := range menuCommands {
		for _, label := range items {
			if label == "" || untranslatedLabel(label) {
				continue
			}
			if _, ok := preferenceChinese[label]; !ok {
				t.Errorf("menu %q: %q has no Chinese translation", menuLabels[i], label)
			}
		}
	}
}

func TestCompareAndMacroNoticesAreTranslated(t *testing.T) {
	state := &model{chineseUI: true}
	for _, notice := range []string{
		"Open two different documents in Split View to compare them",
		"Save this document before comparing it with disk",
		"Compare is unavailable for large documents",
		"No active comparison", "Comparison cleared",
		"Recording macro", "No macro is recording", "Stop recording before playback",
		"No actions recorded; previous macro kept", "Played macro to end of file", "Macro cleared",
	} {
		if got := state.statusMessage(notice); got == notice {
			t.Errorf("notice %q is not translated", notice)
		}
	}
}

func TestEverySubmenuCommandIsTranslated(t *testing.T) {
	groups := []struct {
		name  string
		items []string
	}{
		{"readOnlyCommands", readOnlyCommands[:]},
		{"blankCommands", blankCommands[:]},
		{"bookmarkCommands", bookmarkCommands[:]},
		{"caseCommands", caseCommands[:]},
		{"closeMultipleCommands", closeMultipleCommands[:]},
		{"containingFolderCommands", containingFolderCommands[:]},
		{"copyPathsCommands", copyPathsCommands[:]},
		{"commentCommands", commentCommands[:]},
		{"insertDateCommands", insertDateCommands[:]},
		{"eolCommands", eolCommands[:]},
		{"lineCommands", lineCommands[:]},
		{"selectedSearchCommands", selectedSearchCommands[:]},
		{"sessionCommands", sessionCommands[:]},
		{"symbolCommands", symbolCommands[:]},
		{"viewTabCommands", viewTabCommands[:]},
		{"autoCompletionCommands", autoCompletionCommands[:]},
		{"hashCommands", hashCommands[:]},
		{"pasteSpecialCommands", []string{pasteHTMLCommand, pasteRTFCommand}},
		{"onSelectionExtra", []string{"Open File", "Redact Selection (Shift: ●)", webSearchCommand, webSearchSettingsCommand}},
	}
	for _, group := range groups {
		for _, label := range group.items {
			if label == "" || untranslatedLabel(label) || label == "Macintosh (CR)" {
				continue
			}
			if _, ok := preferenceChinese[label]; !ok {
				t.Errorf("submenu %s: %q has no Chinese translation", group.name, label)
			}
		}
	}
	for _, item := range changeHistoryItems {
		if _, ok := preferenceChinese[item.label]; !ok {
			t.Errorf("changeHistoryItems: %q has no Chinese translation", item.label)
		}
	}
	for _, mode := range multiSelectModes {
		if _, ok := preferenceChinese[mode.label]; !ok {
			t.Errorf("multiSelectModes: %q has no Chinese translation", mode.label)
		}
	}
	for _, spec := range windowSortCommands {
		if _, ok := preferenceChinese[spec.label]; !ok {
			t.Errorf("windowSortCommands: %q has no Chinese translation", spec.label)
		}
	}
}

func TestShortcutDefaultsAreTranslated(t *testing.T) {
	for _, cmd := range shortcuts.Defaults() {
		name := cmd.Name
		if name == "" {
			name = cmd.ID
		}
		if untranslatedLabel(name) {
			continue
		}
		if _, ok := preferenceChinese[name]; !ok {
			t.Errorf("shortcuts.Defaults: %q has no Chinese translation", name)
		}
	}
}

func TestCommonStatusNoticesAreTranslated(t *testing.T) {
	state := &model{chineseUI: true}
	for _, notice := range []string{
		"Finish the open dialog before closing tabs",
		"No matching tabs to close",
		"Closed 3 tab(s)",
		"Bookmark history unavailable; clear bookmarks or reload",
		"Save the document before opening it in a browser",
		"Open request sent to Chrome",
		"No API function catalog for this language",
		"No function parameters at the caret",
		"Select text to convert",
		"Selection unchanged",
		"Change history cleared",
		"Change history shown in the margin",
		"Change history shown as indicators",
		"Change history shown in the margin and as indicators",
		"Change history display off",
		"Read-only document",
		"Column inserted",
		"No comment for this language",
		"No comment changes",
		"Inserted date and time",
		"Date time format saved",
		"Distraction Free Mode unavailable",
		"Save destination is an internal VivaPad data file",
		"This file is already open in another tab",
		"Copied to /tmp/demo.txt",
		"Settings not saved: storage unavailable",
		"Settings not saved: disk full",
	} {
		if got := state.statusMessage(notice); got == notice {
			t.Errorf("status notice %q is not translated", notice)
		}
	}
}

func TestEditorContextMenuItemsAreTranslated(t *testing.T) {
	state := &model{chineseUI: true}
	for _, cmd := range editorContextCommands {
		if got := state.editorContextLabel(cmd); got == cmd {
			t.Errorf("editor context command %q has no Chinese translation", cmd)
		}
	}
}
