package main

import (
	"fmt"

	"github.com/vivaui/viva/text"
	"vivapad/internal/workbench"
)

type modelCommandContext struct {
	state *model
}

func (c modelCommandContext) ActiveText() string {
	doc := c.state.space.Current()
	if doc == nil || doc.LargeFile() != nil {
		return ""
	}
	return c.state.cachedDocText(doc)
}

func (c modelCommandContext) ActiveSelection() string {
	doc := c.state.space.Current()
	if doc == nil || doc.LargeFile() != nil {
		return ""
	}
	sel := doc.Editor.Selection()
	if sel.Start == sel.End {
		return ""
	}
	raw := c.state.cachedDocText(doc)
	s, e := doc.Editor.ByteOffset(sel.Start), doc.Editor.ByteOffset(sel.End)
	if s < 0 || e > len(raw) || s >= e {
		return ""
	}
	return raw[s:e]
}

func (c modelCommandContext) ActiveLanguage() string {
	return c.state.languageFor(c.state.space.Current())
}

func (c modelCommandContext) ActiveFilePath() string {
	if doc := c.state.space.Current(); doc != nil {
		return doc.Path
	}
	return ""
}

func (c modelCommandContext) ReplaceActiveText(next string) error {
	doc := c.state.space.Current()
	if doc == nil || doc.LargeFile() != nil {
		return fmt.Errorf("cannot replace whole text on large paged document")
	}
	if c.state.isReadOnly(doc) {
		return fmt.Errorf("document is read-only")
	}
	doc.Editor.SetSelection(text.Range{Start: 0, End: doc.Editor.RuneCount()})
	doc.Editor.Insert(next)
	c.state.snapshotRecovery()
	c.state.invalidator.Invalidate()
	return nil
}

func (c modelCommandContext) OpenScratchTab(title, content, language string) {
	c.state.openNamedScratchTab(title, content, language)
}

func (c modelCommandContext) ShowToast(msg string)  { c.state.showToast(msg) }
func (c modelCommandContext) ShowNotice(msg string) { c.state.notice = msg }

func (c modelCommandContext) ExecuteCommand(id string) bool {
	c.state.command(id)
	return true
}

func (state *model) openNamedScratchTab(title, content, language string) {
	doc := state.space.NewDocument()
	if title != "" {
		doc.Name = title
	}
	if content != "" {
		doc.Editor.Insert(content)
		doc.Editor.SetSelection(text.Range{Start: 0, End: 0})
	}
	if language != "" {
		state.languages[doc] = language
		state.configureCode(doc)
	}
	state.paneDocs[state.activePane] = doc
	state.resetPaneOwnership()
	state.invalidator.Invalidate()
}

func (state *model) ensureWorkbench() *workbench.Registry {
	if state.wb != nil {
		return state.wb
	}
	reg := workbench.NewRegistry()
	registerFeature := func(id, en, zh, cat, source string, run func(workbench.CommandContext)) {
		_ = reg.RegisterCommand(workbench.Command{
			ID: id, TitleEN: en, TitleZH: zh, Category: cat, Source: source, Run: run,
		})
	}
	registerFeature(feedbackHelpCommand, "Send Feedback & Copy Diagnostics", "反馈问题与复制诊断信息", "Help", "feature:feedback",
		func(workbench.CommandContext) { state.openFeedbackDialog() })
	registerFeature(onboardingCommand, "Quick Setup Guide", "30 秒快速上手引导", "Help", "feature:onboarding",
		func(workbench.CommandContext) { state.openOnboardingDialog() })
	registerFeature(importVSCodeThemeCommand, "Import VS Code Theme...", "导入 VS Code 主题…", "Theme", "feature:themes",
		func(workbench.CommandContext) { state.requestImportVSCodeTheme() })
	registerFeature(nordicMistThemeCommand, "Theme: Nordic Mist", "主题：Nordic Mist（北欧浅灰）", "Theme", "feature:themes",
		func(workbench.CommandContext) { state.applyPortableThemeByName("Nordic Mist") })
	registerFeature(solarizedThemeCommand, "Theme: Solarized Atelier", "主题：Solarized Atelier（暖纸护眼）", "Theme", "feature:themes",
		func(workbench.CommandContext) { state.applyPortableThemeByName("Solarized Atelier") })
	registerFeature(tokyoTwilightCommand, "Theme: Tokyo Twilight", "主题：Tokyo Twilight（东京暮蓝）", "Theme", "feature:themes",
		func(workbench.CommandContext) { state.applyPortableThemeByName("Tokyo Twilight") })
	registerFeature(catppuccinSlateCommand, "Theme: Catppuccin Slate", "主题：Catppuccin Slate（柔紫暗色）", "Theme", "feature:themes",
		func(workbench.CommandContext) { state.applyPortableThemeByName("Catppuccin Slate") })
	registerFeature("Keymap: Notepad++", "Keymap Preset: Notepad++", "键位预设：Notepad++", "Shortcuts", "feature:shortcuts",
		func(workbench.CommandContext) { state.applyKeymapPresetByID("notepad++") })
	registerFeature("Keymap: VS Code", "Keymap Preset: VS Code", "键位预设：VS Code", "Shortcuts", "feature:shortcuts",
		func(workbench.CommandContext) { state.applyKeymapPresetByID("vscode") })
	registerFeature("Keymap: Sublime Text", "Keymap Preset: Sublime Text", "键位预设：Sublime Text", "Shortcuts", "feature:shortcuts",
		func(workbench.CommandContext) { state.applyKeymapPresetByID("sublime") })
	registerFeature("Keymap: JetBrains", "Keymap Preset: JetBrains", "键位预设：JetBrains", "Shortcuts", "feature:shortcuts",
		func(workbench.CommandContext) { state.applyKeymapPresetByID("jetbrains") })
	registerFeature(mergeLogsCommand, "Merge Logs by Time...", "按时间戳合并多份日志…", "Log Workbench", "feature:logmerge",
		func(workbench.CommandContext) { state.openLogMergeDialog() })
	registerFeature(importLogRuleSetCommand, "Import Log Filter Rule Set...", "导入日志过滤规则集…", "Log Workbench", "feature:logfilter",
		func(workbench.CommandContext) { state.requestImportLogRuleSet() })
	registerFeature(exportLogRuleSetCommand, "Export Log Filter Rule Set...", "导出日志过滤规则集…", "Log Workbench", "feature:logfilter",
		func(workbench.CommandContext) { state.requestExportLogRuleSet() })
	registerFeature(csvStreamStatsCommand, "CSV Column Stats (Streaming HLL)", "CSV 流式列统计（HyperLogLog）", "Structured Data", "feature:csvtable",
		func(workbench.CommandContext) { state.runCSVStreamStats() })
	registerFeature(ndjsonTableCommand, "NDJSON / JSON Lines Table View", "NDJSON / JSON Lines 表格视图", "Structured Data", "feature:csvtable",
		func(workbench.CommandContext) { state.toggleCSVTable() })
	registerFeature(sharePackCommand, "Share Pack & Config Sync...", "分享包与无服务配置同步…", "Ecosystem", "feature:sharepack",
		func(workbench.CommandContext) { state.openSharePackDialog() })
	registerFeature(installLangPackCommand, "Install Language Pack (.xml)...", "安装 Chroma XML 语言包…", "Ecosystem", "feature:langpack",
		func(workbench.CommandContext) { state.requestInstallLanguagePack() })
	state.wb = reg
	return reg
}

// activateScratchpadFromHotkey brings the window forward and focuses an existing
// empty scratch tab or opens a fresh one when the global hotkey fires.
func (state *model) activateScratchpadFromHotkey() {
	for i, doc := range state.space.Documents {
		if doc.Path == "" && doc.LargeFile() == nil && doc.Editor.RuneCount() == 0 {
			state.space.Select(i)
			state.paneDocs[state.activePane] = doc
			state.requestEditorCommandFocus()
			state.invalidator.Invalidate()
			return
		}
	}
	state.command("New")
	state.requestEditorCommandFocus()
	state.invalidator.Invalidate()
}
