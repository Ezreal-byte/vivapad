package largefile

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
)

func TestWholeSelectionOverlayVersion(t *testing.T) {
	o, _ := openOverlay(t, []byte("base\r\n猫"))
	version := o.Version()
	unchanged := func() {
		t.Helper()
		if o.Version() != version {
			t.Fatal("failed/no-op operation advanced version")
		}
	}
	if err := o.Replace(0, 0, nil); err != nil {
		t.Fatal(err)
	}
	unchanged()
	if err := o.Replace(-1, 0, nil); err == nil {
		t.Fatal("invalid replace")
	}
	unchanged()
	if o.Undo() || o.Redo() {
		t.Fatal("empty history")
	}
	unchanged()
	advanced := func() {
		t.Helper()
		if next := o.Version(); next <= version {
			t.Fatal("version did not advance")
		} else {
			version = next
		}
	}
	if err := o.Replace(0, o.Len(), []byte("X")); err != nil {
		t.Fatal(err)
	}
	advanced()
	if !o.Undo() {
		t.Fatal("undo")
	}
	advanced()
	if !o.Redo() {
		t.Fatal("redo")
	}
	advanced()
	if err := o.Save(context.Background()); err != nil {
		t.Fatal(err)
	}
	unchanged()
	next, err := Open(o.base.path)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if err = o.Rebase(next); err != nil {
		t.Fatal(err)
	}
	advanced()
}

func TestWholeSelectionBaseReadAt(t *testing.T) {
	file, err := Open(fixture(t, "ab\r\n猫🙂"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var buf [32]byte
	n, err := file.ReadAt(buf[:], 2)
	if !errors.Is(err, io.EOF) || string(buf[:n]) != "\r\n猫🙂" {
		t.Fatalf("read %q: %v", buf[:n], err)
	}
	if n, err = file.ReadAt(buf[:2], 0); err != nil || n != 2 || string(buf[:2]) != "ab" {
		t.Fatalf("read %d: %v", n, err)
	}
	if _, err = file.ReadAt(buf[:], -1); err == nil {
		t.Fatal("negative read")
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = file.ReadAt(buf[:], 0); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("closed read: %v", err)
	}
}
