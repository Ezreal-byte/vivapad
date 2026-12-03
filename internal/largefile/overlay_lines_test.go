package largefile

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestOverlayLinesBaseParity(t *testing.T) {
	o, _ := openOverlay(t, []byte("a\r\nb\rc\nlast"))
	waitOverlayIndex(t, o.base)
	if err := o.EnableLineIndex(); err != nil {
		t.Fatal(err)
	}
	want, err := o.base.Window(1, 20, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, err := o.Window(context.Background(), 1, 20, 0, 0)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v want %+v: %v", got, want, err)
	}
	if err := o.Insert(0, []byte("new\n")); err != nil {
		t.Fatal(err)
	}
	if o.LineCount() != 5 {
		t.Fatalf("lines %d", o.LineCount())
	}
}

// The reference enumerates physical lines independently of the sparse index.
func modelLines(data []byte) []Line {
	result := []Line{}
	start := 0
	for i := 0; i < len(data); i++ {
		if data[i] != '\r' && data[i] != '\n' {
			continue
		}
		end := i
		if data[i] == '\r' && i+1 < len(data) && data[i+1] == '\n' {
			i++
		}
		result = append(result, modelLine(len(result)+1, start, end, data))
		start = i + 1
	}
	return append(result, modelLine(len(result)+1, start, len(data), data))
}
func modelLine(n, start, end int, data []byte) Line {
	shown := data[start:min(end, start+MaxLineBytes)]
	if start+len(shown) < end {
		for tail := max(0, len(shown)-utf8.UTFMax+1); tail < len(shown); {
			if !utf8.FullRune(shown[tail:]) {
				shown = shown[:tail]
				break
			}
			_, width := utf8.DecodeRune(shown[tail:])
			tail += width
		}
	}
	return Line{Number: n, Offset: int64(start), EndOffset: int64(end), DisplayOffset: int64(start), Text: string(shown), Clipped: start+len(shown) < end}
}
func assertOverlayLines(t *testing.T, o *Overlay, data []byte, r *rand.Rand) {
	t.Helper()
	want := modelLines(data)
	if o.LineCount() != len(want) {
		t.Fatalf("count %d want %d data %q", o.LineCount(), len(want), data)
	}
	for range 5 {
		first := r.IntN(len(want)) + 1
		count := r.IntN(30) + 1
		got, err := o.Window(context.Background(), first, count, 0, 0)
		expected := want[first-1 : min(len(want), first-1+count)]
		if err != nil || !reflect.DeepEqual(got, expected) {
			t.Fatalf("window %d: got %+v want %+v err %v", first, got, expected, err)
		}
	}
}
func TestOverlayLinesRandomModel(t *testing.T) {
	for _, seed := range []uint64{1, 17, 4096, 987654321} {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			r := rand.New(rand.NewPCG(seed, seed+71))
			for _, initial := range []string{"", "\n", "\r\n\n\rfinal", strings.Repeat("row\r\n", 2050) + strings.Repeat("z", 5001) + "\ntail"} {
				o, _ := openOverlay(t, []byte(initial))
				waitOverlayIndex(t, o.base)
				if err := o.EnableLineIndex(); err != nil {
					t.Fatal(err)
				}
				assertOverlayLines(t, o, []byte(initial), r)
				states := [][]byte{[]byte(initial)}
				cursor := 0
				for step := range 2500 {
					data := states[cursor]
					switch r.IntN(7) {
					case 0:
						if o.Undo() {
							cursor--
						}
					case 1:
						if o.Redo() {
							cursor++
						}
					default:
						start := r.IntN(len(data) + 1)
						end := start
						if r.IntN(3) != 0 {
							end = start + r.IntN(len(data)-start+1)
						}
						inserts := []string{"", "\n", "\r", "\r\n", "new\nlines\n", "猫é\r\n", strings.Repeat("x", 4099), strings.Repeat("many\n", 1100)}
						added := []byte(inserts[r.IntN(len(inserts))])
						if step%17 == 0 {
							start = 0
						}
						if step%19 == 0 {
							end = len(data)
						}
						operation := r.IntN(3)
						if operation == 0 {
							end = start
						}
						if operation == 1 {
							added = nil
						}
						if step%101 == 0 {
							start = 0
							end = len(data)
							added = nil
							operation = 1
						}
						if start == end && len(added) == 0 {
							continue
						}
						var editErr error
						switch operation {
						case 0:
							editErr = o.Insert(int64(start), added)
						case 1:
							editErr = o.Delete(int64(start), int64(end))
						default:
							editErr = o.Replace(int64(start), int64(end), added)
						}
						if err := editErr; err != nil {
							t.Fatalf("step %d: %v", step, err)
						}
						next := append([]byte(nil), data[:start]...)
						next = append(next, added...)
						next = append(next, data[end:]...)
						states = append(states[:cursor+1], next)
						cursor++
					}
					if step%13 == 0 {
						assertOverlayLines(t, o, states[cursor], r)
					}
				}
				assertOverlayLines(t, o, states[cursor], r)
			}
		})
	}
}

func TestOverlayLinesLargeBaseParity(t *testing.T) {
	var b strings.Builder
	for i := range 20001 {
		switch {
		case i%1024 == 0:
			b.WriteString(strings.Repeat("猫", 1800) + "\r\n")
		case i%3 == 0:
			b.WriteString("mixed\r")
		case i%2 == 0:
			b.WriteString("windows\r\n")
		default:
			b.WriteString("unix\n")
		}
	}
	b.WriteString("no final newline")
	o, _ := openOverlay(t, []byte(b.String()))
	waitOverlayIndex(t, o.base)
	if err := o.EnableLineIndex(); err != nil {
		t.Fatal(err)
	}
	for first := 1; first <= o.LineCount(); first += 173 {
		want, err := o.base.Window(first, 173, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		got, err := o.Window(context.Background(), first, 173, 0, 0)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("base parity at %d: %v", first, err)
		}
	}
}

func TestOverlayLinesLimitsAndIncompleteIndex(t *testing.T) {
	incomplete := &Overlay{base: &File{progress: Progress{Lines: 1}}}
	if err := incomplete.EnableLineIndex(); !errors.Is(err, ErrIndexIncomplete) {
		t.Fatalf("incomplete: %v", err)
	}
	o, _ := openOverlay(t, []byte("a\n"))
	waitOverlayIndex(t, o.base)
	if err := o.EnableLineIndex(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := o.Window(ctx, 1, 1, 0, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	// Deliberately remove the known suffix boundary to exercise the scan budget.
	long, _ := openOverlay(t, []byte(strings.Repeat("x", int(overlayScanLimit)+1)+"\ntail"))
	waitOverlayIndex(t, long.base)
	if err := long.EnableLineIndex(); err != nil {
		t.Fatal(err)
	}
	long.lines.points = []checkpoint{{line: 1}}
	if _, err := long.Window(context.Background(), 1, 1, 0, 0); !errors.Is(err, ErrLineScanLimit) {
		t.Fatalf("limit: %v", err)
	}
	if long.lines.count != 2 {
		t.Fatal("failed read mutated line count")
	}
}

func TestOverlayLinesSparse200MiB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sparse.log")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	const size int64 = 200 << 20
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	// Sparse zero-filled huge lines exercise checkpoint skips without retaining
	// a 200 MiB fixture or scanning giant gaps at window-read time.
	for off := int64(1<<20) - 1; off < size; off += 1 << 20 {
		if _, err := f.WriteAt([]byte{'\n'}, off); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	base, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	waitOverlayIndex(t, base)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	o := NewOverlay(base)
	if err := o.EnableLineIndex(); err != nil {
		t.Fatal(err)
	}
	for i := range 100 {
		off := int64(i*2)*(1<<20) + 100
		if err := o.Insert(off, []byte("new\r\nline\n")); err != nil {
			t.Fatal(err)
		}
	}
	r := rand.New(rand.NewPCG(89, 37))
	for range 100 {
		first := r.IntN(o.LineCount()) + 1
		if _, err := o.Window(context.Background(), first, 40, 0, 0); err != nil {
			t.Fatalf("window %d: %v", first, err)
		}
	}
	runtime.ReadMemStats(&after)
	allocated := after.TotalAlloc - before.TotalAlloc
	// Go 1.26 darwin/arm64 measured baseline: 30,028,112 bytes (28.637 MiB).
	// Twice the rounded 30 MiB baseline accommodates compiler/platform variation.
	// TotalAlloc includes 100 windows of up to 40 independently clipped long lines.
	const limit = 2 * (30 << 20)
	t.Logf("200 MiB sparse, index copy + 100 edits + 100 windows: TotalAlloc=%d bytes (%.3f MiB), budget=%d", allocated, float64(allocated)/(1<<20), limit)
	if allocated > limit {
		t.Fatalf("allocation %d > %d", allocated, limit)
	}
}

func waitOverlayIndex(t testing.TB, f *File) {
	t.Helper()
	if err := f.WaitInitialIndex(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestOverlayLinesCheckpointEdits(t *testing.T) {
	data := []byte(strings.Repeat("line\r\n", 2200) + strings.Repeat("z", 9000) + "\nlast")
	o, _ := openOverlay(t, data)
	waitOverlayIndex(t, o.base)
	if err := o.EnableLineIndex(); err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewPCG(1024, 2048))
	for _, edit := range []struct {
		start, end int
		add        string
	}{
		{1023 * 6, 1023 * 6, "insert\nseveral\r\n"},
		{1024*6 - 1, 1025*6 + 2, "\r"},
		{1022 * 6, 1030 * 6, "joined"},
		{0, 0, strings.Repeat("block\n", 2100)},
	} {
		before := append([]byte(nil), data...)
		if err := o.Replace(int64(edit.start), int64(edit.end), []byte(edit.add)); err != nil {
			t.Fatal(err)
		}
		data = append(append(append([]byte(nil), data[:edit.start]...), []byte(edit.add)...), data[edit.end:]...)
		assertOverlayLines(t, o, data, r)
		if !o.Undo() {
			t.Fatal("undo")
		}
		assertOverlayLines(t, o, before, r)
		if !o.Redo() {
			t.Fatal("redo")
		}
		assertOverlayLines(t, o, data, r)
	}
}

type scanCancelContext struct {
	context.Context
	checks int
}

func (ctx *scanCancelContext) Err() error {
	ctx.checks++
	if ctx.checks >= 4 {
		return context.Canceled
	}
	return nil
}
func TestOverlayLinesCancelDuringScan(t *testing.T) {
	o, _ := openOverlay(t, []byte(strings.Repeat("x", 2*overlayScanBlock)+"\ntail"))
	waitOverlayIndex(t, o.base)
	if err := o.EnableLineIndex(); err != nil {
		t.Fatal(err)
	}
	o.lines.points = []checkpoint{{line: 1}}
	ctx := &scanCancelContext{Context: context.Background()}
	if _, err := o.Window(ctx, 1, 1, 0, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("mid-scan cancel: %v", err)
	}
}

// Build the ordinary first-page state without scheduling an index worker, so
// refusal and subsequent completion do not depend on CPU speed or file size.
func TestOverlayLinesIndexGate(t *testing.T) {
	path := fixtureTB(t, []byte(strings.Repeat("line\r\n", 50000)))
	handle, err := openShared(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := handle.Stat()
	if err != nil {
		_ = handle.Close()
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &File{handle: handle, path: path, info: info, ctx: ctx, cancel: cancel, progress: Progress{Size: info.Size(), Lines: 1}, checkpoints: []checkpoint{{line: 1}}, pages: make(map[int64]*list.Element), resume: make(chan struct{}, 1)}
	defer f.Close()
	buffer := make([]byte, pageSize+1)
	if done, err := f.indexPage(buffer); err != nil || done {
		t.Fatalf("first page: %v %v", done, err)
	}
	o := NewOverlay(f)
	if err := o.EnableLineIndex(); !errors.Is(err, ErrIndexIncomplete) {
		t.Fatalf("incomplete gate: %v", err)
	}
	canceled, stop := context.WithCancel(context.Background())
	stop()
	if err := f.WaitInitialIndex(canceled); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for !f.Progress().Done {
		if _, err := f.indexPage(buffer); err != nil {
			t.Fatal(err)
		}
	}
	if err := o.EnableLineIndex(); err != nil {
		t.Fatal(err)
	}
	if o.LineCount() != 50001 {
		t.Fatal("completed index count")
	}
}
