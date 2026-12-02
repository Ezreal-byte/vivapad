//go:build !darwin && !linux && !windows

package hexview

import "testing"

func prepareSparse(t *testing.T, path string) {
	t.Helper()
	t.Skip("sparse allocation detection is implemented for Windows, Linux and macOS")
}
func diskAllocation(t *testing.T, path string) int64 { t.Helper(); return 0 }
