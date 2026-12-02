//go:build darwin || linux

package main

import (
	"os"
	"syscall"
	"testing"
)

func hexPrepareSparse(t *testing.T, path string) { t.Helper() }

func hexDiskAllocation(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Sys().(*syscall.Stat_t).Blocks * 512
}
