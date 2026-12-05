package main

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
	"vivapad/internal/editorconfig"
	"vivapad/internal/syntax"
)

func (state *model) codeEditor() *components.CodeEditor {
	return state.codeEditorForPane(state.activePane)
}

func (state *model) languageFor(doc *document.Document) string {
	if language, selected := state.languages[doc]; selected && (!strings.HasPrefix(language, "udl:") || state.udlForMode(language) != nil) {
		return language
	}
	extension := strings.ToLower(filepath.Ext(doc.Name))
	for _, definition := range state.udls {
		if slices.Contains(definition.Extensions, strings.TrimPrefix(extension, ".")) {
			return definition.Mode()
		}
	}
	if inferred := syntax.InferModeFromFilename(doc.Name); inferred != "" {
		return inferred
	}
	if extension != "" {
		return extension
	}
	if state.autoDetectLanguage && doc.Path == "" && !doc.Lightweight() && doc.LargeFile() == nil && doc.Editor != nil {
		value := doc.Editor.String()
		sigLen, sigHash := contentSignature(value)
		if entry, ok := state.detectedLangs[doc]; ok && entry.length == sigLen && entry.hash == sigHash {
			return entry.mode
		}
		if state.detectedLangs == nil {
			state.detectedLangs = make(map[*document.Document]detectedLangEntry)
		}
		mode := syntax.DetectContentLanguage(value)
		state.detectedLangs[doc] = detectedLangEntry{length: sigLen, hash: sigHash, mode: mode}
		return mode
	}
	return ""
}

func (state *model) configureCode(doc *document.Document) {
	mode := state.languageFor(doc)
	options, known := codeOptions(mode)
	if definition := state.udlForMode(mode); definition != nil {
		options, known = text.CodeOptions{LineComment: definition.LineComment}, true
	}
	if !known {
		options = text.CodeOptions{TabWidth: 4, HardTabs: true}
	} else {
		options.AutoIndent, options.AutoClose = state.autoIndent, state.autoClose
	}
	options.TabWidth = state.tabWidth
	switch state.indentMode {
	case "tabs":
		options.HardTabs = true
	case "spaces":
		options.HardTabs = false
	}
	if state.editorConfigEnabled {
		if props, ok := state.editorConfigs[doc]; ok {
			if props.TabWidthSet && props.TabWidth > 0 {
				options.TabWidth = props.TabWidth
			} else if props.IndentSizeSet && props.IndentSize > 0 {
				options.TabWidth = props.IndentSize
			}
			switch props.IndentStyle {
			case "tab":
				options.HardTabs = true
			case "space":
				options.HardTabs = false
			}
		}
	}
	doc.Editor.SetCode(options)
}

func (state *model) applyEditorConfigForDoc(doc *document.Document) {
	if !state.editorConfigEnabled || doc == nil || doc.Path == "" || doc.Lightweight() || doc.LargeFile() != nil {
		return
	}
	props, err := editorconfig.Resolve(doc.Path)
	if err != nil {
		return
	}
	if state.editorConfigs == nil {
		state.editorConfigs = make(map[*document.Document]editorconfig.Properties)
	}
	state.editorConfigs[doc] = props
	if !doc.Dirty() && doc.Editor != nil && doc.Editor.RuneCount() == 0 {
		switch props.EndOfLine {
		case "lf":
			doc.SetLineEnding(document.LF)
		case "crlf":
			doc.SetLineEnding(document.CRLF)
		case "cr":
			doc.SetLineEnding(document.CR)
		}
	}
}

func codeOptions(language string) (text.CodeOptions, bool) {
	options := text.CodeOptions{TabWidth: 4, AutoIndent: true, AutoClose: true}
	if spec, ok := syntax.LanguageByMode(language); ok && spec.Lexer != "" {
		options.IndentAfter, options.LineComment = spec.IndentAfter, spec.LineComment
		return options, true
	}
	switch strings.ToLower(language) {
	case ".go", ".c", ".cpp", ".h", ".js", ".jsx", ".ts", ".tsx", ".java", ".kt", ".kts", ".rs", ".swift", ".scala", ".dart", ".proto", ".scss", ".less":
		options.IndentAfter, options.LineComment = "{[(", "//"
	case ".py", ".sh", ".yaml", ".yml", ".toml", ".dockerfile", ".tf", ".hcl", ".graphql", ".nginx":
		options.IndentAfter, options.LineComment = ":", "#"
	case ".json", ".vue":
		options.IndentAfter = "{[("
	default:
		return text.CodeOptions{}, false
	}
	return options, true
}

func languageExtension(name string) (string, bool) {
	if spec, ok := syntax.LanguageByLabel(name); ok {
		return spec.Mode, true
	}
	return "", false
}
