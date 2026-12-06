//go:build darwin && vivapad_native_menu_test

package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func init() {
	if os.Getenv("VIVAPAD_NATIVE_MENU_CHILD") == "1" {
		if err := runNativeMenuCheck(); err != nil {
			_, _ = os.Stderr.WriteString(err.Error() + "\n")
			os.Exit(1)
		}
		os.Exit(0)
	}
}

func runNativeMenuCheck() error {
	state := newModel()
	state.chineseUI = true
	state.language = "zh-CN"
	config := newNativeConfig(state)
	var canvas gfx.Canvas
	var gotTitles string
	err := app.RunApplication(func(application *app.Application) error {
		if _, err := state.openPrimaryWindow(application, config, &canvas); err != nil {
			return err
		}
		gotTitles = darwinMainMenuTitles()
		application.Post(func() { application.Quit() })
		return nil
	})
	if err != nil {
		return err
	}
	_, _ = os.Stdout.WriteString("MENUS=" + gotTitles + "\n")
	return nil
}

func TestNativeMacOSMenuBarSurvivesOpenWindow(t *testing.T) {
	if os.Getenv("VIVAPAD_TEST_NATIVE_MENU") != "1" {
		t.Skip("set VIVAPAD_TEST_NATIVE_MENU=1 to run native macOS menu verification")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0])
	child.Env = append(os.Environ(), "VIVAPAD_NATIVE_MENU_CHILD=1", "VIVA_SOFTWARE_RENDERING=1")
	out, err := child.CombinedOutput()
	if err != nil {
		t.Fatalf("native macOS menu child failed: %v\n%s", err, out)
	}
	text := string(out)
	for _, want := range []string{"文件", "编辑", "选择", "搜索", "视图", "工具", "帮助", "Window"} {
		if !strings.Contains(text, want) {
			t.Fatalf("NSApp.mainMenu missing %q; output:\n%s", want, text)
		}
	}
	t.Logf("verified live macOS NSApp.mainMenu: %s", strings.TrimSpace(text))
}
