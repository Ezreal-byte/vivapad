package main

import (
	"context"
	"testing"

	"github.com/vivaui/viva/app"
)

func TestEditingLargeSearchQueryCancelsOldJobAndNotice(t *testing.T) {
	state, _ := largeReplaceFixture(t)
	driver, err := app.NewDriver(newConfig(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	clickID(t, driver, searchID)
	clickID(t, driver, queryID)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	state.largeSearch = &largeSearchJob{doc: state.space.Current(), cancel: cancel, reply: make(chan largeSearchReply, 1)}
	view := state.largeView(state.space.Current(), 0)
	view.hit.Line = 1
	state.notice = "Searching large file..."
	if err := driver.Type("a"); err != nil {
		t.Fatal(err)
	}
	if state.largeSearch != nil || ctx.Err() != context.Canceled || state.notice != "" || view.hit.Line != 0 {
		t.Fatalf("old search survived query edit: job=%v err=%v notice=%q hit=%+v", state.largeSearch, ctx.Err(), state.notice, view.hit)
	}
	state.setLargeSearchNotice(state.space.Current(), "Text not found")
	if err := driver.Type("b"); err != nil {
		t.Fatal(err)
	}
	if state.notice != "" || state.largeNoticeDoc != nil {
		t.Fatalf("old search result survived query edit: %q, doc=%v", state.notice, state.largeNoticeDoc)
	}
}
