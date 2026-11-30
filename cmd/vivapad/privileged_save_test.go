package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"vivapad/internal/privilegedsave"
)

func TestProtectedFileSaveAuthorizesOnceAndKeepsDraftOnCancel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ACL authorization is covered by native runner")
	}
	root := t.TempDir()
	path := filepath.Join(root, "hosts")
	if err := os.WriteFile(path, []byte("before"), 0644); err != nil {
		t.Fatal(err)
	}
	state := newModelWithFiles([]string{path})
	doc := state.space.Current()
	doc.Editor.Insert("draft ")
	if err := os.Chmod(root, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0700) })
	calls := 0
	state.authorizeSave = func(target string, before, after []byte) error {
		calls++
		if string(before) != "before" || string(after) != "draft before" || target != doc.Path {
			t.Fatalf("unexpected authorization: %q %q %q", target, before, after)
		}
		if calls == 1 {
			return privilegedsave.ErrCanceled
		}
		if err := os.Chmod(root, 0700); err != nil {
			return err
		}
		return os.WriteFile(target, after, 0644)
	}
	if state.save(0, false) || calls != 1 || !doc.Dirty() || !strings.Contains(state.notice, "unsaved") {
		t.Fatalf("canceled authorization: calls=%d dirty=%v notice=%q", calls, doc.Dirty(), state.notice)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "before" {
		t.Fatalf("cancel changed disk: %q %v", data, err)
	}
	if !state.save(0, false) || calls != 2 || doc.Dirty() {
		t.Fatalf("authorized save: calls=%d dirty=%v notice=%q", calls, doc.Dirty(), state.notice)
	}
}
