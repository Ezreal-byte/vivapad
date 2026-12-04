package cliinstall

import (
	"os"
	"path/filepath"
	"strings"
)

// Result summarizes installing the `vp` terminal companion command.
type Result struct {
	CommandPath   string
	AlreadyInPath bool
}

func pathContainsDir(dir string) bool {
	cleaned := filepath.Clean(dir)
	for _, part := range filepath.SplitList(os.Getenv("PATH")) {
		if part == "" {
			continue
		}
		if filepath.Clean(part) == cleaned {
			return true
		}
	}
	return false
}

func normalizeDir(targetDir string) (string, error) {
	if strings.TrimSpace(targetDir) != "" {
		return targetDir, nil
	}
	return DefaultDir()
}
