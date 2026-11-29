//go:build darwin || linux

package largefile

import "os"

func commitReplacement(draft, target string) error {
	return os.Rename(draft, target)
}
