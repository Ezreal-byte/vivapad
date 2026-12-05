package main

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/text"
	"vivapad/internal/logfilter"
)

func TestLogWorkbenchStatusDeltaAndJSONLDrawer(t *testing.T) {
	state, driver := startDriver(t)
	state.chineseUI = true
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	doc.Name = "service.jsonl"
	raw := strings.Join([]string{
		`2026-12-05T07:10:00.100Z INFO {"service":"auth","latencyMs":12,"ok":true}`,
		`2026-12-05T07:10:01.350Z ERROR {"service":"billing","traceId":"tr-99","code":502}`,
	}, "\n")
	doc.Editor.Insert(raw)
	doc.Editor.SetSelection(text.Range{Start: 0, End: doc.Editor.RuneCount()})
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	snap := driver.Snapshot()
	foundDelta := false
	for _, item := range snap.Texts {
		if strings.Contains(item.Value, "+1.250s") {
			foundDelta = true
			break
		}
	}
	if !foundDelta {
		t.Fatal("expected status bar to display log timestamp delta +1.250s")
	}

	// Open Log Filter and match ERROR to populate JSONL Inspector Drawer.
	state.openLogFilter()
	lf := state.ensureLogFilter()
	lf.query.Insert("ERROR")
	state.runLogFilter()
	waitUntil := time.Now().Add(2 * time.Second)
	for lf.running && time.Now().Before(waitUntil) {
		state.consumeLogFilter()
		_ = driver.Pump()
		if lf.running {
			time.Sleep(5 * time.Millisecond)
		}
	}
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	if len(lf.result.Matches) != 1 || lf.result.Matches[0].Level != logfilter.LevelError {
		t.Fatalf("unexpected log filter matches: %+v", lf.result.Matches)
	}
	clickID(t, driver, logJSONCopyID)
	if !strings.Contains(driver.Clipboard(), `"traceId": "tr-99"`) {
		t.Fatalf("copied JSONL payload unexpected: %q", driver.Clipboard())
	}
	clickID(t, driver, logJSONTabID)
	if len(state.space.Documents) != 2 || !strings.Contains(state.space.Current().Editor.String(), `"billing"`) {
		t.Fatalf("open in tab failed: docs=%d content=%q", len(state.space.Documents), state.space.Current().Editor.String())
	}
}
