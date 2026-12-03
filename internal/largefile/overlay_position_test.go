package largefile

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestOverlayLineAtOffset(t *testing.T) {
	o, _ := openOverlay(t, []byte("猫\r\n\n🙂\rtail"))
	if _, _, err := o.LineAtOffset(0); !errors.Is(err, ErrIndexIncomplete) {
		t.Fatal(err)
	}
	waitOverlayIndex(t, o.base)
	if err := o.EnableLineIndex(); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		data := make([]byte, o.Len())
		if _, err := o.ReadAt(data, 0); err != nil {
			t.Fatal(err)
		}
		lines := modelLines(data)
		for off := int64(0); off <= o.Len(); off++ {
			want := lines[0]
			for _, l := range lines {
				if l.Offset > off {
					break
				}
				want = l
			}
			line, start, err := o.LineAtOffset(off)
			if err != nil || line != want.Number || start != want.Offset {
				t.Fatalf("offset %d = %d @%d, %v; want %d @%d", off, line, start, err, want.Number, want.Offset)
			}
		}
	}
	check()
	if err := o.Insert(4, []byte("X\n")); err != nil {
		t.Fatal(err)
	} // split a CRLF
	check()
	if !o.Undo() {
		t.Fatal("undo")
	}
	check()
	if !o.Redo() {
		t.Fatal("redo")
	}
	check()
	for _, off := range []int64{-1, o.Len() + 1} {
		if _, _, err := o.LineAtOffset(off); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatal(err)
		}
	}
}

func TestOverlayHistoryStart(t *testing.T) {
	o, _ := openOverlay(t, []byte("base"))
	if _, ok := o.HistoryStart(false); ok {
		t.Fatal("empty undo")
	}
	if err := o.Insert(2, []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := o.Insert(3, []byte("b")); err != nil {
		t.Fatal(err)
	}
	if off, ok := o.HistoryStart(false); !ok || off != 3 {
		t.Fatal(off, ok)
	}
	if !o.Undo() {
		t.Fatal("undo")
	}
	if off, ok := o.HistoryStart(true); !ok || off != 3 {
		t.Fatal(off, ok)
	}
	if off, ok := o.HistoryStart(false); !ok || off != 2 {
		t.Fatal(off, ok)
	}
}

func TestOverlayLineAtOffsetCheckpoints(t *testing.T) {
	value := strings.Repeat("猫🙂\r\n", 15000)
	o, _ := openOverlay(t, []byte(value))
	waitOverlayIndex(t, o.base)
	if err := o.EnableLineIndex(); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Window(context.Background(), 12000, 30, 0, 0); err != nil {
		t.Fatal(err)
	}
	for _, line := range []int{1, 255, 256, 1024, 12000, 15001} {
		off := int64((line - 1) * len("猫🙂\r\n"))
		got, start, err := o.LineAtOffset(off)
		if err != nil || got != line || start != off {
			t.Fatalf("line %d: %d @%d %v", line, got, start, err)
		}
	}
}
