//go:build linux

package privilegedsave

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func authorize(request Request) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	encoded, err := request.Encode()
	if err != nil {
		return err
	}
	program, err := exec.LookPath("pkexec")
	if err != nil {
		return fmt.Errorf("administrator authorization requires polkit: %w", err)
	}
	output, err := exec.Command(program, executable, "--vivapad-elevated-save", encoded).CombinedOutput()
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) && exitError.ExitCode() == 126 {
			return ErrCanceled
		}
		return fmt.Errorf("administrator authorization failed or was canceled: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
