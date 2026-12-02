//go:build !darwin && !linux && !windows

package main

import "testing"

func hexPrepareSparse(t *testing.T, path string) {
	t.Helper()
	t.Skip("sparse allocation detection is implemented for Windows, Linux and macOS")
}
func hexDiskAllocation(t *testing.T, path string) int64 { t.Helper(); return 0 }
