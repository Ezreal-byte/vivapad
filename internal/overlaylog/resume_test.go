package overlaylog

import (
	"errors"
	"os"
	"testing"
)

func TestResumeKeepsPrefixAndContinues(t *testing.T) {
	path, fp := fixture(t)
	data := journal(t, path, fp, []Record{{Op: Replace, Data: []byte("first")}, {Op: Undo}})
	if err := os.WriteFile(path, data[:len(data)-1], 0600); err != nil {
		t.Fatal(err)
	}
	w, recovered, err := Resume(path, fp)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if !recovered.Truncated || len(recovered.Records) != 1 {
		t.Fatalf("%+v", recovered)
	}
	if other, _, err := Resume(path, fp); !errors.Is(err, ErrLocked) {
		if other != nil {
			other.Close()
		}
		t.Fatal(err)
	}
	if err = w.AppendBatch([]Record{{Op: Undo}, {Op: Redo}}); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := Replay(path, fp)
	if err != nil || got.Truncated || len(got.Records) != 3 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestCreateNeverOverwritesRecovery(t *testing.T) {
	path, fp := fixture(t)
	data := journal(t, path, fp, []Record{{Op: Undo}})
	if w, err := Create(path, fp); !errors.Is(err, os.ErrExist) {
		if w != nil {
			w.Close()
		}
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(data) {
		t.Fatal("existing recovery overwritten")
	}
	changed := fp
	changed.Head[0] ^= 1
	if w, _, err := Resume(path, changed); !errors.Is(err, ErrBaseChanged) {
		if w != nil {
			w.Close()
		}
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	if string(got) != string(data) {
		t.Fatal("mismatch changed recovery")
	}
	if err := Discard(path, fp); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestResumeRefusesTornHeaderAndExplicitDiscard(t *testing.T) {
	path, fp := fixture(t)
	data := journal(t, path, fp, nil)
	data = data[:len(data)-1]
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if w, _, err := Resume(path, fp); err == nil {
		w.Close()
		t.Fatal("resumed incomplete header")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(data) {
		t.Fatal("modified unreadable journal", err)
	}
	if err := Discard(path, Fingerprint{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}
