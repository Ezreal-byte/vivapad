package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEditorConfigAppliesPerDocumentIndentOnOpen(t *testing.T) {
	dir := t.TempDir()
	cfg := "root = true\n[*.py]\nindent_style = space\nindent_size = 2\n\n[*.go]\nindent_style = tab\nindent_size = 8\n"
	if err := os.WriteFile(filepath.Join(dir, ".editorconfig"), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	pyPath := filepath.Join(dir, "app.py")
	if err := os.WriteFile(pyPath, []byte("def hi():\n  pass\n"), 0600); err != nil {
		t.Fatal(err)
	}
	goPath := filepath.Join(dir, "main.go")
	if err := os.WriteFile(goPath, []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}

	state, _ := startDriver(t)
	state.editorConfigEnabled = true
	state.tabWidth = 4
	state.indentMode = "spaces"

	if !state.openDocumentPaths([]string{pyPath}) {
		t.Fatal("failed to open pyPath")
	}
	pyDoc := state.space.Current()
	state.configureCode(pyDoc)
	if opts, ok := pyDoc.Editor.Code(); !ok || opts.TabWidth != 2 || opts.HardTabs {
		t.Fatalf("py CodeOptions = %+v, ok=%t; want TabWidth=2 HardTabs=false", opts, ok)
	}

	if !state.openDocumentPaths([]string{goPath}) {
		t.Fatal("failed to open goPath")
	}
	goDoc := state.space.Current()
	state.configureCode(goDoc)
	if opts, ok := goDoc.Editor.Code(); !ok || opts.TabWidth != 8 || !opts.HardTabs {
		t.Fatalf("go CodeOptions = %+v, ok=%t; want TabWidth=8 HardTabs=true", opts, ok)
	}
}
