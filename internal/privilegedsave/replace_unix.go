//go:build darwin || linux

package privilegedsave

import "os"

func replaceFile(source, target string) error { return os.Rename(source, target) }
