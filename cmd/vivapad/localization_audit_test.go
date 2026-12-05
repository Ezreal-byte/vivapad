package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/text"
	"vivapad/internal/hashops"
	"vivapad/internal/macro"
)

func TestCompareInlineDiffSpansAndAutoSplit(t *testing.T) {
	leftLine := "  \"a\": \"1\"\n"
	rightLine := "  \"b\": \"2\"\n"
	leftSpans := inlineDiffSpans(leftLine, rightLine)
	wantLeft := []text.Span{{Start: 3, End: 4}, {Start: 8, End: 9}}
	if !slices.Equal(leftSpans, wantLeft) {
		t.Fatalf("left inlineDiffSpans = %+v, want %+v", leftSpans, wantLeft)
	}
	rightSpans := inlineDiffSpans(rightLine, leftLine)
	wantRight := []text.Span{{Start: 3, End: 4}, {Start: 8, End: 9}}
	if !slices.Equal(rightSpans, wantRight) {
		t.Fatalf("right inlineDiffSpans = %+v, want %+v", rightSpans, wantRight)
	}

	// Calling Compare Split Views with >=2 open tabs and !splitEnabled should auto-split cleanly.
	state, driver := startDriver(t)
	first := state.space.Current()
	first.Editor.Insert("{\n  \"k\": \"old\"\n}\n")
	second := state.space.NewDocument()
	second.Editor.Insert("{\n  \"k\": \"new\"\n}\n")
	if state.splitEnabled {
		t.Fatal("expected split view initially disabled")
	}
	state.chineseUI = true
	state.command(compareSplitCommand)
	if !state.splitEnabled || state.comparison == nil {
		t.Fatalf("Compare Split Views did not auto-split: split=%t comparison=%v notice=%q", state.splitEnabled, state.comparison, state.notice)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if state.paneDocument(0) == state.paneDocument(1) {
		t.Fatal("auto-split placed the same document in both panes")
	}
	if got := state.statusMessage(state.notice); !strings.Contains(got, "对比") || strings.Contains(got, "Compare") {
		t.Fatalf("compare notice was not localized: %q", got)
	}
}

func modalSnapshotStrings(snapshot app.Snapshot) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(s string) {
		if s == "" {
			return
		}
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	for _, txt := range snapshot.Texts {
		if txt.Layer >= 3 {
			add(txt.Value)
		}
	}
	for _, hit := range snapshot.Hits {
		if hit.Layer >= 3 {
			add(hit.Label)
		}
	}
	return out
}

func TestAllDialogsAndPanelsLocalizedInChinese(t *testing.T) {
	assertLocalized := func(t *testing.T, rendered []string, wantChinese []string, forbidEnglish []string) {
		t.Helper()
		joined := strings.Join(rendered, "\n")
		for _, want := range wantChinese {
			if !strings.Contains(joined, want) {
				t.Errorf("missing expected Chinese text %q in rendered snapshot:\n%s", want, joined)
			}
		}
		for _, bad := range forbidEnglish {
			for _, item := range rendered {
				if item == bad || strings.Contains(item, bad) {
					t.Errorf("leaked untranslated English %q (inside %q)", bad, item)
				}
			}
		}
	}

	cases := []struct {
		name   string
		open   func(state *model)
		want   []string
		forbid []string
	}{
		{
			name:   "Debug Info",
			open:   func(state *model) { state.command(debugHelpCommand) },
			want:   []string{"调试信息", "构建：", "提交版本：", "不可用", "平台：", "复制", "关闭"},
			forbid: []string{"Debug Info", "Development build", "Revision:", "Unavailable", "Copy", "Close"},
		},
		{
			name:   "About",
			open:   func(state *model) { state.command(aboutHelpCommand) },
			want:   []string{"关于 VivaPad", "构建：", "提交版本：", "平台：", "关闭"},
			forbid: []string{"About VivaPad", "Development build", "Unavailable", "Close"},
		},
		{
			name:   "Summary",
			open:   func(state *model) { state.command("Summary...") },
			want:   []string{"文档摘要", "字符数", "单词数：", "行数：", "确定"},
			forbid: []string{"Summary", "Words:", "Lines:", "Document length:", "OK"},
		},
		{
			name:   "Column Editor",
			open:   func(state *model) { state.command("Column Editor...") },
			want:   []string{"列块 / 多选区编辑器", "要插入的文本", "插入", "取消"},
			forbid: []string{"Column / Multi-Selection Editor", "Text to insert", "Cancel"},
		},
		{
			name:   "Date Time Format",
			open:   func(state *model) { state.openDateTimeDialog() },
			want:   []string{"日期时间格式", "自定义格式", "保存", "取消"},
			forbid: []string{"Date Time Format", "Customized format", "Save", "Cancel"},
		},
		{
			name:   "Find Characters in Range",
			open:   func(state *model) { state.openByteRangeDialog() },
			want:   []string{"查找字符范围", "字节范围", "方向", "循环查找", "关闭"},
			forbid: []string{"Find Characters in Range", "Byte range", "Direction", "Wrap around", "Close"},
		},
		{
			name:   "Hash Tool",
			open:   func(state *model) { state.hashAlgorithm = hashops.MD5; state.openHashDialog(hashFromText) },
			want:   []string{"生成 MD5", "待计算文本", "按行分别计算哈希", "复制", "关闭"},
			forbid: []string{"Generate MD5", "Text to hash", "Hash each line", "Copy", "Close"},
		},
		{
			name:   "Save Macro",
			open:   func(state *model) { state.macroLast = []macro.Step{{}}; state.openSaveMacroDialog() },
			want:   []string{"保存当前录制的宏", "宏名称", "保存宏", "取消"},
			forbid: []string{"Save Current Recorded Macro", "Macro name", "Save macro", "Cancel"},
		},
		{
			name:   "Run Macro",
			open:   func(state *model) { state.macroLast = []macro.Step{{}}; state.openRunMacroDialog() },
			want:   []string{"多次运行宏", "当前录制的宏", "运行宏", "取消"},
			forbid: []string{"Run a Macro Multiple Times", "Current recorded macro", "Run until end of file", "Run macro", "Cancel"},
		},
		{
			name:   "Save Session Options",
			open:   func(state *model) { state.saveSessionOptionsOpen = true },
			want:   []string{"保存会话", "同时保存文件夹工作区", "保存...", "取消"},
			forbid: []string{"Save Session", "Save Folder as Workspace", "Save...", "Cancel"},
		},
		{
			name:   "Run Dialog",
			open:   func(state *model) { state.command("Run...") },
			want:   []string{"运行...", "要运行的程序或命令", "运行", "取消"},
			forbid: []string{"Run...", "Program to Run", "Cancel"},
		},
		{
			name:   "Search Engine",
			open:   func(state *model) { state.command(webSearchSettingsCommand) },
			want:   []string{"搜索引擎", "自定义", "保存", "取消"},
			forbid: []string{"Search Engine", "HTTPS search template", "Cancel"},
		},
		{
			name:   "Windows Dialog",
			open:   func(state *model) { state.command("Windows...") },
			want:   []string{"窗口 - ", "个文档", "激活窗口", "关闭窗口", "确定"},
			forbid: []string{"Windows -", "documents", "Activate", "Close window(s)", "OK"},
		},
		{
			name:   "Style Configurator",
			open:   func(state *model) { state.command(styleConfiguratorCommand) },
			want:   []string{"配色与样式配置", "编辑器字号：", "恢复默认设置", "保存", "取消"},
			forbid: []string{"Style Configurator", "Editor font size:", "Restore Defaults", "Save", "Cancel"},
		},
		{
			name:   "Preferences Session",
			open:   func(state *model) { state.command("Preferences..."); state.preferencesPage = preferencesSessionPage },
			want:   []string{"提权保存缓存", "自定义时长", "应用", "提权会话", "立即清除", "关闭"},
			forbid: []string{"Admin save cache", "Custom duration", "Clear Session", "Close"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state, driver := startDriver(t)
			state.chineseUI = true
			if err := driver.Resize(1280, 800); err != nil {
				t.Fatal(err)
			}
			tc.open(state)
			state.invalidator.Invalidate()
			if err := driver.Pump(); err != nil {
				t.Fatal(err)
			}
			assertLocalized(t, modalSnapshotStrings(driver.Snapshot()), tc.want, tc.forbid)
		})
	}

	// Verify newly added v0.5/v0.6 workbenches & popovers are localized in Simplified Chinese.
	allStrings := func(snap app.Snapshot) []string {
		var out []string
		for _, txt := range snap.Texts {
			if txt.Value != "" {
				out = append(out, txt.Value)
			}
		}
		for _, hit := range snap.Hits {
			if scope := hit.ID.Scope(); scope == tabCloseScope || scope == tabPinScope || hit.ID == editorID || hit.ID == rightEditorID {
				continue
			}
			if hit.Label != "" {
				out = append(out, hit.Label)
			}
		}
		return out
	}

	workbenchCases := []struct {
		name   string
		setup  func(state *model)
		want   []string
		forbid []string
	}{
		{
			name: "Extensions Manager",
			setup: func(state *model) {
				state.command(extensionsCommand)
			},
			want:   []string{"外部扩展管理", "安装示例扩展", "导入…", "最近输出 / 错误日志", "关闭"},
			forbid: []string{"External Extensions", "Install Samples", "Import...", "Last Output / Log", "Close"},
		},
		{
			name: "Local History",
			setup: func(state *model) {
				tmp := t.TempDir()
				state.sessionPath = filepath.Join(tmp, "session.json")
				doc := state.space.Current()
				doc.Path = filepath.Join(tmp, "notes.txt")
				doc.Name = "notes.txt"
				doc.Editor.Insert("hello history")
				state.recordLocalHistory(doc, "save")
				state.command(localHistoryCommand)
			},
			want:   []string{"本地历史记录", "恢复此版本", "与当前版本对比", "关闭"},
			forbid: []string{"Local History", "Restore Version", "Compare with Current", "Close"},
		},
		{
			name: "Code Snippets",
			setup: func(state *model) {
				tmp := t.TempDir()
				state.sessionPath = filepath.Join(tmp, "session.json")
				state.command(snippetsCommand)
			},
			want:   []string{"代码片段与模板库", "插入片段", "新建"},
			forbid: []string{"Code Snippets & Templates", "Insert Snippet", "All languages"},
		},
		{
			name: "Outline Panel",
			setup: func(state *model) {
				state.space.Current().Editor.Insert(`{"key":"value"}`)
				state.command(outlinePanelCommand)
			},
			want:   []string{"结构大纲", "复制路径"},
			forbid: []string{"Copy Path", "Open a JSON or XML document"},
		},
		{
			name: "Markdown Preview",
			setup: func(state *model) {
				doc := state.space.Current()
				doc.Editor.Insert("# Hello\n\nBody\n")
				state.languages[doc] = ".md"
				state.command(markdownPreviewCommand)
			},
			want:   []string{"Markdown 实时预览"},
			forbid: []string{"Empty Markdown document"},
		},
		{
			name: "Smart Pill & Selection Decode",
			setup: func(state *model) {
				doc := state.space.Current()
				doc.Editor.Insert(`{"a":1,"b":2,"c":"long enough minified payload for smart pill localization check","d":[1,2,3,4],"color":"#315ca7"}`)
				raw := doc.Editor.String()
				at := strings.Index(raw, "#315ca7")
				doc.Editor.SetSelection(text.Range{Start: at, End: at + 7})
			},
			want:   []string{"检测到压缩 JSON", "格式化", "颜色预览", "复制", "替换"},
			forbid: []string{"Minified JSON", "To YAML", "Replace"},
		},
		{
			name: "Compare Bar Controls",
			setup: func(state *model) {
				d1 := state.space.Current()
				d1.Editor.Insert("left\n")
				d2 := state.space.NewDocument()
				d2.Editor.Insert("right\n")
				state.command(compareSplitCommand)
			},
			want:   []string{"空白", "大小写", "换行", "上一处", "下一处", "退出"},
			forbid: []string{"Space", "Case", "EOL", "Exit"},
		},
	}

	for _, tc := range workbenchCases {
		t.Run(tc.name, func(t *testing.T) {
			state, driver := startDriver(t)
			state.chineseUI = true
			if err := driver.Resize(1280, 800); err != nil {
				t.Fatal(err)
			}
			tc.setup(state)
			state.invalidator.Invalidate()
			if err := driver.Pump(); err != nil {
				t.Fatal(err)
			}
			assertLocalized(t, allStrings(driver.Snapshot()), tc.want, tc.forbid)
		})
	}
}
