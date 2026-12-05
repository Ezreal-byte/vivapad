package main

import (
	"os"
	"path/filepath"
	"testing"

	"vivapad/internal/singleinstance"
)

func TestParseLaunchPlanInDirResolvesRelativePathsAndLineTargets(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.go")
	if err := os.WriteFile(file, []byte("package app\nfunc run() {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	plan := parseLaunchPlanInDir([]string{"--json", "app.go:2:5"}, dir)
	if !plan.formatJSON || len(plan.targets) != 1 || plan.targets[0].path != file || plan.targets[0].line != 2 || plan.targets[0].col != 5 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
}

func TestApplyIncomingLaunchRequestOpensRelativeFileAndJumpsLine(t *testing.T) {
	state, driver := startDriver(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(target, []byte("line1\nline2 target\nline3\n"), 0600); err != nil {
		t.Fatal(err)
	}

	state.applyIncomingLaunchRequest(singleinstance.LaunchRequest{
		Args: []string{"hello.txt:2"},
		Cwd:  dir,
	})
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	doc := state.space.Current()
	want := target
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		want = resolved
	}
	if doc.Path != target && doc.Path != want {
		t.Fatalf("opened doc path = %q, want %q", doc.Path, want)
	}
	if line, _ := doc.Position(); line != 2 {
		t.Fatalf("caret line = %d, want 2", line)
	}
}
