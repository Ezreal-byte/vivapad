package gitinfo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDetectBranchDirectoryDetachedAndWorktreeFile(t *testing.T) {
	// 1. Standard .git/HEAD branch
	repo := t.TempDir()
	sub := filepath.Join(repo, "cmd", "app")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte("ref: refs/heads/feat/v0.7\n"), 0600); err != nil {
		t.Fatal(err)
	}
	root, branch, ok := DetectBranch(filepath.Join(sub, "main.go"))
	if !ok || root != repo || branch != "feat/v0.7" {
		t.Fatalf("DetectBranch = (%q, %q, %t), want (%q, feat/v0.7, true)", root, branch, ok, repo)
	}

	// 2. Detached HEAD 7-char SHA
	if err := os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte("1234567890abcdef1234567890abcdef12345678\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, detached, ok := DetectBranch(filepath.Join(sub, "main.go"))
	if !ok || detached != "1234567" {
		t.Fatalf("detached = (%q, %t), want (1234567, true)", detached, ok)
	}

	// 3. Worktree .git file pointer
	wt := t.TempDir()
	actualGit := filepath.Join(t.TempDir(), "wt-git")
	if err := os.MkdirAll(actualGit, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(actualGit, "HEAD"), []byte("ref: refs/heads/hotfix\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+actualGit+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, wtBranch, ok := DetectBranch(filepath.Join(wt, "notes.txt"))
	if !ok || wtBranch != "hotfix" {
		t.Fatalf("worktree branch = (%q, %t), want (hotfix, true)", wtBranch, ok)
	}

	// 4. Non-git directory
	plain := filepath.Join(t.TempDir(), "plain.txt")
	if _, _, ok := DetectBranch(plain); ok {
		t.Fatal("expected ok=false outside git repo")
	}
}

func TestReadHeadFileReturnsCommittedContents(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary unavailable")
	}
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	runGit("init")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	file := filepath.Join(repo, "config.json")
	if err := os.WriteFile(file, []byte("{\"v\":1}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runGit("add", "config.json")
	runGit("commit", "-m", "init")
	if err := os.WriteFile(file, []byte("{\"v\":2}\n"), 0600); err != nil {
		t.Fatal(err)
	}

	headText, err := ReadHeadFile(context.Background(), file)
	if err != nil {
		t.Fatalf("ReadHeadFile error: %v", err)
	}
	if headText != "{\"v\":1}\n" {
		t.Fatalf("ReadHeadFile = %q, want %q", headText, "{\"v\":1}\n")
	}
}
