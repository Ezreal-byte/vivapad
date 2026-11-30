//go:build darwin

package privilegedsave

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
	commandLine := shellQuote(executable) + " --vivapad-elevated-save " + shellQuote(encoded)
	script := authorizationScript(commandLine, request.Target)
	output, err := exec.Command("osascript", "-e", script).CombinedOutput()
	if err != nil {
		if strings.Contains(string(output), "(-128)") {
			return ErrCanceled
		}
		return fmt.Errorf("administrator authorization failed or was canceled: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func authorizationScript(commandLine, target string) string {
	return "do shell script " + strconv.Quote(commandLine) + " with administrator privileges with prompt " + strconv.Quote("VivaPad needs permission to save "+filepath.Base(target)+".")
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
