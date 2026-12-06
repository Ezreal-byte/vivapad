package main

import (
	"context"
	"path/filepath"
	"time"

	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
	"vivapad/internal/gitinfo"
)

const (
	compareGitHeadCommand = "Compare with Git HEAD"
	gitBranchCacheTTL     = 5 * time.Second
)

var (
	statusGitBranchID     = tree.ID(page, "status-git-branch")
	readGitHeadFileCached = gitinfo.ReadHeadFile
	detectGitBranchDisk   = gitinfo.DetectBranch
)

type gitBranchCacheEntry struct {
	branch    string
	ok        bool
	checkedAt time.Time
}

type gitStatusState struct {
	entries map[string]gitBranchCacheEntry
}

func (g *gitStatusState) invalidate() {
	clear(g.entries)
}

func (state *model) activeGitBranch(doc *document.Document) string {
	if doc == nil || doc.Path == "" {
		return ""
	}
	dir := filepath.Dir(doc.Path)
	now := time.Now()
	if state.gitStatus.entries != nil {
		if entry, ok := state.gitStatus.entries[dir]; ok && now.Sub(entry.checkedAt) < gitBranchCacheTTL {
			if !entry.ok {
				return ""
			}
			return entry.branch
		}
	} else {
		state.gitStatus.entries = make(map[string]gitBranchCacheEntry)
	}
	_, branch, ok := detectGitBranchDisk(doc.Path)
	state.gitStatus.entries[dir] = gitBranchCacheEntry{branch: branch, ok: ok, checkedAt: now}
	if !ok {
		return ""
	}
	return branch
}

func (state *model) compareWithGitHEAD() {
	doc := state.space.Current()
	if doc == nil || doc.Path == "" {
		state.notice = state.tr("Save this file before comparing with Git HEAD", "请先保存文件后再与 Git HEAD 对比")
		return
	}
	if !canCompareDocument(doc) {
		state.notice = "Compare is unavailable for large documents"
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	headText, err := readGitHeadFileCached(ctx, doc.Path)
	if err != nil {
		state.notice = state.tr("Compare with Git HEAD: ", "与 Git HEAD 对比失败：") + err.Error()
		return
	}
	view := &compareView{
		owner:         state,
		current:       -1,
		wasSplit:      state.splitEnabled,
		positionDirty: true,
		gitHead:       true,
		savedPane:     1 - state.activePane,
	}
	view.docs[1-view.savedPane] = doc
	view.values[view.savedPane] = headText
	if !view.refresh() {
		state.notice = "Compare is unavailable for large documents"
		return
	}
	state.comparison = view
	state.notice = view.status()
}

func (state *model) statusGitCellWidth(canvas *gfx.Canvas, doc *document.Document, large bool, width float32) (branchLabel string, cellW float32) {
	if large || width < 850 {
		return "", 0
	}
	branch := state.activeGitBranch(doc)
	if branch == "" {
		return "", 0
	}
	label := "git: " + branch
	w := min(140, max(66, canvas.TextWidth(label, 11)+18))
	return label, w
}
