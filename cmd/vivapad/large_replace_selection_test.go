package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"vivapad/internal/largefile"
)

func TestLargeReplaceOneRejectsManualSelectionAfterSearch(t *testing.T) {
	state, path := largeReplaceFixture(t)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	state.query.Insert("alpha")
	state.replacement.Insert("omega")
	clickID(t, driver, searchID)
	clickID(t, driver, findNextID)
	doc := state.space.Current()
	waitMonitorState(t, driver, func() bool { return state.largeView(doc, 0).selectedText() == "alpha" })
	view := state.largeView(doc, 0)
	other := strings.Index(view.value, "beta")
	if other < 0 {
		t.Fatal("missing alternate selection")
	}
	view.anchor, view.caret = other, other+len("beta")
	clickID(t, driver, replaceID)
	if state.largeReplaceConfirmOpen {
		t.Fatal("Replace offered to write the stale search hit instead of the selected text")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != strings.Repeat("alpha beta\r\n", 24) {
		t.Fatalf("manual selection changed disk: %q, %v", data, err)
	}
}

func TestLargeReplaceOneRejectsPartiallyVisibleLongMatch(t *testing.T) {
	state, originalPath := largeReplaceFixture(t)
	path := filepath.Join(filepath.Dir(originalPath), "long-match.log")
	contents := strings.Repeat("x", largefile.MaxLineBytes*4) + "\n"
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	if !state.openDocumentPaths([]string{path}) {
		t.Fatal(state.notice)
	}
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	state.query.Insert("x+")
	state.replacement.Insert("changed")
	state.searchOptions.Regex = true
	doc := state.space.Current()
	state.find(false)
	waitMonitorState(t, driver, func() bool { return state.largeView(doc, 0).hit.Line != 0 })
	view := state.largeView(doc, 0)
	if view.selectedText() == "" || view.hit.End <= view.lines[0].DisplayOffset+int64(len(view.lines[0].Text)) {
		t.Fatal("fixture did not select a clipped match")
	}
	state.prepareLargeReplace(true)
	if state.largeReplaceConfirmOpen || !strings.Contains(state.notice, "visible segment") {
		t.Fatalf("clipped match offered hidden disk write: confirm=%t notice=%q", state.largeReplaceConfirmOpen, state.notice)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != contents {
		t.Fatalf("source changed after refused replacement: %v", err)
	}
}

func TestLargeReplaceConfirmationShowsRisksInBothLanguages(t *testing.T) {
	state, _ := largeReplaceFixture(t)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	state.query.Insert("alpha")
	state.replacement.Insert("omega")
	clickID(t, driver, searchID)
	clickID(t, driver, replaceAllID)
	for _, language := range []struct {
		chinese bool
		wants   []string
	}{
		{false, []string{"Large-file search/replacement matches within a line only", "File ACLs and extended attributes may be lost.", "Hard links and special permission bits may be lost."}},
		{true, []string{"大文件查找和替换仅匹配同一行内的内容", "文件 ACL 和扩展属性可能丢失。", "硬链接关系和特殊权限位可能丢失。"}},
	} {
		state.chineseUI = language.chinese
		if err := driver.Resize(640, 400); err != nil {
			t.Fatal(err)
		}
		state.invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		for _, want := range language.wants {
			found := false
			for _, label := range driver.Snapshot().Texts {
				found = found || strings.Contains(label.Value, want)
			}
			if !found {
				t.Fatalf("confirmation omitted risk %q", want)
			}
		}
		if problems := headless.CheckLayout(driver.Snapshot()); len(problems) != 0 {
			t.Fatalf("confirmation layout at 640x400: %+v", problems)
		}
	}
}
