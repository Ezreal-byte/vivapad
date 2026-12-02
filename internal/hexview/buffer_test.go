package hexview

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func buffer(t *testing.T, data []byte) (*Buffer, string) {
	t.Helper()
	path := fixture(t, data)
	b, err := NewBuffer(path)
	if err != nil {
		t.Fatal(err)
	}
	return b, path
}

func TestBufferEdits(t *testing.T) {
	b, _ := buffer(t, []byte{0x12, 0x34})
	if b.Dirty() || b.Undo() || b.Redo() {
		t.Fatal("new buffer state")
	}
	for _, tc := range []struct {
		name  string
		off   int64
		high  bool
		value byte
		want  byte
		err   error
	}{
		{"high", 0, true, 0xa, 0xa2, nil},
		{"low", 0, false, 0xb, 0xab, nil},
		{"badNibble", 0, true, 16, 0xab, ErrInvalidNibble},
		{"negative", -1, true, 1, 0xab, ErrInvalidOffset},
		{"beyond", 2, true, 1, 0xab, ErrInvalidOffset},
		{"huge", 1 << 40, true, 1, 0xab, ErrInvalidOffset},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := b.OverwriteNibble(tc.off, tc.high, tc.value)
			if !errors.Is(err, tc.err) || b.Bytes()[0] != tc.want {
				t.Fatal(err, b.Bytes())
			}
		})
	}
	if !b.Dirty() || !b.Undo() || !bytes.Equal(b.Bytes(), []byte{0x12, 0x34}) || b.Dirty() || b.Undo() {
		t.Fatal("merged undo")
	}
	if !b.Redo() || b.Bytes()[0] != 0xab || b.Redo() {
		t.Fatal("merged redo")
	}
	if err := b.Overwrite(1, 0xff); err != nil {
		t.Fatal(err)
	}
	if !b.Undo() || b.Bytes()[1] != 0x34 || !b.Undo() || b.Bytes()[0] != 0x12 {
		t.Fatal("independent byte steps")
	}
	if err := b.Overwrite(0, 0x22); err != nil {
		t.Fatal(err)
	}
	if b.Redo() {
		t.Fatal("edit must discard redo")
	}
	for _, off := range []int64{-1, 2, 1 << 40} {
		if err := b.Overwrite(off, 0); !errors.Is(err, ErrInvalidOffset) {
			t.Fatal(err)
		}
	}
	p := b.Bytes()
	p[0] = 0
	if b.Bytes()[0] != 0x22 {
		t.Fatal("Bytes exposed mutable data")
	}
}

func TestBufferMergeBoundaries(t *testing.T) {
	for _, tc := range []string{"byteSeparates", "differentByte", "undoSeparates", "saveSeparates", "backToOriginal", "noOp"} {
		t.Run(tc, func(t *testing.T) {
			b, _ := buffer(t, []byte{0, 0})
			if err := b.OverwriteNibble(0, true, 1); err != nil {
				t.Fatal(err)
			}
			switch tc {
			case "byteSeparates":
				_ = b.Overwrite(0, 0x20)
				_ = b.OverwriteNibble(0, false, 1)
				if !b.Undo() || b.Bytes()[0] != 0x20 || !b.Undo() || b.Bytes()[0] != 0x10 {
					t.Fatal(b.Bytes())
				}
			case "differentByte":
				_ = b.OverwriteNibble(1, true, 2)
				if !b.Undo() || b.Bytes()[0] != 0x10 || b.Bytes()[1] != 0 {
					t.Fatal(b.Bytes())
				}
			case "undoSeparates":
				b.Undo()
				b.Redo()
				_ = b.OverwriteNibble(0, false, 1)
				if !b.Undo() || b.Bytes()[0] != 0x10 {
					t.Fatal(b.Bytes())
				}
			case "saveSeparates":
				if err := b.Save(); err != nil {
					t.Fatal(err)
				}
				_ = b.OverwriteNibble(0, false, 1)
				if !b.Undo() || b.Bytes()[0] != 0x10 || b.Dirty() {
					t.Fatal(b.Bytes(), b.Dirty())
				}
			case "backToOriginal":
				_ = b.OverwriteNibble(0, true, 0)
				if b.Dirty() || b.Undo() {
					t.Fatal("net-zero merged edit")
				}
			case "noOp":
				_ = b.OverwriteNibble(0, true, 1)
				if !b.Undo() || b.Dirty() || b.Undo() {
					t.Fatal("no-op made a step")
				}
			}
		})
	}
}

func TestHistoryLimit(t *testing.T) {
	b, _ := buffer(t, []byte{0})
	for i := range HistoryLimit + 3 {
		if err := b.Overwrite(0, byte(i%2+1)); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	for b.Undo() {
		count++
	}
	if count != HistoryLimit || !b.Dirty() {
		t.Fatal(count, b.Dirty())
	}
	count = 0
	for b.Redo() {
		count++
	}
	if count != HistoryLimit {
		t.Fatal(count)
	}
}

func TestSaveAndSaveAs(t *testing.T) {
	data := []byte{0, 255, 128, 13, 10, 42}
	b, path := buffer(t, data)
	mode, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Overwrite(1, 0xab); err != nil {
		t.Fatal(err)
	}
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || sha256.Sum256(got) != sha256.Sum256(b.Bytes()) || b.Dirty() {
		t.Fatal(got, err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != mode.Mode().Perm() {
		t.Fatal("permissions changed")
	}
	if !b.Undo() || !b.Dirty() {
		t.Fatal("undo savepoint")
	}
	if !b.Redo() || b.Dirty() {
		t.Fatal("redo savepoint")
	}
	newPath := filepath.Join(t.TempDir(), "另存 🔢.bin")
	if err := b.SaveAs(newPath); err != nil {
		t.Fatal(err)
	}
	_ = b.Overwrite(0, 9)
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(newPath)
	if !bytes.Equal(got, b.Bytes()) {
		t.Fatal(got)
	}
	old, _ := os.ReadFile(path)
	if old[0] != 0 {
		t.Fatal("SaveAs did not change destination")
	}
	entries, _ := os.ReadDir(filepath.Dir(newPath))
	if len(entries) != 1 {
		t.Fatal("temporary files leaked", entries)
	}
}

func TestExternalModification(t *testing.T) {
	for _, kind := range []string{"size", "mtime", "replacement", "deleted", "saveAsSame"} {
		t.Run(kind, func(t *testing.T) {
			b, path := buffer(t, []byte("abc"))
			_ = b.Overwrite(0, 'X')
			switch kind {
			case "size", "saveAsSame":
				if err := os.WriteFile(path, []byte("longer"), 0600); err != nil {
					t.Fatal(err)
				}
			case "mtime":
				info, _ := os.Stat(path)
				// Explicit whole-hour change; no sleeps or timestamp resolution assumptions.
				stamp := info.ModTime().Add(-24 * time.Hour)
				if err := os.Chtimes(path, stamp, stamp); err != nil {
					t.Fatal(err)
				}
			case "replacement":
				info, _ := os.Stat(path)
				replacement := fixture(t, []byte("def"))
				if err := os.Chtimes(replacement, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(replacement, path); err != nil {
					t.Fatal(err)
				}
			case "deleted":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			before, _ := os.ReadFile(path)
			err := b.Save()
			if kind == "saveAsSame" {
				err = b.SaveAs(path)
			}
			if !errors.Is(err, ErrChangedOnDisk) || !b.Dirty() {
				t.Fatal(err)
			}
			after, _ := os.ReadFile(path)
			if !bytes.Equal(before, after) {
				t.Fatal("changed external data")
			}
			if err := b.SaveAs(filepath.Join(t.TempDir(), "recovered.bin")); err != nil {
				t.Fatal("SaveAs must allow recovery", err)
			}
		})
	}
}

func TestSaveFailurePreservesOriginal(t *testing.T) {
	b, path := buffer(t, []byte("original"))
	_ = b.Overwrite(0, 'X')
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0500); err != nil {
		t.Skipf("cannot make directory read-only: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0700) })
	probe, err := os.CreateTemp(dir, "permission-probe-")
	if err == nil {
		_ = probe.Close()
		_ = os.Remove(probe.Name())
		t.Skip("filesystem/user does not enforce read-only directory permissions")
	}
	if err := b.Save(); err == nil {
		t.Fatal("save succeeded in read-only directory")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "original" || !b.Dirty() {
		t.Fatal(string(got), err)
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatal("temporary file leaked")
	}
}

func TestSaveAsErrors(t *testing.T) {
	for _, kind := range []string{"directory", "missingParent", "fileParent", "empty"} {
		t.Run(kind, func(t *testing.T) {
			b, path := buffer(t, []byte("original"))
			_ = b.Overwrite(0, 'X')
			var dest string
			switch kind {
			case "directory":
				dest = t.TempDir()
			case "missingParent":
				dest = filepath.Join(t.TempDir(), "missing", "file")
			case "fileParent":
				dest = filepath.Join(path, "child")
			}
			if err := b.SaveAs(dest); err == nil {
				t.Fatal("save succeeded")
			}
			got, _ := os.ReadFile(path)
			if string(got) != "original" || !b.Dirty() {
				t.Fatal(string(got))
			}
		})
	}
}

func TestBufferEmptyAndLimits(t *testing.T) {
	b, _ := buffer(t, nil)
	if err := b.Overwrite(0, 1); !errors.Is(err, ErrInvalidOffset) {
		t.Fatal(err)
	}
	if err := b.Save(); err != nil || b.Dirty() {
		t.Fatal(err)
	}
	if b.Bytes() == nil {
		t.Fatal("Bytes should return an owned empty slice")
	}
	for _, size := range []int64{MaxEditSize, MaxEditSize + 1} {
		path := fixture(t, nil)
		if err := os.Truncate(path, size); err != nil {
			t.Fatal(err)
		}
		b, err := NewBuffer(path)
		if size > MaxEditSize {
			if !errors.Is(err, ErrTooLargeToEdit) || b != nil {
				t.Fatal(b, err)
			}
		} else if err != nil || len(b.Bytes()) != MaxEditSize {
			t.Fatal(err)
		}
	}
	for _, path := range []string{t.TempDir(), filepath.Join(t.TempDir(), "missing")} {
		if b, err := NewBuffer(path); err == nil || b != nil {
			t.Fatal("accepted invalid file")
		}
	}
}
