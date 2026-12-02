//go:build !windows

package hexview

import "os"

// replaceFile atomically replaces target with draft.
func replaceFile(draft, target string) error { return os.Rename(draft, target) }
