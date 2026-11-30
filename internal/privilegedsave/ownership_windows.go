//go:build windows

package privilegedsave

import "os"

func preserveOwnership(_ *os.File, _ os.FileInfo) error { return nil }
