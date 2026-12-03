package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
)

func TestLargeWholeSelectionCrashRecovery(t *testing.T) {
	const original = "first猫\r\nsecond🙂\r\n"
	if root := os.Getenv("VIVAPAD_SELECTION_CRASH_ROOT"); root != "" {
		document.LargeFileThreshold = 1
		state := newStartupModel([]string{filepath.Join(root, "base.txt")}, filepath.Join(root, "config", "session.json"))
		doc := state.space.Current()
		if err := doc.LargeFile().WaitInitialIndex(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := state.enableOverlayJournal(doc); err != nil {
			t.Fatal(err)
		}
		driver, err := app.NewDriver(newConfig(state), nil)
		if err != nil {
			t.Fatal(err)
		}
		clickID(t, driver, editorID)
		if _, err = driver.ShortcutChord(primary(), 'a'); err != nil {
			t.Fatal(err)
		}
		action := os.Getenv("VIVAPAD_SELECTION_CRASH_ACTION")
		if strings.HasPrefix(action, "typing") {
			err = driver.Type("X")
		} else {
			err = driver.Key(gfx.KeyDelete, 0)
		}
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(action, "undo") {
			state.command("Undo")
		}
		inputEmptyEditor(t, doc)
		if err = state.overlayJournals[doc].flush(context.Background()); err != nil {
			t.Fatal(err)
		}
		// Exit without cleanup: a fresh process must reconstruct only from the journal.
		os.Exit(0)
	}
	for _, action := range []string{"typing", "delete", "typing undo", "delete undo"} {
		t.Run(action, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "base.txt"), []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			child := exec.Command(os.Args[0], "-test.run=^TestLargeWholeSelectionCrashRecovery$")
			child.Env = append(os.Environ(), "VIVAPAD_SELECTION_CRASH_ROOT="+root, "VIVAPAD_SELECTION_CRASH_ACTION="+action)
			if output, err := child.CombinedOutput(); err != nil {
				t.Fatalf("crash child: %v\n%s", err, output)
			}
			state := newStartupModel(nil, filepath.Join(root, "config", "session.json"))
			defer state.shutdownOverlayJournals()
			if len(state.largeRecovery) != 1 {
				t.Fatalf("candidates %d: %s", len(state.largeRecovery), state.notice)
			}
			state.acceptLargeRecovery()
			doc := state.space.Current()
			defer doc.Close()
			want := ""
			if strings.HasPrefix(action, "typing") {
				want = "X"
			}
			if strings.HasSuffix(action, "undo") {
				want = original
			}
			if !doc.OverlayEditing() || string(overlayBytes(t, doc)) != want {
				t.Fatalf("recovered %q want %q: %s", overlayBytes(t, doc), want, state.notice)
			}
			if strings.HasSuffix(action, "undo") {
				state.historyLarge(doc, true)
			} else {
				state.historyLarge(doc, false)
			}
			inverse := original
			if strings.HasSuffix(action, "undo") {
				inverse = ""
				if strings.HasPrefix(action, "typing") {
					inverse = "X"
				}
			}
			if string(overlayBytes(t, doc)) != inverse {
				t.Fatal("recovered history differs")
			}
			inputEmptyEditor(t, doc)
		})
	}
}
