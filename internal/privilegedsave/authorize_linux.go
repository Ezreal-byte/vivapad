//go:build linux

package privilegedsave

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

func authorize(request Request) error {
	executable, err := resolveExecutable()
	if err != nil {
		return err
	}
	encoded, err := request.Encode()
	if err != nil {
		return err
	}
	return runPkexec(executable, oneShotFlag, encoded)
}

func authorizeHelper(bootstrapPath, _ string, _ time.Duration) error {
	executable, err := resolveExecutable()
	if err != nil {
		return err
	}
	return runPkexec(executable, helperLaunchFlag, bootstrapPath)
}

func runPkexec(executable, flag, arg string) error {
	program, err := exec.LookPath("pkexec")
	if err != nil {
		return fmt.Errorf("administrator authorization requires polkit: %w", err)
	}
	output, err := exec.Command(program, executable, flag, arg).CombinedOutput()
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) && exitError.ExitCode() == 126 {
			return ErrCanceled
		}
		return fmt.Errorf("administrator authorization failed or was canceled: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
