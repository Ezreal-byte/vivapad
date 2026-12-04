package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
)

func TestSmartScratchpadAutoDetectAndOverride(t *testing.T) {
	state, driver := startDriver(t)
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	doc.Editor.Insert("{\n  \"service\": \"vivapad\",\n  \"port\": 8080\n}")
	if got := state.languageFor(doc); got != ".json" {
		t.Fatalf("untitled JSON auto-detect = %q, want .json", got)
	}
	// Explicit user override to Normal Text must always take priority.
	state.languages[doc] = ""
	if got := state.languageFor(doc); got != "" {
		t.Fatalf("explicit override = %q, want empty", got)
	}
}

func TestSmartContextualPillFormatsMinifiedJSONAndReopensGBK(t *testing.T) {
	state, driver := startDriver(t)
	state.chineseUI = true
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	minified := `{"alpha":1,"beta":2,"gamma":"hello world","delta":[1,2,3,4,5],"epsilon":{"nested":true,"ok":1}}`
	doc.Editor.Insert(minified)
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) != 0 {
		t.Fatalf("smart pill layout problems: %+v", problems)
	}
	clickID(t, driver, smartPillAction1ID)
	if !strings.Contains(doc.Editor.String(), "\n") {
		t.Fatalf("smart pill Format did not pretty-print JSON: %q", doc.Editor.String())
	}

	// Test suspected GBK probe on a UTF-8 file containing replacement runes (U+FFFD)
	// that decodes cleanly without replacement runes under GB18030.
	gbkPath := filepath.Join(t.TempDir(), "gbk.txt")
	if err := os.WriteFile(gbkPath, []byte("\ufffd\ufffd"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := state.space.Open(gbkPath); err != nil {
		t.Fatal(err)
	}
	opened := state.space.Current()
	state.showInActivePane(opened)
	if !state.probeDocumentGBK(opened) {
		t.Fatal("expected probeDocumentGBK to detect valid GB18030 fallback")
	}
	spec, ok := state.detectSmartPill(opened, opened.Editor.String())
	if !ok || spec.kind != "possible-gbk" {
		t.Fatalf("detectSmartPill = %+v, %t; want possible-gbk", spec, ok)
	}
}

func TestSmartSelectionDecodeDetectsAndReplaces(t *testing.T) {
	state, driver := startDriver(t)
	state.chineseUI = true
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	doc.Editor.Insert("color=#315ca7 b64=Vml2YVBhZCE= url=hello%20world%21 ts=1700000000")
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	// Color hex selection
	doc.Editor.SetSelection(text.Range{Start: 6, End: 13})
	spec, ok := state.detectSelectionDecode(doc, doc.Editor.String())
	if !ok || !spec.hasColor || spec.decoded != "rgb(49, 92, 167)" {
		t.Fatalf("color decode = %+v, %t", spec, ok)
	}
	// Base64 selection & popover layout + Replace button
	doc.Editor.SetSelection(text.Range{Start: 18, End: 30})
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) != 0 {
		t.Fatalf("decode popover layout problems: %+v", problems)
	}
	clickID(t, driver, smartDecodeReplID)
	if !strings.Contains(doc.Editor.String(), "b64=VivaPad!") {
		t.Fatalf("decode replace did not update text: %q", doc.Editor.String())
	}
}
