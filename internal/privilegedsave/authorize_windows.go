//go:build windows

package privilegedsave

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unicode/utf16"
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
	script := "$ErrorActionPreference='Stop'; try { $p=Start-Process -FilePath '" + strings.ReplaceAll(executable, "'", "''") + "' -ArgumentList '--vivapad-elevated-save " + encoded + "' -Verb RunAs -Wait -PassThru; exit $p.ExitCode } catch { if ($_.Exception.NativeErrorCode -eq 1223 -or $_.Exception.InnerException.NativeErrorCode -eq 1223) { exit 126 }; throw }"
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
