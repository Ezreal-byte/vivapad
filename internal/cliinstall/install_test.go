package cliinstall

import (
	"os"
	"testing"
)

func TestInstallCreatesLauncherAndDetectsPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	res, err := Install(dir, "/opt/VivaPad/vivapad")
	if err != nil {
		t.Fatalf("Install error: %v", err)
	}
	if !res.AlreadyInPath {
		t.Fatalf("expected AlreadyInPath=true when dir=%q is in PATH", dir)
	}
	if _, err := os.Lstat(res.CommandPath); err != nil {
		t.Fatalf("launcher missing at %q: %v", res.CommandPath, err)
	}
}
