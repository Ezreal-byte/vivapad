package main

import (
	"strings"
	"testing"

	"vivapad/internal/searchfiles"
)

func TestTruncatedFindHeadingKeepsLimitVisibleWithLongQuery(t *testing.T) {
	state, driver := startDriver(t)
	state.chineseUI = true
	state.resultQuery = strings.Repeat("long-pattern-", 20)
	state.resultDocument = state.space.Current()
	state.replaceFileResults(searchfiles.Result{Truncated: true, Matches: make([]searchfiles.Match, 2000)})
	state.resultsOpen = true
	if err := driver.Resize(640, 400); err != nil {
		t.Fatal(err)
	}
	for _, label := range driver.Snapshot().Labels {
		if strings.Contains(label.Value, "仅显示前 2000 条") {
			return
		}
	}
	t.Fatal("long query hid the truncated result limit")
}
