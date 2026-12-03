package main

import (
	"github.com/vivaui/viva/gfx"
	"testing"
)

func TestLargeInputTypingDriver(t *testing.T) {
	state, driver := startDriver(t)
	doc := openOverlayTab(t, state)
	if err := doc.EnableOverlayEdit(); err != nil {
		t.Fatal(err)
	}
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	clickID(t, driver, editorID)
	state.largeView(doc, 0).anchor, state.largeView(doc, 0).caret = 0, 0
	for _, value := range []string{"A", "猫", "🙂"} {
		if err := driver.Type(value); err != nil {
			t.Fatal(err)
		}
	}
	if got := string(overlayBytes(t, doc)); got != "A猫🙂base\n" {
		t.Fatalf("typing = %q", got)
	}
	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatal(err)
	}
	if got := string(overlayBytes(t, doc)); got != "A猫base\n" {
		t.Fatalf("backspace = %q", got)
	}
	if doc.Editor.String() != "" {
		t.Fatal("large-file Editor polluted")
	}
}
