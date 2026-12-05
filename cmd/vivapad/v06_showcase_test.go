package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/headless"
	"vivapad/internal/preferences"
)

func TestCaptureV06ShowcaseWhenRequested(t *testing.T) {
	output := os.Getenv("VIVAPAD_V06_SHOTS")
	if output == "" {
		t.Skip("set VIVAPAD_V06_SHOTS to capture v0.6.0 showcase screenshots")
	}

	// 1. Modern Dark: YAML Sticky Scroll + Outline Tree Workbench
	{
		dir := t.TempDir()
		yamlPath := filepath.Join(dir, "vivapad-release.yaml")
		var yamlBuilder strings.Builder
		yamlBuilder.WriteString("app:\n  name: VivaPad\n  version: v0.6.0\n  platforms:\n")
		for i := 1; i <= 26; i++ {
			yamlBuilder.WriteString("    - target_module_" + string(rune('a'+(i-1)%26)) + ": enabled\n")
		}
		yamlBuilder.WriteString("  observability:\n    stickyScroll:\n      enabled: true\n      maxLines: 4\n    logWorkbench:\n      deltaTime: true\n      jsonlDrawer: true\n")
		if err := os.WriteFile(yamlPath, []byte(yamlBuilder.String()), 0600); err != nil {
			t.Fatal(err)
		}

		state := newStartupModel([]string{yamlPath}, filepath.Join(dir, "session.json"))
		state.chineseUI = true
		state.themeChoice = preferences.ModernDark
		state.stickyScroll = true
		state.outlineVisible = true

		session, err := headless.Open(newConfig(state), nil, headless.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if err := session.Resize(1280, 800); err != nil {
			session.Close()
			t.Fatal(err)
		}
		doc := state.space.Current()
		doc.GoToLine(34)
		state.invalidator.Invalidate()
		if err := session.Driver().Pump(); err != nil {
			session.Close()
			t.Fatal(err)
		}
		state.codeEditor().Reveal(doc.Editor.ByteOffset(doc.Editor.Caret()))
		state.invalidator.Invalidate()
		if err := session.Driver().Pump(); err != nil {
			session.Close()
			t.Fatal(err)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			session.Close()
			t.Fatalf("v06-sticky-outline-dark layout problems: %+v", problems)
		}
		if err := session.Screenshot(filepath.Join(output, "v06-sticky-outline-dark.png")); err != nil {
			session.Close()
			t.Fatal(err)
		}
		session.Close()
	}

	// 2. Classic Light: CSV / TSV Table View (with active cell & Formula Bar)
	{
		dir := t.TempDir()
		csvPath := filepath.Join(dir, "cluster-metrics.csv")
		csvData := strings.Join([]string{
			"service,region,p99_ms,qps,status,owner",
			"api-gateway,cn-hangzhou,14.2,12840,healthy,platform",
			"auth-token,cn-hangzhou,8.9,9420,healthy,security",
			"billing-core,cn-shanghai,27.5,3150,healthy,commerce",
			"search-index,cn-beijing,42.8,5680,degraded,discovery",
			"log-ingestor,cn-shanghai,19.1,21400,healthy,infra",
			"notify-push,cn-shenzhen,11.4,6710,healthy,growth",
			"order-engine,cn-hangzhou,23.0,4890,healthy,commerce",
			"worker-sync,cn-beijing,64.3,1290,warning,infra",
		}, "\n")
		if err := os.WriteFile(csvPath, []byte(csvData), 0600); err != nil {
			t.Fatal(err)
		}
		state := newStartupModel([]string{csvPath}, filepath.Join(dir, "session.json"))
		state.chineseUI = true
		state.themeChoice = preferences.ClassicLight
		session, err := headless.Open(newConfig(state), nil, headless.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if err := session.Resize(1280, 800); err != nil {
			session.Close()
			t.Fatal(err)
		}
		state.command(csvTableCommand)
		state.invalidator.Invalidate()
		if err := session.Driver().Pump(); err != nil {
			session.Close()
			t.Fatal(err)
		}
		clickID(t, session.Driver(), csvColScope.At(2))
		clickID(t, session.Driver(), csvCellScope.At(2))
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			session.Close()
			t.Fatalf("v06-csv-table-light layout problems: %+v", problems)
		}
		if err := session.Screenshot(filepath.Join(output, "v06-csv-table-light.png")); err != nil {
			session.Close()
			t.Fatal(err)
		}
		session.Close()
	}

	// 4. Modern Dark: Code Snippets & Templates Manager
	{
		dir := t.TempDir()
		goPath := filepath.Join(dir, "server.go")
		if err := os.WriteFile(goPath, []byte("package main\n\nfunc run() error {\n\treturn nil\n}\n"), 0600); err != nil {
			t.Fatal(err)
		}
		state := newStartupModel([]string{goPath}, filepath.Join(dir, "session.json"))
		state.chineseUI = true
		state.themeChoice = preferences.ModernDark
		state.command(snippetsCommand)

		session, err := headless.Open(newConfig(state), nil, headless.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if err := session.Resize(1280, 800); err != nil {
			session.Close()
			t.Fatal(err)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			session.Close()
			t.Fatalf("v06-snippets-dark layout problems: %+v", problems)
		}
		if err := session.Screenshot(filepath.Join(output, "v06-snippets-dark.png")); err != nil {
			session.Close()
			t.Fatal(err)
		}
		session.Close()
	}

	// 3. Classic Light: Local File History Dialog
	{
		dir := t.TempDir()
		notesPath := filepath.Join(dir, "config.json")
		if err := os.WriteFile(notesPath, []byte("{\n  \"port\": 8080\n}\n"), 0600); err != nil {
			t.Fatal(err)
		}
		state := newStartupModel([]string{notesPath}, filepath.Join(dir, "session.json"))
		state.chineseUI = true
		state.themeChoice = preferences.ClassicLight
		doc := state.space.Current()
		if err := replaceDocumentText(doc, "{\n  \"host\": \"127.0.0.1\",\n  \"port\": 8080,\n  \"theme\": \"modern-dark\"\n}\n"); err != nil {
			t.Fatal(err)
		}
		state.recordLocalHistory(doc, "save")
		if err := replaceDocumentText(doc, "{\n  \"host\": \"0.0.0.0\",\n  \"port\": 9090,\n  \"theme\": \"modern-dark\",\n  \"stickyScroll\": true\n}\n"); err != nil {
			t.Fatal(err)
		}
		state.recordLocalHistory(doc, "format")
		state.command(localHistoryCommand)

		session, err := headless.Open(newConfig(state), nil, headless.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if err := session.Resize(1280, 800); err != nil {
			session.Close()
			t.Fatal(err)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			session.Close()
			t.Fatalf("v06-local-history-light layout problems: %+v", problems)
		}
		if err := session.Screenshot(filepath.Join(output, "v06-local-history-light.png")); err != nil {
			session.Close()
			t.Fatal(err)
		}
		session.Close()
	}
}
