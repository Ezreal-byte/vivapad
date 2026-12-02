package largefile

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"vivapad/internal/overlaylog"
)

// A snapshot model intentionally shares no piece-table or log framing logic.
type journalModel struct {
	states [][]byte
	cursor int
}

func model(base []byte) *journalModel { return &journalModel{states: [][]byte{bytes.Clone(base)}} }
func (m *journalModel) apply(r Record) bool {
	switch r.Op {
	case overlaylog.Replace:
		old := m.states[m.cursor]
		if r.Start < 0 || r.End < r.Start || r.End > int64(len(old)) {
			return false
		}
		if r.Start == r.End && len(r.Data) == 0 {
			return true
		}
		next := append(bytes.Clone(old[:r.Start]), r.Data...)
		next = append(next, old[r.End:]...)
		m.states = append(m.states[:m.cursor+1], next)
		m.cursor++
	case overlaylog.Undo:
		if m.cursor == 0 {
			return false
		}
		m.cursor--
	case overlaylog.Redo:
		if m.cursor+1 == len(m.states) {
			return false
		}
		m.cursor++
	default:
		return false
	}
	return true
}
func (m *journalModel) content() []byte { return m.states[m.cursor] }

func exerciseJournal(t testing.TB, choices []byte) {
	t.Helper()
	base := []byte("abc\n猫\x00tail")
	original, path := openOverlay(t, base)
	observed := Observe(original)
	fp, err := original.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	logPath := overlaylog.LogPath(t.TempDir(), path)
	w, err := overlaylog.OpenWithPolicy(logPath, fp, overlaylog.EveryN, 17)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	var recs []Record
	observed.SetObserver(func(e Edit) {
		// These acquire the underlying lock: callbacks must run after unlocking.
		_ = original.Len()
		_ = original.Dirty()
		recs = append(recs, e)
		if err := w.Append(e); err != nil {
			t.Fatal(err)
		}
	})
	reference := model(base)
	for i, v := range choices {
		var rec Record
		switch v % 5 {
		case 0:
			rec.Op = overlaylog.Undo
			if observed.Undo() != reference.apply(rec) {
				t.Fatal("undo model")
			}
		case 1:
			rec.Op = overlaylog.Redo
			if observed.Redo() != reference.apply(rec) {
				t.Fatal("redo model")
			}
		default:
			size := len(reference.content())
			start := (int(v) + i) % (size + 1)
			end := start + (int(v)/3)%(size-start+1)
			data := []byte{v, byte(i), '\n'}
			if v%7 == 0 {
				data = nil
			}
			rec = Record{Op: overlaylog.Replace, Start: int64(start), End: int64(end), Data: data}
			if err := observed.Replace(rec.Start, rec.End, rec.Data); err != nil {
				t.Fatal(err)
			}
			if !reference.apply(rec) {
				t.Fatal("model replace")
			}
		}
		assertOverlay(t, original, reference.content())
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	recovered, err := overlaylog.Replay(logPath, fp)
	if err != nil || recovered.Truncated {
		t.Fatalf("%+v %v", recovered, err)
	}
	fresh, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	restored := Observe(NewOverlay(fresh))
	called := false
	restored.SetObserver(func(Edit) { called = true })
	if err = restored.Restore(recovered.Records); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("restore emitted observer")
	}
	assertOverlay(t, restored.Overlay, reference.content())
	if restored.Dirty() != original.Dirty() || restored.EditCount() != original.EditCount() {
		t.Fatal("history/save-point mismatch")
	}
	// Compare all remaining undo and redo operations after restoration too.
	for range len(recs) + 1 {
		if restored.Undo() != original.Undo() {
			t.Fatal("restored undo history")
		}
		if !bytes.Equal(overlayBytes(t, restored.Overlay), overlayBytes(t, original)) {
			t.Fatal("undo bytes")
		}
	}
	for range len(recs) + 1 {
		if restored.Redo() != original.Redo() {
			t.Fatal("restored redo history")
		}
		if !bytes.Equal(overlayBytes(t, restored.Overlay), overlayBytes(t, original)) {
			t.Fatal("redo bytes")
		}
	}
}

func TestOverlayJournalRandomRoundTrip(t *testing.T) {
	for _, seed := range []uint64{1, 42, 0xdeadbeef} {
		t.Run(fmtSeed(seed), func(t *testing.T) {
			r := rand.New(rand.NewPCG(seed, 19))
			input := make([]byte, 350)
			for i := range input {
				input[i] = byte(r.Uint32())
			}
			exerciseJournal(t, input)
		})
	}
}
func fmtSeed(seed uint64) string {
	const chars = "0123456789abcdef"
	var b [16]byte
	for i := range b {
		b[15-i] = chars[seed&15]
		seed >>= 4
	}
	return string(b[:])
}

func TestOverlayJournalEveryByteCrashRestore(t *testing.T) {
	base := []byte("abcdef")
	original, path := openOverlay(t, base)
	fp, err := original.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	logPath := overlaylog.LogPath(t.TempDir(), path)
	w, err := overlaylog.Open(logPath, fp)
	if err != nil {
		t.Fatal(err)
	}
	recs := []Record{
		{Op: overlaylog.Replace, Start: 1, End: 3, Data: []byte("XYZ")},
		{Op: overlaylog.Replace, Start: 0, End: 0, Data: []byte("!")},
		{Op: overlaylog.Undo}, {Op: overlaylog.Redo}, {Op: overlaylog.Undo},
		{Op: overlaylog.Replace, Start: 0, End: 1, Data: []byte("?")},
	}
	for _, r := range recs {
		if err = w.Append(r); err != nil {
			t.Fatal(err)
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	header := 100 + len(fp.Path)
	ends := make([]int, len(recs))
	end := header
	for i, r := range recs {
		end += 12 + 17 + len(r.Data)
		ends[i] = end
	}
	for cut := 0; cut <= len(data); cut++ {
		if err = os.WriteFile(logPath, data[:cut], 0600); err != nil {
			t.Fatal(err)
		}
		got, err := overlaylog.Replay(logPath, fp)
		if err != nil {
			t.Fatalf("cut %d: %v", cut, err)
		}
		reference := model(base)
		count := 0
		for i, end := range ends {
			if end <= cut {
				reference.apply(recs[i])
				count++
			}
		}
		if len(got.Records) != count {
			t.Fatalf("cut %d: count=%d want %d", cut, len(got.Records), count)
		}
		fresh := NewOverlay(original.base)
		if err = fresh.Restore(got.Records); err != nil {
			t.Fatalf("cut %d: %v", cut, err)
		}
		assertOverlay(t, fresh, reference.content())
	}
	t.Logf("restored reference state at all %d byte boundaries (header %d, %d records)", len(data)+1, header, len(recs))
}

func TestOverlayJournalObserverSemantics(t *testing.T) {
	original, _ := openOverlay(t, []byte("abc"))
	o := Observe(original)
	var edits []Edit
	o.SetObserver(func(e Edit) { _ = o.Len(); _ = o.Dirty(); edits = append(edits, e); o.SetObserver(nil) })
	data := []byte("XY")
	if err := o.Replace(1, 2, data); err != nil {
		t.Fatal(err)
	}
	data[0] = '!'
	if string(edits[0].Data) != "XY" {
		t.Fatal("observer aliased input")
	}
	edits[0].Data[0] = '?'
	assertOverlay(t, original, []byte("aXYc"))
	o.SetObserver(func(e Edit) { _ = o.EditCount(); edits = append(edits, e) })
	if err := o.Replace(-1, 0, nil); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if err := o.Replace(0, 0, nil); err != nil {
		t.Fatal(err)
	}
	if o.Redo() {
		t.Fatal("redo")
	}
	if !o.Undo() || o.Undo() || !o.Redo() {
		t.Fatal("history")
	}
	if len(edits) != 3 || edits[1].Op != overlaylog.Undo || edits[2].Op != overlaylog.Redo {
		t.Fatalf("%+v", edits)
	}
	o.SetObserver(nil)
	if err := o.Insert(0, []byte("!")); err != nil {
		t.Fatal(err)
	}
	if err := o.Delete(0, 1); err != nil {
		t.Fatal(err)
	}
	if len(edits) != 3 {
		t.Fatal("cleared observer")
	}
}

func TestOverlayJournalSavedSignal(t *testing.T) {
	original, path := openOverlay(t, []byte("abc"))
	o := Observe(original)
	signals := 0
	o.SetSavedObserver(func() {
		if o.Dirty() {
			t.Fatal("save signal before clean point")
		}
		_ = o.Len()
		signals++
		o.SetSavedObserver(nil)
	})
	o.Insert(1, []byte("X"))
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := o.Save(canceled); err == nil || signals != 0 {
		t.Fatalf("%v signals=%d", err, signals)
	}
	if err := o.Save(context.Background()); err != nil {
		t.Fatal(err)
	}
	if signals != 1 {
		t.Fatal(signals)
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "aXbc" {
		t.Fatalf("%s %v", content, err)
	}
}

func TestOverlayJournalRestoreLimits(t *testing.T) {
	if overlaylog.MaxRecords != MaxPieces {
		t.Fatal("record/piece contract drift")
	}
	o, _ := openOverlay(t, []byte("base"))
	records := []Record{{Op: overlaylog.Replace, Start: 0, End: 0, Data: make([]byte, MaxAddedBytes)}, {Op: overlaylog.Replace, Start: 0, End: 0, Data: []byte{1}}}
	if err := o.Restore(records); !errors.Is(err, ErrTooManyEdits) {
		t.Fatal(err)
	}
	if o.Len() != MaxAddedBytes+4 || o.EditCount() != 1 || !o.Dirty() {
		t.Fatal("failed prefix state")
	}
	if !o.Undo() || o.Dirty() {
		t.Fatal("prefix undo")
	}
	for _, recs := range [][]Record{{{Op: overlaylog.Undo}}, {{Op: overlaylog.Redo}}, {{Op: overlaylog.Save}}, {{Op: overlaylog.Replace, Start: -1}}} {
		fresh, _ := openOverlay(t, nil)
		if err := fresh.Restore(recs); err == nil {
			t.Fatal("invalid restore")
		}
	}
	fresh, _ := openOverlay(t, nil)
	fresh.Insert(0, []byte{1})
	if err := fresh.Restore(nil); err == nil {
		t.Fatal("accepted used overlay")
	}
}

func TestOverlayJournalFingerprintBase(t *testing.T) {
	o, path := openOverlay(t, []byte("base"))
	before, err := o.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	o.Insert(0, []byte("overlay"))
	after, err := o.Fingerprint()
	if err != nil || before != after {
		t.Fatal("fingerprint included edits")
	}
	// Close the caller-owned handle before touching the path (Windows discipline).
	if err = o.base.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = o.Fingerprint(); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = NewOverlay(nil).Fingerprint(); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	if filepath.Base(before.Path) == "" {
		t.Fatal("missing base path")
	}
}

func FuzzOverlayJournalRoundTrip(f *testing.F) {
	f.Add([]byte{2, 0, 1, 3, 0, 4, 1})
	f.Add([]byte("recover edits and branches"))
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) > 100 {
			input = input[:100]
		}
		exerciseJournal(t, input)
	})
}
