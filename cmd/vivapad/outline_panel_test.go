package main

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func TestOutlinePanelJSONJumpFilterAndCopyPath(t *testing.T) {
	state, driver := startDriver(t)
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	doc.Editor.Insert("{\n  \"server\": {\n    \"host\": \"127.0.0.1\",\n    \"port\": 9090\n  }\n}\n")

	state.command(outlinePanelCommand)
	if !state.outlineVisible || state.activeDock() != "outline" {
		t.Fatalf("expected outlineVisible=true, activeDock=%q", state.activeDock())
	}
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) != 0 {
		t.Fatalf("outline layout problems: %+v", problems)
	}

	// Expand $.server and click $.server.port row.
	state.outlineExpanded["$.server"] = true
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	portIdx := -1
	for i, item := range state.outlineFlat {
		if item.Node.Path == "$.server.port" {
			portIdx = i
			break
		}
	}
	if portIdx < 0 {
		t.Fatalf("missing $.server.port in outlineFlat: %+v", state.outlineFlat)
	}
	clickID(t, driver, outlineRowScope.At(portIdx))
	if state.outlineSelectedPath != "$.server.port" {
		t.Fatalf("selectedPath = %q, want $.server.port", state.outlineSelectedPath)
	}

	// Test Copy Path.
	copied := ""
	state.outlineCopyFn = func(s string) error {
		copied = s
		return nil
	}
	clickID(t, driver, outlineCopyPathID)
	if copied != "$.server.port" {
		t.Fatalf("copied path = %q, want $.server.port", copied)
	}

	// Test localized Chinese UI.
	state.chineseUI = true
	state.ensureOutlineFilter().Insert("port")
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) != 0 {
		t.Fatalf("outline zh-CN layout problems: %+v", problems)
	}

	clickID(t, driver, outlineCloseID)
	if state.outlineVisible {
		t.Fatal("outlineCloseID did not close outline panel")
	}
	_ = gfx.Color{}
}

func TestOutlinePanelPathQueryAndExtract(t *testing.T) {
	state, driver := startDriver(t)
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	state.chineseUI = true
	doc := state.space.Current()
	doc.Name = "services.yaml"
	state.languages[doc] = ".yaml"
	doc.Editor.Insert("services:\n  - name: gateway\n    port: 8080\n  - name: worker\n    port: 9002\n")

	state.command(outlinePanelCommand)
	state.ensureOutlineFilter().Insert("$.services[*].port")
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) != 0 {
		t.Fatalf("outline path query layout problems: %+v", problems)
	}
	clickID(t, driver, outlineQueryExtractID)
	if len(state.space.Documents) != 2 {
		t.Fatalf("expected extracted query tab, docs=%d", len(state.space.Documents))
	}
	extracted := state.space.Current().Editor.String()
	if !strings.Contains(extracted, "8080") || !strings.Contains(extracted, "9002") {
		t.Fatalf("extracted query JSON = %q", extracted)
	}
}
