package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func TestFolderWorkspaceLiveFilterPreservesAncestorsAndClears(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "pkg", "billing")
	other := filepath.Join(root, "docs")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(other, 0755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(sub, "invoice_service.go")
	if err := os.WriteFile(target, []byte("package billing\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "readme.md"), []byte("# Readme\n"), 0600); err != nil {
		t.Fatal(err)
	}

	state, driver := startDriver(t)
	if err := driver.Resize(900, 600); err != nil {
		t.Fatal(err)
	}
	if err := state.addFolderRoot(root); err != nil {
		t.Fatal(err)
	}
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) > 0 {
		t.Fatalf("workspace toolbar layout issues: %+v", problems)
	}

	clickID(t, driver, folderFilterInputID)
	if err := driver.Type("invoice"); err != nil {
		t.Fatal(err)
	}
	rows := state.filteredFolderRows()
	// Expect root -> pkg -> billing -> invoice_service.go (4 rows)
	if len(rows) != 4 || rows[3].name != "invoice_service.go" || rows[1].name != "pkg" || rows[2].name != "billing" {
		t.Fatalf("filtered rows = %+v, want ancestor chain ending at invoice_service.go", rows)
	}

	clickID(t, driver, folderFilterClearID)
	if got := state.folderFilterText(); got != "" {
		t.Fatalf("filter after clear = %q, want empty", got)
	}
	unfiltered := state.filteredFolderRows()
	if len(unfiltered) != 1 {
		t.Fatalf("expected unexpanded single root after clearing filter, got %+v", unfiltered)
	}
}

func TestFolderWorkspaceCRUDAndSafetyGuards(t *testing.T) {
	root := t.TempDir()
	state, driver := startDriver(t)
	if err := driver.Resize(900, 600); err != nil {
		t.Fatal(err)
	}
	if err := state.addFolderRoot(root); err != nil {
		t.Fatal(err)
	}
	canonicalRoot := state.folderRoots[0]
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	// Root cannot be renamed or deleted.
	state.folderSelected = canonicalRoot
	state.startFolderRename()
	if state.folderOps.mode != folderOpNone {
		t.Fatalf("root rename was allowed: mode=%v", state.folderOps.mode)
	}
	state.startFolderDelete()
	if state.folderOps.mode != folderOpNone {
		t.Fatalf("root delete was allowed: mode=%v", state.folderOps.mode)
	}

	// New Folder
	clickID(t, driver, folderNewDirBtnID)
	if state.folderOps.mode != folderOpNewFolder {
		t.Fatalf("mode = %v, want folderOpNewFolder", state.folderOps.mode)
	}
	if err := driver.Type("configs"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(canonicalRoot, "configs")
	if info, err := os.Stat(subDir); err != nil || !info.IsDir() {
		t.Fatalf("new directory missing: %v", err)
	}

	// Invalid path traversal name refused cleanly.
	state.folderSelected = subDir
	clickID(t, driver, folderNewFileBtnID)
	if err := driver.Type("../evil.txt"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if state.folderOps.mode != folderOpNewFile || state.folderOps.errorMsg == "" {
		t.Fatalf("expected error on path traversal name, mode=%v err=%q", state.folderOps.mode, state.folderOps.errorMsg)
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}

	// New File inside configs/ opens in editor.
	state.folderSelected = subDir
	clickID(t, driver, folderNewFileBtnID)
	if err := driver.Type("app.yaml"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	createdFile := filepath.Join(subDir, "app.yaml")
	if _, err := os.Stat(createdFile); err != nil {
		t.Fatalf("created file missing: %v", err)
	}
	if got := state.space.Current().Path; got != createdFile {
		t.Fatalf("active doc Path = %q, want %q", got, createdFile)
	}

	// Rename file updates disk AND open tab path/name.
	state.folderSelected = createdFile
	clickID(t, driver, folderRenameBtnID)
	if err := driver.Type("prod.yaml"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	renamedFile := filepath.Join(subDir, "prod.yaml")
	if _, err := os.Stat(renamedFile); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
	if _, err := os.Stat(createdFile); !os.IsNotExist(err) {
		t.Fatalf("old file still exists: %v", err)
	}
	if got := state.space.Current().Path; got != renamedFile || state.space.Current().Name != "prod.yaml" {
		t.Fatalf("open tab not updated on rename: path=%q name=%q", got, state.space.Current().Name)
	}

	// Delete file moves via trashPath after confirmation.
	var trashed string
	state.trashPath = func(path string) error {
		trashed = path
		return os.Remove(path)
	}
	state.folderSelected = renamedFile
	clickID(t, driver, folderDeleteBtnID)
	if state.folderOps.mode != folderOpDeleteConfirm {
		t.Fatalf("mode = %v, want folderOpDeleteConfirm", state.folderOps.mode)
	}
	clickID(t, driver, folderCrudOkID)
	if trashed != renamedFile {
		t.Fatalf("trashed = %q, want %q", trashed, renamedFile)
	}
	if _, err := os.Stat(renamedFile); !os.IsNotExist(err) {
		t.Fatalf("deleted file still exists: %v", err)
	}

	// Delete folder removes subdirectory.
	state.folderSelected = subDir
	clickID(t, driver, folderDeleteBtnID)
	clickID(t, driver, folderCrudOkID)
	if _, err := os.Stat(subDir); !os.IsNotExist(err) {
		t.Fatalf("deleted directory still exists: %v", err)
	}
}
