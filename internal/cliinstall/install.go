package cliinstall

import (
	"os"
	"path/filepath"
	"strings"
)

// Options controls where and how the `vp` CLI launcher and PATH entry are installed.
type Options struct {
	TargetDir string
	ExecPath  string
	HomeDir   string // Optional override for testing; defaults to os.UserHomeDir().
	Shell     string // Optional override for testing; defaults to os.Getenv("SHELL").
}

// Result summarizes installing the `vp` terminal companion command and PATH setup.
type Result struct {
	CommandPath     string
	AlreadyInPath   bool
	PathConfigured  bool
	UpdatedProfiles []string
	ConfigError     string
}

func pathContainsDir(dir string) bool {
	cleaned := filepath.Clean(dir)
	for _, part := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.TrimSpace(part) == "" {
			continue
		}
		if filepath.Clean(part) == cleaned {
			return true
		}
	}
	return false
}

func prependProcessPath(dir string) {
	if strings.TrimSpace(dir) == "" || pathContainsDir(dir) {
		return
	}
	current := os.Getenv("PATH")
	if current == "" {
		_ = os.Setenv("PATH", dir)
		return
	}
	_ = os.Setenv("PATH", dir+string(os.PathListSeparator)+current)
}

func normalizeDir(targetDir string) (string, error) {
	if strings.TrimSpace(targetDir) != "" {
		return targetDir, nil
	}
	return DefaultDir()
}

func trimWindowsPathEntry(entry string) string {
	s := strings.TrimSpace(entry)
	s = strings.Trim(s, `"`)
	s = strings.TrimSpace(s)
	for len(s) > 1 && (s[len(s)-1] == '\\' || s[len(s)-1] == '/') {
		if len(s) == 3 && s[1] == ':' && (s[2] == '\\' || s[2] == '/') {
			break
		}
		s = s[:len(s)-1]
	}
	return s
}

// mergeWindowsPath appends dir to a semicolon-delimited Windows PATH string
// when no case-insensitive duplicate already exists.
func mergeWindowsPath(current, dir string) (string, bool) {
	target := trimWindowsPathEntry(dir)
	if target == "" {
		return current, false
	}
	var kept []string
	for _, raw := range strings.Split(current, ";") {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}
		if strings.EqualFold(trimWindowsPathEntry(part), target) {
			return current, false
		}
		kept = append(kept, part)
	}
	kept = append(kept, target)
	return strings.Join(kept, ";"), true
}
