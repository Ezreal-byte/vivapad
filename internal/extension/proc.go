package extension

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

var (
	ErrInputTooLarge = errors.New("selection or document exceeds 16 MiB extension limit")
	ErrTooManyProcs  = errors.New("too many extension processes running")
	ErrTimedOut      = errors.New("extension timed out")
	ErrOutputTooBig  = errors.New("extension output exceeds 32 MiB limit")
)

// Runner executes extension processes cleanly with concurrency bounds and process-tree cleanup.
type Runner struct {
	sem     chan struct{}
	mu      sync.Mutex
	nextID  uint64
	cancels map[uint64]context.CancelFunc
}

func NewRunner() *Runner {
	return &Runner{
		sem:     make(chan struct{}, MaxConcurrentProcs),
		cancels: make(map[uint64]context.CancelFunc),
	}
}

// Close cancels and terminates all currently running extension invocations.
func (r *Runner) Close() {
	r.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(r.cancels))
	for _, cancel := range r.cancels {
		cancels = append(cancels, cancel)
	}
	r.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (r *Runner) registerCancel(cancel context.CancelFunc) uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	id := r.nextID
	r.cancels[id] = cancel
	return id
}

func (r *Runner) unregisterCancel(id uint64) {
	r.mu.Lock()
	delete(r.cancels, id)
	r.mu.Unlock()
}

func (r *Runner) Invoke(ctx context.Context, ext LoadedExtension, cmdSpec CommandSpec, req InvokeRequest) (InvokeResult, string, error) {
	if len(req.Input.Text) > MaxInputBytes {
		return InvokeResult{}, "", ErrInputTooLarge
	}
	select {
	case r.sem <- struct{}{}:
		defer func() { <-r.sem }()
	case <-ctx.Done():
		return InvokeResult{}, "", ctx.Err()
	default:
		return InvokeResult{}, "", ErrTooManyProcs
	}

	timeout := DefaultTimeout
	if cmdSpec.TimeoutMS > 0 {
		timeout = min(MaxTimeout, time.Duration(cmdSpec.TimeoutMS)*time.Millisecond)
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	id := r.registerCancel(cancel)
	defer r.unregisterCancel(id)

	cmd := exec.Command(ext.Executable, ext.Args...)
	cmd.Dir = ext.Dir
	cmd.Env = whitelistedEnv(ext.Manifest.Runtime.Env)
	configureProcessGroup(cmd)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return InvokeResult{}, "", err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return InvokeResult{}, "", err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return InvokeResult{}, "", err
	}

	handle, err := startProcess(cmd)
	if err != nil {
		return InvokeResult{}, "", err
	}

	reqLine, err := json.Marshal(req)
	if err != nil {
		killProcessTree(handle)
		_ = cmd.Wait()
		return InvokeResult{}, "", err
	}
	reqLine = append(reqLine, '\n')
	go func() {
		_, _ = stdin.Write(reqLine)
		_ = stdin.Close()
	}()

	type readOut struct {
		line     []byte
		overflow bool
		err      error
	}
	outCh := make(chan readOut, 1)
	errTail := &tailWriter{limit: MaxStderrBytes}
	errDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(errTail, stderr)
		close(errDone)
	}()
	go func() {
		line, overflow, rerr := readBoundedLine(stdout, maxOutputBytes)
		outCh <- readOut{line: line, overflow: overflow, err: rerr}
	}()

	var outRes readOut
	select {
	case <-runCtx.Done():
		killProcessTree(handle)
		_ = stdout.Close()
		_ = stderr.Close()
		<-outCh
		<-errDone
		_ = cmd.Wait()
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return InvokeResult{}, errTail.String(), ErrTimedOut
		}
		return InvokeResult{}, errTail.String(), runCtx.Err()
	case outRes = <-outCh:
	}

	if outRes.overflow {
		killProcessTree(handle)
		_ = stdout.Close()
		<-errDone
		_ = cmd.Wait()
		return InvokeResult{}, errTail.String(), ErrOutputTooBig
	}

	<-errDone
	waitErr := cmd.Wait()
	cleanupProcessHandle(handle)

	if len(outRes.line) == 0 {
		if waitErr != nil {
			msg := strings.TrimSpace(errTail.String())
			if msg != "" {
				return InvokeResult{}, msg, fmt.Errorf("extension failed: %w: %s", waitErr, SanitizeMessage(msg))
			}
			return InvokeResult{}, "", fmt.Errorf("extension failed: %w", waitErr)
		}
		if outRes.err != nil {
			return InvokeResult{}, errTail.String(), outRes.err
		}
		return InvokeResult{}, errTail.String(), errors.New("extension produced empty output")
	}

	var result InvokeResult
	if err := json.Unmarshal(outRes.line, &result); err != nil {
		return InvokeResult{}, errTail.String(), fmt.Errorf("invalid extension JSON response: %w", err)
	}
	if result.ID != "" && req.ID != "" && result.ID != req.ID {
		return InvokeResult{}, errTail.String(), fmt.Errorf("extension result id mismatch (%q != %q)", result.ID, req.ID)
	}
	if waitErr != nil && result.Status != "error" {
		return InvokeResult{}, errTail.String(), fmt.Errorf("extension exited non-zero: %w", waitErr)
	}
	return result, errTail.String(), nil
}

func readBoundedLine(r io.Reader, limit int) ([]byte, bool, error) {
	reader := bufio.NewReaderSize(r, 16<<10)
	var buf []byte
	for {
		chunk, err := reader.ReadSlice('\n')
		if len(buf)+len(chunk) > limit {
			return nil, true, nil
		}
		buf = append(buf, chunk...)
		if err == nil {
			return buf, false, nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			if errors.Is(err, io.EOF) {
				return buf, false, nil
			}
			return buf, false, err
		}
	}
}

func whitelistedEnv(extra map[string]string) []string {
	allow := []string{"PATH", "HOME", "USERPROFILE", "TEMP", "TMP", "LANG", "SystemRoot", "SYSTEMROOT"}
	env := make([]string, 0, len(allow)+len(extra))
	for _, key := range allow {
		if val, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+val)
		}
	}
	for k, v := range extra {
		if k != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

type tailWriter struct {
	mu    sync.Mutex
	limit int
	buf   []byte
}

func (w *tailWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(p) >= w.limit {
		w.buf = append(w.buf[:0], p[len(p)-w.limit:]...)
		return len(p), nil
	}
	w.buf = append(w.buf, p...)
	if len(w.buf) > w.limit {
		excess := len(w.buf) - w.limit
		copy(w.buf, w.buf[excess:])
		w.buf = w.buf[:w.limit]
	}
	return len(p), nil
}

func (w *tailWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return string(w.buf)
}
