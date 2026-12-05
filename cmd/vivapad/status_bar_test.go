package main

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
	"vivapad/internal/buildinfo"
)

func TestShortVersionBadge(t *testing.T) {
	origVer, origChan := buildinfo.Version, buildinfo.Channel
	t.Cleanup(func() {
		buildinfo.Version, buildinfo.Channel = origVer, origChan
	})

	buildinfo.Version, buildinfo.Channel = "0.1.0", "development"
	if got := shortVersionBadge(); got != "dev" {
		t.Fatalf("dev badge = %q, want dev", got)
	}

	buildinfo.Version, buildinfo.Channel = "0.7.0", "stable"
	if got := shortVersionBadge(); got != "v0.7" {
		t.Fatalf("stable badge = %q, want v0.7", got)
	}
	if got := buildVersionLabel(); got != "v0.7.0" {
		t.Fatalf("buildVersionLabel = %q, want v0.7.0", got)
	}

	buildinfo.Version, buildinfo.Channel = "v1.2.3-beta.4", "beta"
	if got := shortVersionBadge(); got != "v1.2" {
		t.Fatalf("beta badge = %q, want v1.2", got)
	}
}

func TestStatusBarSelectionAndMultiCursorCounts(t *testing.T) {
	state, driver := startDriver(t)
	doc := state.space.Current()
	doc.Editor.Insert("alpha beta\ngamma delta\nalpha")
	doc.Editor.SetSelection(text.Range{Start: 0, End: len("alpha beta\ngamma")})

	if got := state.statusSelectionSummary(doc); got != "Sel: 16 (2L)" {
		t.Fatalf("selection summary = %q, want %q", got, "Sel: 16 (2L)")
	}
	state.chineseUI = true
	state.invalidator.Invalidate()
	if got := state.statusSelectionSummary(doc); got != "选中：16字 (2行)" {
		t.Fatalf("zh selection summary = %q, want %q", got, "选中：16字 (2行)")
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	snap := driver.Snapshot()
	foundSel := false
	for _, item := range snap.Texts {
		if strings.Contains(item.Value, "选中：16字 (2行)") {
			foundSel = true
			break
		}
	}
	if !foundSel {
		t.Fatal("status bar missing Chinese selection count")
	}
	if issues := headless.CheckLayout(snap); len(issues) > 0 {
		t.Fatalf("1280x800 layout issues with selection cell: %v", issues)
	}

	// Narrow viewport (640x400) should also stay clean without overlap.
	if err := driver.Resize(640, 400); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if issues := headless.CheckLayout(driver.Snapshot()); len(issues) > 0 {
		t.Fatalf("640x400 layout issues with selection summary: %v", issues)
	}

	// Multi-cursor selection count.
	doc.Editor.SetSelections([]text.Range{{Start: 0, End: 5}, {Start: 23, End: 28}}, 0)
	state.chineseUI = false
	if got := state.statusSelectionSummary(doc); got != "2 cursors" {
		t.Fatalf("multi-cursor summary = %q, want %q", got, "2 cursors")
	}
	state.chineseUI = true
	if got := state.statusSelectionSummary(doc); got != "2 个光标" {
		t.Fatalf("zh multi-cursor summary = %q, want %q", got, "2 个光标")
	}
}
