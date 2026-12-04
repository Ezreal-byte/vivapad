//go:build darwin

package privilegedsave

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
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
	commandLine := shellQuote(executable) + " " + oneShotFlag + " " + shellQuote(encoded)
	script := authorizationScript(commandLine, request.Target)
	return runOSAScript(script)
}

func authorizeHelper(bootstrapPath, target string, idle time.Duration) error {
	executable, err := resolveExecutable()
	if err != nil {
		return err
	}
	commandLine := shellQuote(executable) + " " + helperLaunchFlag + " " + shellQuote(bootstrapPath)
	script := authorizationHelperScript(commandLine, target, idle)
	return runOSAScript(script)
}

func runOSAScript(script string) error {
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

func authorizationHelperScript(commandLine, target string, idle time.Duration) string {
	minutes := max(1, int(idle/time.Minute))
	prompt := "VivaPad needs permission to save " + filepath.Base(target) + " (remembered for " + strconv.Itoa(minutes) + " min while VivaPad is open)."
	return "do shell script " + strconv.Quote(commandLine) + " with administrator privileges with prompt " + strconv.Quote(prompt)
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
