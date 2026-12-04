//go:build windows

package privilegedsave

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unicode/utf16"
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
	return runElevatedPowerShell(executable, "'"+oneShotFlag+" "+encoded+"'")
}

func authorizeHelper(bootstrapPath, _ string, _ time.Duration) error {
	executable, err := resolveExecutable()
	if err != nil {
		return err
	}
	argList := "@('" + helperLaunchFlag + "', '" + strings.ReplaceAll(bootstrapPath, "'", "''") + "')"
	return runElevatedPowerShell(executable, argList)
}

func runElevatedPowerShell(executable, argList string) error {
	script := "$ErrorActionPreference='Stop'; try { $p=Start-Process -FilePath '" + strings.ReplaceAll(executable, "'", "''") + "' -ArgumentList " + argList + " -Verb RunAs -Wait -PassThru; exit $p.ExitCode } catch { if ($_.Exception.NativeErrorCode -eq 1223 -or $_.Exception.InnerException.NativeErrorCode -eq 1223) { exit 126 }; throw }"
	characters := utf16.Encode([]rune(script))
	bytes := make([]byte, len(characters)*2)
	for index, character := range characters {
		bytes[index*2], bytes[index*2+1] = byte(character), byte(character>>8)
	}
	output, err := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(bytes)).CombinedOutput()
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) && exitError.ExitCode() == 126 {
			return ErrCanceled
		}
		return fmt.Errorf("administrator authorization failed or was canceled: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
