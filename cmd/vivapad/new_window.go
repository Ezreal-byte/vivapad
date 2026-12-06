package main

import (
	"encoding/json"
	"os"
	"os/exec"

	"github.com/vivaui/viva/gfx"
	"vivapad/internal/crashguard"
	"vivapad/internal/document"
)

const (
	newWindowCommand        = "Open in New Window"
	moveTabNewWindowCommand = "Move Tab to New Window"
	newWindowFlag           = "--new-window"
	tearoffDraftFlag        = "--tearoff-draft"
)

type tearoffDraftPayload struct {
	Name       string              `json:"name"`
	Path       string              `json:"path,omitempty"`
	Language   string              `json:"language,omitempty"`
	Content    string              `json:"content"`
	Dirty      bool                `json:"dirty"`
	HasFormat  bool                `json:"has_format,omitempty"`
	Encoding   document.Encoding   `json:"encoding,omitempty"`
	LineEnding document.LineEnding `json:"line_ending,omitempty"`
}

func launchVivaPadWindow(args ...string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	child := exec.Command(executable, args...)
	if err := child.Start(); err != nil {
		return err
	}
	crashguard.Go(func() { _ = child.Wait() })
	return nil
}

func (state *model) openNewWindow(doc *document.Document) {
	args := []string{newWindowFlag, "--"}
	if doc.Path != "" {
		if err := doc.CheckDiskPath(); err != nil {
			state.notice = "New window: " + err.Error()
			return
		}
		args = append(args, doc.Path)
	}
	if err := state.launchWindow(args...); err != nil {
		state.notice = "New window: " + err.Error()
		return
	}
	state.notice = "Opened a new VivaPad window"
}

func (state *model) canTearOffTab(doc *document.Document) bool {
	if doc == nil || len(state.space.Documents) <= 1 {
		return false
	}
	if doc.LargeFile() != nil {
		return !doc.Dirty() && doc.Path != ""
	}
	return true
}

func (state *model) isTabDragTearoffPoint(x, y float32, vp gfx.Size) bool {
	if vp.Width <= 0 || vp.Height <= 0 {
		return false
	}
	const marginX, marginY = float32(32), float32(24)
	return y < -marginY || y > vp.Height+marginY || x < -marginX || x > vp.Width+marginX
}

func (state *model) moveTabToNewWindow(doc *document.Document) {
	if doc == nil {
		doc = state.paneDocument(state.activePane)
	}
	if !state.canTearOffTab(doc) {
		if doc != nil && doc.LargeFile() != nil && doc.Dirty() {
			state.notice = state.tr("Save large-file changes before moving tab to a new window", "请先保存超大文件修改，再移至独立新窗口")
		} else {
			state.notice = state.tr("Open at least two tabs before moving a tab to a new window", "至少打开两个标签页时才可将标签页移至独立新窗口")
		}
		return
	}
	index := state.documentIndex(doc)
	if index < 0 {
		return
	}

	if doc.Path != "" && !doc.Dirty() {
		if err := doc.CheckDiskPath(); err != nil {
			state.notice = "New window: " + err.Error()
			return
		}
		if err := state.launchWindow(newWindowFlag, "--", doc.Path); err != nil {
			state.notice = "New window: " + err.Error()
			return
		}
		state.detachTabAfterTearoff(index, doc)
		msg := state.tr("Moved tab to a new VivaPad window", "已将标签页移至独立新窗口")
		state.notice = msg
		state.showToast(msg)
		return
	}

	payload := tearoffDraftPayload{
		Name:       doc.Name,
		Path:       doc.Path,
		Language:   state.languages[doc],
		Content:    state.cachedDocText(doc),
		Dirty:      doc.Dirty(),
		HasFormat:  true,
		Encoding:   doc.Encoding(),
		LineEnding: doc.LineEnding(),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		state.notice = "New window: " + err.Error()
		return
	}
	tmp, err := os.CreateTemp("", "vivapad-tearoff-*.json")
	if err != nil {
		state.notice = "New window: " + err.Error()
		return
	}
	tmpPath := tmp.Name()
	if _, werr := tmp.Write(raw); werr != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		state.notice = "New window: " + werr.Error()
		return
	}
	_ = tmp.Chmod(0o600)
	_ = tmp.Close()

	if err := state.launchWindow(newWindowFlag, tearoffDraftFlag, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		state.notice = "New window: " + err.Error()
		return
	}
	state.detachTabAfterTearoff(index, doc)
	msg := state.tr("Moved tab to a new VivaPad window", "已将标签页移至独立新窗口")
	state.notice = msg
	state.showToast(msg)
}

func (state *model) detachTabAfterTearoff(index int, doc *document.Document) {
	if index < 0 || index >= len(state.space.Documents) || state.space.Documents[index] != doc {
		index = state.documentIndex(doc)
	}
	if index < 0 {
		return
	}
	_ = state.removeOverlayJournal(doc)
	if err := state.space.Close(index, true); err != nil {
		state.notice = err.Error()
		return
	}
	state.releaseDocument(doc)
	state.rebindClosedDocument(doc)
	state.invalidator.Invalidate()
}

func (state *model) applyTearoffDraft(draftPath string) {
	if draftPath == "" {
		return
	}
	raw, err := os.ReadFile(draftPath)
	_ = os.Remove(draftPath)
	if err != nil {
		return
	}
	var payload tearoffDraftPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return
	}
	if payload.Path != "" && fileExistsOnDisk(payload.Path) {
		state.openDocumentPaths([]string{payload.Path})
		doc := state.space.Current()
		if doc != nil && doc.Path == payload.Path && payload.Dirty && doc.Editor != nil {
			if doc.Editor.String() != payload.Content {
				_ = replaceDocumentText(doc, payload.Content)
			}
			if payload.HasFormat {
				doc.SetEncoding(payload.Encoding)
				doc.SetLineEnding(payload.LineEnding)
			}
		}
		if doc != nil && payload.Language != "" {
			state.languages[doc] = payload.Language
		}
		return
	}
	doc := state.space.Current()
	if doc == nil || (!state.space.IsSoleBlankUntitled() || doc.Editor.RuneCount() > 0) {
		doc = state.space.NewDocument()
	}
	if payload.Name != "" {
		doc.Name = payload.Name
	}
	if payload.Content != "" && doc.Editor != nil {
		doc.Editor.Insert(payload.Content)
		if !payload.Dirty {
			doc.Editor.ClearHistory()
		}
	}
	if payload.HasFormat {
		doc.SetEncoding(payload.Encoding)
		doc.SetLineEnding(payload.LineEnding)
	}
	if payload.Language != "" {
		state.languages[doc] = payload.Language
	}
	if idx := state.documentIndex(doc); idx >= 0 {
		state.space.Select(idx)
	}
	state.showInActivePane(doc)
}
