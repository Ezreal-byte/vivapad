package updater

import (
	"strings"
	"testing"
)

func TestSummarizeReleaseNotesBilingualConcise(t *testing.T) {
	sample := `# VivaPad v0.9.0

## 中文

### 功能
- 新增智能未保存草稿标题推导：自动从首段有效 SQL、JSON、Markdown 或代码内容生成标签页标题。
- 新增「最近关闭的草稿…」本地安全回收站（internal/drafttrash）：放弃保存的非空临时草稿自动保留 7 天（最多 25 份），支持一键恢复。
- 新增多色高亮词顶部标记栏与「多色标记选中词」右键动作：自动分配最多 5 种高亮色块。
- 分屏对比视图新增「JSON/XML 语义归一」按钮，自动递归排序 JSON 键并统一缩进格式后对比差异。
- 查找替换栏新增实时替换预览。

## English

### Features
- Added smart auto-derived scratchpad tab titles from the first meaningful SQL, JSON, or code line (` + "`cmd/vivapad/split_tabs.go`" + `).
- Added **Closed Scratch Drafts Trash** (` + "`internal/drafttrash`" + `): non-empty unsaved scratch tabs are archived locally for 7 days.
- Added a visual **Multi-Color Token Marker Bar** above the editor with clickable jump chips and Extract Lines.
`

	zh := SummarizeReleaseNotes(sample, true, 4)
	if len(zh) != 4 {
		t.Fatalf("len(zh) = %d, want 4: %#v", len(zh), zh)
	}
	if strings.Contains(zh[1], "internal/drafttrash") {
		t.Fatalf("expected code path stripped from summary, got %q", zh[1])
	}
	if strings.Contains(zh[0], "English") {
		t.Fatalf("zh summary leaked English section: %#v", zh)
	}

	en := SummarizeReleaseNotes(sample, false, 3)
	if len(en) != 3 {
		t.Fatalf("len(en) = %d, want 3: %#v", len(en), en)
	}
	if strings.Contains(en[0], "split_tabs.go") || strings.Contains(en[1], "**") {
		t.Fatalf("expected clean English bullets, got %#v", en)
	}
}

func TestParseGitHubFeedRepo(t *testing.T) {
	owner, repo, ok := parseGitHubFeedRepo("https://github.com/caichangqing1120/vivapad/releases/latest/download/latest.json")
	if !ok || owner != "caichangqing1120" || repo != "vivapad" {
		t.Fatalf("parseGitHubFeedRepo = %q, %q, %v", owner, repo, ok)
	}
	if _, _, ok := parseGitHubFeedRepo("https://example.com/feed/latest.json"); ok {
		t.Fatal("expected non-GitHub URL to return false")
	}
}
