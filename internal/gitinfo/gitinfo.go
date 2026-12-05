package gitinfo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// DetectBranch walks ancestor directories from filePath to find a Git repository root
// and parses its current branch (or 7-char detached HEAD) directly from disk without spawning git.
func DetectBranch(filePath string) (root, branch string, ok bool) {
	if filePath == "" {
		return "", "", false
	}
	abs, err := filepath.Abs(filePath)
	if err != nil {
		return "", "", false
	}
	dir := abs
	if info, statErr := os.Stat(abs); statErr != nil || !info.IsDir() {
		dir = filepath.Dir(abs)
	}
	for {
		dotGit := filepath.Join(dir, ".git")
		if info, err := os.Stat(dotGit); err == nil {
			gitDir := ""
			if info.IsDir() {
				gitDir = dotGit
			} else {
				gitDir = resolveGitDirFile(dir, dotGit)
			}
			if gitDir != "" {
				if br, found := parseHeadFile(filepath.Join(gitDir, "HEAD")); found {
					return dir, br, true
				}
			}
			return "", "", false
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", false
		}
		dir = parent
	}
}

func resolveGitDirFile(worktreeDir, dotGitFile string) string {
	raw, err := os.ReadFile(dotGitFile)
	if err != nil {
		return ""
	}
	text := strings.TrimSpace(string(raw))
	const prefix = "gitdir:"
	if len(text) < len(prefix) || !strings.EqualFold(text[:len(prefix)], prefix) {
		return ""
	}
	target := strings.TrimSpace(text[len(prefix):])
	if target == "" {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Clean(filepath.Join(worktreeDir, target))
	}
	return target
}

func parseHeadFile(headPath string) (string, bool) {
	raw, err := os.ReadFile(headPath)
	if err != nil {
		return "", false
	}
	line := strings.TrimSpace(string(raw))
	if line == "" {
		return "", false
	}
	if strings.HasPrefix(line, "ref:") {
		ref := strings.TrimSpace(strings.TrimPrefix(line, "ref:"))
		if strings.HasPrefix(ref, "refs/heads/") {
			return strings.TrimPrefix(ref, "refs/heads/"), true
		}
		if strings.HasPrefix(ref, "refs/") {
			return strings.TrimPrefix(ref, "refs/"), true
		}
		return ref, ref != ""
	}
	if len(line) >= 7 {
		return line[:7], true
	}
	return line, true
}

// ReadHeadFile returns the HEAD revision contents of filePath with LF line endings.
func ReadHeadFile(ctx context.Context, filePath string) (string, error) {
	if filePath == "" {
		return "", errors.New("file has not been saved to disk")
	}
	abs, err := filepath.Abs(filePath)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	root, _, ok := DetectBranch(abs)
	if !ok || root == "" {
		return "", errors.New("file is not inside a Git repository")
	}
	if resolvedRoot, err := filepath.EvalSymlinks(root); err == nil {
		root = resolvedRoot
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("file is outside repository root %s", root)
	}
	gitSpec := "HEAD:" + filepath.ToSlash(rel)

	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "git", "-C", root, "show", gitSpec)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git show %s: %s", gitSpec, msg)
	}
	text := strings.ReplaceAll(stdout.String(), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return text, nil
}
