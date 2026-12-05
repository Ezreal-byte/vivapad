package compressedlog

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const MaxDecompressedBytes int64 = 512 << 20

var (
	ErrArchiveTooLarge      = errors.New("compressed stream exceeds 512 MiB safety limit")
	ErrBinaryArchivePayload = errors.New("compressed archive contains binary payload")
	ErrEmptyZipArchive      = errors.New("zip archive contains no readable text or log files")
)

// Extracted holds metadata and a cleanup callback for a session-scoped decompressed file.
type Extracted struct {
	ArchivePath string
	TempPath    string
	DisplayName string
	InnerName   string
	Bytes       int64
	Cleanup     func() error
}

// IsCompressedLogPath reports whether path is a supported single-stream .gz or .zip archive.
func IsCompressedLogPath(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(base, ".gz") && !strings.HasSuffix(base, ".tar.gz") && !strings.HasSuffix(base, ".tgz") {
		return true
	}
	return strings.HasSuffix(base, ".zip")
}

// OpenToTemp stream-decompresses a .gz or .zip file into a private 0700 temp directory
// without writing anything into the user's source directory.
func OpenToTemp(archivePath string, maxBytes int64) (*Extracted, error) {
	if maxBytes <= 0 {
		maxBytes = MaxDecompressedBytes
	}
	abs, err := filepath.Abs(archivePath)
	if err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	lower := strings.ToLower(filepath.Base(abs))
	switch {
	case strings.HasSuffix(lower, ".gz") && !strings.HasSuffix(lower, ".tar.gz"):
		return extractGzip(abs, maxBytes)
	case strings.HasSuffix(lower, ".zip"):
		return extractZip(abs, maxBytes)
	default:
		return nil, fmt.Errorf("unsupported compressed format: %s", filepath.Base(abs))
	}
}

func extractGzip(absPath string, maxBytes int64) (*Extracted, error) {
	f, err := os.Open(absPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("invalid gzip stream: %w", err)
	}
	defer gz.Close()

	archiveBase := filepath.Base(absPath)
	inner := strings.TrimSuffix(archiveBase, filepath.Ext(archiveBase))
	if inner == "" || inner == archiveBase {
		inner = archiveBase + ".log"
	}
	if filepath.Ext(inner) == "" && gz.Name != "" && filepath.Ext(gz.Name) != "" {
		inner = sanitizeFileName(filepath.Base(gz.Name))
	} else {
		inner = sanitizeFileName(inner)
	}
	return streamIntoTempFile(absPath, archiveBase, inner, gz, maxBytes)
}

func extractZip(absPath string, maxBytes int64) (*Extracted, error) {
	zr, err := zip.OpenReader(absPath)
	if err != nil {
		return nil, fmt.Errorf("invalid zip archive: %w", err)
	}
	defer zr.Close()

	var (
		chosen    *zip.File
		chosenPri int
		fileCount int
	)
	for _, entry := range zr.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		clean := filepath.ToSlash(entry.Name)
		base := filepath.Base(clean)
		if strings.HasPrefix(clean, "__MACOSX/") || strings.HasPrefix(base, "._") || base == ".DS_Store" {
			continue
		}
		fileCount++
		pri := entryTextPriority(base)
		if pri < 0 {
			continue
		}
		if chosen == nil || pri > chosenPri || (pri == chosenPri && entry.UncompressedSize64 > chosen.UncompressedSize64) {
			chosen = entry
			chosenPri = pri
		}
	}
	if chosen == nil {
		return nil, ErrEmptyZipArchive
	}
	if maxBytes > 0 && chosen.UncompressedSize64 > uint64(maxBytes) {
		return nil, ErrArchiveTooLarge
	}

	rc, err := chosen.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	archiveBase := filepath.Base(absPath)
	inner := sanitizeFileName(filepath.Base(filepath.ToSlash(chosen.Name)))
	display := archiveBase
	if fileCount > 1 {
		display = fmt.Sprintf("%s · %s", archiveBase, inner)
	}
	return streamIntoTempFile(absPath, display, inner, rc, maxBytes)
}

func streamIntoTempFile(absArchive, display, inner string, r io.Reader, maxBytes int64) (*Extracted, error) {
	tmpDir, err := os.MkdirTemp("", "vivapad-compressed-*")
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(tmpDir, 0o700)
	cleanup := func() error {
		return os.RemoveAll(tmpDir)
	}

	tempPath := filepath.Join(tmpDir, inner)
	out, err := os.OpenFile(tempPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		_ = cleanup()
		return nil, err
	}

	buf := make([]byte, 64<<10)
	var (
		written     int64
		probedBytes []byte
	)
	for {
		n, rerr := r.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if len(probedBytes) < 4096 {
				need := min(len(chunk), 4096-len(probedBytes))
				probedBytes = append(probedBytes, chunk[:need]...)
				if looksBinarySample(probedBytes) {
					_ = out.Close()
					_ = cleanup()
					return nil, ErrBinaryArchivePayload
				}
			}
			written += int64(n)
			if written > maxBytes {
				_ = out.Close()
				_ = cleanup()
				return nil, ErrArchiveTooLarge
			}
			if _, werr := out.Write(chunk); werr != nil {
				_ = out.Close()
				_ = cleanup()
				return nil, werr
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			_ = out.Close()
			_ = cleanup()
			return nil, rerr
		}
	}
	if err := out.Close(); err != nil {
		_ = cleanup()
		return nil, err
	}
	return &Extracted{
		ArchivePath: absArchive,
		TempPath:    tempPath,
		DisplayName: display,
		InnerName:   inner,
		Bytes:       written,
		Cleanup:     cleanup,
	}, nil
}

func looksBinarySample(sample []byte) bool {
	if len(sample) == 0 {
		return false
	}
	// Allow UTF-16 LE / BE BOM files.
	if len(sample) >= 2 && ((sample[0] == 0xFF && sample[1] == 0xFE) || (sample[0] == 0xFE && sample[1] == 0xFF)) {
		return false
	}
	return bytes.IndexByte(sample, 0) >= 0
}

func entryTextPriority(base string) int {
	ext := strings.ToLower(filepath.Ext(base))
	switch ext {
	case ".log", ".jsonl", ".ndjson", ".out", ".err":
		return 4
	case ".txt", ".json", ".xml", ".yaml", ".yml", ".csv", ".tsv", ".sql", ".md", ".conf", ".ini":
		return 3
	case ".exe", ".dll", ".so", ".dylib", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".pdf", ".class", ".jar", ".zip", ".gz", ".tar":
		return -1
	default:
		return 1
	}
}

func sanitizeFileName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r == 0 {
			return '_'
		}
		return r
	}, name)
	if name == "" || name == "." || name == ".." {
		return "decompressed.log"
	}
	return name
}
