package main

import (
	"errors"
	"os"
	"path/filepath"
)

var errNPPImportBusy = errors.New("another Notepad++ import owns this configuration")

// The empty lock file stays in place to avoid unlink/reopen races. The OS drops
// the advisory lock on Close or process exit, including after a crash.
func acquireNPPImportLock(directory string) (*os.File, error) {
	if directory == "" {
		return nil, errors.New("configuration storage unavailable")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(directory, ".npp-import.lock")
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, errors.New("import lock must be a regular file")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	bound, err := os.Lstat(path)
	if err != nil || !bound.Mode().IsRegular() {
		file.Close()
		return nil, errors.New("import lock must be a regular file")
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(bound, opened) {
		file.Close()
		return nil, errors.New("import lock changed while opening")
	}
	if err := lockNPPImportFile(file); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}
