package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"vivapad/internal/syntax"
)

func TestCustomTitlebarConfigAndWindowControlsStyle(t *testing.T) {
	state := newModel()
	cfg := newConfig(state)
	if cfg.WindowMode != app.WindowCustomTitlebar {
		t.Fatalf("WindowMode = %v, want WindowCustomTitlebar", cfg.WindowMode)
	}
	if cfg.TitlebarHeight != menuHeight {
		t.Fatalf("in-window menu TitlebarHeight = %v, want %v", cfg.TitlebarHeight, menuHeight)
	}
	if cfg.WindowControls == nil {
		t.Fatal("expected dynamic WindowControls style callback")
	}

	state.language = "en"
	state.resolveInterfaceLanguage()
	lightStyle := cfg.WindowControls()
	if lightStyle.Minimize != "Minimize" || lightStyle.CloseName != "Close" {
		t.Fatalf("unexpected English window control labels: %+v", lightStyle)
	}

	state.command("Theme: Modern Dark")
	state.language = "zh-CN"
	state.resolveInterfaceLanguage()
	darkStyle := cfg.WindowControls()
	if darkStyle.Minimize != "最小化" || darkStyle.Maximize != "最大化" || darkStyle.Restore != "还原" || darkStyle.CloseName != "关闭" {
		t.Fatalf("unexpected Chinese window control labels: %+v", darkStyle)
	}
	if darkStyle.Foreground == lightStyle.Foreground {
		t.Fatalf("expected WindowControls foreground to follow theme change, stayed %+v", darkStyle.Foreground)
	}

	state.nativeMenuBar = true
	nativeTabsCfg := newConfig(state)
	if nativeTabsCfg.TitlebarHeight != tabHeight {
		t.Fatalf("native-menu merged tabs TitlebarHeight = %v, want %v", nativeTabsCfg.TitlebarHeight, tabHeight)
	}

	nativeLaunchState := newModel()
	nativeLaunchCfg := newNativeConfig(nativeLaunchState)
	wantLaunchH := menuHeight
	if runtime.GOOS == "darwin" {
		wantLaunchH = tabHeight
	}
	if nativeLaunchCfg.WindowMode != app.WindowCustomTitlebar || nativeLaunchCfg.TitlebarHeight != wantLaunchH {
		t.Fatalf("newNativeConfig = mode:%v height:%v, want CustomTitlebar height:%v", nativeLaunchCfg.WindowMode, nativeLaunchCfg.TitlebarHeight, wantLaunchH)
	}
}

func TestCustomTitlebarMacOSMergedTabsHeadlessE2E(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS merged titlebar tabs with left traffic-light insets apply on darwin; Windows/Linux custom titlebar is covered below")
	}
	shotDir := os.Getenv("VIVAPAD_TITLEBAR_SHOTS")
	saveShot := func(session *headless.Session, name string) {
		t.Helper()
		if shotDir == "" {
			return
		}
		if err := os.MkdirAll(shotDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := session.Screenshot(filepath.Join(shotDir, name)); err != nil && !strings.Contains(err.Error(), "no offscreen renderer") {
			t.Fatalf("screenshot %s: %v", name, err)
		}
	}

	dir := t.TempDir()
	goPath := filepath.Join(dir, "server.go")
	jsonPath := filepath.Join(dir, "config.json")
	mdPath := filepath.Join(dir, "README.md")
	if err := os.WriteFile(goPath, []byte("package main\n\nimport \"net/http\"\n\nfunc StartServer(addr string) error {\n\treturn http.ListenAndServe(addr, nil)\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jsonPath, []byte("{\n  \"service\": \"vivapad\",\n  \"customTitlebar\": true,\n  \"port\": 8080\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mdPath, []byte("# VivaPad Custom Titlebar\n\nTabs merge cleanly beside macOS traffic lights.\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	state := newModelWithFiles([]string{goPath, jsonPath, mdPath})
	state.nativeMenuBar = true
	state.testTitlebarInsets = &[2]float32{70, 0}
	state.language = "zh-CN"
	state.resolveInterfaceLanguage()
	state.command("Theme: Modern Dark")
	state.togglePinned(state.space.Documents[2], 0)
	state.space.Select(1)
	state.space.Current().Editor.Insert("// unsaved edit\n")
	state.space.Select(0)
	state.showInActivePane(state.space.Documents[0])

	session, err := headless.Open(newConfig(state), nil, headless.Options{Scale: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	driver := session.Driver()

	if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
		t.Fatalf("macOS merged titlebar dark 1280x800 layout problems: %+v", problems)
	}
	saveShot(session, "16-macos-titlebar-tabs-dark-1280x800.png")

	// Verify traffic-light clearance (X >= 70), merged tab strip at Y=0, and toolbar at Y=32..70.
	var tabBarRect, firstTabRect, newBtnRect, pickerBtnRect gfx.Rect
	firstTabID := tabScope.At(state.tabHitIndex(state.space.Documents[0]))
	for _, hit := range session.Snapshot().Hits {
		switch hit.ID {
		case tabBarID:
			tabBarRect = hit.Bounds
		case firstTabID:
			firstTabRect = hit.Bounds
		case newID:
			newBtnRect = hit.Bounds
		case tabPickerBtnID:
			pickerBtnRect = hit.Bounds
		}
	}
	if tabBarRect.X != 70 || tabBarRect.Y != 0 || tabBarRect.Height != tabHeight {
		t.Fatalf("expected tabBarID at X=70 Y=0 H=%v, got %+v", tabHeight, tabBarRect)
	}
	if firstTabRect.X < 70 || firstTabRect.Y < 0 || firstTabRect.Y+firstTabRect.Height > tabHeight {
		t.Fatalf("first tab overlaps traffic lights or leaves titlebar strip: %+v", firstTabRect)
	}
	if newBtnRect.Y < tabHeight || newBtnRect.Y+newBtnRect.Height > tabHeight+toolbarHeight {
		t.Fatalf("toolbar New button not in second row [%v, %v): %+v", tabHeight, tabHeight+toolbarHeight, newBtnRect)
	}
	if pickerBtnRect.Y < 0 || pickerBtnRect.Y+pickerBtnRect.Height > tabHeight {
		t.Fatalf("tab picker button outside merged titlebar row: %+v", pickerBtnRect)
	}

	// Switch to Classic Light and verify layout & visual appearance.
	state.command("Theme: Classic Light")
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if state.renderTheme != syntax.ClassicLight {
		t.Fatalf("expected ClassicLight, got %v", state.renderTheme)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
		t.Fatalf("macOS merged titlebar light 1280x800 layout problems: %+v", problems)
	}
	saveShot(session, "17-macos-titlebar-tabs-light-1280x800.png")

	// Switch back to Modern Dark, open All Open Tabs picker ('⌄') and verify Y-anchor right below titlebar.
	state.command("Theme: Modern Dark")
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	clickID(t, driver, tabPickerBtnID)
	if !state.tabPicker.open {
		t.Fatal("expected tab overflow picker to open")
	}
	var pickerPanel gfx.Rect
	for _, hit := range session.Snapshot().Hits {
		if hit.ID == tabPickerPanelID {
			pickerPanel = hit.Bounds
			break
		}
	}
	if pickerPanel.Y != tabHeight+4 {
		t.Fatalf("expected tab picker anchored below merged titlebar at Y=%v, got %+v", tabHeight+4, pickerPanel)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
		t.Fatalf("macOS merged titlebar tab-picker layout problems: %+v", problems)
	}
	saveShot(session, "18-macos-titlebar-tabs-picker-dark.png")
	clickID(t, driver, tabPickerBtnID)

	// Double-clicking empty space in the merged titlebar creates a new tab in headless/driver mode.
	beforeDocs := len(state.space.Documents)
	if err := driver.DoubleClick(tabBarRect.X+tabBarRect.Width-80, tabBarRect.Y+tabBarRect.Height/2); err != nil {
		t.Fatal(err)
	}
	if len(state.space.Documents) != beforeDocs+1 {
		t.Fatalf("double-clicking empty merged titlebar did not create tab: got %d want %d", len(state.space.Documents), beforeDocs+1)
	}

	// Verify Split View in merged titlebar both without and with left sidebar.
	state.command("Split View")
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	var leftSplitRect gfx.Rect
	for _, hit := range session.Snapshot().Hits {
		if hit.ID == leftPaneID {
			leftSplitRect = hit.Bounds
			break
		}
	}
	if leftSplitRect.X < 70 || leftSplitRect.Y != 0 {
		t.Fatalf("split leftPaneID without sidebar must clear traffic lights at X>=70 Y=0, got %+v", leftSplitRect)
	}

	state.folderRoots = []string{dir}
	state.folderVisible = true
	state.invalidator.Invalidate()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
		t.Fatalf("macOS merged titlebar split+sidebar layout problems: %+v", problems)
	}
	saveShot(session, "19-macos-titlebar-split-and-sidebar-dark.png")

	// Compact 640x400 with overflow tabs.
	state.folderVisible = false
	state.command("Split View")
	for range 3 {
		state.showInActivePane(state.space.NewDocument())
	}
	if err := session.Resize(640, 400); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
		t.Fatalf("macOS merged titlebar 640x400 compact layout problems: %+v", problems)
	}
	saveShot(session, "20-macos-titlebar-tabs-compact-640x400.png")

	// Fullscreen clears traffic-light leading inset to 0 and restores on exit.
	if err := driver.SetFullscreen(true); err != nil {
		t.Fatal(err)
	}
	for _, hit := range session.Snapshot().Hits {
		if hit.ID == tabBarID && hit.Bounds.X != 0 {
			t.Fatalf("fullscreen tabBarID should start at X=0, got %+v", hit.Bounds)
		}
	}
	if err := driver.SetFullscreen(false); err != nil {
		t.Fatal(err)
	}
	for _, hit := range session.Snapshot().Hits {
		if hit.ID == tabBarID && hit.Bounds.X != 70 {
			t.Fatalf("restored windowed tabBarID should return to X=70, got %+v", hit.Bounds)
		}
	}
}

func TestCustomTitlebarWindowsLinuxMenuStripHeadlessE2E(t *testing.T) {
	shotDir := os.Getenv("VIVAPAD_TITLEBAR_SHOTS")
	const trailingControls = 3 * app.WindowControlWidth // 138px on Windows/Linux

	state := newModel()
	state.language = "zh-CN"
	state.resolveInterfaceLanguage()
	state.command("Theme: Modern Dark")
	state.space.Current().Editor.Insert("package main\n\nfunc main() {\n\tprintln(\"Windows & Linux Custom Titlebar\")\n}\n")
	state.languages[state.space.Current()] = ".go"
	state.configureCode(state.space.Current())
	// Use native platform insets plus trailing WindowControls reserve so neither
	// macOS headless traffic lights nor Windows/Linux min/max/close overlap menus.
	lead := float32(0)
	if runtime.GOOS == "darwin" {
		lead = 70
	}
	state.testTitlebarInsets = &[2]float32{lead, trailingControls}

	session, err := headless.Open(newConfig(state), nil, headless.Options{Scale: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	driver := session.Driver()

	for _, tc := range []struct {
		name   string
		width  int
		height int
	}{
		{"desktop", 1280, 800},
		{"compact", 640, 400},
	} {
		if err := session.Resize(tc.width, tc.height); err != nil {
			t.Fatal(err)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			t.Fatalf("%s menu-in-titlebar layout problems: %+v", tc.name, problems)
		}
		maxRight := float32(tc.width) - trailingControls
		for _, hit := range session.Snapshot().Hits {
			if hit.ID.Scope() == menuScope || hit.ID == menuOverflowID {
				if hit.Bounds.X < lead || hit.Bounds.X+hit.Bounds.Width > maxRight {
					t.Fatalf("%s menu control %v overlaps titlebar insets [%v, %v]: %+v", tc.name, hit.Label, lead, maxRight, hit.Bounds)
				}
			}
		}
		if tc.name == "desktop" && shotDir != "" {
			if err := os.MkdirAll(shotDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := session.Screenshot(filepath.Join(shotDir, "21-inwindow-menu-titlebar-dark-1280x800.png")); err != nil && !strings.Contains(err.Error(), "no offscreen renderer") {
				t.Fatal(err)
			}
		}
	}

	// Narrow width forces menuOverflowID, which must still stay left of trailing window controls.
	if err := session.Resize(380, 400); err != nil {
		t.Fatal(err)
	}
	foundOverflow := false
	for _, hit := range session.Snapshot().Hits {
		if hit.ID == menuOverflowID {
			foundOverflow = true
			if hit.Bounds.X+hit.Bounds.Width > 380-trailingControls {
				t.Fatalf("menuOverflowID intrudes into trailing window controls: %+v", hit.Bounds)
			}
		}
	}
	if !foundOverflow {
		t.Fatal("expected menuOverflowID at narrow 380px width with trailing window controls")
	}

	// Post-It mode restore button also stays clear of trailing window controls.
	if err := session.Resize(640, 400); err != nil {
		t.Fatal(err)
	}
	state.requestAlwaysOnTop = func(bool) error { return nil }
	state.requestDecoration = func(_ bool, done func(error)) error { done(nil); return nil }
	state.command(postItCommand)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if !state.postIt.active {
		t.Fatal("expected Post-It mode to activate")
	}
	for _, hit := range session.Snapshot().Hits {
		if hit.ID == postItRestoreID {
			if hit.Bounds.X+hit.Bounds.Width > 640-trailingControls {
				t.Fatalf("postItRestoreID overlaps trailing window controls: %+v", hit.Bounds)
			}
		}
	}
	clickID(t, driver, postItRestoreID)
	if state.postIt.active {
		t.Fatal("expected clicking postItRestoreID to exit Post-It mode")
	}
}
