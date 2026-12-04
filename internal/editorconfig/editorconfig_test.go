package editorconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveHierarchyRootAndGlobs(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "pkg", "sub")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	// Outer root should be stopped by child root = true.
	outerCfg := "[*]\nindent_style = tab\nindent_size = 8\n"
	if err := os.WriteFile(filepath.Join(root, ".editorconfig"), []byte(outerCfg), 0600); err != nil {
		t.Fatal(err)
	}
	pkgCfg := "root = true\n[*]\nindent_style = space\nindent_size = 2\nend_of_line = lf\ninsert_final_newline = true\n\n[*.{go,Makefile}]\nindent_style = tab\nindent_size = 4\n\n[sub/*.py]\nindent_style = space\nindent_size = 4\nend_of_line = crlf\n"
	if err := os.WriteFile(filepath.Join(root, "pkg", ".editorconfig"), []byte(pkgCfg), 0600); err != nil {
		t.Fatal(err)
	}

	goProps, err := Resolve(filepath.Join(sub, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if goProps.IndentStyle != "tab" || goProps.IndentSize != 4 || goProps.EndOfLine != "lf" {
		t.Fatalf("main.go props = %+v", goProps)
	}

	pyProps, err := Resolve(filepath.Join(sub, "app.py"))
	if err != nil {
		t.Fatal(err)
	}
	if pyProps.IndentStyle != "space" || pyProps.IndentSize != 4 || pyProps.EndOfLine != "crlf" {
		t.Fatalf("app.py props = %+v", pyProps)
	}

	jsonProps, err := Resolve(filepath.Join(sub, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if jsonProps.IndentStyle != "space" || jsonProps.IndentSize != 2 || jsonProps.EndOfLine != "lf" {
		t.Fatalf("data.json props = %+v", jsonProps)
	}
}
