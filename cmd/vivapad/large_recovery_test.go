package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
	"vivapad/internal/overlaylog"
)

func overlayBytes(t *testing.T, doc *document.Document) []byte {
	t.Helper()
	b := make([]byte, doc.Overlay().Len())
	if len(b) > 0 {
		if n, err := doc.Overlay().ReadAt(b, 0); err != nil || n != len(b) {
			t.Fatalf("read %d %v", n, err)
		}
	}
	return b
}

// The child exits without any model/document/writer cleanup. The kernel, not
// test code releasing a lock, simulates losing the process and its memory.
func TestLargeJournalProcessCrash(t *testing.T) {
	if root := os.Getenv("VIVAPAD_APP_OVERLAY_CRASH"); root != "" {
		document.LargeFileThreshold = 1
		state := newStartupModel([]string{filepath.Join(root, "base.txt")}, filepath.Join(root, "config", "session.json"))
		doc := state.space.Current()
		if err := state.enableOverlayJournal(doc); err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"猫\x00\n", "second"} {
			if err := doc.Overlay().Insert(1, []byte(s)); err != nil {
				t.Fatal(err)
			}
		}
		if !doc.Overlay().Undo() || !doc.Overlay().Redo() {
			t.Fatal("history")
		}
		if err := state.overlayJournals[doc].flush(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "want"), overlayBytes(t, doc), 0600); err != nil {
			t.Fatal(err)
		}
		os.Exit(0)
	}
	root := t.TempDir()
	base := filepath.Join(root, "base.txt")
	if err := os.WriteFile(base, []byte("base\n"), 0600); err != nil {
		t.Fatal(err)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestLargeJournalProcessCrash$")
	child.Env = append(os.Environ(), "VIVAPAD_APP_OVERLAY_CRASH="+root)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	state := newStartupModel(nil, filepath.Join(root, "config", "session.json"))
	defer state.shutdownOverlayJournals()
	if len(state.largeRecovery) != 1 {
		t.Fatalf("missing prompt: %s", state.notice)
	}
	state.acceptLargeRecovery()
	doc := state.space.Current()
	want, err := os.ReadFile(filepath.Join(root, "want"))
	if err != nil {
		t.Fatal(err)
	}
	if !doc.OverlayEditing() || !doc.Dirty() || !bytes.Equal(overlayBytes(t, doc), want) {
		t.Fatalf("not restored: %s", state.notice)
	}
	defer doc.Close()
	if err := doc.Overlay().Insert(0, []byte("continued")); err != nil {
		t.Fatal(err)
	}
	if err := state.overlayJournals[doc].flush(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func journalFixture(t *testing.T) (*model, *document.Document, string) {
	t.Helper()
	old := document.LargeFileThreshold
	document.LargeFileThreshold = 1
	t.Cleanup(func() { document.LargeFileThreshold = old })
	root := t.TempDir()
	base := filepath.Join(root, "base.txt")
	if err := os.WriteFile(base, []byte("base\n"), 0600); err != nil {
		t.Fatal(err)
	}
	state := newStartupModel([]string{base}, filepath.Join(root, "config", "session.json"))
	doc := state.space.Current()
	if err := state.enableOverlayJournal(doc); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { state.shutdownOverlayJournals(); _ = doc.Close() })
	return state, doc, overlaylog.LogPath(filepath.Join(root, "config", "large-recovery"), doc.Path)
}

func TestLargeJournalLifecycle(t *testing.T) {
	for _, action := range []string{"save", "discard", "cancel", "failed save"} {
		t.Run(action, func(t *testing.T) {
			state, doc, path := journalFixture(t)
			if err := doc.Overlay().Insert(0, []byte("draft")); err != nil {
				t.Fatal(err)
			}
			if err := state.overlayJournals[doc].flush(context.Background()); err != nil {
				t.Fatal(err)
			}
			switch action {
			case "save":
				job, err := doc.BeginOverlaySave()
				if err != nil {
					t.Fatal(err)
				}
				job.Run(context.Background())
				if err = doc.FinishOverlaySave(job); err != nil {
					t.Fatal(err)
				}
			case "discard":
				state.pendingClose = state.documentIndex(doc)
				state.finishClose(true)
			case "cancel":
				state.pendingClose = state.documentIndex(doc)
				state.cancelClose()
			case "failed save":
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				job, _ := doc.BeginOverlaySave()
				job.Run(ctx)
				if doc.FinishOverlaySave(job) == nil {
					t.Fatal("save succeeded")
				}
			}
			if j := state.overlayJournals[doc]; j != nil {
				if err := j.flush(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			_, err := os.Stat(path)
			if action == "save" || action == "discard" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("retained journal %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLargeJournalChangedBasePreserved(t *testing.T) {
	for _, kind := range []string{"missing", "head with same size and mtime"} {
		t.Run(kind, func(t *testing.T) {
			state, doc, path := journalFixture(t)
			if err := doc.Overlay().Insert(0, []byte("draft")); err != nil {
				t.Fatal(err)
			}
			state.shutdownOverlayJournals()
			if err := doc.Close(); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(doc.Path)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "missing" {
				err = os.Remove(doc.Path)
			} else {
				err = os.WriteFile(doc.Path, []byte("BASE\n"), 0600)
				if err == nil {
					err = os.Chtimes(doc.Path, info.ModTime(), info.ModTime())
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			restarted := newStartupModel(nil, state.sessionPath)
			defer restarted.shutdownOverlayJournals()
			if len(restarted.largeRecovery) != 1 || !errors.Is(restarted.largeRecovery[0].err, overlaylog.ErrBaseChanged) {
				t.Fatalf("%+v", restarted.largeRecovery)
			}
			restarted.acceptLargeRecovery()
			if restarted.space.Current().OverlayEditing() {
				t.Fatal("applied changed base")
			}
			if _, err = os.Stat(path); err != nil {
				t.Fatal("deleted recovery", err)
			}
			restarted.discardLargeRecovery()
			if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
		})
	}
}

func TestLargeJournalTornTail(t *testing.T) {
	state, doc, path := journalFixture(t)
	if err := doc.Overlay().Insert(0, []byte("first")); err != nil {
		t.Fatal(err)
	}
	want := overlayBytes(t, doc)
	if err := doc.Overlay().Insert(0, []byte("torn")); err != nil {
		t.Fatal(err)
	}
	state.shutdownOverlayJournals()
	_ = doc.Close()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Truncate(path, info.Size()-1); err != nil {
		t.Fatal(err)
	}
	restarted := newStartupModel(nil, state.sessionPath)
	defer restarted.shutdownOverlayJournals()
	restarted.acceptLargeRecovery()
	restored := restarted.space.Current()
	defer restored.Close()
	if !restored.OverlayEditing() || !bytes.Equal(overlayBytes(t, restored), want) || !strings.Contains(restarted.notice, "incomplete") {
		t.Fatalf("%s", restarted.notice)
	}
	if err = restored.Overlay().Insert(0, []byte("next")); err != nil {
		t.Fatal(err)
	}
	if err = restarted.overlayJournals[restored].flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	fp, _ := restored.Overlay().Fingerprint()
	got, err := overlaylog.Replay(path, fp)
	if err != nil || got.Truncated || len(got.Records) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestLargeJournalSlowStorageBackpressure(t *testing.T) {
	state, doc, path := journalFixture(t)
	j := state.overlayJournals[doc]
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	j.appendBatch = func(records []overlaylog.Record) error {
		// This takes Overlay locks on the worker while the editing callback is
		// running. Keeping the engine lock in notify would deadlock this test.
		_ = doc.Overlay().Len()
		once.Do(func() { close(entered); <-release })
		return j.writer.AppendBatch(records)
	}
	if err := doc.Overlay().Insert(0, []byte("first")); err != nil {
		t.Fatal(err)
	}
	<-entered
	for i := 0; i < overlayQueueCapacity; i++ {
		if err := doc.Overlay().Insert(0, []byte("q")); err != nil {
			t.Fatal(err)
		}
	}
	if len(j.queue) != overlayQueueCapacity {
		t.Fatal("queue not saturated")
	}
	callback := make(chan struct{})
	doc.Overlay().SetObserver(func(rec overlaylog.Record) { close(callback); j.edit(rec) })
	done := make(chan error, 1)
	go func() { done <- doc.Overlay().Insert(0, []byte("last")) }()
	<-callback
	_ = doc.Overlay().Len() // saturated callback MUST hold no engine lock
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := j.flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	fp, _ := doc.Overlay().Fingerprint()
	recovered, err := overlaylog.Replay(path, fp)
	if err != nil || len(recovered.Records) != overlayQueueCapacity+2 {
		t.Fatalf("dropped records: %+v %v", recovered, err)
	}
}

func TestLargeJournalWriteFailureVisibleAndSaveUsable(t *testing.T) {
	state, doc, _ := journalFixture(t)
	j := state.overlayJournals[doc]
	j.appendBatch = func([]overlaylog.Record) error { return syscall.ENOSPC }
	if err := doc.Overlay().Insert(0, []byte("save me")); err != nil {
		t.Fatal(err)
	}
	if err := j.flush(context.Background()); !errors.Is(err, syscall.ENOSPC) {
		t.Fatal(err)
	}
	state.observeOverlayJournalErrors()
	if !strings.Contains(state.notice, "Recovery unavailable") || !strings.Contains(state.largeStatus(doc), "Recovery unavailable") {
		t.Fatalf("silent failure: %s", state.notice)
	}
	state.chineseUI = true
	state.observeOverlayJournalErrors()
	if !strings.Contains(state.notice, "恢复不可用") {
		t.Fatal(state.notice)
	}
	state.startOverlaySave(doc)
	job := state.largeSave
	if job == nil {
		t.Fatal("save disabled after journal failure")
	}
	<-job.done
	state.consumeOverlaySave()
	if err := j.flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if doc.Dirty() {
		t.Fatal("save did not succeed")
	}
	checkOverlaySaved(t, doc.Path, "save mebase\n")
}

func TestLargeJournalOtherWindowAndRefusedEnable(t *testing.T) {
	state, doc, path := journalFixture(t)
	if err := doc.Overlay().Insert(0, []byte("owned")); err != nil {
		t.Fatal(err)
	}
	if err := state.overlayJournals[doc].flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	second := newStartupModel(nil, state.sessionPath)
	if len(second.largeRecovery) != 1 || !errors.Is(second.largeRecovery[0].err, overlaylog.ErrLocked) {
		t.Fatalf("not locked: %+v", second.largeRecovery)
	}
	second.acceptLargeRecovery()
	second.discardLargeRecovery()
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if second.space.Current().OverlayEditing() {
		t.Fatal("second window applied log")
	}
	// An unhandled journal must also prevent enabling through a normal tab.
	duplicate, err := document.OpenLarge(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer duplicate.Close()
	if err = second.enableOverlayJournal(duplicate); !errors.Is(err, overlaylog.ErrLocked) || duplicate.OverlayEditing() {
		t.Fatalf("enabled without recovery: %v", err)
	}
	state.shutdownOverlayJournals()
	if err = second.enableOverlayJournal(duplicate); !errors.Is(err, os.ErrExist) || duplicate.OverlayEditing() {
		t.Fatalf("overwrote old recovery: %v", err)
	}
}

func TestLargeJournalNextEditAfterSave(t *testing.T) {
	state, doc, path := journalFixture(t)
	if err := doc.Overlay().Insert(0, []byte("saved")); err != nil {
		t.Fatal(err)
	}
	job, _ := doc.BeginOverlaySave()
	job.Run(context.Background())
	if err := doc.FinishOverlaySave(job); err != nil {
		t.Fatal(err)
	}
	j := state.overlayJournals[doc]
	if err := j.flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	// The clean state retains exclusion despite no journal data file existing.
	duplicate, err := overlaylog.Create(path, overlaylog.Fingerprint{Path: doc.Path})
	if !errors.Is(err, overlaylog.ErrLocked) {
		if duplicate != nil {
			duplicate.Close()
		}
		t.Fatal(err)
	}
	if err := doc.Overlay().Insert(0, []byte("next")); err != nil {
		t.Fatal(err)
	}
	if err := j.flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	fp, err := doc.Overlay().Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := overlaylog.Replay(path, fp)
	if err != nil || len(recovered.Records) != 1 || string(recovered.Records[0].Data) != "next" {
		t.Fatalf("old base/history used: %+v %v", recovered, err)
	}
}

func TestLargeJournalEnableFailureRemainsReadOnly(t *testing.T) {
	state, doc, _ := journalFixture(t)
	state.shutdownOverlayJournals()
	other, err := document.OpenLarge(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	// A file in place of the recovery directory deterministically simulates
	// unavailable configuration on all OSes (chmod-based tests fail as root).
	root := t.TempDir()
	blocked := filepath.Join(root, "blocked")
	if err = os.WriteFile(blocked, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	state.sessionPath = filepath.Join(blocked, "session.json")
	state.space.AddRecovered(other)
	state.overlayEnableDoc = other
	state.confirmOverlayEdit()
	if other.OverlayEditing() || !strings.Contains(state.notice, "Cannot enable editing") {
		t.Fatalf("unsafe enable: %s", state.notice)
	}
}

func TestLargeJournalRecoveryReusesOpenTabSafely(t *testing.T) {
	for _, undone := range []bool{false, true} {
		t.Run(fmt.Sprint(undone), func(t *testing.T) {
			state, doc, path := journalFixture(t)
			if err := doc.Overlay().Insert(0, []byte("draft")); err != nil {
				t.Fatal(err)
			}
			if undone && !doc.Overlay().Undo() {
				t.Fatal("undo")
			}
			state.shutdownOverlayJournals()
			_ = doc.Close()
			restarted := newStartupModel([]string{doc.Path}, state.sessionPath)
			defer restarted.shutdownOverlayJournals()
			restarted.acceptLargeRecovery()
			restored := restarted.space.Current()
			defer restored.Close()
			if !restored.OverlayEditing() || !restored.Dirty() || restarted.overlayJournals[restored] == nil {
				t.Fatalf("lost recovered state: %s", restarted.notice)
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatal("adopting tab deleted recovery", err)
			}
			if err := restored.Overlay().Insert(0, []byte("again")); err != nil {
				t.Fatal(err)
			}
			if err := restarted.overlayJournals[restored].flush(context.Background()); err != nil {
				t.Fatal(err)
			}
			job, _ := restored.BeginOverlaySave()
			job.Run(context.Background())
			if err := restored.FinishOverlaySave(job); err != nil {
				t.Fatal(err)
			}
			if restored.Dirty() {
				t.Fatal("saved restored document dirty")
			}
		})
	}
}

func TestLargeJournalRecoveryPromptDriver(t *testing.T) {
	for _, choice := range []string{"recover", "keep", "discard"} {
		t.Run(choice, func(t *testing.T) {
			state, doc, path := journalFixture(t)
			if err := doc.Overlay().Insert(0, []byte("draft")); err != nil {
				t.Fatal(err)
			}
			state.shutdownOverlayJournals()
			_ = doc.Close()
			restarted := newStartupModel(nil, state.sessionPath)
			driver, err := app.NewDriver(newConfig(restarted), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(driver.Close)
			ids := map[string]gfx.ID{"recover": largeRecoverID, "keep": largeRecoveryKeepID, "discard": largeRecoveryDiscardID}
			clickID(t, driver, ids[choice])
			if len(restarted.largeRecovery) != 0 {
				t.Fatal("prompt action did not complete")
			}
			if choice == "recover" {
				restored := restarted.space.Current()
				if !restored.OverlayEditing() || !restored.Dirty() || string(overlayBytes(t, restored)) != "draftbase\n" {
					t.Fatalf("%s", restarted.notice)
				}
			}
			_, err = os.Stat(path)
			if choice == "discard" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLargeJournalExitFlushesQueuedEdits(t *testing.T) {
	state, doc, path := journalFixture(t)
	for i := 0; i < 120; i++ {
		if err := doc.Overlay().Insert(0, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	state.persistSession() // Must drain and release locks BEFORE the exit callback.
	fp, err := doc.Overlay().Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	writer, recovered, err := overlaylog.Resume(path, fp)
	if err != nil {
		t.Fatal("exit left a live lock or invalid journal", err)
	}
	defer writer.Close()
	if recovered.Truncated || len(recovered.Records) != 120 {
		t.Fatalf("exit lost queued edits: %+v", recovered)
	}
}

func TestLargeJournalMissingStartupConfigRefusesEditing(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "base.txt")
	if err := os.WriteFile(path, []byte("base\n"), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := document.OpenLarge(path)
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	state := newStartupModel(nil, "")
	defer state.shutdownOverlayJournals()
	if err = state.enableOverlayJournal(doc); err == nil || doc.OverlayEditing() {
		t.Fatal("enabled with a transient, undiscoverable recovery directory")
	}
}

func TestLargeJournalFailedUpdateKeepsRecovery(t *testing.T) {
	state, doc, path := journalFixture(t)
	if err := doc.Overlay().Insert(0, []byte("draft")); err != nil {
		t.Fatal(err)
	}
	state.updates.restarting = true
	state.updates.approved = make(map[*document.Document]bool)
	state.updates.engine = testM6Updater{install: func(func()) error { return errors.New("install failed") }}
	state.allowClose = func() { t.Fatal("failed update exited") }
	state.pendingClose = state.documentIndex(doc)
	state.finishClose(true)
	if state.overlayJournals[doc] == nil || !doc.Dirty() {
		t.Fatal("aborted exit removed recovery while leaving an editable draft")
	}
	if err := doc.Overlay().Insert(0, []byte("continued")); err != nil {
		t.Fatal(err)
	}
	if err := state.overlayJournals[doc].flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	fp, _ := doc.Overlay().Fingerprint()
	recovered, err := overlaylog.Replay(path, fp)
	if err != nil || len(recovered.Records) != 2 {
		t.Fatalf("unlogged edits after aborted exit: %+v %v", recovered, err)
	}
}

func TestLargeJournalSuccessfulUpdateDiscardsJournal(t *testing.T) {
	state, doc, path := journalFixture(t)
	if err := doc.Overlay().Insert(0, []byte("discard")); err != nil {
		t.Fatal(err)
	}
	state.updates.restarting = true
	state.updates.approved = make(map[*document.Document]bool)
	state.updates.engine = testM6Updater{install: func(quit func()) error { quit(); return nil }}
	exited := false
	state.allowClose = func() { exited = true }
	state.pendingClose = state.documentIndex(doc)
	state.finishClose(true)
	if !exited || !doc.Dirty() {
		t.Fatal("update exit did not preserve its established tab behavior")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("discarded journal survived exit", err)
	}
}

// Enabling large-file editing and then leaving without a single edit must not
// leave a journal behind, otherwise the next start would offer to "restore"
// an empty edit list. Each case uses the application's real exit path: closing
// the tab, discarding, and quitting through persistSession.
func TestLargeJournalEnabledButUneditedLeavesNothing(t *testing.T) {
	for _, action := range []string{"close tab", "discard", "quit"} {
		t.Run(action, func(t *testing.T) {
			state, doc, path := journalFixture(t)
			if doc.Dirty() {
				t.Fatal("a freshly enabled overlay must be clean")
			}
			switch action {
			case "close tab":
				state.closeTab(state.documentIndex(doc))
			case "discard":
				state.pendingClose = state.documentIndex(doc)
				state.finishClose(true)
			case "quit":
				state.persistSession()
			}
			if j := state.overlayJournals[doc]; j != nil {
				<-j.done
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("journal left behind for an unedited overlay: %v", err)
			}
			// A new start must find nothing to offer.
			next := newStartupModel(nil, filepath.Join(filepath.Dir(filepath.Dir(path)), "session.json"))
			next.scanLargeRecovery()
			if len(next.largeRecovery) != 0 {
				t.Fatalf("recovery offered for an unedited overlay: %d candidates", len(next.largeRecovery))
			}
		})
	}
}

// A process killed right after enabling large-file editing, before any edit,
// leaves a journal that holds no records. Startup must not offer to restore it
// as if there were edits, and must not keep the empty file around.
func TestLargeJournalEmptyAfterCrashIsNotOffered(t *testing.T) {
	state, doc, path := journalFixture(t)
	// Simulate the kill: release the files without any exit handling, then
	// start a new model on the same configuration directory.
	state.shutdownOverlayJournals()
	_ = doc.Close()
	next := newStartupModel(nil, filepath.Join(filepath.Dir(filepath.Dir(path)), "session.json"))
	next.scanLargeRecovery()
	for _, candidate := range next.largeRecovery {
		if candidate.err == nil {
			t.Fatalf("an empty journal is offered for restore: %s", candidate.path)
		}
	}
}
