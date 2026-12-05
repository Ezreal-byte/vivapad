//go:build !windows

package cliinstall

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const vivapadPathMarker = "# Added by VivaPad"

func unixShellTargets(home, shell string) []string {
	if strings.TrimSpace(home) == "" {
		return nil
	}
	shellName := strings.ToLower(filepath.Base(strings.TrimSpace(shell)))
	switch shellName {
	case "zsh":
		return []string{filepath.Join(home, ".zshrc")}
	case "bash":
		var targets []string
		if runtime.GOOS == "darwin" {
			bp := filepath.Join(home, ".bash_profile")
			rc := filepath.Join(home, ".bashrc")
			if fileExists(bp) {
				targets = append(targets, bp)
			}
			if fileExists(rc) {
				targets = append(targets, rc)
			}
			if len(targets) == 0 {
				targets = append(targets, bp)
			}
			return targets
		}
		rc := filepath.Join(home, ".bashrc")
		prof := filepath.Join(home, ".profile")
		if fileExists(rc) {
			targets = append(targets, rc)
		}
		if fileExists(prof) {
			targets = append(targets, prof)
		}
		if len(targets) == 0 {
			targets = append(targets, rc)
		}
		return targets
	case "fish":
		return []string{filepath.Join(home, ".config", "fish", "conf.d", "vivapad.fish")}
	default:
		if runtime.GOOS == "darwin" && (shellName == "" || shellName == "." || shellName == "/") {
			return []string{filepath.Join(home, ".zshrc")}
		}
		var targets []string
		if runtime.GOOS == "darwin" {
			zshrc := filepath.Join(home, ".zshrc")
			if fileExists(zshrc) {
				targets = append(targets, zshrc)
			}
		}
		targets = append(targets, filepath.Join(home, ".profile"))
		return targets
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func unixPathExpr(home, dir string) (expr string, aliases []string) {
	cleanDir := filepath.Clean(dir)
	cleanHome := filepath.Clean(home)
	aliases = []string{cleanDir}
	if cleanHome != "" {
		if rel, err := filepath.Rel(cleanHome, cleanDir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			if rel == "." {
				expr = "$HOME"
				aliases = append(aliases, "$HOME", "${HOME}", "~")
				return expr, aliases
			}
			slashRel := filepath.ToSlash(rel)
			expr = "$HOME/" + slashRel
			aliases = append(aliases,
				"$HOME/"+slashRel,
				"${HOME}/"+slashRel,
				"~/"+slashRel,
			)
			return expr, aliases
		}
	}
	return cleanDir, aliases
}

func profileHasPathDir(content string, aliases []string) bool {
	if strings.Contains(content, vivapadPathMarker) {
		return true
	}
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.Contains(line, "PATH") && !strings.Contains(line, "fish_add_path") {
			continue
		}
		for _, alias := range aliases {
			if strings.Contains(line, alias) {
				return true
			}
		}
	}
	return false
}

func ensureUnixShellPath(home, dir, shell string) (updated []string, alreadyConfigured bool, firstErr error) {
	targets := unixShellTargets(home, shell)
	if len(targets) == 0 {
		return nil, false, fmt.Errorf("cannot locate user home directory")
	}
	expr, aliases := unixPathExpr(home, dir)
	for _, target := range targets {
		isFish := strings.HasSuffix(target, ".fish")
		var existing string
		mode := os.FileMode(0644)
		if info, err := os.Stat(target); err == nil {
			mode = info.Mode().Perm()
			raw, rerr := os.ReadFile(target)
			if rerr != nil {
				if firstErr == nil {
					firstErr = rerr
				}
				continue
			}
			existing = string(raw)
		} else if !os.IsNotExist(err) {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}

		if profileHasPathDir(existing, aliases) {
			alreadyConfigured = true
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}

		var block string
		if isFish {
			block = fmt.Sprintf("%s\nfish_add_path -m \"%s\"\n", vivapadPathMarker, expr)
		} else {
			block = fmt.Sprintf("%s\ncase \":$PATH:\" in\n  *:\"%s\":*) ;;\n  *) export PATH=\"%s:$PATH\" ;;\nesac\n", vivapadPathMarker, expr, expr)
		}
		if existing != "" && !strings.HasSuffix(existing, "\n") {
			existing += "\n"
		}
		if existing != "" && !strings.HasSuffix(existing, "\n\n") {
			existing += "\n"
		}
		if err := os.WriteFile(target, []byte(existing+block), mode); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		updated = append(updated, target)
	}
	return updated, alreadyConfigured, firstErr
}
