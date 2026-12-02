package hexview

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func fixture(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bytes 二进制.bin")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func source(t *testing.T, data []byte) *Source {
	t.Helper()
	s, err := Open(fixture(t, data))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestReadAt(t *testing.T) {
	data := bytes.Repeat([]byte{0, 1, 127, 255}, PageSize/2+3)
	s := source(t, data)
	for _, tc := range []struct {
		name string
		off  int64
		n    int
		want int
		err  error
	}{
		{"first", 0, 4, 4, nil}, {"boundary", PageSize - 2, 8, 8, nil},
		{"pages", 0, PageSize + 10, PageSize + 10, nil},
		{"last", int64(len(data) - 1), 4, 1, io.EOF},
		{"eof", int64(len(data)), 1, 0, io.EOF},
		{"beyond", int64(len(data) + 9), 1, 0, io.EOF},
		{"negative", -1, 1, 0, ErrInvalidOffset},
		{"empty", 0, 0, 0, nil}, {"emptyBeyond", 1 << 40, 0, 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := make([]byte, tc.n)
			n, err := s.ReadAt(p, tc.off)
			if n != tc.want || !errors.Is(err, tc.err) {
				t.Fatalf("ReadAt = %d, %v; want %d, %v", n, err, tc.want, tc.err)
			}
			if n > 0 && !bytes.Equal(p[:n], data[tc.off:tc.off+int64(n)]) {
				t.Fatal("bytes differ")
			}
		})
	}
	if s.Size() != int64(len(data)) {
		t.Fatal("size")
	}
}

func TestWindow(t *testing.T) {
	s := source(t, []byte{0, 1, 2, 3, 4})
	for _, tc := range []struct {
		name      string
		off       int64
		rows, bpr int
		lengths   []int
		err       error
	}{
		{"partial", 1, 4, 3, []int{3, 1}, nil},
		{"all", 0, 2, 4, []int{4, 1}, nil},
		{"noRows", 0, 0, 4, nil, nil},
		{"atEnd", 5, 2, 4, nil, nil},
		{"beyond", 6, 2, 4, nil, io.EOF},
		{"negative", -1, 2, 4, nil, ErrInvalidOffset},
		{"badRows", 0, -1, 4, nil, ErrInvalidWindow},
		{"badWidth", 0, 2, 0, nil, ErrInvalidWindow},
		{"hugeRequest", 4, int(^uint(0) >> 1), int(^uint(0) >> 1), []int{1}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := s.Window(tc.off, tc.rows, tc.bpr)
			if !errors.Is(err, tc.err) || len(rows) != len(tc.lengths) {
				t.Fatalf("Window = %v, %v", rows, err)
			}
			for i, row := range rows {
				if len(row.Bytes) != tc.lengths[i] || row.Offset != tc.off+int64(i*tc.bpr) {
					t.Fatalf("row %d = %v", i, row)
				}
				row.Bytes[0] = 99
			}
		})
	}
	p := make([]byte, 5)
	_, _ = s.ReadAt(p, 0)
	if !bytes.Equal(p, []byte{0, 1, 2, 3, 4}) {
		t.Fatal("Window exposed cached bytes")
	}
}

func TestEmptyAndClosed(t *testing.T) {
	s := source(t, nil)
	if s.Size() != 0 {
		t.Fatal("nonempty")
	}
	if n, err := s.ReadAt(make([]byte, 1), 0); n != 0 || err != io.EOF {
		t.Fatal(n, err)
	}
	if rows, err := s.Window(0, 1, 16); len(rows) != 0 || err != nil {
		t.Fatal(rows, err)
	}
	if _, found, err := s.Search(context.Background(), []byte{1}, 0, false); found || err != nil {
		t.Fatal(found, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadAt(make([]byte, 1), 0); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	if _, err := s.Window(0, 1, 16); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	if _, err := s.Refresh(); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	if _, _, err := s.Search(context.Background(), []byte{1}, 0, false); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
}

func TestRefresh(t *testing.T) {
	path := fixture(t, []byte("abc"))
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := make([]byte, 3)
	_, _ = s.ReadAt(p, 0)
	if changed, err := s.Refresh(); changed || err != nil {
		t.Fatal(changed, err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write([]byte("def"))
	if closeErr := f.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	if changed, err := s.Refresh(); !changed || err != nil || s.Size() != 6 {
		t.Fatal(changed, err, s.Size())
	}
	p = make([]byte, 6)
	if _, err := s.ReadAt(p, 0); err != nil || string(p) != "abcdef" {
		t.Fatal(string(p), err)
	}
	// A replacement with the same length/mtime must also invalidate the cache.
	info, _ := os.Stat(path)
	replacement := fixture(t, []byte("ABCDEF"))
	if err := os.Chtimes(replacement, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	replaceOpenFile(t, replacement, path)
	if changed, err := s.Refresh(); !changed || err != nil {
		t.Fatal(changed, err)
	}
	if _, err := s.ReadAt(p, 0); err != nil || string(p) != "ABCDEF" {
		t.Fatal(string(p), err)
	}
	if err := os.WriteFile(path, []byte("!"), 0600); err != nil {
		t.Fatal(err)
	}
	if changed, err := s.Refresh(); !changed || err != nil || s.Size() != 1 {
		t.Fatal(changed, err)
	}
}

func TestSearch(t *testing.T) {
	data := bytes.Repeat([]byte{'_'}, 2*PageSize+12)
	copy(data[2:], "ababa")
	copy(data[PageSize-2:], "ababa")
	copy(data[2*PageSize+7:], "ababa")
	s := source(t, data)
	for _, tc := range []struct {
		name    string
		pattern string
		start   int64
		back    bool
		want    int64
		found   bool
		err     error
	}{
		{"first", "aba", 0, false, 2, true, nil},
		{"inclusive", "aba", 2, false, 2, true, nil},
		{"overlap", "aba", 3, false, 4, true, nil},
		{"crossPage", "ababa", 7, false, PageSize - 2, true, nil},
		{"last", "ababa", PageSize, false, 2*PageSize + 7, true, nil},
		{"missing", "xyz", 0, false, 0, false, nil},
		{"end", "aba", int64(len(data)), false, 0, false, nil},
		{"backLast", "ababa", int64(len(data)), true, 2*PageSize + 7, true, nil},
		{"backInclusive", "ababa", PageSize - 2, true, PageSize - 2, true, nil},
		{"backCrossPage", "ababa", PageSize, true, PageSize - 2, true, nil},
		{"backOverlap", "aba", 5, true, 4, true, nil},
		{"backFirst", "ababa", 2, true, 2, true, nil},
		{"noWrap", "ababa", 1, true, 0, false, nil},
		{"negative", "a", -1, false, 0, false, ErrInvalidOffset},
		{"negativeBack", "a", -1, true, 0, false, ErrInvalidOffset},
		{"emptyPattern", "", 0, false, 0, false, ErrEmptyPattern},
		{"hugeOffset", "ababa", 1 << 62, true, 2*PageSize + 7, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			off, found, err := s.Search(context.Background(), []byte(tc.pattern), tc.start, tc.back)
			if off != tc.want || found != tc.found || !errors.Is(err, tc.err) {
				t.Fatalf("Search = %d, %v, %v; want %d, %v, %v", off, found, err, tc.want, tc.found, tc.err)
			}
		})
	}
	long := bytes.Repeat([]byte{'_'}, PageSize+3)
	if off, found, err := s.Search(context.Background(), long, 7, false); err != nil || !found || off != PageSize+3 {
		t.Fatal(off, found, err)
	}
	if off, found, err := s.Search(context.Background(), long, 2*PageSize+6, true); err != nil || !found || off != PageSize+4 {
		t.Fatal(off, found, err)
	}
}

func TestConcurrentSource(t *testing.T) {
	s := source(t, bytes.Repeat([]byte{1, 2, 3, 4}, PageSize))
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			for j := range 12 {
				p := make([]byte, 32)
				if _, err := s.ReadAt(p, int64(i*PageSize+j)); err != nil {
					t.Error(err)
				}
				if _, _, err := s.Search(context.Background(), []byte{3, 4}, int64(j), j%2 == 0); err != nil {
					t.Error(err)
				}
				if _, err := s.Refresh(); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
}

func TestOpenErrors(t *testing.T) {
	for _, path := range []string{filepath.Join(t.TempDir(), "missing"), t.TempDir()} {
		if s, err := Open(path); err == nil {
			s.Close()
			t.Fatal("accepted", path)
		}
	}
}

func TestReadAtDoesNotExposeUnrefreshedAppend(t *testing.T) {
	path := fixture(t, []byte("abc"))
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write([]byte("def"))
	if closeErr := f.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	p := bytes.Repeat([]byte{'!'}, 6)
	if n, err := s.ReadAt(p, 0); n != 3 || err != io.EOF || string(p) != "abc!!!" {
		t.Fatal(n, err, string(p))
	}
}

func TestSearchAgainstByteSlice(t *testing.T) {
	// Compare both directions to the standard byte-slice search, including
	// repeated prefixes, arbitrary binary data and starts around page boundaries.
	rng := rand.New(rand.NewPCG(13, 64))
	data := make([]byte, 2*PageSize+31)
	for i := range data {
		data[i] = byte(rng.IntN(4))
	}
	s := source(t, data)
	for trial := range 80 {
		width := rng.IntN(9) + 1
		at := rng.IntN(len(data) - width)
		pattern := append([]byte{}, data[at:at+width]...)
		if trial%4 == 0 {
			pattern[0] = 255
		}
		for _, start := range []int64{0, 1, PageSize - 2, PageSize, PageSize + 1, int64(at), int64(len(data)), 1 << 62} {
			for _, backward := range []bool{false, true} {
				want := -1
				if backward {
					end := int64(len(data))
					if start <= end-int64(width) {
						end = start + int64(width)
					}
					want = bytes.LastIndex(data[:end], pattern)
				} else if start < int64(len(data)) {
					want = bytes.Index(data[start:], pattern)
					if want >= 0 {
						want += int(start)
					}
				}
				got, found, err := s.Search(context.Background(), pattern, start, backward)
				if err != nil || found != (want >= 0) || found && got != int64(want) {
					t.Fatalf("start=%d backward=%v pattern=%x: %d %v %v; want %d", start, backward, pattern, got, found, err, want)
				}
			}
		}
	}
}

// replaceOpenFile swaps replacement into path while a Source still holds path
// open. Source opens files with FILE_SHARE_DELETE, so on Windows the file can be
// removed while open, but os.Rename cannot replace a destination that other
// handles keep open and fails with "Access is denied". Remove it first there.
func replaceOpenFile(t *testing.T, replacement, path string) {
	t.Helper()
	if err := os.Rename(replacement, path); err == nil {
		return
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, path); err != nil {
		t.Fatal(err)
	}
}
