package crashguard

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxLogEntries      = 200
	defaultHookTimeout = 500 * time.Millisecond
	reportFilePrefix   = "crash-"
	reportFileSuffix   = ".txt"
	seenIndexFileName  = "seen.json"
	maxStoredReports   = 25
	maxReportReadBytes = 256 << 10
)

// Meta identifies the running VivaPad binary without including user files or paths.
type Meta struct {
	Version     string
	Commit      string
	Channel     string
	VivaVersion string
	OS          string
	Arch        string
}

// Report describes a persisted crash report file.
type Report struct {
	Name    string
	Path    string
	ModTime time.Time
	Size    int64
	Summary string
	Content string
}

type hookEntry struct {
	id   uint64
	name string
	fn   func()
}

type guardState struct {
	mu          sync.Mutex
	dir         string
	meta        Meta
	installed   bool
	exitFn      func(int)
	workerFn    func(summary, reportPath string)
	hookTimeout time.Duration
	nextHookID  uint64
	hooks       []hookEntry
	logs        [maxLogEntries]string
	logHead     int
	logCount    int
	lastReport  string
}

var global = &guardState{
	exitFn:      os.Exit,
	hookTimeout: defaultHookTimeout,
}

func normalizeMeta(m Meta) Meta {
	if m.OS == "" {
		m.OS = runtime.GOOS
	}
	if m.Arch == "" {
		m.Arch = runtime.GOARCH
	}
	if m.VivaVersion == "" {
		m.VivaVersion = detectVivaVersion()
	}
	if m.Version == "" {
		m.Version = "unknown"
	}
	if m.Channel == "" {
		m.Channel = "development"
	}
	if m.Commit == "" {
		m.Commit = "unknown"
	}
	return m
}

func detectVivaVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, dep := range info.Deps {
		if dep.Path == "github.com/vivaui/viva" {
			if dep.Replace != nil && dep.Replace.Version != "" {
				return dep.Replace.Version
			}
			if dep.Version != "" {
				return dep.Version
			}
		}
	}
	return "unknown"
}

// Install configures the directory and build metadata for crash reports.
func Install(dir string, meta Meta) {
	global.mu.Lock()
	defer global.mu.Unlock()
	global.dir = dir
	global.meta = normalizeMeta(meta)
	global.installed = dir != ""
	if dir != "" {
		_ = os.MkdirAll(dir, 0o700)
	}
}

// SetExitFunc overrides the exit function invoked after handling a fatal panic.
// Passing nil restores os.Exit. Primarily used by tests.
func SetExitFunc(fn func(int)) func(int) {
	global.mu.Lock()
	defer global.mu.Unlock()
	prev := global.exitFn
	if fn == nil {
		global.exitFn = os.Exit
	} else {
		global.exitFn = fn
	}
	return prev
}

// SetHookTimeout overrides how long emergency hooks may run during a panic.
func SetHookTimeout(d time.Duration) time.Duration {
	global.mu.Lock()
	defer global.mu.Unlock()
	prev := global.hookTimeout
	if d > 0 {
		global.hookTimeout = d
	}
	return prev
}

// Dir returns the currently configured crash report directory.
func Dir() string {
	global.mu.Lock()
	defer global.mu.Unlock()
	return global.dir
}

// LastReportPath returns the path written by the most recent HandlePanic call.
func LastReportPath() string {
	global.mu.Lock()
	defer global.mu.Unlock()
	return global.lastReport
}

// Log appends a sanitized single-line diagnostic entry into the 200-entry ring buffer.
// Callers must never pass user document contents or local file paths.
func Log(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	msg = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(strings.TrimSpace(msg))
	if msg == "" {
		return
	}
	entry := time.Now().UTC().Format("15:04:05.000") + " " + msg
	global.mu.Lock()
	global.logs[global.logHead] = entry
	global.logHead = (global.logHead + 1) % maxLogEntries
	if global.logCount < maxLogEntries {
		global.logCount++
	}
	global.mu.Unlock()
}

// RecentLogs returns up to maxLogEntries buffered diagnostic lines in chronological order.
func RecentLogs() []string {
	global.mu.Lock()
	defer global.mu.Unlock()
	return recentLogsLocked()
}

func recentLogsLocked() []string {
	if global.logCount == 0 {
		return nil
	}
	out := make([]string, global.logCount)
	start := (global.logHead - global.logCount + maxLogEntries) % maxLogEntries
	for i := 0; i < global.logCount; i++ {
		out[i] = global.logs[(start+i)%maxLogEntries]
	}
	return out
}

// ResetLogs clears the internal diagnostic ring buffer.
func ResetLogs() {
	global.mu.Lock()
	defer global.mu.Unlock()
	global.logHead = 0
	global.logCount = 0
}

// RegisterEmergencyHook registers a callback executed during panic handling
// (e.g. synchronously flushing recovery.json). Returns an unregister function.
func RegisterEmergencyHook(name string, fn func()) func() {
	if fn == nil {
		return func() {}
	}
	global.mu.Lock()
	global.nextHookID++
	id := global.nextHookID
	global.hooks = append(global.hooks, hookEntry{id: id, name: name, fn: fn})
	global.mu.Unlock()
	return func() {
		global.mu.Lock()
		defer global.mu.Unlock()
		for i, h := range global.hooks {
			if h.id == id {
				global.hooks = append(global.hooks[:i], global.hooks[i+1:]...)
				return
			}
		}
	}
}

// Protect runs fn inside a panic guard. On panic it runs emergency hooks,
// writes a crash report, and calls the configured exit function.
func Protect(fn func()) {
	if fn == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			exitFn := handlePanicAndExit(r)
			exitFn(2)
		}
	}()
	fn()
}

// ProtectResult runs fn inside a panic guard and returns fallback if exitFn returns (in tests).
func ProtectResult[T any](fn func() T, fallback T) (res T) {
	if fn == nil {
		return fallback
	}
	res = fallback
	defer func() {
		if r := recover(); r != nil {
			exitFn := handlePanicAndExit(r)
			exitFn(2)
		}
	}()
	return fn()
}

// SetWorkerPanicHandler registers an optional non-fatal callback invoked when
// a background goroutine spawned via Go panics. Unlike Protect, Go isolates the
// worker failure without running UI-thread emergency hooks or terminating the process.
func SetWorkerPanicHandler(fn func(summary, reportPath string)) func(summary, reportPath string) {
	global.mu.Lock()
	defer global.mu.Unlock()
	prev := global.workerFn
	global.workerFn = fn
	return prev
}

// Go spawns a background goroutine whose panics are isolated, logged to a crash
// report, and reported via SetWorkerPanicHandler without terminating the editor.
func Go(fn func()) {
	if fn == nil {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				HandleWorkerPanic(r)
			}
		}()
		fn()
	}()
}

// HandleWorkerPanic records an isolated background-worker crash report without
// invoking UI-thread emergency hooks or exiting the process.
func HandleWorkerPanic(recovered any) string {
	stack := debug.Stack()
	summary := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(strings.TrimSpace(fmt.Sprintf("%v", recovered)))
	Log("worker panic isolated: %s", summary)

	global.mu.Lock()
	dir := global.dir
	meta := normalizeMeta(global.meta)
	logs := recentLogsLocked()
	workerFn := global.workerFn
	global.mu.Unlock()

	notes := []string{"- background-worker: isolated (editor process preserved)"}
	path := persistCrashReport(dir, meta, recovered, stack, notes, logs)
	if workerFn != nil {
		func() {
			defer func() { _ = recover() }()
			workerFn(summary, path)
		}()
	}
	return path
}

// HandlePanic records a crash report and executes emergency hooks without exiting.
func HandlePanic(recovered any) string {
	stack := debug.Stack()
	global.mu.Lock()
	dir := global.dir
	meta := normalizeMeta(global.meta)
	hooks := append([]hookEntry(nil), global.hooks...)
	timeout := global.hookTimeout
	logs := recentLogsLocked()
	global.mu.Unlock()

	hookNotes := runEmergencyHooks(hooks, timeout)
	return persistCrashReport(dir, meta, recovered, stack, hookNotes, logs)
}

func persistCrashReport(dir string, meta Meta, recovered any, stack []byte, hookNotes, logs []string) string {
	now := time.Now().UTC()
	reportText := formatCrashReport(now, meta, recovered, stack, hookNotes, logs)
	if dir == "" {
		return ""
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ""
	}
	name := fmt.Sprintf("%s%s%s", reportFilePrefix, now.Format("20060102-150405.000"), reportFileSuffix)
	path := filepath.Join(dir, name)
	// Avoid overwriting if multiple panics occur within the same millisecond.
	for suffix := 1; ; suffix++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			break
		}
		path = filepath.Join(dir, fmt.Sprintf("%s%s-%d%s", reportFilePrefix, now.Format("20060102-150405.000"), suffix, reportFileSuffix))
	}
	if err := os.WriteFile(path, []byte(reportText), 0o600); err != nil {
		return ""
	}
	pruneOldReports(dir, maxStoredReports)
	global.mu.Lock()
	global.lastReport = path
	global.mu.Unlock()
	return path
}

func handlePanicAndExit(recovered any) func(int) {
	_ = HandlePanic(recovered)
	global.mu.Lock()
	exitFn := global.exitFn
	global.mu.Unlock()
	if exitFn == nil {
		return os.Exit
	}
	return exitFn
}

func runEmergencyHooks(hooks []hookEntry, timeout time.Duration) []string {
	if len(hooks) == 0 {
		return nil
	}
	if timeout <= 0 {
		timeout = defaultHookTimeout
	}
	var notesMu sync.Mutex
	notes := make([]string, len(hooks))
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i, h := range hooks {
			status := runSingleHook(h)
			notesMu.Lock()
			notes[i] = fmt.Sprintf("- %s: %s", h.name, status)
			notesMu.Unlock()
		}
	}()
	select {
	case <-done:
		notesMu.Lock()
		out := append([]string(nil), notes...)
		notesMu.Unlock()
		return out
	case <-time.After(timeout):
		notesMu.Lock()
		defer notesMu.Unlock()
		out := make([]string, 0, len(hooks))
		for i, h := range hooks {
			if notes[i] != "" {
				out = append(out, notes[i])
			} else {
				out = append(out, fmt.Sprintf("- %s: timed out after %s", h.name, timeout))
			}
		}
		return out
	}
}

func runSingleHook(h hookEntry) (status string) {
	status = "ok"
	defer func() {
		if r := recover(); r != nil {
			status = fmt.Sprintf("panicked (%v)", r)
		}
	}()
	h.fn()
	return status
}

func formatCrashReport(now time.Time, meta Meta, recovered any, stack []byte, hookNotes, logs []string) string {
	var b strings.Builder
	b.WriteString("VivaPad Crash Report\n")
	b.WriteString("====================\n")
	fmt.Fprintf(&b, "Timestamp:    %s\n", now.Format(time.RFC3339Nano))
	fmt.Fprintf(&b, "Version:      %s (%s)\n", meta.Version, meta.Channel)
	fmt.Fprintf(&b, "Commit:       %s\n", meta.Commit)
	fmt.Fprintf(&b, "Viva:         %s\n", meta.VivaVersion)
	fmt.Fprintf(&b, "Platform:     %s/%s\n", meta.OS, meta.Arch)
	fmt.Fprintf(&b, "Go:           %s\n", runtime.Version())
	fmt.Fprintf(&b, "Goroutines:   %d\n", runtime.NumGoroutine())
	fmt.Fprintf(&b, "Panic:        %v\n", recovered)
	if len(hookNotes) > 0 {
		b.WriteString("\nEmergency Recovery Hooks:\n")
		for _, line := range hookNotes {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	if len(logs) > 0 {
		fmt.Fprintf(&b, "\nRecent Internal Events (%d):\n", len(logs))
		for _, line := range logs {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	b.WriteString("\nStack Trace:\n")
	b.Write(stack)
	if len(stack) == 0 || stack[len(stack)-1] != '\n' {
		b.WriteByte('\n')
	}
	return b.String()
}

// DiagnosticSummary formats a privacy-safe diagnostic snippet suitable for
// pasting into chat groups or GitHub issues (never includes document contents or paths).
func DiagnosticSummary(meta Meta) string {
	meta = normalizeMeta(meta)
	logs := RecentLogs()
	var b strings.Builder
	b.WriteString("VivaPad Diagnostics\n")
	fmt.Fprintf(&b, "- Version: %s (%s)\n", meta.Version, meta.Channel)
	fmt.Fprintf(&b, "- Commit: %s\n", meta.Commit)
	fmt.Fprintf(&b, "- Viva: %s\n", meta.VivaVersion)
	fmt.Fprintf(&b, "- Platform: %s/%s\n", meta.OS, meta.Arch)
	fmt.Fprintf(&b, "- Go: %s\n", runtime.Version())
	fmt.Fprintf(&b, "- CPUs / Goroutines: %d / %d\n", runtime.NumCPU(), runtime.NumGoroutine())
	if len(logs) > 0 {
		tail := logs
		if len(tail) > 30 {
			tail = tail[len(tail)-30:]
		}
		fmt.Fprintf(&b, "- Recent Events (%d):\n", len(tail))
		for _, line := range tail {
			b.WriteString("  ")
			b.WriteString(line)
			b.WriteByte('\n')
		}
	} else {
		b.WriteString("- Recent Events: none\n")
	}
	return b.String()
}

type seenIndex struct {
	Seen []string `json:"seen"`
}

func loadSeen(dir string) map[string]bool {
	out := make(map[string]bool)
	raw, err := os.ReadFile(filepath.Join(dir, seenIndexFileName))
	if err != nil {
		return out
	}
	var idx seenIndex
	if json.Unmarshal(raw, &idx) != nil {
		return out
	}
	for _, name := range idx.Seen {
		out[name] = true
	}
	return out
}

func saveSeen(dir string, seen map[string]bool) error {
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	data, err := json.Marshal(seenIndex{Seen: names})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, seenIndexFileName), data, 0o600)
}

func listReportFiles(dir string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []os.DirEntry
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, reportFilePrefix) && strings.HasSuffix(name, reportFileSuffix) {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() > out[j].Name() })
	return out, nil
}

func pruneOldReports(dir string, keep int) {
	if keep <= 0 {
		return
	}
	files, err := listReportFiles(dir)
	if err != nil || len(files) <= keep {
		return
	}
	for _, f := range files[keep:] {
		_ = os.Remove(filepath.Join(dir, f.Name()))
	}
}

// UnreadReports returns crash reports in dir that have not yet been marked read,
// ordered newest-first.
func UnreadReports(dir string) ([]Report, error) {
	if dir == "" {
		return nil, nil
	}
	files, err := listReportFiles(dir)
	if err != nil || len(files) == 0 {
		return nil, err
	}
	seen := loadSeen(dir)
	var out []Report
	for _, f := range files {
		if seen[f.Name()] {
			continue
		}
		full := filepath.Join(dir, f.Name())
		info, err := f.Info()
		if err != nil {
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		if len(data) > maxReportReadBytes {
			data = data[:maxReportReadBytes]
		}
		content := string(data)
		out = append(out, Report{
			Name:    f.Name(),
			Path:    full,
			ModTime: info.ModTime(),
			Size:    info.Size(),
			Summary: extractPanicSummary(content),
			Content: content,
		})
	}
	return out, nil
}

// MarkAllRead records all existing crash report files in dir as seen.
func MarkAllRead(dir string) error {
	if dir == "" {
		return nil
	}
	files, err := listReportFiles(dir)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		seen[f.Name()] = true
	}
	return saveSeen(dir, seen)
}

func extractPanicSummary(content string) string {
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "Panic:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Panic:"))
		}
	}
	return "unexpected panic"
}
