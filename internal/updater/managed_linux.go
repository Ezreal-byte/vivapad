//go:build linux

package updater

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func managedByPackageManager() bool {
	executable, err := os.Executable()
	if err != nil {
		return false
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return false
	}
	if program, err := exec.LookPath("dpkg-query"); err == nil {
		if output, err := exec.Command(program, "-S", executable).CombinedOutput(); err == nil && strings.Contains(string(output), executable) {
			return true
		}
	}
	if program, err := exec.LookPath("rpm"); err == nil {
		return exec.Command(program, "-qf", executable).Run() == nil
	}
	return false
}
