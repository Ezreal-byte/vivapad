package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
	"vivapad/internal/largefile"
)

func selectionClipboard(t *testing.T, initial string) *string {
	t.Helper()
	clip := initial
	read, write := largeClipboardRead, largeClipboardWrite
	largeClipboardRead = func() (string, error) { return clip, nil }
	largeClipboardWrite = func(s string) error { clip = s; return nil }
	t.Cleanup(func() { largeClipboardRead, largeClipboardWrite = read, write })
	return &clip
}

// Waiting on a worker completion is deterministic; no short timeout or sleep.
func finishSelectionCopy(t *testing.T, state *model, driver *app.Driver) {
	t.Helper()
	if job := state.largeCopy; job != nil {
		<-job.done
		state.consumeLargeCopy()
	}
	pumpInput(t, state, driver)
}

func assertSelectionContent(t *testing.T, state *model, doc *document.Document, want string) {
	t.Helper()
	if got := string(overlayBytes(t, doc)); got != want {
		t.Fatalf("content %q want %q: %s", got, want, state.notice)
	}
	if state.largeView(doc, 0).selectAll {
		t.Fatal("selection survived edit")
	}
	inputEmptyEditor(t, doc)
}

func TestLargeWholeSelectionDriverEdits(t *testing.T) {
	for _, eol := range []string{"\n", "\r\n"} {
		for _, action := range []string{"typing", "delete", "backspace", "paste", "native paste", "cut", "enter", "tab"} {
			t.Run(fmt.Sprintf("%q/%s", eol, action), func(t *testing.T) {
				initial := strings.Repeat("猫🙂 first"+eol+"second"+eol, 200)
				state, driver, doc := largeInputFixture(t, initial, false)
				clip := selectionClipboard(t, "p\r\nq\rr\n猫")
				if _, err := driver.ShortcutChord(primary(), 'a'); err != nil {
					t.Fatal(err)
				}
				view := state.largeView(doc, 0)
				if !view.selectAll || state.notice != state.largeSelectionNotice(doc) || len(view.value) >= len(initial) {
					t.Fatalf("not entire document selected: %s", state.notice)
				}
				textState := state.largeTextState(doc, 0)
				if textState.Selection.Start != 0 || textState.Selection.End == 0 {
					t.Fatal("native selection not highlighted")
				}
				var err error
				want := ""
				switch action {
				case "typing":
					err = driver.Type("X")
					want = "X"
				case "delete":
					err = driver.Key(gfx.KeyDelete, 0)
				case "backspace":
					err = driver.Key(gfx.KeyBackspace, 0)
				case "paste":
					state.command("Paste")
					want = "p" + eol + "q" + eol + "r" + eol + "猫"
				case "native paste":
					driver.SetClipboard(*clip)
					_, err = driver.ShortcutChord(primary(), 'v')
					want = "p" + eol + "q" + eol + "r" + eol + "猫"
				case "cut":
					err = driver.Chord(primary(), "x")
					finishSelectionCopy(t, state, driver)
					if *clip != initial {
						t.Fatal("cut clipboard differs from physical bytes")
					}
				case "enter":
					err = driver.Key(gfx.KeyEnter, 0)
					want = eol
				case "tab":
					err = driver.Key(gfx.KeyTab, 0)
					want = "\t"
				}
				if err != nil {
					t.Fatal(err)
				}
				pumpInput(t, state, driver)
				assertSelectionContent(t, state, doc, want)
				_, _, off := view.position()
				if off != int64(len(want)) {
					t.Fatalf("caret %d want %d", off, len(want))
				}
				if doc.Overlay().EditCount() != 1 {
					t.Fatal("whole replacement was not one undo step")
				}
				state.command("Undo")
				assertSelectionContent(t, state, doc, initial)
				state.command("Redo")
				assertSelectionContent(t, state, doc, want)
				inputEmptyEditor(t, doc)
			})
		}
	}
}

func readonlySelectionFixture(t *testing.T, initial string) (*model, *app.Driver, *document.Document) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "readonly.log")
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := document.OpenLarge(path)
	if err != nil {
		t.Fatal(err)
	}
	state := newModel()
	if err = state.space.AddOpened(doc); err != nil {
		t.Fatal(err)
	}
	state.activateOpenedDocument(doc)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { driver.Close(); doc.Close() })
	if err = doc.LargeFile().WaitInitialIndex(context.Background()); err != nil {
		t.Fatal(err)
	}
	pumpInput(t, state, driver)
	clickID(t, driver, editorID)
	return state, driver, doc
}

func TestLargeWholeSelectionReadOnly(t *testing.T) {
	for _, eol := range []string{"\n", "\r\n"} {
		t.Run(fmt.Sprintf("%q", eol), func(t *testing.T) {
			initial := strings.Repeat("猫🙂 first"+eol, 200)
			state, driver, doc := readonlySelectionFixture(t, initial)
			clip := selectionClipboard(t, "unchanged")
			for _, lang := range []string{"en", "zh-CN"} {
				state.language = lang
				state.resolveInterfaceLanguage()
				state.command("Select All")
				if !state.largeView(doc, 0).selectAll || state.notice != state.largeSelectionNotice(doc) {
					t.Fatal("read-only select all")
				}
				if !strings.Contains(state.largeStatus(doc), state.notice) {
					t.Fatal("status does not disclose whole selection")
				}
				state.command("Copy")
				finishSelectionCopy(t, state, driver)
				if *clip != initial {
					t.Fatal("read-only copy differs")
				}
				for _, action := range []string{"Cut", "Delete", "typing"} {
					state.command("Select All")
					if action == "typing" {
						if err := driver.Key(gfx.KeyEnter, 0); err != nil {
							t.Fatal(err)
						}
						state.largeTextInput(doc, 0).OnEvent(app.TextEvent{Kind: app.TextInsert, Text: "X"})
					} else {
						state.command(action)
					}
					if !strings.Contains(state.notice, state.tr("enable large-file editing first", "请先启用大文件编辑")) {
						t.Fatalf("gate %s: %s", action, state.notice)
					}
					if doc.OverlayEditing() || !state.largeView(doc, 0).selectAll {
						t.Fatal("read-only mutation accepted")
					}
				}
			}
			inputEmptyEditor(t, doc)
		})
	}
}

func TestLargeWholeSelectionNavigationLifecycle(t *testing.T) {
	state, driver, doc := largeInputFixture(t, strings.Repeat("line\n", 1000), false)
	state.command("Select All")
	view := state.largeView(doc, 0)
	state.scrollLarge(0, doc, gfx.ScrollEvent{DeltaY: 200, Precise: true})
	pumpInput(t, state, driver)
	if !view.selectAll || view.top == 1 {
		t.Fatal("scroll lost selection")
	}
	state.jumpLarge(doc, 500, largefile.Match{})
	pumpInput(t, state, driver)
	a, b := view.selection()
	if !view.selectAll || a != 0 || b != len(view.value) {
		t.Fatal("jump lost highlight")
	}
	for _, key := range []gfx.Key{gfx.KeyLeft, gfx.KeyUp, gfx.KeyHome, gfx.KeyPageUp, gfx.KeyRight, gfx.KeyDown, gfx.KeyEnd, gfx.KeyPageDown, gfx.KeyEscape} {
		state.command("Select All")
		if err := driver.Key(key, 0); err != nil {
			t.Fatal(err)
		}
		if view.selectAll {
			t.Fatalf("key %v did not exit", key)
		}
		_, _, off := view.position()
		switch key {
		case gfx.KeyLeft, gfx.KeyUp, gfx.KeyHome, gfx.KeyPageUp:
			if off != 0 {
				t.Fatalf("key %v offset %d", key, off)
			}
		case gfx.KeyRight, gfx.KeyDown, gfx.KeyEnd, gfx.KeyPageDown:
			if off != doc.Overlay().Len() {
				t.Fatalf("key %v offset %d", key, off)
			}
		}
	}
	state.command("Select All")
	clickID(t, driver, editorID)
	if view.selectAll {
		t.Fatal("click did not exit")
	}
	state.command("Select All")
	other := state.space.NewDocument()
	state.activateOpenedDocument(other)
	if view.selectAll {
		t.Fatal("tab switch retained selection")
	}
	state.space.Select(state.documentIndex(doc))
	state.activateOpenedDocument(doc)
	if view.selectAll {
		t.Fatal("selection leaked on return")
	}
	state.command("Select All")
	state.closeTab(state.documentIndex(doc))
	if _, ok := state.largeViews[doc]; ok {
		t.Fatal("closed view retained")
	}
	inputEmptyEditor(t, doc)
	inputEmptyEditor(t, other)
}

func TestLargeWholeSelectionCopyLimitAndFailure(t *testing.T) {
	state, driver, doc := largeInputFixture(t, "first\r\n猫\r\n", false)
	clip := selectionClipboard(t, "unchanged")
	limit := largeCopyLimit
	largeCopyLimit = 2
	t.Cleanup(func() { largeCopyLimit = limit })
	for _, command := range []string{"Copy", "Cut"} {
		state.command("Select All")
		state.command(command)
		if state.largeCopy != nil || *clip != "unchanged" || !strings.Contains(state.notice, "128 MiB") {
			t.Fatal("oversize copy accepted")
		}
		if string(overlayBytes(t, doc)) != "first\r\n猫\r\n" {
			t.Fatal("failed cut deleted document")
		}
	}
	largeCopyLimit = limit
	largeClipboardWrite = func(string) error { return errors.New("clipboard unavailable") }
	state.command("Cut")
	finishSelectionCopy(t, state, driver)
	if string(overlayBytes(t, doc)) != "first\r\n猫\r\n" || state.notice != "clipboard unavailable" {
		t.Fatal("clipboard failure deleted document")
	}
	inputEmptyEditor(t, doc)
}

func TestLargeWholeSelectionCopySynchronization(t *testing.T) {
	for _, action := range []string{"edit", "undo edit", "escape", "switch", "close", "input gate", "duplicate"} {
		t.Run(action, func(t *testing.T) {
			state, driver, doc := largeInputFixture(t, "first\nsecond\n", false)
			clip := selectionClipboard(t, "unchanged")
			read := largeCopyReadAt
			entered, release := make(chan struct{}), make(chan struct{})
			largeCopyReadAt = func(ctx context.Context, source io.ReaderAt, p []byte, off int64) (int, error) {
				close(entered)
				select {
				case <-release:
				case <-ctx.Done():
					return 0, ctx.Err()
				}
				return read(ctx, source, p, off)
			}
			t.Cleanup(func() { largeCopyReadAt = read })
			state.command("Select All")
			state.command("Cut")
			job := state.largeCopy
			<-entered
			switch action {
			case "edit", "undo edit":
				if err := doc.Overlay().Insert(0, []byte("X")); err != nil {
					t.Fatal(err)
				}
				if action == "undo edit" {
					doc.Overlay().Undo()
				}
			case "escape":
				if err := driver.Key(gfx.KeyEscape, 0); err != nil {
					t.Fatal(err)
				}
			case "switch":
				other := state.space.NewDocument()
				state.activateOpenedDocument(other)
				inputEmptyEditor(t, other)
			case "close":
				state.closeTab(state.documentIndex(doc))
			case "input gate":
				state.readOnly[doc] = true
			case "duplicate":
				state.command("Copy")
				state.command("Cut")
				if state.largeCopy != job {
					t.Fatal("duplicate worker")
				}
			}
			close(release)
			<-job.done
			state.consumeLargeCopy()
			if action == "duplicate" {
				if *clip != "first\nsecond\n" || doc.Overlay().Len() != 0 {
					t.Fatal("copy/cut did not complete")
				}
			} else {
				if *clip != "unchanged" {
					t.Fatal("stale/canceled copy changed clipboard")
				}
				if action != "close" && doc.Overlay().Len() == 0 {
					t.Fatal("failed cut deleted")
				}
				if (action == "edit" || action == "undo edit") && state.notice != state.tr("Document changed; please retry", "文档已变化，请重试") {
					t.Fatalf("change notice: %s", state.notice)
				}
			}
			inputEmptyEditor(t, doc)
		})
	}
}

func TestLargeWholeSelectionRealScaleCut(t *testing.T) {
	// 80 MiB built in 1 MiB writes. The clipboard seam keeps only size and hash.
	root := t.TempDir()
	path := filepath.Join(root, "80MiB.log")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	chunk := strings.Repeat("123456789abcdef\n", 1<<16)
	expected := sha256.New()
	for range 80 {
		if _, err = io.WriteString(file, chunk); err != nil {
			file.Close()
			t.Fatal(err)
		}
		io.WriteString(expected, chunk)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	chunk = ""
	doc, err := document.OpenLarge(path)
	if err != nil {
		t.Fatal(err)
	}
	state := newModel()
	if err = state.space.AddOpened(doc); err != nil {
		t.Fatal(err)
	}
	state.activateOpenedDocument(doc)
	if err = doc.LargeFile().WaitInitialIndex(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err = doc.EnableOverlayEdit(); err != nil {
		t.Fatal(err)
	}
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { driver.Close(); doc.Close() })
	clipLen := 0
	var clipHash [32]byte
	write := largeClipboardWrite
	largeClipboardWrite = func(s string) error {
		clipLen = len(s)
		hash := sha256.New()
		var block [1 << 20]byte
		for off := 0; off < len(s); {
			n := copy(block[:], s[off:min(off+len(block), len(s))])
			hash.Write(block[:n])
			off += n
		}
		copy(clipHash[:], hash.Sum(nil))
		return nil
	}
	t.Cleanup(func() { largeClipboardWrite = write })
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	state.command("Select All")
	state.command("Cut")
	finishSelectionCopy(t, state, driver)
	if clipLen != 80<<20 || fmt.Sprintf("%x", clipHash) != fmt.Sprintf("%x", expected.Sum(nil)) || doc.Overlay().Len() != 0 {
		t.Fatal("real-scale cut differs")
	}
	state.command("Undo")
	hash := sha256.New()
	buf := make([]byte, 1<<20)
	for off := int64(0); off < doc.Overlay().Len(); off += int64(len(buf)) {
		n, err := doc.Overlay().ReadAt(buf, off)
		if err != nil {
			t.Fatal(err)
		}
		hash.Write(buf[:n])
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != fmt.Sprintf("%x", expected.Sum(nil)) {
		t.Fatal("real-scale undo differs")
	}
	runtime.ReadMemStats(&after)
	allocated := after.TotalAlloc - before.TotalAlloc
	// Baseline on macOS/arm64: 92,220,880 bytes (87.95 MiB). Allow twice
	// that rounded to MiB for runner/allocator differences, without a time gate.
	const allocationLimit = 176 << 20
	t.Logf("80 MiB cut + undo + streamed hash: TotalAlloc=%d bytes (%.2f MiB), limit=%d", allocated, float64(allocated)/(1<<20), allocationLimit)
	if allocated > allocationLimit {
		t.Fatalf("allocation exceeded bound: %d", allocated)
	}
	inputEmptyEditor(t, doc)
}

func TestLargeWholeSelectionValidationAndLongPaste(t *testing.T) {
	state, driver, doc := largeInputFixture(t, "base\r\nsecond\r\n", false)
	clip := selectionClipboard(t, "")
	for _, bad := range []string{string([]byte{0xff}), strings.Repeat("x", largeInputLimit+1)} {
		state.command("Select All")
		*clip = bad
		state.command("Paste")
		if !state.largeView(doc, 0).selectAll || doc.Overlay().EditCount() != 0 || state.notice == state.largeSelectionNotice(doc) {
			t.Fatal("invalid paste mutated selection/content")
		}
	}
	state.command("Select All")
	state.insertLarge(doc, "\x01\x7f", false)
	if !state.largeView(doc, 0).selectAll || doc.Overlay().EditCount() != 0 {
		t.Fatal("filtered typing deleted selection")
	}
	*clip = strings.Repeat("猫🙂", 1000)
	state.command("Paste")
	pumpInput(t, state, driver)
	assertSelectionContent(t, state, doc, *clip)
	_, column, off := state.largeView(doc, 0).position()
	if off != int64(len(*clip)) || column != 2001 {
		t.Fatalf("long paste caret %d:%d", column, off)
	}
	state.command("Select All")
	state.command("Delete")
	assertSelectionContent(t, state, doc, "")
	state.command("Undo")
	assertSelectionContent(t, state, doc, *clip)
	inputEmptyEditor(t, doc)
}

func TestLargeWholeSelectionCopyReadFailure(t *testing.T) {
	state, driver, doc := largeInputFixture(t, "base\nsecond\n", false)
	clip := selectionClipboard(t, "unchanged")
	read := largeCopyReadAt
	largeCopyReadAt = func(context.Context, io.ReaderAt, []byte, int64) (int, error) { return 0, io.ErrUnexpectedEOF }
	t.Cleanup(func() { largeCopyReadAt = read })
	state.command("Select All")
	state.command("Cut")
	finishSelectionCopy(t, state, driver)
	if *clip != "unchanged" || string(overlayBytes(t, doc)) != "base\nsecond\n" || state.notice != io.ErrUnexpectedEOF.Error() {
		t.Fatal("read failure changed clipboard/document")
	}
	inputEmptyEditor(t, doc)
}

func TestLargeWholeSelectionClippedEndNavigation(t *testing.T) {
	initial := strings.Repeat("猫🙂", 2000)
	for _, readonly := range []bool{false, true} {
		t.Run(fmt.Sprint(readonly), func(t *testing.T) {
			var state *model
			var driver *app.Driver
			var doc *document.Document
			if readonly {
				state, driver, doc = readonlySelectionFixture(t, initial)
			} else {
				state, driver, doc = largeInputFixture(t, initial, false)
			}
			state.command("Select All")
			if err := driver.Key(gfx.KeyRight, 0); err != nil {
				t.Fatal(err)
			}
			view := state.largeView(doc, 0)
			_, _, off := view.position()
			if off != int64(len(initial)) {
				t.Fatalf("collapsed caret %d want EOF %d", off, len(initial))
			}
			if job := state.largeEnd; job != nil {
				reply := <-job.reply
				job.reply <- reply
				state.consumeLargeEnd()
				pumpInput(t, state, driver)
			}
			_, column, off := view.position()
			if column != 4001 || off != int64(len(initial)) {
				t.Fatalf("settled caret %d:%d", column, off)
			}
			inputEmptyEditor(t, doc)
		})
	}
}

func TestLargeWholeSelectionEmptyDelete(t *testing.T) {
	state, driver, doc := largeInputFixture(t, "", false)
	state.command("Select All")
	if err := driver.Key(gfx.KeyDelete, 0); err != nil {
		t.Fatal(err)
	}
	assertSelectionContent(t, state, doc, "")
	if doc.Overlay().EditCount() != 0 {
		t.Fatal("empty delete created history")
	}
	inputEmptyEditor(t, doc)
}

func TestLargeWholeSelectionCopyChunkBound(t *testing.T) {
	initial := strings.Repeat("line猫\r\n", 300000)
	state, driver, doc := largeInputFixture(t, initial, false)
	clip := selectionClipboard(t, "unchanged")
	read := largeCopyReadAt
	var next int64
	calls := 0
	largeCopyReadAt = func(ctx context.Context, source io.ReaderAt, p []byte, off int64) (int, error) {
		if len(p) > 1<<20 || off != next {
			return 0, errors.New("copy read exceeded chunk bound or skipped bytes")
		}
		n, err := read(ctx, source, p, off)
		next += int64(n)
		calls++
		return n, err
	}
	t.Cleanup(func() { largeCopyReadAt = read })
	if err := driver.Chord(primary(), "a"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Chord(primary(), "c"); err != nil {
		t.Fatal(err)
	}
	finishSelectionCopy(t, state, driver)
	if calls != 3 || next != int64(len(initial)) || *clip != initial {
		t.Fatalf("chunked copy calls=%d bytes=%d: %s", calls, next, state.notice)
	}
	inputEmptyEditor(t, doc)
}

func TestLargeWholeSelectionTabRoutes(t *testing.T) {
	for _, route := range []string{"view menu", "cycle", "numbered", "split click", "document list"} {
		t.Run(route, func(t *testing.T) {
			state, driver, doc := largeInputFixture(t, "first\nsecond\n", false)
			other := state.space.NewDocument()
			other.Name = "other-selection.txt"
			state.space.Select(state.documentIndex(doc))
			state.activateOpenedDocument(doc)
			if route == "split click" {
				peer := state.space.NewDocument()
				state.paneOwner[peer] = 1
				state.space.Select(state.documentIndex(doc))
				state.showInActivePane(doc)
				state.toggleSplit()
				state.activatePane(0)
				t.Cleanup(func() { inputEmptyEditor(t, peer) })
			}
			pumpInput(t, state, driver)
			state.command("Select All")
			switch route {
			case "view menu":
				state.selectViewTab(1)
			case "cycle":
				state.cycleTabs(false)
			case "numbered":
				if err := driver.Chord(primary(), "2"); err != nil {
					t.Fatal(err)
				}
			case "split click":
				found := false
				for _, hit := range driver.Snapshot().Hits {
					if hit.ID.Scope() == leftTabScope && hit.Label == other.Name {
						clickID(t, driver, hit.ID)
						found = true
						break
					}
				}
				if !found {
					t.Fatal("split tab missing")
				}
			case "document list":
				state.documentListVisible = true
				pumpInput(t, state, driver)
				found := false
				for _, hit := range driver.Snapshot().Hits {
					if hit.Label == "Open "+other.Name {
						clickID(t, driver, hit.ID)
						found = true
						break
					}
				}
				if !found {
					t.Fatal("document list entry missing")
				}
			}
			pumpInput(t, state, driver)
			if state.space.Current() != other || state.largeView(doc, 0).selectAll {
				t.Fatalf("route %s retained old selection/current document", route)
			}
			state.space.Select(state.documentIndex(doc))
			state.activateOpenedDocument(doc)
			pumpInput(t, state, driver)
			if state.largeView(doc, 0).selectAll {
				t.Fatal("selection reappeared after returning")
			}
			inputEmptyEditor(t, doc)
			inputEmptyEditor(t, other)
		})
	}
}
