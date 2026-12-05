package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/headless"
)

func TestGitBranchStatusPillAndCompareWithHEAD(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte("ref: refs/heads/release-check\n"), 0600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(repo, "app.txt")
	if err := os.WriteFile(target, []byte("line1\nline2 modified\n"), 0600); err != nil {
		t.Fatal(err)
	}

	origRead := readGitHeadFileCached
	readGitHeadFileCached = func(_ context.Context, path string) (string, error) {
		return "line1\nline2 original\n", nil
	}
	t.Cleanup(func() { readGitHeadFileCached = origRead })

	state, driver := startDriver(t)
	if err := state.space.Open(target); err != nil {
		t.Fatal(err)
	}
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	snap := driver.Snapshot()
	foundBranch := false
	for _, txt := range snap.Texts {
		if strings.Contains(txt.Value, "release-check") {
			foundBranch = true
			break
		}
	}
	if !foundBranch {
		t.Fatal("status bar did not display detected Git branch pill")
	}
	if issues := headless.CheckLayout(snap); len(issues) > 0 {
		t.Fatalf("status bar with Git branch pill layout issues: %v", issues)
	}

	// Clicking the Git branch pill launches Compare with Git HEAD.
	clickID(t, driver, statusGitBranchID)
	view := state.activeComparison()
	if view == nil || !view.gitHead || !view.isPreview() {
		t.Fatalf("clicking Git branch pill did not open Git HEAD compare view: %+v", view)
	}
	if len(view.result.Hunks) != 1 {
		t.Fatalf("expected 1 diff hunk against HEAD, got %d", len(view.result.Hunks))
	}
	if issues := headless.CheckLayout(driver.Snapshot()); len(issues) > 0 {
		t.Fatalf("Compare with Git HEAD layout issues: %v", issues)
	}
}
