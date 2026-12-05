package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/vivaui/viva/app"
	"vivapad/internal/document"
	"vivapad/internal/privilegedsave"
)

func (state *model) openRemembered(path string, encodings map[string]string) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
		absolute = resolved
	}
	if label := encodings[absolute]; label != "" {
		format, ok := document.EncodingFromLabel(label)
		if !ok {
			return fmt.Errorf("unsupported session encoding %q", label)
		}
		return state.space.OpenWithEncoding(absolute, format)
	}
	return state.space.Open(absolute)
}

func (state *model) openFiles() {
	state.cancelFileCommandComposition(state.space.Current())
	defer state.requestNativeChooserFocus()
	paths, err := app.OpenFiles(app.OpenFileOptions{Title: state.tr("Open", "打开文件"), AllowMultiple: true})
	if err != nil {
		if !errors.Is(err, app.ErrCanceled) {
			state.notice = err.Error()
		}
		return
	}
	state.openDocumentPaths(paths)
}

func (state *model) openDocumentPaths(paths []string) bool {
	return state.openDocumentBatch(paths, state.space.OpenInteractive)
}

func (state *model) openDocumentBatch(paths []string, open func(string) error) (opened bool) {
	for _, path := range paths {
		if err := state.openIntoWorkspace(func() error { return open(path) }); err != nil {
			state.notice = err.Error() + state.hexDecodeHint(err)
			state.offerHexForDecodeError(err)
		} else {
			doc := state.space.Current()
			state.clearHexOfferPath(doc.Path)
			state.applyEditorConfigForDoc(doc)
			// Keep new tabs in the initiating pane until the batch is complete.
			if _, owned := state.paneOwner[doc]; !owned {
				state.showInActivePane(doc)
			}
			state.rememberRecent(doc)
			opened = true
		}
	}
	if opened {
		state.activateOpenedDocument(state.space.Current())
		state.invalidator.Invalidate()
	}
	return opened
}

func (state *model) openFilesWithEncoding(encoding document.Encoding) {
	state.cancelFileCommandComposition(state.space.Current())
	defer state.requestNativeChooserFocus()
	spec, _ := encoding.LegacySpec()
	title := state.tr("Open as ", "指定编码打开：") + spec.Label
	paths, err := app.OpenFiles(app.OpenFileOptions{Title: title, AllowMultiple: true})
	if err != nil {
		if !errors.Is(err, app.ErrCanceled) {
			state.notice = err.Error()
		}
		return
	}
	state.openDocumentBatch(paths, func(path string) error {
		return state.space.OpenInteractiveWithEncoding(path, encoding)
	})
}

func (state *model) save(index int, saveAs bool) bool {
	doc := state.space.Documents[index]
	if doc.LargeFile() != nil {
		if saveAs || !doc.OverlayEditing() {
			state.notice = document.ErrLargeFileReadOnly.Error()
		} else {
			state.startOverlaySave(doc)
		}
		return false
	}
	state.cancelFileCommandComposition(doc)
	path := doc.Path
	choosingPath := saveAs || path == ""
	if choosingPath {
		defer state.requestNativeChooserFocus()
		chosen, err := app.SaveFile(app.SaveFileOptions{Title: state.tr("Save As", "另存为"), SuggestedName: doc.Name, DefaultExtension: "txt"})
		if err != nil {
			if !errors.Is(err, app.ErrCanceled) {
				state.notice = err.Error()
			}
			return false
		}
		path = chosen
	}
	absolute, err := document.CanonicalSavePath(path)
	if err != nil {
		state.notice = err.Error()
		return false
	}
	if state.isPrivateDataPath(absolute) {
		state.notice = "Save destination is an internal VivaPad data file"
		return false
	}
	var target os.FileInfo
	if choosingPath {
		target, _ = os.Stat(absolute)
	}
	for _, other := range state.space.Documents {
		if other != doc && other.Path != "" && destinationMatchesFile(absolute, target, other.Path) {
			state.notice = "This file is already open in another tab"
			return false
		}
	}
	authorize := state.authorizeSave
	if authorize == nil {
		authorize = privilegedsave.Save
	}
	if err := doc.SaveWithPermission(path, authorize); err != nil {
		if errors.Is(err, privilegedsave.ErrCanceled) {
			state.notice = state.tr("Save canceled; changes remain unsaved", "已取消保存；修改仍未保存")
		} else if errors.Is(err, os.ErrPermission) {
			state.notice = state.tr("Save failed: permission denied", "保存失败：权限不足")
		} else {
			state.notice = state.tr("Save failed: ", "保存失败：") + err.Error()
		}
		return false
	}
	state.notice = "Saved " + filepath.Base(doc.Path)
	state.recordLocalHistory(doc, "save")
	state.applyEditorConfigForDoc(doc)
	state.showToast(state.statusMessage(state.notice))
	state.stopMonitorAfterPathChange(doc)
	state.rememberRecent(doc)
	return true
}

func (state *model) saveCopy(index int) bool {
	doc := state.space.Documents[index]
	if doc.LargeFile() != nil {
		state.notice = document.ErrLargeFileReadOnly.Error()
		return false
	}
	state.cancelFileCommandComposition(doc)
	defer state.requestNativeChooserFocus()
	path, err := app.SaveFile(app.SaveFileOptions{Title: state.tr("Save a Copy As", "保存副本为"), SuggestedName: doc.Name, DefaultExtension: "txt"})
	if err != nil {
		if !errors.Is(err, app.ErrCanceled) {
			state.notice = err.Error()
		}
		return false
	}
	absolute, err := document.CanonicalSavePath(path)
	if err != nil {
		state.notice = err.Error()
		return false
	}
	if state.isPrivateDataPath(absolute) {
		state.notice = "Copy destination is an internal VivaPad data file"
		return false
	}
	target, _ := os.Stat(absolute)
	for _, open := range state.space.Documents {
		if open.Path != "" && destinationMatchesFile(absolute, target, open.Path) {
			state.notice = "Copy destination is already open in a tab"
			return false
		}
	}
	if err := doc.SaveCopy(absolute); err != nil {
		state.notice = err.Error()
		return false
	}
	state.notice = "Copied to " + filepath.Base(absolute)
	return true
}

func (state *model) openArguments(paths []string, encodings map[string]string) {
	for _, path := range paths {
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			state.notice = "Cannot open " + path
			continue
		}
		if err := state.openRemembered(path, encodings); err != nil {
			state.notice = err.Error()
			state.offerHexForDecodeError(err)
		} else {
			cur := state.space.Current()
			state.clearHexOfferPath(cur.Path)
			state.applyEditorConfigForDoc(cur)
			state.rememberRecent(cur)
		}
	}
}
