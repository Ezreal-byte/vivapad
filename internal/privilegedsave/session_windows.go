//go:build windows

package privilegedsave

import (
	"bufio"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

type winSession struct {
	dir   string
	addr  string
	token string
}

var activeWinSession *winSession

func saveViaSession(request Request, idle time.Duration) error {
	sessionMu.Lock()
	defer sessionMu.Unlock()

	if activeWinSession != nil {
		resp, err := sendWinRPC(activeWinSession.addr, helperRPCRequest{
			Token:   activeWinSession.token,
			Action:  "save",
			Request: request,
		})
		if err == nil {
			return mapRPCError(resp)
		}
		cleanupWinSessionLocked()
	}

	dir, err := os.MkdirTemp("", "vivapad-elevated-session-*")
	if err != nil {
		return err
	}
	readyFile := filepath.Join(dir, "ready.txt")
	bootstrapPath := filepath.Join(dir, "bootstrap.json")
	token, err := randomToken()
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	secs, ms := idleFields(idle)
	bootstrap := helperBootstrap{
		ReadyFile:    readyFile,
		Token:        token,
		ParentPID:    os.Getpid(),
		IdleSeconds:  secs,
		IdleMillis:   ms,
		FirstRequest: request,
	}
	data, err := json.Marshal(bootstrap)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	if err := os.WriteFile(bootstrapPath, data, 0600); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	defer os.Remove(bootstrapPath)

	if err := launchHelper(bootstrapPath, request.Target, idle); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	addrBytes, err := os.ReadFile(readyFile)
	_ = os.Remove(readyFile)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	addr := strings.TrimSpace(string(addrBytes))
	if addr == "" {
		_ = os.RemoveAll(dir)
		return errors.New("elevated save helper did not publish an address")
	}
	activeWinSession = &winSession{dir: dir, addr: addr, token: token}
	return nil
}

func closeActiveSessionLocked() {
	if activeWinSession == nil {
		return
	}
	_, _ = sendWinRPC(activeWinSession.addr, helperRPCRequest{
		Token:  activeWinSession.token,
		Action: "shutdown",
	})
	cleanupWinSessionLocked()
}

func hasActiveSessionLocked() bool {
	if activeWinSession == nil {
		return false
	}
	conn, err := net.DialTimeout("tcp", activeWinSession.addr, 150*time.Millisecond)
	if err != nil {
		cleanupWinSessionLocked()
		return false
	}
	_ = conn.Close()
	return true
}

func cleanupWinSessionLocked() {
	if activeWinSession == nil {
		return
	}
	dir := activeWinSession.dir
	activeWinSession = nil
	if strings.HasPrefix(filepath.Base(dir), "vivapad-elevated-session-") {
		_ = os.RemoveAll(dir)
	}
}

func sendActiveRawRPC(req helperRPCRequest) (helperRPCResponse, error) {
	sessionMu.Lock()
	session := activeWinSession
	sessionMu.Unlock()
	if session == nil {
		return helperRPCResponse{}, errors.New("no active session")
	}
	return sendWinRPC(session.addr, req)
}

func sendWinRPC(addr string, req helperRPCRequest) (helperRPCResponse, error) {
	var resp helperRPCResponse
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		return resp, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	line, err := json.Marshal(req)
	if err != nil {
		return resp, err
	}
	line = append(line, '\n')
	if _, err := conn.Write(line); err != nil {
		return resp, err
	}
	reader := bufio.NewReader(io.LimitReader(conn, 64<<10))
	raw, err := reader.ReadBytes('\n')
	if err != nil && len(raw) == 0 {
		return resp, err
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return resp, err
	}
	return resp, nil
}

func runHelperLaunch(bootstrapPath string) error {
	info, err := os.Lstat(bootstrapPath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 64<<10 {
		return errors.New("invalid helper bootstrap file")
	}
	raw, err := os.ReadFile(bootstrapPath)
	_ = os.Remove(bootstrapPath)
	if err != nil {
		return err
	}
	var bootstrap helperBootstrap
	if err := json.Unmarshal(raw, &bootstrap); err != nil {
		return err
	}
	if bootstrap.Token == "" || bootstrap.ParentPID <= 1 || !filepath.IsAbs(bootstrap.ReadyFile) {
		return errors.New("incomplete helper bootstrap configuration")
	}
	if err := Apply(bootstrap.FirstRequest); err != nil {
		return err
	}

	executable, err := resolveExecutable()
	if err != nil {
		return err
	}
	cfgR, cfgW, err := os.Pipe()
	if err != nil {
		return err
	}
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		cfgR.Close()
		cfgW.Close()
		return err
	}

	cmd := exec.Command(executable, helperDaemonFlag)
	cmd.SysProcAttr = &windows.SysProcAttr{
		CreationFlags: windows.CREATE_NO_WINDOW | windows.DETACHED_PROCESS,
	}
	cmd.Stdin = cfgR
	cmd.Stdout = devNull
	cmd.Stderr = devNull
	if err := cmd.Start(); err != nil {
		cfgR.Close()
		cfgW.Close()
		devNull.Close()
		return err
	}
	cfgR.Close()
	devNull.Close()

	cfgData, err := json.Marshal(helperConfig{
		ReadyFile:   bootstrap.ReadyFile,
		Token:       bootstrap.Token,
		ParentPID:   bootstrap.ParentPID,
		IdleSeconds: bootstrap.IdleSeconds,
		IdleMillis:  bootstrap.IdleMillis,
	})
	if err != nil {
		cfgW.Close()
		_ = cmd.Process.Kill()
		return err
	}
	_, writeErr := cfgW.Write(cfgData)
	closeErr := cfgW.Close()
	if writeErr != nil {
		_ = cmd.Process.Kill()
		return writeErr
	}
	if closeErr != nil {
		_ = cmd.Process.Kill()
		return closeErr
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(bootstrap.ReadyFile); err == nil && strings.TrimSpace(string(b)) != "" {
			return nil
		}
		time.Sleep(15 * time.Millisecond)
	}
	_ = cmd.Process.Kill()
	return errors.New("elevated save helper timed out before becoming ready")
}

func runHelperDaemon() error {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 64<<10))
	_ = os.Stdin.Close()
	if err != nil {
		return err
	}
	var cfg helperConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	if cfg.Token == "" || cfg.ParentPID <= 1 || !filepath.IsAbs(cfg.ReadyFile) {
		return errors.New("invalid helper daemon configuration")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()

	readyTmp := cfg.ReadyFile + ".tmp"
	if err := os.WriteFile(readyTmp, []byte(listener.Addr().String()+"\n"), 0600); err != nil {
		return err
	}
	if err := os.Rename(readyTmp, cfg.ReadyFile); err != nil {
		_ = os.Remove(readyTmp)
		return err
	}

	idleDur := configIdleDuration(cfg.IdleSeconds, cfg.IdleMillis)
	doneCh := make(chan struct{})
	activity := make(chan struct{}, 1)
	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			close(doneCh)
			_ = listener.Close()
		})
	}
	signalActivity := func() {
		select {
		case activity <- struct{}{}:
		default:
		}
	}

	go func() {
		idleTimer := time.NewTimer(idleDur)
		defer idleTimer.Stop()
		for {
			select {
			case <-doneCh:
				return
			case <-activity:
				if !idleTimer.Stop() {
					select {
					case <-idleTimer.C:
					default:
					}
				}
				idleTimer.Reset(idleDur)
			case <-idleTimer.C:
				stop()
				return
			}
		}
	}()

	go func() {
		h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(cfg.ParentPID))
		if err != nil {
			stop()
			return
		}
		defer windows.CloseHandle(h)
		_, _ = windows.WaitForSingleObject(h, windows.INFINITE)
		stop()
	}()

	for {
		conn, err := listener.Accept()
		if err != nil {
			select {
			case <-doneCh:
				return nil
			default:
				return err
			}
		}
		handleWinDaemonConn(conn, cfg, signalActivity, stop)
	}
}

func handleWinDaemonConn(conn net.Conn, cfg helperConfig, signalActivity, stop func()) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	reader := bufio.NewReader(io.LimitReader(conn, 64<<10))
	raw, err := reader.ReadBytes('\n')
	if len(raw) == 0 && err != nil {
		return
	}
	var req helperRPCRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return
	}
	if len(req.Token) != len(cfg.Token) || subtle.ConstantTimeCompare([]byte(req.Token), []byte(cfg.Token)) != 1 {
		writeWinRPCResponse(conn, helperRPCResponse{Error: "unauthorized helper request"})
		return
	}
	switch req.Action {
	case "shutdown":
		writeWinRPCResponse(conn, helperRPCResponse{OK: true})
		stop()
	case "save":
		signalActivity()
		writeWinRPCResponse(conn, makeRPCResponse(Apply(req.Request)))
	default:
		writeWinRPCResponse(conn, helperRPCResponse{Error: "unknown helper action"})
	}
}

func writeWinRPCResponse(conn net.Conn, resp helperRPCResponse) {
	data, err := json.Marshal(resp)
	if err != nil {
		return
	}
	data = append(data, '\n')
	_, _ = conn.Write(data)
}
