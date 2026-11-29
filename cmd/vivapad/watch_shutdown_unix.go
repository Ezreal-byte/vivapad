//go:build !windows

package main

func closeFileWatcher(close func()) {
	close()
}
