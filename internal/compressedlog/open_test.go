package compressedlog

import (
	"archive/zip"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenToTempGzipAndCleanup(t *testing.T) {
	dir := t.TempDir()
	gzPath := filepath.Join(dir, "payment-service.log.gz")

	f, err := os.Create(gzPath)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	content := "2026-12-05 12:00:01 INFO startup ok\n2026-12-05 12:00:02 ERROR order failed\n"
	if _, err := gw.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	if !IsCompressedLogPath(gzPath) {
		t.Fatal("expected .log.gz to be recognized")
	}
	if IsCompressedLogPath(filepath.Join(dir, "bundle.tar.gz")) {
		t.Fatal("expected .tar.gz to be excluded")
	}

	ext, err := OpenToTemp(gzPath, MaxDecompressedBytes)
	if err != nil {
		t.Fatal(err)
	}
	if ext.DisplayName != "payment-service.log.gz" || ext.InnerName != "payment-service.log" {
		t.Fatalf("unexpected names: %+v", ext)
	}
	// Source directory must remain untouched (only the original .gz exists).
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("source dir polluted: %v, err=%v", entries, err)
	}
	got, err := os.ReadFile(ext.TempPath)
	if err != nil || string(got) != content {
		t.Fatalf("decompressed content = %q, err=%v", string(got), err)
	}
	tempDir := filepath.Dir(ext.TempPath)
	if err := ext.Cleanup(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tempDir); !os.IsNotExist(err) {
		t.Fatalf("expected temp dir removed after Cleanup, stat err=%v", err)
	}
}

func TestOpenToTempZipPicksLogAndEnforcesBombCap(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "diag-bundle.zip")

	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	w1, _ := zw.Create("readme.txt")
	_, _ = w1.Write([]byte("bundle info\n"))
	w2, _ := zw.Create("logs/gateway.jsonl")
	_, _ = w2.Write([]byte(`{"level":"ERROR","msg":"upstream timeout"}` + "\n"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = zf.Close()

	ext, err := OpenToTemp(zipPath, 1024)
	if err != nil {
		t.Fatal(err)
	}
	defer ext.Cleanup()
	if ext.InnerName != "gateway.jsonl" || !strings.Contains(ext.DisplayName, "gateway.jsonl") {
		t.Fatalf("expected gateway.jsonl selected, got %+v", ext)
	}

	// Verify bomb cap enforcement.
	if _, err := OpenToTemp(zipPath, 10); !errors.Is(err, ErrArchiveTooLarge) {
		t.Fatalf("expected ErrArchiveTooLarge, got %v", err)
	}
}
