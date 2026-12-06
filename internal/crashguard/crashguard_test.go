package crashguard

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProtectWritesReportRunsHooksAndMarksRead(t *testing.T) {
	dir := t.TempDir()
	ResetLogs()
	Install(dir, Meta{Version: "1.2.0-test", Commit: "abc123", Channel: "beta"})
	var exitCode atomic.Int32
	prevExit := SetExitFunc(func(code int) { exitCode.Store(int32(code)) })
	t.Cleanup(func() { SetExitFunc(prevExit) })

	var hookRan atomic.Bool
	unreg := RegisterEmergencyHook("flush-recovery", func() { hookRan.Store(true) })
	t.Cleanup(unreg)

	Log("opening tab count=%d", 2)
	Protect(func() {
		panic("boom synthetic crash")
	})

	if got := exitCode.Load(); got != 2 {
		t.Fatalf("exitCode = %d, want 2", got)
	}
	if !hookRan.Load() {
		t.Fatal("emergency hook did not run")
	}

	reports, err := UnreadReports(dir)
	if err != nil {
		t.Fatalf("UnreadReports: %v", err)
	}
	if len(reports) != 1 {
		t.Fatalf("len(reports) = %d, want 1", len(reports))
	}
	r := reports[0]
	if r.Summary != "boom synthetic crash" {
		t.Fatalf("summary = %q", r.Summary)
	}
	for _, want := range []string{"1.2.0-test", "beta", "abc123", "flush-recovery: ok", "opening tab count=2", "Stack Trace:"} {
		if !strings.Contains(r.Content, want) {
			t.Fatalf("report missing %q:\n%s", want, r.Content)
		}
	}

	if err := MarkAllRead(dir); err != nil {
		t.Fatalf("MarkAllRead: %v", err)
	}
	unread, err := UnreadReports(dir)
	if err != nil {
		t.Fatalf("UnreadReports after MarkAllRead: %v", err)
	}
	if len(unread) != 0 {
		t.Fatalf("expected 0 unread reports, got %d", len(unread))
	}
}

func TestEmergencyHookTimeoutAndNestedPanic(t *testing.T) {
	dir := t.TempDir()
	Install(dir, Meta{Version: "1.2.0"})
	prevTimeout := SetHookTimeout(40 * time.Millisecond)
	t.Cleanup(func() { SetHookTimeout(prevTimeout) })

	u1 := RegisterEmergencyHook("bad-hook", func() { panic("hook explode") })
	u2 := RegisterEmergencyHook("slow-hook", func() { time.Sleep(250 * time.Millisecond) })
	t.Cleanup(func() { u1(); u2() })

	start := time.Now()
	path := HandlePanic("outer")
	if time.Since(start) > 220*time.Millisecond {
		t.Fatalf("HandlePanic blocked too long: %s", time.Since(start))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "bad-hook: panicked (hook explode)") {
		t.Fatalf("missing nested hook panic note:\n%s", text)
	}
	if !strings.Contains(text, "slow-hook: timed out") {
		t.Fatalf("missing timeout note:\n%s", text)
	}
}

func TestRingBufferCapsAt200AndDiagnosticsSafe(t *testing.T) {
	ResetLogs()
	for i := 0; i < 250; i++ {
		Log("evt-%d", i)
	}
	logs := RecentLogs()
	if len(logs) != maxLogEntries {
		t.Fatalf("len(logs) = %d, want %d", len(logs), maxLogEntries)
	}
	if !strings.HasSuffix(logs[0], fmt.Sprintf("evt-%d", 50)) {
		t.Fatalf("oldest log = %q, want evt-50", logs[0])
	}
	if !strings.HasSuffix(logs[len(logs)-1], "evt-249") {
		t.Fatalf("newest log = %q, want evt-249", logs[len(logs)-1])
	}
	summary := DiagnosticSummary(Meta{Version: "1.2.0", Channel: "stable", Commit: "deadbeef"})
	if !strings.Contains(summary, "1.2.0 (stable)") || !strings.Contains(summary, "evt-249") {
		t.Fatalf("unexpected diagnostics summary:\n%s", summary)
	}
}

func TestProtectResultAndGo(t *testing.T) {
	dir := t.TempDir()
	Install(dir, Meta{Version: "1.2.0"})
	var exited atomic.Bool
	prev := SetExitFunc(func(int) { exited.Store(true) })
	t.Cleanup(func() { SetExitFunc(prev) })

	if got := ProtectResult(func() int { return 42 }, -1); got != 42 {
		t.Fatalf("got %d, want 42", got)
	}
	if got := ProtectResult(func() int { panic("fail") }, -1); got != -1 {
		t.Fatalf("got %d, want -1", got)
	}
	if !exited.Load() {
		t.Fatal("expected exit callback")
	}

	var workerExited atomic.Bool
	var hookTouched atomic.Bool
	unreg := RegisterEmergencyHook("ui-only-hook", func() { hookTouched.Store(true) })
	t.Cleanup(unreg)
	SetExitFunc(func(int) { workerExited.Store(true) })

	done := make(chan string, 1)
	prevWorker := SetWorkerPanicHandler(func(summary, reportPath string) {
		done <- summary + "|" + reportPath
	})
	t.Cleanup(func() { SetWorkerPanicHandler(prevWorker) })

	Go(func() { panic("bg crash") })
	select {
	case got := <-done:
		if !strings.HasPrefix(got, "bg crash|") {
			t.Fatalf("unexpected worker panic payload: %q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("background panic was not caught")
	}
	if workerExited.Load() {
		t.Fatal("background worker panic must not invoke process exit")
	}
	if hookTouched.Load() {
		t.Fatal("background worker panic must not run UI-thread emergency hooks")
	}
}
