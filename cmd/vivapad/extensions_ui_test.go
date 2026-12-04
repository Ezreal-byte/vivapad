package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
	"vivapad/internal/extension"
)

func waitExtensionDone(t *testing.T, state *model, pump func() error) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		state.consumeExtensionResult()
		if es := state.extensions; es != nil && es.job == nil {
			_ = pump()
			return
		}
		_ = pump()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("extension job did not finish in time")
}

func TestExtensionManagerConsentSingleStepUndoAndRevisionGuard(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fixture uses /bin/sh")
	}
	configDir := t.TempDir()
	extDir := filepath.Join(configDir, "extensions", "com.demo.upper")
	binDir := filepath.Join(extDir, "bin")
	if err := os.MkdirAll(binDir, 0755); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(binDir, "run.sh")
	script := "#!/bin/sh\nread line\necho '{\"v\":1,\"type\":\"result\",\"id\":\"call-5\",\"status\":\"ok\",\"replace_all\":\"HELLO\"}' \n"
	if err := os.WriteFile(scriptPath, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"schema":1,"id":"com.demo.upper","name":"Upper Demo","version":"1.0.0","runtime":{"command":["./bin/run.sh"]},"commands":[{"id":"up","title":{"en":"Uppercase","zh-CN":"转大写"},"input":"document","output":"replace_input","permissions":["read_document","write_document"]}]}`
	if err := os.WriteFile(filepath.Join(extDir, "manifest.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}

	state, driver := startDriver(t)
	state.preferencesPath = filepath.Join(configDir, "settings.json")
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	doc.Editor.Insert("hello")
	doc.Editor.ClearHistory()

	state.command(extensionsCommand)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if state.extensions == nil || !state.extensions.open || len(state.extensions.exts) != 1 {
		t.Fatalf("extensions dialog did not discover test extension: %+v", state.extensions)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) != 0 {
		t.Fatalf("extensions manager layout problems: %+v", problems)
	}

	// Clicking Run opens permission consent first; Deny keeps doc untouched.
	clickID(t, driver, extRunScope.At(0))
	if state.extensions.pending == nil {
		t.Fatal("expected permission consent prompt")
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) != 0 {
		t.Fatalf("consent dialog layout problems: %+v", problems)
	}
	clickID(t, driver, extConsentDenyID)
	if doc.Editor.String() != "hello" || state.extensions.pending != nil {
		t.Fatalf("deny modified doc or left consent open: %q", doc.Editor.String())
	}

	// Run again and Allow Once -> applies single-step Undo edit.
	clickID(t, driver, extRunScope.At(0))
	clickID(t, driver, extConsentOnceID)
	waitExtensionDone(t, state, driver.Pump)
	if doc.Editor.String() != "HELLO" {
		t.Fatalf("extension result = %q, want HELLO", doc.Editor.String())
	}
	doc.Editor.Undo()
	if doc.Editor.String() != "hello" {
		t.Fatalf("undo did not revert extension edit in single step: %q", doc.Editor.String())
	}

	// Reset grants & close cleanly.
	state.openExtensionsDialog()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	clickID(t, driver, extResetGrantsID)
	clickID(t, driver, extensionsCloseID)
	if state.extensions.open {
		t.Fatal("extensions dialog did not close")
	}
}

func TestExtensionRevisionMismatchRefusesStaleApply(t *testing.T) {
	state, driver := startDriver(t)
	doc := state.space.Current()
	doc.Editor.Insert("initial")
	es := state.ensureExtensions()
	replyCh := make(chan extRunReply, 1)
	repl := "MUTATED"
	replyCh <- extRunReply{
		result: extension.InvokeResult{V: 1, Type: "result", ID: "x", Status: "ok", ReplaceAll: &repl},
	}
	es.job = &extRunJob{
		doc:         doc,
		snapshotDoc: "initial",
		docEOL:      "\n",
		cancel:      func() {},
		reply:       replyCh,
		cmd:         extension.CommandSpec{ID: "c", Permissions: []string{"write_document"}},
	}
	doc.Editor.Insert(" changed")
	state.consumeExtensionResult()
	_ = driver.Pump()
	if doc.Editor.String() != "initial changed" || !strings.Contains(state.notice, "Document changed") {
		t.Fatalf("stale apply was not rejected cleanly: text=%q notice=%q", doc.Editor.String(), state.notice)
	}
}

func TestDevToolsSmartJWTJSONYAMLAndRegexExtract(t *testing.T) {
	state, _ := startDriver(t)
	doc := state.space.Current()
	replaceDocText := func(s string) {
		doc.Editor.MoveTo(0, false)
		doc.Editor.MoveTo(doc.Editor.RuneCount(), true)
		doc.Editor.Insert(s)
	}
	selectDocAll := func() {
		doc.Editor.MoveTo(0, false)
		doc.Editor.MoveTo(doc.Editor.RuneCount(), true)
	}

	// JSON -> YAML -> JSON
	doc.Editor.Insert(`{"app":"vivapad","n":3}`)
	state.command("JSON to YAML")
	if !strings.Contains(doc.Editor.String(), "app: vivapad") || !strings.Contains(doc.Editor.String(), "n: 3") {
		t.Fatalf("JSON to YAML = %q", doc.Editor.String())
	}
	state.command("YAML to JSON")
	var parsed map[string]any
	if err := json.Unmarshal([]byte(doc.Editor.String()), &parsed); err != nil || parsed["app"] != "vivapad" {
		t.Fatalf("YAML to JSON = %q err=%v", doc.Editor.String(), err)
	}

	// Line Frequency Stats
	replaceDocText("x\ny\nx\n")
	state.command("Line Frequency Stats")
	if doc.Editor.String() != "2\tx\n1\ty" {
		t.Fatalf("Line Frequency Stats = %q", doc.Editor.String())
	}

	// JWT smart context menu & decode
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256"}`))
	pay := base64.RawURLEncoding.EncodeToString([]byte(`{"role":"admin"}`))
	replaceDocText(hdr + "." + pay + ".sig")
	selectDocAll()
	cmd, label := state.editorSmartSelectionAction(doc, false, true, false, false)
	if cmd != "Decode JWT" || label == "" {
		t.Fatalf("smart action = (%q, %q)", cmd, label)
	}
	state.command(cmd)
	if !strings.Contains(doc.Editor.String(), `"role": "admin"`) {
		t.Fatalf("Decode JWT = %q", doc.Editor.String())
	}

	// Extract Regex Matches to new tab
	replaceDocText("user=alice\nuser=bob\n")
	state.query = text.NewEditor(`user=(\w+)`)
	tabsBefore := len(state.space.Documents)
	state.command(extractRegexMatchesCommand)
	if len(state.space.Documents) != tabsBefore+1 || state.space.Current().Editor.String() != "alice\nbob" {
		t.Fatalf("ExtractRegexMatches docs=%d content=%q", len(state.space.Documents), state.space.Current().Editor.String())
	}
}

func TestExtensionInstallSamplesRunLogAndRemove(t *testing.T) {
	configDir := t.TempDir()
	state, driver := startDriver(t)
	state.preferencesPath = filepath.Join(configDir, "settings.json")
	if err := driver.Resize(1280, 800); err != nil {
		t.Fatal(err)
	}
	doc := state.space.Current()
	doc.Editor.Insert("select a, b from users where id = 1")
	doc.Editor.ClearHistory()

	state.command(extensionsCommand)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	clickID(t, driver, extInstallSamplesID)
	if len(state.extensions.exts) != 1 || len(state.extensions.exts[0].Manifest.Commands) != 3 {
		t.Fatalf("Install Samples exts = %+v", state.extensions.exts)
	}
	if problems := headless.CheckLayout(driver.Snapshot()); len(problems) != 0 {
		t.Fatalf("samples extensions layout problems: %+v", problems)
	}

	// Run sample sql-format command end-to-end.
	clickID(t, driver, extRunScope.At(0))
	clickID(t, driver, extConsentOnceID)
	waitExtensionDone(t, state, driver.Pump)
	if !strings.Contains(doc.Editor.String(), "\nFROM users\nWHERE id = 1") {
		t.Fatalf("sample sql-format = %q (lastLog=%q err=%t notice=%q)", doc.Editor.String(), state.extensions.lastLogBody, state.extensions.lastLogErr, state.extensions.notice)
	}
	if state.extensions.lastLogBody == "" || state.extensions.lastLogErr {
		t.Fatalf("expected non-error lastLogBody, got body=%q err=%t", state.extensions.lastLogBody, state.extensions.lastLogErr)
	}

	// Reopen and test Remove button.
	state.openExtensionsDialog()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	clickID(t, driver, extRemoveScope.At(0))
	if len(state.extensions.exts) != 0 {
		t.Fatalf("expected extension removed, got %+v", state.extensions.exts)
	}
}
