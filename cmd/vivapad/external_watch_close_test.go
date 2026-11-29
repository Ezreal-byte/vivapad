package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"vivapad/internal/document"
)

func blockedExternalWatcher(t *testing.T) (*externalWatcher, chan struct{}) {
	t.Helper()
	source, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	return &externalWatcher{source: source, done: done, dirs: make(map[string]int), paths: make(map[string]int), ready: make(map[string]bool)}, done
}

func TestExternalWatchReleaseKeepsReusableWatcherOffClosePath(t *testing.T) {
	state := newModel()
	path := filepath.Join(t.TempDir(), "watched.txt")
	if err := os.WriteFile(path, []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	watcher, backendDone := blockedExternalWatcher(t)
	dir := watchKey(filepath.Dir(path))
	watcher.dirs[dir], watcher.paths[watchKey(path)] = 1, 1
	state.externalWatcher = watcher
	state.externalBindings = map[*document.Document]externalBinding{doc: {path: path}}
	finished := make(chan struct{})
	go func() {
		state.releaseExternalWatch(doc)
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(500 * time.Millisecond):
		close(backendDone)
		<-finished
		t.Fatal("releasing last watched tab waited for fsnotify Close")
	}
	if state.externalWatcher != watcher || len(watcher.dirs) != 0 || len(state.externalBindings) != 0 {
		t.Fatalf("idle watcher was not retained: current=%p want=%p dirs=%v bindings=%v", state.externalWatcher, watcher, watcher.dirs, state.externalBindings)
	}
	close(backendDone)
	watcher.close()
}

func TestExternalWatchTeardownDoesNotWaitForBackendClose(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows watcher teardown must not block the UI")
	}
	state := newModel()
	watcher, backendDone := blockedExternalWatcher(t)
	state.externalWatcher = watcher
	finished := make(chan struct{})
	go func() {
		newConfig(state).OnClosed()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(500 * time.Millisecond):
		close(backendDone)
		<-finished
		t.Fatal("closing the window waited for fsnotify Close")
	}
	if state.externalWatcher != nil {
		t.Fatal("closed model kept a watcher reference")
	}
	close(backendDone)
}

func TestUnixExternalWatchTeardownFinishesBeforeWindowClose(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows watcher teardown is asynchronous")
	}
	state := newModel()
	watcher, backendDone := blockedExternalWatcher(t)
	state.externalWatcher = watcher
	finished := make(chan struct{})
	go func() {
		newConfig(state).OnClosed()
		close(finished)
	}()
	select {
	case _, ok := <-watcher.source.Events:
		if ok {
			close(backendDone)
			<-finished
			t.Fatal("unexpected filesystem event")
		}
	case <-time.After(time.Second):
		close(backendDone)
		<-finished
		t.Fatal("watcher shutdown did not start")
	}
	select {
	case <-finished:
		close(backendDone)
		t.Fatal("window closed before its external watcher stopped")
	default:
	}
	close(backendDone)
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("window did not close after the watcher stopped")
	}
}

func TestExternalWatchReusesIdleWatcherForNewFile(t *testing.T) {
	root := t.TempDir()
	firstDir, secondDir := filepath.Join(root, "first"), filepath.Join(root, "second")
	for _, dir := range []string{firstDir, secondDir} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	first, second := filepath.Join(firstDir, "one.txt"), filepath.Join(secondDir, "two.txt")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("before"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	state, driver := m5Driver(t, first)
	t.Cleanup(func() {
		for doc := range state.externalBindings {
			state.releaseExternalWatch(doc)
		}
	})
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	watcher := state.externalWatcher
	if watcher == nil || len(watcher.dirs) != 1 {
		t.Fatal("first file was not watched")
	}
	state.command("Close")
	if state.externalWatcher != watcher || len(watcher.dirs) != 0 {
		t.Fatal("closing the last file did not retain an idle watcher")
	}
	if !state.openDocumentPaths([]string{second}) {
		t.Fatal(state.notice)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	if state.externalWatcher != watcher || len(watcher.dirs) != 1 || state.externalBindings[doc].path != doc.Path {
		t.Fatalf("new file was not bound to the same watcher: current=%p want=%p dirs=%v binding=%+v", state.externalWatcher, watcher, watcher.dirs, state.externalBindings[doc])
	}
	if err := os.WriteFile(second, []byte("after"), 0600); err != nil {
		t.Fatal(err)
	}
	waitM5ExternalChange(t, state, driver)
	if state.externalChanges[doc] == "" || doc.Editor.String() != "before" {
		t.Fatal("reused watcher missed the external change or discarded the buffer")
	}
	state.command("Close")
}
