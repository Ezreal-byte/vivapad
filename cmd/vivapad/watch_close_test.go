package main

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"vivapad/internal/document"
	"vivapad/internal/foldertree"
)

func blockedMonitorClose(t *testing.T) (*fileMonitor, func()) {
	t.Helper()
	source, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	monitor := &fileMonitor{source: source, stop: make(chan struct{}), done: done}
	var once sync.Once
	release := func() { once.Do(func() { close(done) }) }
	t.Cleanup(func() {
		release()
		_ = monitor.Close()
	})
	return monitor, release
}

func assertUIStopReturns(t *testing.T, stop, release func()) {
	t.Helper()
	finished := make(chan struct{})
	go func() {
		stop()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(500 * time.Millisecond):
		release()
		<-finished
		t.Fatal("UI stop waited for the watcher backend to close")
	}
}

func awaitMonitorCloseStart(t *testing.T, monitor *fileMonitor) {
	t.Helper()
	select {
	case <-monitor.stop:
	case <-time.After(time.Second):
		t.Fatal("detached monitor was never closed")
	}
}

func TestMonitoringCommandDoesNotWaitForMonitorClose(t *testing.T) {
	state := newModel()
	doc := state.space.Current()
	monitor, release := blockedMonitorClose(t)
	state.monitors = map[*document.Document]*fileMonitor{doc: monitor}

	assertUIStopReturns(t, func() { state.command("Monitoring (tail -f)") }, release)
	if state.monitors[doc] != nil || state.notice != "Monitoring stopped for "+doc.Name {
		t.Fatalf("monitoring command did not clear its state: %q", state.notice)
	}
	awaitMonitorCloseStart(t, monitor)
	release()
	if err := monitor.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWindowCloseDoesNotWaitForAllMonitorCloses(t *testing.T) {
	state := newModel()
	first, second := state.space.Current(), state.space.NewDocument()
	firstMonitor, releaseFirst := blockedMonitorClose(t)
	secondMonitor, releaseSecond := blockedMonitorClose(t)
	state.monitors = map[*document.Document]*fileMonitor{first: firstMonitor, second: secondMonitor}
	release := func() { releaseFirst(); releaseSecond() }

	assertUIStopReturns(t, newConfig(state).OnClosed, release)
	if len(state.monitors) != 0 {
		t.Fatal("window close retained monitors")
	}
	awaitMonitorCloseStart(t, firstMonitor)
	awaitMonitorCloseStart(t, secondMonitor)
	release()
	if err := firstMonitor.Close(); err != nil {
		t.Fatal(err)
	}
	if err := secondMonitor.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestFolderDockCloseDoesNotWaitForWatcherClose(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the native Windows watcher Close can block indefinitely")
	}
	root := t.TempDir()
	entered := make(chan struct{}, 1)
	done := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(done) }) }
	watcher, err := foldertree.NewWatcher(func() {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-done
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		release()
		_ = watcher.Close()
	})
	if err := watcher.Add(root); err != nil {
		t.Fatal(err)
	}
	state := newModel()
	state.folderVisible = true
	state.folderWatcher = watcher
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	state.folderWatching[root] = info
	if err := os.WriteFile(filepath.Join(root, "changed.txt"), []byte("change"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("folder watcher did not receive the filesystem event")
	}

	assertUIStopReturns(t, func() { state.command("Folder as Workspace") }, release)
	if state.folderVisible || state.folderWatcher != nil || len(state.folderWatching) != 0 {
		t.Fatal("hiding the dock retained the old folder watch")
	}
	state.command("Folder as Workspace")
	state.ensureFolderWatch(root)
	if state.folderWatcher == nil || state.folderWatcher == watcher || state.folderWatching[root] == nil {
		t.Fatal("reopened dock failed to attach a fresh folder watch")
	}
	fresh := state.folderWatcher
	state.stopFolderWatching()
	release()
	if err := watcher.Close(); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Close(); err != nil {
		t.Fatal(err)
	}
}
