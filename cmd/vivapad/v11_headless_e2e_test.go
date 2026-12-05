package main

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
)

func TestV11TopTierCampaignsHeadlessE2E(t *testing.T) {
	shotDir := os.Getenv("VIVAPAD_V11_SHOTS")
	saveShot := func(session *headless.Session, name string) {
		t.Helper()
		if shotDir == "" {
			return
		}
		if err := os.MkdirAll(shotDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := session.Screenshot(filepath.Join(shotDir, name)); err != nil {
			t.Fatalf("screenshot %s: %v", name, err)
		}
	}

	// =========================================================================
	// Campaign 1A: Multiline Syntax Engine, Modern Extensions & Searchable Language Menu
	// =========================================================================
	{
		dir := t.TempDir()
		tsPath := filepath.Join(dir, "service.tsx")
		tsSrc := strings.Join([]string{
			"/** Multi-line JSDoc block comment",
			" *  const ignoredKeyword = 42;",
			" *  @returns JSX view */",
			"export function Dashboard() {",
			"  const sql = `SELECT id, total_amount",
			"    FROM orders WHERE status = 'PAID'",
			"    ORDER BY created_at DESC`;",
			"  return <section className=\"card\">{sql}</section>;",
			"}",
		}, "\n")
		if err := os.WriteFile(tsPath, []byte(tsSrc), 0o600); err != nil {
			t.Fatal(err)
		}
		dockerPath := filepath.Join(dir, "Dockerfile")
		if err := os.WriteFile(dockerPath, []byte("FROM golang:1.25-alpine\nRUN go build -o /bin/vivapad ./cmd/vivapad\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		state := newStartupModel([]string{tsPath, dockerPath}, filepath.Join(dir, "session.json"))
		state.chineseUI = true
		state.language = "zh-CN"
		state.command("Theme: Modern Dark")

		session, err := headless.Open(newConfig(state), nil, headless.Options{Scale: 2})
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		driver := session.Driver()
		if err := session.Resize(1280, 820); err != nil {
			t.Fatal(err)
		}
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}

		if got := state.languageLabel(state.space.Documents[0]); got != "TypeScript JSX (TSX)" {
			t.Fatalf("TSX language label = %q", got)
		}
		if got := state.languageLabel(state.space.Documents[1]); got != "Dockerfile" {
			t.Fatalf("Dockerfile language label = %q", got)
		}

		// Open searchable Language menu and filter for "rust"
		clickID(t, driver, menuScope.At(5))
		clickID(t, driver, languageFilterID)
		if err := driver.Type("rust"); err != nil {
			t.Fatal(err)
		}
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			t.Fatalf("searchable language menu layout: %+v", problems)
		}
		saveShot(session, "01-multiline-tsx-and-searchable-lang-menu.png")
		state.menuOpen = -1
		state.ensureLanguageFilter().SetSelection(text.Range{Start: 0, End: state.ensureLanguageFilter().RuneCount()})
		state.ensureLanguageFilter().Insert("")
	}

	// =========================================================================
	// Campaign 1B: Large-File Viewport Syntax, Cross-Viewport Selection Copy, Save As & .tar.gz Multi-Entry
	// =========================================================================
	{
		origThreshold := document.LargeFileThreshold
		document.LargeFileThreshold = 128
		defer func() { document.LargeFileThreshold = origThreshold }()

		dir := t.TempDir()
		sqlPath := filepath.Join(dir, "dump.sql")
		var sqlBuilder strings.Builder
		for i := 1; i <= 80; i++ {
			sqlBuilder.WriteString("SELECT id, email, balance FROM accounts WHERE account_id = ")
			sqlBuilder.WriteString(strings.Repeat("1", 4))
			sqlBuilder.WriteString(";\n")
		}
		if err := os.WriteFile(sqlPath, []byte(sqlBuilder.String()), 0o600); err != nil {
			t.Fatal(err)
		}

		// Also prepare a multi-entry .tar.gz bundle
		tgzPath := filepath.Join(dir, "cluster-logs.tar.gz")
		tf, err := os.Create(tgzPath)
		if err != nil {
			t.Fatal(err)
		}
		gw := gzip.NewWriter(tf)
		tw := tar.NewWriter(gw)
		writeTar := func(name, body string) {
			_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(body)), Typeflag: tar.TypeReg})
			_, _ = tw.Write([]byte(body))
		}
		writeTar("ingress.log", "2026-12-06 00:01:00 ERROR upstream 502 bad gateway\n2026-12-06 00:01:01 WARN retry #1\n")
		writeTar("worker.json", "{\"worker\":\"node-1\",\"healthy\":true}\n")
		_ = tw.Close()
		_ = gw.Close()
		_ = tf.Close()

		var copiedText string
		origClipWrite := largeClipboardWrite
		largeClipboardWrite = func(val string) error {
			copiedText = val
			return nil
		}
		defer func() { largeClipboardWrite = origClipWrite }()

		state := newStartupModel([]string{sqlPath}, filepath.Join(dir, "session.json"))
		state.chineseUI = true
		state.language = "zh-CN"
		state.command("Theme: Modern Dark")

		session, err := headless.Open(newConfig(state), nil, headless.Options{Scale: 2})
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		driver := session.Driver()
		if err := session.Resize(1280, 620); err != nil {
			t.Fatal(err)
		}
		doc := state.space.Current()
		waitUntilLargeIndexed(t, doc, driver)

		clickID(t, driver, editorID)
		lv := state.largeView(doc, 0)
		lv.anchor, lv.caret = 0, 0

		// Shift+PageDown twice to select across multiple viewports!
		if err := driver.Key(gfx.KeyPageDown, gfx.ModifierShift); err != nil {
			t.Fatal(err)
		}
		if err := driver.Key(gfx.KeyPageDown, gfx.ModifierShift); err != nil {
			t.Fatal(err)
		}
		state.invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if !lv.rangeActive || lv.rangeCaret <= lv.rangeAnchor {
			t.Fatalf("expected cross-viewport rangeActive, got active=%v anchor=%d caret=%d", lv.rangeActive, lv.rangeAnchor, lv.rangeCaret)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			t.Fatalf("large-file cross-viewport layout: %+v", problems)
		}
		saveShot(session, "02-largefile-sql-syntax-and-cross-viewport-select.png")

		state.command("Copy")
		if strings.Count(copiedText, "\n") < 25 {
			t.Fatalf("expected multi-screen copy >= 25 lines, got %d lines", strings.Count(copiedText, "\n"))
		}

		// Enable Large-File Overlay Editing and verify Save As...
		if err := doc.EnableOverlayEdit(); err != nil {
			t.Fatal(err)
		}
		if err := doc.Overlay().Insert(0, []byte("-- EXPORTED HEADER\n")); err != nil {
			t.Fatal(err)
		}
		saveAsTarget := filepath.Join(dir, "exported-dump.sql")
		state.saveLargeFilePicker = func(app.SaveFileOptions) (string, error) {
			return saveAsTarget, nil
		}
		state.save(state.space.Active, true)
		deadline := time.Now().Add(3 * time.Second)
		for state.largeSave != nil && time.Now().Before(deadline) {
			state.consumeOverlaySave()
			_ = driver.Pump()
			time.Sleep(10 * time.Millisecond)
		}
		exportedBytes, err := os.ReadFile(saveAsTarget)
		if err != nil || !strings.HasPrefix(string(exportedBytes), "-- EXPORTED HEADER\nSELECT id") {
			t.Fatalf("large-file Save As failed: err=%v", err)
		}

		// Restore threshold and verify .tar.gz multi-entry direct open & entry switch pill
		document.LargeFileThreshold = origThreshold
		state.openDocumentPaths([]string{tgzPath})
		state.invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(state.space.Current().Name, "ingress.log") {
			t.Fatalf("expected ingress.log opened first from .tar.gz, got %q", state.space.Current().Name)
		}
		clickID(t, driver, smartPillAction1ID)
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(state.space.Current().Name, "worker.json") {
			t.Fatalf("expected entry switch to worker.json, got %q", state.space.Current().Name)
		}
		document.LargeFileThreshold = 128
	}
	document.LargeFileThreshold = 64 << 20

	// =========================================================================
	// Campaign 2A: Compare 2.0 (26px Center Bridge Connectors + Inline Apply Hunk + Preview Syntax)
	// =========================================================================
	{
		dir := t.TempDir()
		state := newStartupModel(nil, filepath.Join(dir, "session.json"))
		state.chineseUI = true
		state.language = "zh-CN"
		state.command("Theme: Classic Light")

		doc := state.space.Current()
		state.languages[doc] = ".json"
		doc.Editor.Insert("{\n  \"service\": \"order-api\",\n  \"timeoutMs\": 1500,\n  \"retries\": 2,\n  \"region\": \"cn-east\"\n}\n")

		origClip := readCompareClipboard
		readCompareClipboard = func() (string, error) {
			return "{\n  \"service\": \"order-api\",\n  \"timeoutMs\": 5000,\n  \"retries\": 5,\n  \"circuitBreaker\": true,\n  \"region\": \"cn-east\"\n}\n", nil
		}
		defer func() { readCompareClipboard = origClip }()

		session, err := headless.Open(newConfig(state), nil, headless.Options{Scale: 2})
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		driver := session.Driver()
		if err := session.Resize(1280, 780); err != nil {
			t.Fatal(err)
		}

		state.command(compareClipboardCommand)
		state.invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			t.Fatalf("compare 2.0 layout: %+v", problems)
		}
		saveShot(session, "03-compare-v2-bridge-connectors-light.png")

		// Click inline bridge pill (←) WITHOUT clicking Next first!
		clickID(t, driver, compareBridgeApplyScope.At(0))
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(doc.Editor.String(), `"timeoutMs": 5000`) || !strings.Contains(doc.Editor.String(), `"circuitBreaker": true`) {
			t.Fatalf("inline bridge hunk apply failed:\n%s", doc.Editor.String())
		}
		// Clicking preview pane must NOT destroy comparison!
		clickID(t, driver, comparePreviewID)
		if state.comparison == nil {
			t.Fatal("clicking preview pane unexpectedly cleared comparison")
		}
	}

	// =========================================================================
	// Campaign 2B: Markdown Preview 2.0 (CJK Wrapping + Inline Code Pills + Checkboxes + Highlighted Code)
	// =========================================================================
	{
		dir := t.TempDir()
		mdPath := filepath.Join(dir, "architecture.md")
		mdContent := strings.Join([]string{
			"# VivaPad Top-Tier 架构演进说明",
			"",
			"这是一段完全不包含英文空格的超长中文技术说明段落，用于严格验证全新的中日英混排逐字折行排版引擎在窄分栏视口下能够自然优雅地多行折行显示，彻底告别旧版单行截断省略号问题。",
			"",
			"- [x] 已完成 **全语言跨行词法高亮** 与 `LineHighlighter` 增量缓存",
			"- [ ] 支持 *斜体强调*、~~旧版黑幕模态框~~ 与 [GitHub Release](https://github.com/caichangqing1120/vivapad)",
			"",
			"> 真正的旗舰级桌面工具追求毫秒级响应与呼吸感排版细节。",
			"",
			"```go",
			"func RunPipeline(input string) (Result, error) {",
			"    return pipeline.Execute(input, \"grep ERROR | uniq -c\")",
			"}",
			"```",
			"",
			"| 模块 | 延迟 | 内存占用 |",
			"| ---- | ---- | -------- |",
			"| 大文件引擎 | 0.8 ms | < 32 MiB |",
			"| 流式文本管道 | 0.3 ms | O(N) 流式 |",
		}, "\n")
		if err := os.WriteFile(mdPath, []byte(mdContent), 0o600); err != nil {
			t.Fatal(err)
		}

		state := newStartupModel([]string{mdPath}, filepath.Join(dir, "session.json"))
		state.chineseUI = true
		state.language = "zh-CN"
		state.markdownPreviewOpen = true
		state.command("Theme: Classic Light")

		session, err := headless.Open(newConfig(state), nil, headless.Options{Scale: 2})
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		driver := session.Driver()
		if err := session.Resize(1280, 820); err != nil {
			t.Fatal(err)
		}
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			t.Fatalf("markdown preview 2.0 layout: %+v", problems)
		}
		saveShot(session, "04-markdown-preview-v2-cjk-rich.png")
	}

	// =========================================================================
	// Campaign 2C: Dirty JSON Auto-Rescue Pill & Unicode Escape Selection Decode Popover
	// =========================================================================
	{
		dir := t.TempDir()
		state := newStartupModel(nil, filepath.Join(dir, "session.json"))
		state.chineseUI = true
		state.language = "zh-CN"
		state.command("Theme: Modern Dark")

		doc := state.space.Current()
		dirty := "{// upstream debug payload\n  service: 'payment-core',\n  ok: False,\n  reason: '\\u4f59\\u989d\\u4e0d\\u8db3',\n  tags: ['prod', 'urgent',],\n}"
		doc.Editor.Insert(dirty)
		// Select the \uXXXX sequence to trigger Unicode Escape Decode Popover simultaneously!
		rawStr := doc.Editor.String()
		uStart := strings.Index(rawStr, `\u4f59`)
		uEnd := uStart + len(`\u4f59\u989d\u4e0d\u8db3`)
		doc.Editor.SetSelection(text.Range{Start: doc.Editor.RuneIndex(uStart), End: doc.Editor.RuneIndex(uEnd)})

		session, err := headless.Open(newConfig(state), nil, headless.Options{Scale: 2})
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		driver := session.Driver()
		if err := session.Resize(1280, 760); err != nil {
			t.Fatal(err)
		}
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			t.Fatalf("dirty json & unicode decode popover layout: %+v", problems)
		}
		saveShot(session, "05-dirty-json-pill-and-unicode-decode.png")

		// Click Replace in Unicode Decode Popover, then click Repair & Format in Contextual Pill!
		clickID(t, driver, smartDecodeReplID)
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(doc.Editor.String(), "余额不足") {
			t.Fatalf("unicode decode replace did not produce 余额不足: %q", doc.Editor.String())
		}
		doc.Editor.SetSelection(text.Range{Start: 0, End: 0})
		state.invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		clickID(t, driver, smartPillAction1ID)
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(doc.Editor.String(), `"ok": false`) || !strings.Contains(doc.Editor.String(), `"service": "payment-core"`) {
			t.Fatalf("dirty json repair failed:\n%s", doc.Editor.String())
		}
	}

	// =========================================================================
	// Campaign 3A: De-Modalized Find/Replace in Files + Per-File Checkboxes + Live Find
	// =========================================================================
	{
		dir := t.TempDir()
		workDir, err := os.MkdirTemp("", "vp-repo-*")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(workDir)
		if shortWork, err := os.MkdirTemp("/tmp", "vp-repo-*"); err == nil {
			_ = os.RemoveAll(workDir)
			workDir = shortWork
			defer os.RemoveAll(shortWork)
		}
		fileA := filepath.Join(workDir, "alpha.go")
		fileB := filepath.Join(workDir, "beta.go")
		_ = os.WriteFile(fileA, []byte("package repo\nconst LegacyHost = \"old.internal\"\n"), 0o600)
		_ = os.WriteFile(fileB, []byte("package repo\nconst BackupHost = \"old.internal\"\n"), 0o600)

		state := newStartupModel([]string{fileA}, filepath.Join(dir, "session.json"))
		state.chineseUI = true
		state.language = "zh-CN"
		state.command("Theme: Classic Light")

		session, err := headless.Open(newConfig(state), nil, headless.Options{Scale: 2})
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		driver := session.Driver()
		if err := session.Resize(1280, 800); err != nil {
			t.Fatal(err)
		}

		state.command("Replace in Files...")
		state.filesRoot = text.NewEditor(workDir)
		state.query = text.NewEditor("old.internal")
		state.replacement = text.NewEditor("api.vivapad.dev")
		state.invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			t.Fatalf("de-modalized Replace in Files layout: %+v", problems)
		}
		saveShot(session, "06-demodalized-replace-in-files-sheet.png")

		clickID(t, driver, replacePreviewID)
		deadline := time.Now().Add(3 * time.Second)
		for !state.replaceConfirmOpen && time.Now().Before(deadline) {
			state.consumeFileSearch()
			_ = driver.Pump()
			time.Sleep(10 * time.Millisecond)
		}
		if !state.replaceConfirmOpen || len(state.replacePlan.Changes) != 2 {
			t.Fatalf("expected 2 files in replace preview, got open=%v plan=%+v", state.replaceConfirmOpen, state.replacePlan)
		}
		// Uncheck the second file (beta.go) via checkbox hit!
		clickID(t, driver, replaceFileCheckScope.At(1))
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		saveShot(session, "07-replace-preview-selective-checkboxes.png")

		clickID(t, driver, replaceConfirmID)
		for state.filesApplying && time.Now().Before(deadline) {
			state.consumeFileSearch()
			_ = driver.Pump()
			time.Sleep(10 * time.Millisecond)
		}
		gotA, _ := os.ReadFile(fileA)
		gotB, _ := os.ReadFile(fileB)
		if !strings.Contains(string(gotA), "api.vivapad.dev") {
			t.Fatalf("checked file alpha.go was not updated: %q", string(gotA))
		}
		if !strings.Contains(string(gotB), "old.internal") {
			t.Fatalf("unchecked file beta.go should have been excluded, got: %q", string(gotB))
		}
	}

	// =========================================================================
	// Campaign 3B: Horizontal Split (Top/Bottom), Drag-Tab-to-Split Preview & Cursor-Anchored Clipboard Card
	// =========================================================================
	{
		dir := t.TempDir()
		state := newStartupModel(nil, filepath.Join(dir, "session.json"))
		state.chineseUI = true
		state.language = "zh-CN"
		state.command("Theme: Modern Dark")

		topDoc := state.space.Current()
		state.languages[topDoc] = ".sql"
		topDoc.Editor.Insert("SELECT trace_id, service_name, latency_ms, status_code FROM gateway_access_logs WHERE latency_ms > 500 ORDER BY latency_ms DESC;\n")
		botDoc := state.space.NewDocument()
		state.languages[botDoc] = ".json"
		botDoc.Editor.Insert("{\n  \"trace_id\": \"tr-99812\",\n  \"latency_ms\": 1284,\n  \"upstream\": \"billing-v2\"\n}\n")

		state.recordClipboardHistory("SELECT COUNT(*) FROM gateway_access_logs;")
		state.recordClipboardHistory("curl -fsSL https://vivapad.dev/install.sh | sh")

		session, err := headless.Open(newConfig(state), nil, headless.Options{Scale: 2})
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		driver := session.Driver()
		if err := session.Resize(1280, 820); err != nil {
			t.Fatal(err)
		}

		// Trigger Horizontal Top/Bottom Split!
		state.command(splitHorizontallyCommand)
		state.invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if !state.splitEnabled || !state.splitHorizontal {
			t.Fatal("expected horizontal top/bottom split active")
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			t.Fatalf("horizontal top/bottom split layout: %+v", problems)
		}
		saveShot(session, "08-horizontal-top-bottom-split-dark.png")

		// Open backdrop-free cursor-anchored Clipboard History popover!
		state.command(clipboardRingCommand)
		state.invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			t.Fatalf("backdrop-free clipboard popover layout: %+v", problems)
		}
		saveShot(session, "09-backdrop-free-clipboard-popover.png")
		state.closeClipboardRingDialog()

		// Also verify Live Find-as-you-type + multi-line newline button (↵) + Drag-Tab-to-Split drop zone!
		state.command(splitHorizontallyCommand) // toggle off split first
		state.command("Replace...")
		state.invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		clickID(t, driver, queryID)
		if err := driver.Type("latency_ms"); err != nil {
			t.Fatal(err)
		}
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if state.liveSearchDoc == nil || state.liveSearchMark.End <= state.liveSearchMark.Start {
			t.Fatalf("expected live Find-as-you-type mark while typing into queryID, got doc=%v span=%+v", state.liveSearchDoc, state.liveSearchMark)
		}
		clickID(t, driver, replaceNewlineBtnID)
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if state.replacement.String() != "\n" {
			t.Fatalf("expected ↵ button to insert newline, got %q", state.replacement.String())
		}
		state.tabDragging = true
		state.tabDragDoc = botDoc
		state.tabDragX = 1100
		state.tabDragY = 420
		state.invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if state.tabDropSplitZone != 1 {
			t.Fatalf("expected right split drop zone = 1, got %d", state.tabDropSplitZone)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			t.Fatalf("live find + drag-tab-to-split preview layout: %+v", problems)
		}
		saveShot(session, "11-live-find-multiline-and-tab-split-dropzone.png")
		state.tabDragging = false
		state.tabDragDoc = nil
		state.tabDropSplitZone = 0
	}

	// =========================================================================
	// Campaign 4: Live Interactive Text Pipeline (Primary+\) & Unified Bottom Dock Switcher
	// =========================================================================
	{
		dir := t.TempDir()
		logPath := filepath.Join(dir, "production.jsonl")
		logLines := strings.Join([]string{
			`{"ts":"2026-12-06T00:01:01Z","level":"INFO","svc":"gateway","msg":"request ok"}`,
			`{"ts":"2026-12-06T00:01:02Z","level":"ERROR","svc":"order-svc","msg":"deadlock detected"}`,
			`{"ts":"2026-12-06T00:01:03Z","level":"ERROR","svc":"payment-svc","msg":"upstream 504"}`,
			`{"ts":"2026-12-06T00:01:04Z","level":"ERROR","svc":"order-svc","msg":"deadlock detected"}`,
			`{"ts":"2026-12-06T00:01:05Z","level":"WARN","svc":"auth-svc","msg":"token near expiry"}`,
			`{"ts":"2026-12-06T00:01:06Z","level":"ERROR","svc":"order-svc","msg":"deadlock detected"}`,
		}, "\n") + "\n"
		if err := os.WriteFile(logPath, []byte(logLines), 0o600); err != nil {
			t.Fatal(err)
		}

		state := newStartupModel([]string{logPath}, filepath.Join(dir, "session.json"))
		state.chineseUI = true
		state.language = "zh-CN"
		state.command("Theme: Modern Dark")

		session, err := headless.Open(newConfig(state), nil, headless.Options{Scale: 2})
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		driver := session.Driver()
		if err := session.Resize(1280, 820); err != nil {
			t.Fatal(err)
		}

		// Open Log Filter FIRST, then Find All Results, then Text Pipeline via Primary+\ chord!
		state.command(filterLinesCommand)
		state.applyLogFilterPreset(0) // ERROR preset
		deadline := time.Now().Add(2 * time.Second)
		for state.logFilter.running && time.Now().Before(deadline) {
			state.consumeLogFilter()
			_ = driver.Pump()
			time.Sleep(10 * time.Millisecond)
		}

		state.query = text.NewEditor("ERROR")
		state.findAllCurrent()
		state.invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}

		// Invoke Primary+\ shortcut chord to open Text Pipeline alongside Search Results & Log Filter!
		if _, err := driver.ShortcutChord(primary(), '\\'); err != nil {
			t.Fatal(err)
		}
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if !state.pipelineVisible() || len(state.activeBottomDocks()) != 3 {
			t.Fatalf("expected 3 coexisting bottom docks (results, logfilter, pipeline), got %v", state.activeBottomDocks())
		}

		clickID(t, driver, pipelineQueryID)
		if err := driver.Type(`grep ERROR | jq .svc | uniq -c`); err != nil {
			t.Fatal(err)
		}
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			t.Fatalf("text pipeline + bottom dock switcher 1280x820 layout: %+v", problems)
		}
		saveShot(session, "10-text-pipeline-and-bottom-dock-switcher.png")

		// Verify 960x640 compact layout check as well
		if err := session.Resize(960, 640); err != nil {
			t.Fatal(err)
		}
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) != 0 {
			t.Fatalf("text pipeline + bottom dock switcher 960x640 layout: %+v", problems)
		}
		if err := session.Resize(1280, 820); err != nil {
			t.Fatal(err)
		}

		// Click Apply to write pipeline output into document and verify single-step Undo!
		clickID(t, driver, pipelineApplyID)
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		doc := state.space.Current()
		if !strings.Contains(doc.Editor.String(), "3  order-svc") || !strings.Contains(doc.Editor.String(), "1  payment-svc") {
			t.Fatalf("pipeline Apply output unexpected:\n%s", doc.Editor.String())
		}
		if !doc.Editor.Undo() || doc.Editor.String() != logLines {
			t.Fatal("expected single-step Undo to restore original production.jsonl")
		}
	}
}

func waitUntilLargeIndexed(t *testing.T, doc *document.Document, driver *app.Driver) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !doc.LargeProgress().Done && time.Now().Before(deadline) {
		_ = driver.Pump()
		time.Sleep(5 * time.Millisecond)
	}
	if !doc.LargeProgress().Done {
		t.Fatal("large file index did not complete in time")
	}
}
