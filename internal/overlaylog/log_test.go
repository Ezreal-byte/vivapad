package overlaylog

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
)

func fixture(t testing.TB) (string, Fingerprint) {
	t.Helper()
	base := filepath.Join(t.TempDir(), "base")
	if err := os.WriteFile(base, []byte("abcdef"), 0600); err != nil {
		t.Fatal(err)
	}
	fp, err := ComputeFingerprint(base)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(t.TempDir(), "test.olog"), fp
}
func journal(t testing.TB, path string, fp Fingerprint, recs []Record) []byte {
	t.Helper()
	w, err := Open(path, fp)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		if err = w.Append(r); err != nil {
			t.Fatal(err)
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func TestLogRoundTripPolicies(t *testing.T) {
	for _, policy := range []SyncPolicy{EveryRecord, EveryN, OnClose} {
		t.Run([]string{"record", "batch", "close"}[policy], func(t *testing.T) {
			path, fp := fixture(t)
			w, err := OpenWithPolicy(path, fp, policy, 3)
			if err != nil {
				t.Fatal(err)
			}
			recs := []Record{{Op: Replace, Start: 1, End: 2, Data: []byte("xyz")}, {Op: Undo}, {Op: Redo}}
			for _, rec := range recs {
				if err = w.Append(rec); err != nil {
					t.Fatal(err)
				}
			}
			if policy == EveryRecord || policy == EveryN {
				r, e := Replay(path, fp)
				if e != nil || len(r.Records) != 3 {
					t.Fatalf("durability boundary: %+v %v", r, e)
				}
			}
			if err = w.Close(); err != nil {
				t.Fatal(err)
			}
			if err = w.Close(); err != nil {
				t.Fatal(err)
			}
			got, err := Replay(path, fp)
			if err != nil || got.Truncated || len(got.Records) != 3 {
				t.Fatalf("%+v %v", got, err)
			}
			if !bytes.Equal(got.Records[0].Data, recs[0].Data) {
				t.Fatal("data")
			}
			if err = w.Remove(); err != nil {
				t.Fatal(err)
			}
			if _, err = Replay(path, fp); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("missing: %v", err)
			}
		})
	}
}

func TestLogEveryByteCrashPrefix(t *testing.T) {
	path, fp := fixture(t)
	recs := []Record{{Op: Replace, Start: 1, End: 2, Data: []byte("XYZ")}, {Op: Undo}, {Op: Redo}, {Op: Replace, Start: 0, End: 1}}
	data := journal(t, path, fp, recs)
	header := headerFixed + len(fp.Path) + 4
	ends := []int{header}
	for _, r := range recs {
		ends = append(ends, ends[len(ends)-1]+framePrefix+recordFixed+len(r.Data))
	}
	for cut := 0; cut <= len(data); cut++ {
		if err := os.WriteFile(path, data[:cut], 0600); err != nil {
			t.Fatal(err)
		}
		got, err := Replay(path, fp)
		if err != nil {
			t.Fatalf("cut %d: %v", cut, err)
		}
		count := 0
		for _, end := range ends[1:] {
			if end <= cut {
				count++
			}
		}
		complete := false
		for _, end := range ends {
			if end == cut {
				complete = true
			}
		}
		if len(got.Records) != count || got.Truncated == complete || got.Dropped != btoi(!complete) {
			t.Fatalf("cut %d: %+v want count %d complete %v", cut, got, count, complete)
		}
	}
	t.Logf("exhausted %d byte boundaries (header %d, %d records)", len(data)+1, header, len(recs))
}
func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestLogCorruption(t *testing.T) {
	path, fp := fixture(t)
	original := journal(t, path, fp, []Record{{Op: Replace, Start: 1, End: 2, Data: []byte("safe")}, {Op: Undo}})
	header := headerFixed + len(fp.Path) + 4
	for _, tc := range []struct {
		name   string
		offset int
		err    error
	}{
		{"magic", 0, ErrInvalidHeader}, {"version", 8, ErrVersion}, {"fingerprint", 32, ErrInvalidHeader},
		{"header crc", header - 1, ErrInvalidHeader}, {"length", header, nil}, {"crc", header + 8, nil}, {"payload", header + framePrefix + recordFixed, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := bytes.Clone(original)
			b[tc.offset] ^= 1
			os.WriteFile(path, b, 0600)
			got, err := Replay(path, fp)
			if tc.err != nil {
				if !errors.Is(err, tc.err) {
					t.Fatalf("%v", err)
				}
				return
			}
			if err != nil || !got.Truncated || len(got.Records) != 0 {
				t.Fatalf("applied corrupt data: %+v %v", got, err)
			}
		})
	}
	// A length large enough to overflow/allocate must be rejected before allocation.
	b := bytes.Clone(original)
	order.PutUint64(b[header:], 1<<62)
	os.WriteFile(path, b, 0600)
	if _, err := Replay(path, fp); !errors.Is(err, ErrLogTooLarge) {
		t.Fatal(err)
	}
	// A damaged middle frame is terminal even though a valid Undo follows it.
	b = bytes.Clone(original)
	b[header+8] ^= 1
	os.WriteFile(path, b, 0600)
	got, err := Replay(path, fp)
	if err != nil || len(got.Records) != 0 || !got.Truncated {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestLogLimitsAndValidation(t *testing.T) {
	path, fp := fixture(t)
	w, err := OpenWithPolicy(path, fp, OnClose, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for _, rec := range []Record{{Op: 0}, {Op: Replace, Start: -1}, {Op: Undo, Data: []byte{1}}, {Op: Redo, End: 1}} {
		if err := w.Append(rec); !errors.Is(err, ErrInvalidRecord) {
			t.Fatal(err)
		}
	}
	// Exercise boundaries without a million fsyncs or a 256 MiB in-memory fixture.
	w.count = MaxRecords
	if err = w.Append(Record{Op: Undo}); !errors.Is(err, ErrLogTooLarge) {
		t.Fatal(err)
	}
	w.count = 0
	w.size = MaxLogBytes
	if err = w.Append(Record{Op: Undo}); !errors.Is(err, ErrLogTooLarge) {
		t.Fatal(err)
	}
	w.size = 100
	if err = w.Append(Record{Op: Replace, Data: make([]byte, MaxDataBytes+1)}); !errors.Is(err, ErrLogTooLarge) {
		t.Fatal(err)
	}
	if err = w.Remove(); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	err = f.Truncate(MaxLogBytes + 1)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Replay(path, fp); !errors.Is(err, ErrLogTooLarge) {
		t.Fatal(err)
	}
	if _, err = OpenWithPolicy(path, fp, EveryN, 0); err == nil {
		t.Fatal("invalid policy")
	}
}

func TestLogSaveAndGenerations(t *testing.T) {
	path, fp := fixture(t)
	first, err := Open(path, fp)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := Open(path, fp); !errors.Is(err, ErrLocked) {
		if second != nil {
			second.Close()
		}
		t.Fatalf("second writer: %v", err)
	}
	if _, err = Replay(path, fp); err != nil {
		t.Fatal("replay must ignore active lock", err)
	}
	if err = first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(path, fp)
	if err != nil {
		t.Fatal(err)
	}
	if err = first.Remove(); !errors.Is(err, ErrLocked) {
		t.Fatalf("old Remove: %v", err)
	}
	if err = second.Close(); err != nil {
		t.Fatal(err)
	}
	if err = first.Remove(); !errors.Is(err, ErrLocked) {
		t.Fatalf("closed successor: %v", err)
	}
	if err = second.Remove(); err != nil {
		t.Fatal(err)
	}
	third, err := Open(path, fp)
	if err != nil {
		t.Fatal(err)
	}
	if err = third.Append(Record{Op: Save}); err != nil {
		t.Fatal(err)
	}
	if _, err = Replay(path, fp); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err = third.Append(Record{Op: Undo}); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
}

func TestLogStaleLockProcess(t *testing.T) {
	if os.Getenv("VIVAPAD_OVERLAY_CRASH") == "1" {
		w, err := Open(os.Getenv("VIVAPAD_OVERLAY_LOG"), Fingerprint{})
		if err != nil {
			os.Exit(2)
		}
		if err = w.Append(Record{Op: Undo}); err != nil {
			os.Exit(3)
		}
		os.Exit(0) // No Close: kernel must release the lock, metadata remains.
	}
	path, _ := fixture(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestLogStaleLockProcess$")
	cmd.Env = append(os.Environ(), "VIVAPAD_OVERLAY_CRASH=1", "VIVAPAD_OVERLAY_LOG="+path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	if _, err := Replay(path, Fingerprint{}); err != nil {
		t.Fatal(err)
	}
	w, err := Open(path, Fingerprint{})
	if err != nil {
		t.Fatalf("stale lock: %v", err)
	}
	if err = w.Remove(); err != nil {
		t.Fatal(err)
	}
}

func TestFingerprintSamples(t *testing.T) {
	for _, size := range []int{0, 1, 65535, 65536, 100000, 131072, 200000} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			path, _ := fixture(t)
			data := make([]byte, size)
			for i := range data {
				data[i] = byte(i * 17)
			}
			os.WriteFile(path, data, 0600)
			fp, err := ComputeFingerprint(path)
			if err != nil {
				t.Fatal(err)
			}
			n := min(size, 64<<10)
			if fp.Head != sha256.Sum256(data[:n]) || fp.Tail != sha256.Sum256(data[size-n:]) {
				t.Fatal("wrong overlap")
			}
		})
	}
}
func TestFingerprintBaseChanges(t *testing.T) {
	for _, kind := range []string{"size", "mtime", "head", "tail", "middle"} {
		t.Run(kind, func(t *testing.T) {
			path, _ := fixture(t)
			data := make([]byte, 200000)
			os.WriteFile(path, data, 0600)
			fp, err := ComputeFingerprint(path)
			if err != nil {
				t.Fatal(err)
			}
			info, _ := os.Stat(path)
			log := LogPath(t.TempDir(), path)
			journal(t, log, fp, nil)
			switch kind {
			case "size":
				data = append(data, 0)
			case "head":
				data[0] = 1
			case "tail":
				data[len(data)-1] = 1
			case "middle":
				data[100000] = 1
			}
			if kind != "mtime" {
				os.WriteFile(path, data, 0600)
				os.Chtimes(path, info.ModTime(), info.ModTime())
			} else {
				changed := info.ModTime().Add(10_000_000_000)
				os.Chtimes(path, changed, changed)
			}
			current, err := ComputeFingerprint(path)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Replay(log, current)
			if kind == "middle" {
				if err != nil {
					t.Fatalf("documented unsampled limitation: %v", err)
				}
			} else if !errors.Is(err, ErrBaseChanged) {
				t.Fatalf("%v", err)
			}
		})
	}
}

func TestFingerprintSparseGiBAllocation(t *testing.T) {
	path, _ := fixture(t)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	err = f.Truncate(1 << 30)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fp, err := ComputeFingerprint(path)
	runtime.ReadMemStats(&after)
	if err != nil || fp.Size != 1<<30 {
		t.Fatalf("%+v %v", fp, err)
	}
	t.Logf("1 GiB sampling TotalAlloc: %d bytes", after.TotalAlloc-before.TotalAlloc)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 2<<20 {
		t.Fatalf("sampling allocated %d bytes", allocated)
	}
}

func TestLogPathPrivate(t *testing.T) {
	dir := t.TempDir()
	got := LogPath(dir, "secret:<>?name")
	if filepath.Dir(got) != dir || len(filepath.Base(got)) != 64+len(".olog") {
		t.Fatal(got)
	}
	if got != LogPath(dir, "secret:<>?name") {
		t.Fatal("unstable")
	}
}

func FuzzReplay(f *testing.F) {
	header, _ := encodeHeader(Fingerprint{})
	f.Add(header)
	f.Add([]byte{})
	f.Add(append(bytes.Clone(header), bytes.Repeat([]byte{255}, 12)...))
	path := filepath.Join(f.TempDir(), "fuzz.olog")
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<20 {
			t.Skip()
		}
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		got, err := Replay(path, Fingerprint{})
		if err == nil {
			for _, r := range got.Records {
				if validRecord(r) != nil {
					t.Fatal("invalid record escaped")
				}
			}
		}
	})
}

func TestLogBatchBoundary(t *testing.T) {
	path, fp := fixture(t)
	w, err := OpenWithPolicy(path, fp, EveryN, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for i := 0; i < 2; i++ {
		if err = w.Append(Record{Op: Undo}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Replay(path, fp)
	if err != nil || len(got.Records) != 0 || got.Truncated {
		t.Fatalf("before batch boundary: %+v %v", got, err)
	}
	if err = w.Append(Record{Op: Undo}); err != nil {
		t.Fatal(err)
	}
	got, err = Replay(path, fp)
	if err != nil || len(got.Records) != 3 {
		t.Fatalf("at batch boundary: %+v %v", got, err)
	}
}

func TestLogCorruptSuffixKeepsPrefix(t *testing.T) {
	path, fp := fixture(t)
	data := journal(t, path, fp, []Record{{Op: Replace, Start: 0, End: 1, Data: []byte("a")}, {Op: Undo}, {Op: Redo}})
	second := headerFixed + len(fp.Path) + 4 + framePrefix + recordFixed + 1
	data[second+8] ^= 1
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := Replay(path, fp)
	if err != nil || !got.Truncated || got.Dropped != 1 || len(got.Records) != 1 || string(got.Records[0].Data) != "a" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestLogSameBaseAlternateFilenameLocked(t *testing.T) {
	path, fp := fixture(t)
	w, err := Open(path, fp)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	other, err := Open(filepath.Join(filepath.Dir(path), "alternate.olog"), fp)
	if !errors.Is(err, ErrLocked) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("same base must be exclusive: %v", err)
	}
}

func TestReplayRecordCountLimit(t *testing.T) {
	path, fp := fixture(t)
	header, err := encodeHeader(fp)
	if err != nil {
		t.Fatal(err)
	}
	// Valid control frames, generated in fixed-size chunks without building a
	// million-element input slice. Replay must reject frame MaxRecords+1.
	var frame [framePrefix + recordFixed]byte
	order.PutUint64(frame[:8], recordFixed)
	frame[framePrefix] = byte(Undo)
	crc := crc32.New(crcTable)
	crc.Write(frame[:8])
	crc.Write(frame[framePrefix:])
	order.PutUint32(frame[8:], crc.Sum32())
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write(header); err != nil {
		f.Close()
		t.Fatal(err)
	}
	chunk := bytes.Repeat(frame[:], 1000)
	for i := 0; i < MaxRecords/1000; i++ {
		if _, err = f.Write(chunk); err != nil {
			f.Close()
			t.Fatal(err)
		}
	}
	if _, err = f.Write(frame[:]); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = Replay(path, fp); !errors.Is(err, ErrLogTooLarge) {
		t.Fatalf("record count: %v", err)
	}
}
