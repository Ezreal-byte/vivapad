package hexview

import "strings"

// Kept free of Windows APIs so drive/UNC/extended-path rules are testable on
// every host. The caller supplies an absolute path resolved by Windows itself.
func extendedWindowsPath(full string) string {
	if len(full) < 248 || strings.HasPrefix(full, `\\?\`) || strings.HasPrefix(full, `\\.\`) {
		return full
	}
	if strings.HasPrefix(full, `\\`) {
		return `\\?\UNC\` + full[2:]
	}
	return `\\?\` + full
}
