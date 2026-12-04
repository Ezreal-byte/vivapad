//go:build windows

package cliinstall

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultDir returns %LOCALAPPDATA%\VivaPad\bin on Windows.
func DefaultDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if strings.TrimSpace(base) == "" {
		cfg, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		base = cfg
	}
	return filepath.Join(base, "VivaPad", "bin"), nil
}

// Install creates vp.cmd in targetDir forwarding arguments to execPath.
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
	cmdPath := filepath.Join(dir, "vp.cmd")
	quoted := strings.ReplaceAll(execPath, `"`, `""`)
	script := fmt.Sprintf("@echo off\r\n\"%s\" %%*\r\n", quoted)
	if err := os.WriteFile(cmdPath, []byte(script), 0644); err != nil {
		return Result{}, err
	}
	return Result{
		CommandPath:   cmdPath,
		AlreadyInPath: pathContainsDir(dir),
	}, nil
}
