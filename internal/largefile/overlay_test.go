package largefile

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"sync"
	"testing"
)

func openOverlay(t testing.TB, source []byte) (*Overlay, string) {
	t.Helper()
	path := fixtureTB(t, source)
	base, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = base.Close() })
	return NewOverlay(base), path
}

func overlayBytes(t testing.TB, o *Overlay) []byte {
	t.Helper()
	result := make([]byte, o.Len())
	for start := 0; start < len(result); {
		end := min(len(result), start+137)
		n, err := o.ReadAt(result[start:end], int64(start))
		if err != nil || n != end-start {
			t.Fatalf("read at %d: %d, %v", start, n, err)
		}
		start = end
	}
	return result
}

func assertOverlay(t testing.TB, o *Overlay, want []byte) {
	t.Helper()
	if o.Len() != int64(len(want)) || !bytes.Equal(overlayBytes(t, o), want) {
		t.Fatalf("overlay differs: length=%d want=%d", o.Len(), len(want))
	}
	var end [1]byte
	if n, err := o.ReadAt(end[:], o.Len()); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("EOF: %d %v", n, err)
	}
}

func TestOverlayEdits(t *testing.T) {
	for _, tc := range []struct {
		name, base string
		start, end int64
		data, want string
	}{
		{"empty insert", "", 0, 0, "abc", "abc"},
		{"prepend", "abc", 0, 0, "!", "!abc"},
		{"append", "abc", 3, 3, "!", "abc!"},
		{"delete all", "abc", 0, 3, "", ""},
		{"middle", "abcdef", 2, 4, "XYZ", "abXYZef"},
		{"byte boundary", "猫狗", 1, 4, "x", "\xe7x\x8b\x97"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o, _ := openOverlay(t, []byte(tc.base))
			if err := o.Replace(tc.start, tc.end, []byte(tc.data)); err != nil {
				t.Fatal(err)
			}
			assertOverlay(t, o, []byte(tc.want))
			if !o.Dirty() || o.EditCount() != 1 || o.AddedBytes() != int64(len(tc.data)) {
				t.Fatal("edit accounting")
			}
			if !o.Undo() || o.Undo() || o.Dirty() {
				t.Fatal("undo accounting")
			}
			assertOverlay(t, o, []byte(tc.base))
			if !o.Redo() || o.Redo() || !o.Dirty() {
				t.Fatal("redo accounting")
			}
			assertOverlay(t, o, []byte(tc.want))
		})
	}
}

func TestOverlayUndoGroupingAndBranch(t *testing.T) {
	o, _ := openOverlay(t, []byte("base"))
	for _, s := range []string{"a", "b", "c"} {
		if err := o.Insert(o.Len(), []byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	if o.EditCount() != 3 || len(o.pieces) != 2 {
		t.Fatal("storage coalescing must not group undo steps")
	}
	for _, want := range []string{"baseab", "basea", "base"} {
		if !o.Undo() {
			t.Fatal("undo")
		}
		assertOverlay(t, o, []byte(want))
	}
	if !o.Redo() {
		t.Fatal("redo")
	}
	if err := o.Insert(o.Len(), []byte("!")); err != nil || o.Redo() {
		t.Fatalf("new branch must discard redo: %v", err)
	}
	assertOverlay(t, o, []byte("basea!"))
	if o.AddedBytes() != 4 || o.EditCount() != 2 {
		t.Fatal("abandoned branch still consumes append budget")
	}
	for range 2 {
		if err := o.Delete(o.Len()-1, o.Len()); err != nil {
			t.Fatal(err)
		}
	}
	if !o.Undo() {
		t.Fatal("undo delete")
	}
	assertOverlay(t, o, []byte("basea"))
}

func TestOverlayCrossPieceAndReaderAt(t *testing.T) {
	o, _ := openOverlay(t, []byte("abcdef"))
	if err := o.Insert(3, []byte("XYZ")); err != nil {
		t.Fatal(err)
	}
	if err := o.Delete(2, 7); err != nil {
		t.Fatal(err)
	}
	assertOverlay(t, o, []byte("abef"))
	if err := o.Delete(0, o.Len()); err != nil {
		t.Fatal(err)
	}
	if err := o.Insert(0, []byte("reborn")); err != nil {
		t.Fatal(err)
	}
	assertOverlay(t, o, []byte("reborn"))
	for _, tc := range []struct {
		off    int64
		len, n int
		err    error
	}{
		{0, 6, 6, nil}, {4, 8, 2, io.EOF}, {6, 1, 0, io.EOF},
		{9, 0, 0, nil}, {6, 0, 0, nil}, {math.MaxInt64, 1, 0, io.EOF},
	} {
		p := make([]byte, tc.len)
		n, err := o.ReadAt(p, tc.off)
		if n != tc.n || !errors.Is(err, tc.err) {
			t.Fatalf("ReadAt(%d,%d): %d %v", tc.off, tc.len, n, err)
		}
	}
	if _, err := o.ReadAt(make([]byte, 1), -1); err == nil {
		t.Fatal("negative read accepted")
	}
	for _, pair := range [][2]int64{{-1, 0}, {2, 1}, {0, 7}, {math.MaxInt64, math.MaxInt64}} {
		if err := o.Replace(pair[0], pair[1], []byte("x")); err == nil {
			t.Fatalf("bad range %v accepted", pair)
		}
	}
	before, added := o.EditCount(), o.AddedBytes()
	if err := o.Insert(0, nil); err != nil {
		t.Fatal(err)
	}
	if err := o.Delete(1, 1); err != nil || o.EditCount() != before || o.AddedBytes() != added {
		t.Fatal("empty operations must not record history")
	}
	assertOverlay(t, o, []byte("reborn"))
}

func TestOverlayLimitsAreAtomic(t *testing.T) {
	t.Run("added bytes", func(t *testing.T) {
		o, _ := openOverlay(t, []byte("a"))
		// Populate the append budget without making the test copy 64 MiB again.
		o.added = make([]byte, MaxAddedBytes)
		if err := o.Insert(0, []byte("x")); !errors.Is(err, ErrTooManyEdits) {
			t.Fatalf("limit: %v", err)
		}
		if o.EditCount() != 0 || o.Dirty() || o.AddedBytes() != MaxAddedBytes {
			t.Fatal("failed edit changed state")
		}
		assertOverlay(t, o, []byte("a"))
	})
	t.Run("piece count", func(t *testing.T) {
		o, _ := openOverlay(t, []byte("a"))
		o.added = []byte("b")
		o.pieces = make([]piece, MaxPieces)
		o.ends = make([]int64, MaxPieces)
		for i := range o.pieces {
			o.pieces[i] = piece{length: 1, added: i%2 == 1}
			o.ends[i] = int64(i + 1)
		}
		old := &o.pieces[0]
		if err := o.Insert(1, []byte("x")); !errors.Is(err, ErrTooManyEdits) {
			t.Fatalf("piece limit: %v", err)
		}
		if &o.pieces[0] != old || len(o.pieces) != MaxPieces || o.Len() != MaxPieces || o.AddedBytes() != 1 || o.EditCount() != 0 || o.Dirty() {
			t.Fatal("piece rejection partially changed state")
		}
		// An edit at the cap that reduces pieces is still legal.
		if err := o.Delete(0, MaxPieces); err != nil {
			t.Fatal(err)
		}
		if o.Len() != 0 || !o.Undo() || len(o.pieces) != MaxPieces {
			t.Fatal("undo must restore exactly the allowed cap")
		}
	})
}

func TestOverlayAlignToRune(t *testing.T) {
	o, _ := openOverlay(t, []byte("a猫"))
	if err := o.Insert(o.Len(), []byte("😀z\xff\x80")); err != nil {
		t.Fatal(err)
	}
	// Split the UTF-8 rune across base and append pieces without changing bytes.
	if err := o.Replace(2, 3, []byte{0x8c}); err != nil {
		t.Fatal(err)
	}
	for off, want := range []int64{0, 1, 1, 1, 4, 4, 4, 4, 8, 9, 10, 11} {
		got, err := o.AlignToRune(int64(off))
		if err != nil || got != want {
			t.Fatalf("align %d: %d %v want %d", off, got, err, want)
		}
	}
	for _, off := range []int64{-1, 12} {
		if _, err := o.AlignToRune(off); err == nil {
			t.Fatal("invalid alignment accepted")
		}
	}
}

func TestOverlayLineStarts(t *testing.T) {
	o, _ := openOverlay(t, []byte("ab\r\ncd\ref\ntail"))
	if err := o.Insert(5, []byte("\n")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		back             bool
		off, limit, want int64
		found            bool
	}{
		{false, 0, 4, 4, true}, {false, 0, 3, 0, false},
		{false, 4, 2, 6, true}, {false, 6, 5, 11, true},
		{false, 11, math.MaxInt64, 11, false}, {false, 15, 100, 15, false},
		{false, 4, 0, 4, false}, {true, 0, 0, 0, true},
		{true, 3, 3, 0, true}, {true, 3, 2, 3, false},
		{true, 4, 1, 4, true}, {true, 9, 3, 9, false},
		{true, 9, 4, 6, true}, {true, 15, math.MaxInt64, 11, true},
	} {
		var got int64
		var found bool
		var err error
		if tc.back {
			got, found, err = o.PrevLineStart(tc.off, tc.limit)
		} else {
			got, found, err = o.NextLineStart(tc.off, tc.limit)
		}
		if err != nil || got != tc.want || found != tc.found {
			t.Fatalf("%+v: %d %t %v", tc, got, found, err)
		}
	}
	for _, pair := range [][2]int64{{-1, 1}, {16, 1}, {0, -1}} {
		if _, _, err := o.NextLineStart(pair[0], pair[1]); err == nil {
			t.Fatal("bad next scan")
		}
		if _, _, err := o.PrevLineStart(pair[0], pair[1]); err == nil {
			t.Fatal("bad prev scan")
		}
	}
	long, _ := openOverlay(t, append(bytes.Repeat([]byte("x"), 100_000), '\n'))
	if got, ok, err := long.NextLineStart(0, 100_001); err != nil || !ok || got != 100_001 {
		t.Fatalf("chunked next: %d %t %v", got, ok, err)
	}
	if got, ok, err := long.PrevLineStart(100_000, 100_000); err != nil || !ok || got != 0 {
		t.Fatalf("chunked prev: %d %t %v", got, ok, err)
	}
}

// runOverlaySequence is shared by fixed PCG sequences and Go's mutating fuzzer.
// The reference keeps full small byte slices; production history stores deltas.
func runOverlaySequence(t testing.TB, a, b uint64, steps int) {
	t.Helper()
	rng := rand.New(rand.NewPCG(a, b))
	initial := make([]byte, rng.IntN(32))
	if a == 0 {
		initial = nil // fixed and fuzz seeds explicitly exercise an empty base
	}
	for i := range initial {
		initial[i] = byte(rng.Uint32())
	}
	o, _ := openOverlay(t, initial)
	states := [][]byte{bytes.Clone(initial)}
	cursor, added := 0, int64(0)
	for step := range steps {
		current := states[cursor]
		op := rng.IntN(5)
		if op < 3 {
			start, end := rng.IntN(len(current)+1), rng.IntN(len(current)+1)
			if start > end {
				start, end = end, start
			}
			data := make([]byte, rng.IntN(24))
			for i := range data {
				data[i] = byte(rng.Uint32())
			}
			if op == 0 {
				end = start
			}
			if op == 1 {
				data = nil
			}
			var err error
			switch op {
			case 0:
				err = o.Insert(int64(start), data)
			case 1:
				err = o.Delete(int64(start), int64(end))
			case 2:
				err = o.Replace(int64(start), int64(end), data)
			}
			if err != nil {
				t.Fatalf("step %d: %v", step, err)
			}
			if start != end || len(data) > 0 {
				next := append(bytes.Clone(current[:start]), data...)
				next = append(next, current[end:]...)
				states = append(states[:cursor+1], next)
				cursor++
				added += int64(len(data))
			}
		} else if op == 3 {
			if got := o.Undo(); got != (cursor > 0) {
				t.Fatalf("step %d undo=%t cursor=%d", step, got, cursor)
			}
			cursor = max(0, cursor-1)
		} else {
			if got := o.Redo(); got != (cursor+1 < len(states)) {
				t.Fatalf("step %d redo=%t", step, got)
			}
			cursor = min(cursor+1, len(states)-1)
		}
		want := states[cursor]
		if o.Len() != int64(len(want)) || o.EditCount() != cursor || o.AddedBytes() != added || o.Dirty() != (cursor != 0) {
			t.Fatalf("accounting at step %d", step)
		}
		if step%7 == 0 {
			assertOverlay(t, o, want)
			off := rng.IntN(len(want) + 1)
			p := make([]byte, rng.IntN(48)+1)
			n, err := o.ReadAt(p, int64(off))
			expected := min(len(p), len(want)-off)
			if n != expected || !bytes.Equal(p[:n], want[off:off+n]) || (err == io.EOF) != (expected < len(p)) || err != nil && err != io.EOF {
				t.Fatalf("random read at step %d: %d %v", step, n, err)
			}
		}
	}
	assertOverlay(t, o, states[cursor])
}

func TestOverlayRandomSequences(t *testing.T) {
	for _, seed := range [][2]uint64{{0, 0}, {1, 42}, {9, 71}, {123, 456}, {math.MaxUint64, 7}, {808, 2026}} {
		t.Run(fmt.Sprintf("%d-%d", seed[0], seed[1]), func(t *testing.T) {
			runOverlaySequence(t, seed[0], seed[1], 4000)
		})
	}
}

func FuzzOverlaySequence(f *testing.F) {
	f.Add(uint64(0), uint64(0))
	f.Add(uint64(1), uint64(42))
	f.Add(uint64(808), uint64(2026))
	f.Fuzz(func(t *testing.T, a, b uint64) { runOverlaySequence(t, a, b, 2000) })
}

func TestOverlayConcurrentReadersAndEdits(t *testing.T) {
	o, _ := openOverlay(t, bytes.Repeat([]byte("a"), 1024))
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			for range 300 {
				var buf [100]byte
				if n, err := o.ReadAt(buf[:], 0); err != nil || n != len(buf) {
					t.Errorf("concurrent read: %d %v", n, err)
				}
				_, _, _ = o.NextLineStart(0, 512)
				_, _ = o.AlignToRune(1)
				_ = o.Dirty()
			}
		})
	}
	for range 300 {
		if err := o.Replace(0, 1, []byte("b")); err != nil {
			t.Fatal(err)
		}
		if !o.Undo() || !o.Redo() {
			t.Fatal("concurrent edit history")
		}
	}
	group.Wait()
}
