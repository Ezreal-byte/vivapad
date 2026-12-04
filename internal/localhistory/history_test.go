package localhistory

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreRecordDeduplicatePruneReadAndClear(t *testing.T) {
	root := filepath.Join(t.TempDir(), "history")
	store := NewStore(root)
	tick := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	store.now = func() time.Time {
		tick = tick.Add(time.Second)
		return tick
	}

	target := filepath.Join(t.TempDir(), "demo.go")
	e1, ok, err := store.Record(target, []byte("v1\nline2\n"), "save")
	if err != nil || !ok || e1.Lines != 3 {
		t.Fatalf("first Record = (%+v, %t, %v)", e1, ok, err)
	}
	// Same content deduplicates
	if _, dupOk, err := store.Record(target, []byte("v1\nline2\n"), "save"); err != nil || dupOk {
		t.Fatalf("expected deduplicated save, got ok=%t err=%v", dupOk, err)
	}
	// Exceed MaxEntriesPerFile and verify pruning
	for i := 2; i <= MaxEntriesPerFile+5; i++ {
		_, ok, err := store.Record(target, []byte(fmt.Sprintf("version %d", i)), "save")
		if err != nil || !ok {
			t.Fatalf("Record %d failed: ok=%t err=%v", i, ok, err)
		}
	}
	entries, err := store.List(target)
	if err != nil || len(entries) != MaxEntriesPerFile {
		t.Fatalf("List len = %d, err = %v; want %d", len(entries), err, MaxEntriesPerFile)
	}
	raw, err := store.Read(target, entries[0].ID)
	if err != nil || string(raw) != fmt.Sprintf("version %d", MaxEntriesPerFile+5) {
		t.Fatalf("Read latest = %q, %v", raw, err)
	}
	if err := store.Clear(target); err != nil {
		t.Fatal(err)
	}
	if left, err := store.List(target); err != nil || len(left) != 0 {
		t.Fatalf("expected cleared history, got %d (%v)", len(left), err)
	}
}
