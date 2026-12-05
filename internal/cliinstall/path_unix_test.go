//go:build !windows

package cliinstall

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInstallUnixAutoConfiguresZshAndIsIdempotent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PATH", "/usr/bin:/bin")

	res, err := InstallWithOptions(Options{
		ExecPath: "/Applications/VivaPad.app/Contents/MacOS/vivapad",
		HomeDir:  home,
		Shell:    "/bin/zsh",
	})
	if err != nil {
		t.Fatalf("InstallWithOptions error: %v", err)
	}
	wantBin := filepath.Join(home, ".local", "bin", "vp")
	if res.CommandPath != wantBin || !res.PathConfigured || len(res.UpdatedProfiles) != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}

	rcPath := filepath.Join(home, ".zshrc")
	raw, err := os.ReadFile(rcPath)
	if err != nil {
		t.Fatalf("missing %s: %v", rcPath, err)
	}
	if !strings.Contains(string(raw), vivapadPathMarker) || !strings.Contains(string(raw), `$HOME/.local/bin`) {
		t.Fatalf("unexpected .zshrc content:\n%s", string(raw))
	}

	// Simulate fresh shell process where ~/.local/bin isn't in PATH yet, but ~/.zshrc already has the marker.
	t.Setenv("PATH", "/usr/bin:/bin")
	res2, err := InstallWithOptions(Options{
		ExecPath: "/Applications/VivaPad.app/Contents/MacOS/vivapad",
		HomeDir:  home,
		Shell:    "/bin/zsh",
	})
	if err != nil {
		t.Fatalf("second InstallWithOptions error: %v", err)
	}
	if res2.PathConfigured || !res2.AlreadyInPath {
		t.Fatalf("expected AlreadyInPath=true and PathConfigured=false on 2nd run, got %+v", res2)
	}
	raw2, err := os.ReadFile(rcPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw2) != string(raw) {
		t.Fatalf(".zshrc modified on repeat run:\n%s", string(raw2))
	}
}

func TestInstallUnixDetectsExistingManualPathAndSupportsBashAndFish(t *testing.T) {
	// Pre-existing manual export -> untouched
	home := t.TempDir()
	t.Setenv("PATH", "/usr/bin:/bin")
	rcPath := filepath.Join(home, ".zshrc")
	manual := "export PATH=\"$HOME/.local/bin:$PATH\"\n"
	if err := os.WriteFile(rcPath, []byte(manual), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := InstallWithOptions(Options{
		ExecPath: "/usr/local/bin/vivapad",
		HomeDir:  home,
		Shell:    "/bin/zsh",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.PathConfigured || !res.AlreadyInPath {
		t.Fatalf("expected AlreadyInPath=true when manual export exists: %+v", res)
	}
	got, _ := os.ReadFile(rcPath)
	if string(got) != manual {
		t.Fatalf("existing manual .zshrc was modified: %q", string(got))
	}

	// Bash
	bashHome := t.TempDir()
	t.Setenv("PATH", "/usr/bin:/bin")
	bashRes, err := InstallWithOptions(Options{
		ExecPath: "/usr/local/bin/vivapad",
		HomeDir:  bashHome,
		Shell:    "/bin/bash",
	})
	if err != nil || !bashRes.PathConfigured || len(bashRes.UpdatedProfiles) == 0 {
		t.Fatalf("bash InstallWithOptions = (%+v, %v)", bashRes, err)
	}
	wantBash := ".bashrc"
	if runtime.GOOS == "darwin" {
		wantBash = ".bash_profile"
	}
	if filepath.Base(bashRes.UpdatedProfiles[0]) != wantBash {
		t.Fatalf("bash target = %q, want %s", bashRes.UpdatedProfiles[0], wantBash)
	}

	// Fish
	fishHome := t.TempDir()
	t.Setenv("PATH", "/usr/bin:/bin")
	fishRes, err := InstallWithOptions(Options{
		ExecPath: "/usr/local/bin/vivapad",
		HomeDir:  fishHome,
		Shell:    "/opt/homebrew/bin/fish",
	})
	if err != nil || !fishRes.PathConfigured || len(fishRes.UpdatedProfiles) != 1 {
		t.Fatalf("fish InstallWithOptions = (%+v, %v)", fishRes, err)
	}
	fishRaw, err := os.ReadFile(filepath.Join(fishHome, ".config", "fish", "conf.d", "vivapad.fish"))
	if err != nil || !strings.Contains(string(fishRaw), `fish_add_path -m "$HOME/.local/bin"`) {
		t.Fatalf("unexpected fish conf: %q, %v", string(fishRaw), err)
	}
}
