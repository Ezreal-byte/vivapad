package hexview

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
)

func TestBufferReadAtVisibleWindow(t *testing.T) {
	b, _ := buffer(t, []byte{1, 2, 3, 4})
	if b.Size() != 4 {
		t.Fatal("size")
	}
	for _, tc := range []struct {
		off       int64
		length, n int
		err       error
	}{{0, 2, 2, nil}, {3, 2, 1, io.EOF}, {4, 1, 0, io.EOF}, {-1, 1, 0, ErrInvalidOffset}, {100, 0, 0, nil}, {-1, 0, 0, ErrInvalidOffset}} {
		p := make([]byte, tc.length)
		n, err := b.ReadAt(p, tc.off)
		if n != tc.n || !errors.Is(err, tc.err) {
			t.Fatalf("%+v: %d %v", tc, n, err)
		}
		if n > 0 && !bytes.Equal(p[:n], []byte{1, 2, 3, 4}[tc.off:tc.off+int64(n)]) {
			t.Fatal(p)
		}
		if len(p) > 0 {
			p[0] = 0xff
		}
	}
	if b.Bytes()[0] != 1 {
		t.Fatal("reader exposed backing storage")
	}
	_ = b.Overwrite(1, 0xfe)
	p := make([]byte, 1)
	_, _ = b.ReadAt(p, 1)
	if p[0] != 0xfe {
		t.Fatal("read ignored edits")
	}
}
func TestBufferStreamingSearch(t *testing.T) {
	data := bytes.Repeat([]byte{'a'}, PageSize*2)
	copy(data[PageSize-2:], []byte("needle"))
	b, _ := buffer(t, data)
	_ = b.Overwrite(0, 'X')
	for _, backward := range []bool{false, true} {
		start := int64(0)
		if backward {
			start = b.Size()
		}
		off, ok, err := b.Search(context.Background(), []byte("needle"), start, backward)
		if err != nil || !ok || off != PageSize-2 {
			t.Fatal(off, ok, err)
		}
	}
	off, ok, err := b.Search(context.Background(), []byte{'X'}, 0, false)
	if err != nil || !ok || off != 0 {
		t.Fatal(off, ok, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := b.Search(ctx, []byte{'a'}, 0, false); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, _, err := b.Search(context.Background(), nil, 0, false); !errors.Is(err, ErrEmptyPattern) {
		t.Fatal(err)
	}
	if _, _, err := b.Search(context.Background(), []byte{'a'}, -1, false); !errors.Is(err, ErrInvalidOffset) {
		t.Fatal(err)
	}
	if _, ok, err := b.Search(context.Background(), []byte{'q'}, 0, false); ok || err != nil {
		t.Fatal(ok, err)
	}
}
