//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd && !dragonfly && !windows

package overlaylog

import "os"

// Fail closed rather than pretending a pid file provides crash-safe exclusion.
func lockFile(*os.File) error { return ErrLockUnsupported }
