//go:build !windows

package cliinstall

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultDir returns ~/.local/bin on Unix platforms.
func DefaultDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "bin"), nil
}

// Install installs an executable `vp` launcher in targetDir pointing to execPath.
func Install(targetDir, execPath string) (Result, error) {
	if strings.TrimSpace(execPath) == "" {
		return Result{}, fmt.Errorf("cliinstall: executable path is empty")
	}
	dir, err := normalizeDir(targetDir)
	if err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return Result{}, err
	}
	linkPath := filepath.Join(dir, "vp")
	_ = os.Remove(linkPath)
	if err := os.Symlink(execPath, linkPath); err != nil {
		quoted := strings.ReplaceAll(execPath, `"`, `\"`)
		script := fmt.Sprintf("#!/bin/sh\nexec \"%s\" \"$@\"\n", quoted)
		if werr := os.WriteFile(linkPath, []byte(script), 0755); werr != nil {
			return Result{}, werr
		}
	}
	return Result{
		CommandPath:   linkPath,
		AlreadyInPath: pathContainsDir(dir),
	}, nil
}
