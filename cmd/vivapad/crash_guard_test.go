package main

import (
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/headless"
	"vivapad/internal/crashguard"
)

func TestCrashGuardEmergencyRecoveryAndBannerRoundTrip(t *testing.T) {
	dir := t.TempDir()
	sessionPath := filepath.Join(dir, "session.json")

	var exited atomic.Int32
	prevExit := crashguard.SetExitFunc(func(code int) { exited.Store(int32(code)) })
	t.Cleanup(func() { crashguard.SetExitFunc(prevExit) })

	// First session: edit an untitled document without calling queueRecovery first,
	// then trigger a panic through the wrapped UI callback.
	state1 := newStartupModelMode(nil, sessionPath, false)
	t.Cleanup(func() {
		if state1.unregisterCrashHook != nil {
			state1.unregisterCrashHook()
		}
	})
	wantText := "critical unsaved log findings line 1\ntrace_id=abc-987654321\n"
	state1.space.Current().Editor.Insert(wantText)

	cfg1 := wrapConfigWithCrashGuard(newConfig(state1))
	cfg1.OnWake = func() { panic("synthetic ui panic for e2e") }
	cfg1 = wrapConfigWithCrashGuard(cfg1)
	cfg1.OnWake()

	if exited.Load() != 2 {
		t.Fatalf("expected crashguard exit code 2, got %d", exited.Load())
	}
	// Cleanly unregister state1 hook before simulating relaunch.
	state1.unregisterCrashHook()
	state1.unregisterCrashHook = nil

	// Second session (relaunch): should recover exact content AND show crash banner.
	state2 := newStartupModelMode(nil, sessionPath, false)
	t.Cleanup(func() {
		if state2.unregisterCrashHook != nil {
			state2.unregisterCrashHook()
		}
	})
	if got := state2.space.Current().Editor.String(); got != wantText {
		t.Fatalf("recovered text mismatch:\ngot:  %q\nwant: %q", got, wantText)
	}
	if !state2.crashBanner.visible {
		t.Fatal("expected crash recovery banner visible on relaunch")
	}
	if state2.crashBanner.recoveredCount < 1 {
		t.Fatalf("recoveredCount = %d, want >= 1", state2.crashBanner.recoveredCount)
	}
	var openedDir string
	state2.openFolderFn = func(d string) error { openedDir = d; return nil }

	session, err := headless.Open(newConfig(state2), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatalf("headless.Open: %v", err)
	}
	defer session.Close()

	driver := session.Driver()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
		t.Fatalf("crash banner layout problems: %+v", problems)
	}
	clickID(t, driver, crashBannerFolderID)
	if !strings.HasSuffix(openedDir, "crashes") {
		t.Fatalf("openedDir = %q, want suffix crashes", openedDir)
	}
	clickID(t, driver, crashBannerDismissID)
	if state2.crashBanner.visible {
		t.Fatal("crash banner remained visible after clicking dismiss")
	}

	// Third launch: unread report was marked read, so banner stays hidden.
	state3 := newStartupModelMode(nil, sessionPath, false)
	t.Cleanup(func() {
		if state3.unregisterCrashHook != nil {
			state3.unregisterCrashHook()
		}
	})
	if state3.crashBanner.visible {
		t.Fatal("crash banner should remain hidden after dismissal")
	}
}

func TestRecoveryFlushCompletesWithinOneSecond(t *testing.T) {
	dir := t.TempDir()
	sessionPath := filepath.Join(dir, "session.json")
	state := newStartupModelMode(nil, sessionPath, false)
	t.Cleanup(func() {
		if state.unregisterCrashHook != nil {
			state.unregisterCrashHook()
		}
	})
	state.space.Current().Editor.Insert("quick-save-check")
	start := time.Now()
	state.queueRecovery(false)
	if err := state.recoveryWriter.Wait(); err != nil {
		t.Fatalf("recovery Wait: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("recovery flush took %s, want <= 1s", elapsed)
	}
}
