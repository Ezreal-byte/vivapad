package main

import (
	"context"
	"testing"
	"time"

	"vivapad/internal/document"
	"vivapad/internal/largefile"
)

func TestCancelLargeSearchReturnsWithoutWaitingForScanner(t *testing.T) {
	state := newModel()
	_, cancel := context.WithCancel(context.Background())
	job := &largeSearchJob{cancel: cancel, reply: make(chan largeSearchReply, 1)}
	state.largeSearch = job
	state.notice = "Searching large file..."
	done := make(chan struct{})
	go func() {
		state.cancelLargeSearch()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		job.reply <- largeSearchReply{}
		<-done
		t.Fatal("cancel waited for the scanner on the UI path")
	}
	if state.largeSearch != nil || state.notice != "" {
		t.Fatalf("canceled search retained job or progress: job=%v notice=%q", state.largeSearch, state.notice)
	}
}

func TestLargeSearchStaleReplyClearsProgressAfterTabSwitch(t *testing.T) {
	state := newModel()
	first := state.space.Current()
	state.space.NewDocument()
	second := state.space.Current()
	state.query.Insert("needle")
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	job := &largeSearchJob{
		doc: first, query: "needle", options: document.SearchOptions{}, cancel: cancel,
		reply: make(chan largeSearchReply, 1),
	}
	job.reply <- largeSearchReply{hit: largefile.Match{Line: 1}, found: true}
	state.largeSearch = job
	state.notice = "Searching large file..."
	state.consumeLargeSearch()
	if state.space.Current() != second || state.largeSearch != nil || state.notice != "" {
		t.Fatalf("stale reply leaked into current tab: job=%v notice=%q", state.largeSearch, state.notice)
	}
}
