package main

import "testing"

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
