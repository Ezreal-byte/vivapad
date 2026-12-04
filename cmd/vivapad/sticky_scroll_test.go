package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestStickyScopesAtLineExtractsHierarchy(t *testing.T) {
	goSrc := strings.Join([]string{
		"package demo",
		"type Service struct {",
		"    name string",
		"}",
		"func (s *Service) Handle(req string) {",
		"    if req != \"\" {",
		"        println(req)",
		"    }",
		"    step := 1",
		"    println(step)",
		"}",
	}, "\n")
	if got := stickyScopesAtLine(".go", goSrc, 1); got != nil {
		t.Fatalf("line 1 should yield nil sticky scopes, got %+v", got)
	}
	got := stickyScopesAtLine(".go", goSrc, 10)
	if len(got) != 1 || got[0].line != 5 || !strings.Contains(got[0].label, "func (s *Service) Handle") {
		t.Fatalf("stickyScopesAtLine(.go, line 10) = %+v", got)
	}

	mdSrc := "# Title\n\nIntro\n\n## Details\n\n### Deep Section\n\nBody\n"
	mdGot := stickyScopesAtLine(".md", mdSrc, 9)
	if len(mdGot) != 2 || mdGot[0].label != "## Details" || mdGot[1].label != "### Deep Section" {
		t.Fatalf("stickyScopesAtLine(.md, line 9) = %+v", mdGot)
	}

	jsonSrc := "{\n  \"server\": {\n    \"tls\": {\n      \"enabled\": true\n    }\n  }\n}"
	jsonGot := stickyScopesAtLine(".json", jsonSrc, 4)
	if len(jsonGot) != 2 || !strings.Contains(jsonGot[0].label, `"server"`) || !strings.Contains(jsonGot[1].label, `"tls"`) {
		t.Fatalf("stickyScopesAtLine(.json, line 4) = %+v", jsonGot)
	}
}

func TestStickyScrollRendersWhenScrolledAndJumpsOnClick(t *testing.T) {
	state, driver := startDriver(t)
	var b strings.Builder
	b.WriteString("package main\nfunc topHandler() {\n")
	for i := 1; i <= 80; i++ {
		fmt.Fprintf(&b, "\tval%d := %d\n", i, i)
	}
	b.WriteString("}\n")
	doc := state.space.Current()
	doc.Editor.Insert(b.String())
	state.languages[doc] = ".go"

	// Move caret to line 65 and reveal so the viewport scrolls down cleanly.
	if !doc.GoToLine(65) {
		t.Fatal("missing line 65")
	}
	off := doc.Editor.ByteOffset(doc.Editor.Caret())
	state.codeEditorForPane(0).Reveal(off)
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}

	snap := driver.Snapshot()
	var found bool
	for _, hit := range snap.Hits {
		if hit.ID == stickyScrollScope.At(0) {
			found = true
			if !strings.Contains(hit.Label, "func topHandler") {
				t.Fatalf("unexpected sticky header label: %q", hit.Label)
			}
			break
		}
	}
	if !found {
		t.Fatal("expected sticky scroll header hit when scrolled inside function")
	}

	clickID(t, driver, stickyScrollScope.At(0))
	line, _ := doc.Position()
	if line != 2 {
		t.Fatalf("clicking sticky header moved to line %d, want 2", line)
	}

	// Toggle Sticky Scroll off and verify header disappears even when scrolled.
	doc.GoToLine(65)
	state.codeEditorForPane(0).Reveal(doc.Editor.ByteOffset(doc.Editor.Caret()))
	state.command(stickyScrollCommand)
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID.Scope() == stickyScrollScope {
			t.Fatalf("sticky scroll hit remained after toggle off: %+v", hit)
		}
	}
}
