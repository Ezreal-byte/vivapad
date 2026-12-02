package hexview

import (
	"bytes"
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func sparseFile(t *testing.T, size int64) string {
	t.Helper()
	path := fixture(t, nil)
	prepareSparse(t, path)
	if err := os.Truncate(path, size); err != nil {
		t.Skipf("filesystem cannot truncate sparse files: %v", err)
	}
	if allocated := diskAllocation(t, path); allocated > 8<<20 {
		t.Skipf("filesystem does not provide sparse allocation: %d physical bytes for %d logical bytes", allocated, size)
	}
	return path // fixture's TempDir cleanup removes the file even on Skip/Fatal.
}

func TestSparseMemoryBound(t *testing.T) {
	path := sparseFile(t, 1<<30)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pos, found, err := s.Search(context.Background(), []byte{0xde, 0xad, 0xbe, 0xef}, 0, false)
	runtime.ReadMemStats(&after)
	allocated := after.TotalAlloc - before.TotalAlloc
	if err != nil || found || pos != 0 {
		t.Fatal(pos, found, err)
	}
	if allocated >= 8<<20 {
		t.Fatalf("1 GiB scan allocated %d bytes (limit <8 MiB)", allocated)
	}
	t.Logf("1 GiB full missing-pattern scan: TotalAlloc delta %d bytes", allocated)
	cache := 0
	for _, pg := range s.pages {
		cache += cap(pg.data)
	}
	if cache != CachePages*PageSize {
		t.Fatalf("cache = %d", cache)
	}
}

func TestSparseLargeOffsetsAndLRU(t *testing.T) {
	const off int64 = 3<<30 + 17
	path := sparseFile(t, off+16)
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("hello"), off); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := make([]byte, 5)
	if _, err := s.ReadAt(p, off); err != nil || string(p) != "hello" {
		t.Fatal(string(p), err)
	}
	rows, err := s.Window(off, 2, 8)
	if err != nil || len(rows) != 2 || rows[0].Offset != off || !bytes.Equal(rows[0].Bytes[:5], p) {
		t.Fatal(rows, err)
	}
	for _, back := range []bool{false, true} {
		if pos, found, err := s.Search(context.Background(), p, off-2+boolInt(back)*4, back); err != nil || !found || pos != off {
			t.Fatal(pos, found, err)
		}
	}
	for i := range CachePages {
		if _, err := s.ReadAt(p[:1], int64(i)*PageSize); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = s.ReadAt(p[:1], 0) // page 0 is now most recently used
	_, _ = s.ReadAt(p[:1], CachePages*PageSize)
	contains := func(off int64) bool {
		for _, pg := range s.pages {
			if pg.offset == off {
				return true
			}
		}
		return false
	}
	if !contains(0) || contains(PageSize) || !contains(CachePages*PageSize) {
		t.Fatal("LRU evicted the wrong page")
	}
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// The rendezvous cancels an actual running search after it has scanned a page,
// without sleeps, deadline races or assumptions about filesystem/clock speed.
type rendezvousContext struct {
	context.Context
	calls   int
	reached chan struct{}
	resume  chan struct{}
}

func (c *rendezvousContext) Err() error {
	c.calls++
	if c.calls == 300 {
		close(c.reached)
		<-c.resume
	}
	return c.Context.Err()
}

func TestSearchCancellation(t *testing.T) {
	path := sparseFile(t, 1<<30)
	for _, back := range []bool{false, true} {
		t.Run(map[bool]string{false: "forward", true: "backward"}[back], func(t *testing.T) {
			s, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			base, cancel := context.WithCancel(context.Background())
			defer cancel()
			ctx := &rendezvousContext{Context: base, reached: make(chan struct{}), resume: make(chan struct{})}
			done := make(chan error, 1)
			go func() { _, _, err := s.Search(ctx, []byte{0xde, 0xad}, boolInt(back)*(1<<30), back); done <- err }()
			<-ctx.reached
			cancel()
			close(ctx.resume)
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if s.clock != 2 {
				t.Fatalf("cancellation must stop within the second page, got %d reads", s.clock)
			}
		})
	}
	s := source(t, []byte("abc"))
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := s.Search(canceled, []byte("a"), 0, false); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	// A fixed historical deadline tests DeadlineExceeded without a short timer.
	expired, stop := context.WithDeadline(context.Background(), time.Unix(1, 0))
	defer stop()
	if _, _, err := s.Search(expired, []byte("a"), 0, false); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestWindowsPathRules(t *testing.T) {
	for _, tc := range []struct{ name, path, want string }{
		{"drive", `C:\folder\bytes.bin`, `C:\folder\bytes.bin`},
		{"unc", `\\server\share\bytes.bin`, `\\server\share\bytes.bin`},
		{"longDrive", `C:\` + strings.Repeat("a", 248), `\\?\C:\` + strings.Repeat("a", 248)},
		{"longUNC", `\\server\share\` + strings.Repeat("a", 248), `\\?\UNC\server\share\` + strings.Repeat("a", 248)},
		{"extended", `\\?\C:\` + strings.Repeat("a", 248), `\\?\C:\` + strings.Repeat("a", 248)},
		{"device", `\\.\` + strings.Repeat("a", 248), `\\.\` + strings.Repeat("a", 248)},
		{"belowThreshold", `C:\` + strings.Repeat("a", 244), `C:\` + strings.Repeat("a", 244)},
		{"atThreshold", `C:\` + strings.Repeat("a", 245), `\\?\C:\` + strings.Repeat("a", 245)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := extendedWindowsPath(tc.path); got != tc.want {
				t.Fatalf("%q; want %q", got, tc.want)
			}
		})
	}
}
