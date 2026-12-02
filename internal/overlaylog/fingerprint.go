package overlaylog

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// LogPath uses only a hash as its filename, never user-controlled path text.
// Callers must use the same absolute, cleaned base path for all writers.
func LogPath(dir, basePath string) string {
	path, err := filepath.Abs(basePath)
	if err != nil {
		path = filepath.Clean(basePath)
	}
	digest := sha256.Sum256([]byte(path))
	return filepath.Join(dir, fmt.Sprintf("%x.olog", digest))
}

func ComputeFingerprint(path string) (Fingerprint, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return Fingerprint{}, err
	}
	f, err := os.Open(absolute)
	if err != nil {
		return Fingerprint{}, err
	}
	defer f.Close()
	return FingerprintFile(absolute, f)
}

// FingerprintFile samples an already-open base handle with at most 128 KiB of
// reads and 64 KiB of scratch space, independent of file size. It does not
// close the handle. Stat checks bracket sampling to detect concurrent changes.
func FingerprintFile(path string, f *os.File) (Fingerprint, error) {
	before, err := f.Stat()
	if err != nil {
		return Fingerprint{}, err
	}
	if !before.Mode().IsRegular() {
		return Fingerprint{}, ErrBaseChanged
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return Fingerprint{}, err
	}
	fp := Fingerprint{Path: absolute, Size: before.Size(), ModTime: before.ModTime().UnixNano()}
	buffer := make([]byte, min(fp.Size, 64<<10))
	if _, err := f.ReadAt(buffer, 0); err != nil && !(len(buffer) == 0 && err == io.EOF) {
		return Fingerprint{}, err
	}
	fp.Head = sha256.Sum256(buffer)
	if _, err := f.ReadAt(buffer, fp.Size-int64(len(buffer))); err != nil && !(len(buffer) == 0 && err == io.EOF) {
		return Fingerprint{}, err
	}
	fp.Tail = sha256.Sum256(buffer)
	after, err := f.Stat()
	if err != nil {
		return Fingerprint{}, err
	}
	if !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return Fingerprint{}, ErrBaseChanged
	}
	return fp, nil
}
