//go:build darwin || linux

package privilegedsave

import (
	"bufio"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type unixSession struct {
	dir    string
	socket string
	token  string
}

var activeUnixSession *unixSession

func saveViaSession(request Request, idle time.Duration) error {
	sessionMu.Lock()
	defer sessionMu.Unlock()

	if activeUnixSession != nil {
		resp, err := sendUnixRPC(activeUnixSession.socket, helperRPCRequest{
			Token:   activeUnixSession.token,
			Action:  "save",
			Request: request,
		})
		if err == nil {
			return mapRPCError(resp)
		}
		cleanupUnixSessionLocked()
	}

	dir, err := createUnixSessionDir()
	if err != nil {
		return err
	}
	sockPath := filepath.Join(dir, "h.sock")
	bootstrapPath := filepath.Join(dir, "bootstrap.json")
	token, err := randomToken()
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	secs, ms := idleFields(idle)
	bootstrap := helperBootstrap{
		Socket:       sockPath,
		Token:        token,
		ParentPID:    os.Getpid(),
		ClientUID:    os.Getuid(),
		ClientGID:    os.Getgid(),
		IdleSeconds:  secs,
		IdleMillis:   ms,
		FirstRequest: request,
	}
	data, err := json.Marshal(bootstrap)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	bf, err := os.OpenFile(bootstrapPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	if _, err := bf.Write(data); err != nil {
		bf.Close()
		_ = os.RemoveAll(dir)
		return err
	}
	if err := bf.Close(); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	defer os.Remove(bootstrapPath)

	if err := launchHelper(bootstrapPath, request.Target, idle); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	activeUnixSession = &unixSession{dir: dir, socket: sockPath, token: token}
	return nil
}

func closeActiveSessionLocked() {
	if activeUnixSession == nil {
		return
	}
	_, _ = sendUnixRPC(activeUnixSession.socket, helperRPCRequest{
		Token:  activeUnixSession.token,
		Action: "shutdown",
	})
	cleanupUnixSessionLocked()
}

func hasActiveSessionLocked() bool {
	if activeUnixSession == nil {
		return false
	}
	if _, err := os.Stat(activeUnixSession.socket); err != nil {
		cleanupUnixSessionLocked()
		return false
	}
	return true
}

func cleanupUnixSessionLocked() {
	if activeUnixSession == nil {
		return
	}
	dir := activeUnixSession.dir
	activeUnixSession = nil
	removeSafeSessionDir(dir)
}

func createUnixSessionDir() (string, error) {
	dir, err := os.MkdirTemp("", "vivapad-elevated-session-*")
	if err != nil {
		return "", err
	}
	if len(filepath.Join(dir, "h.sock")) > 96 {
		_ = os.RemoveAll(dir)
		dir, err = os.MkdirTemp("/tmp", "vp-*")
		if err != nil {
			return "", err
		}
	}
	if err := os.Chmod(dir, 0700); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

func removeSafeSessionDir(dir string) {
	if dir == "" {
		return
	}
	base := filepath.Base(dir)
	if !strings.HasPrefix(base, "vivapad-elevated-session-") && !strings.HasPrefix(base, "vp-") {
		return
	}
	_ = os.RemoveAll(dir)
}

func sendActiveRawRPC(req helperRPCRequest) (helperRPCResponse, error) {
	sessionMu.Lock()
	session := activeUnixSession
	sessionMu.Unlock()
	if session == nil {
		return helperRPCResponse{}, errors.New("no active session")
	}
	return sendUnixRPC(session.socket, req)
}

func sendUnixRPC(sockPath string, req helperRPCRequest) (helperRPCResponse, error) {
	var resp helperRPCResponse
	conn, err := net.DialTimeout("unix", sockPath, 3*time.Second)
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

func verifyPayloadUID(payloadPath string, clientUID int) error {
	info, err := os.Lstat(payloadPath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return errors.New("authorized save payload is not a private regular file")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != clientUID {
		return errors.New("authorized save payload owner mismatch")
	}
	return nil
}

func runHelperLaunch(bootstrapPath string) error {
	info, err := os.Lstat(bootstrapPath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 64<<10 {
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
	if bootstrap.Token == "" || bootstrap.ParentPID <= 1 || !filepath.IsAbs(bootstrap.Socket) {
		return errors.New("incomplete helper bootstrap configuration")
	}
	if err := verifyPayloadUID(bootstrap.FirstRequest.Payload, bootstrap.ClientUID); err != nil {
		return err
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
	readyR, readyW, err := os.Pipe()
	if err != nil {
		cfgR.Close()
		cfgW.Close()
		return err
	}
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		cfgR.Close()
		cfgW.Close()
		readyR.Close()
		readyW.Close()
		return err
	}

	cmd := exec.Command(executable, helperDaemonFlag)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdin = cfgR
	cmd.Stdout = devNull
	cmd.Stderr = devNull
	cmd.ExtraFiles = []*os.File{readyW}

	if err := cmd.Start(); err != nil {
		cfgR.Close()
		cfgW.Close()
		readyR.Close()
		readyW.Close()
		devNull.Close()
		return err
	}
	cfgR.Close()
	readyW.Close()
	devNull.Close()

	cfgData, err := json.Marshal(helperConfig{
		Socket:      bootstrap.Socket,
		Token:       bootstrap.Token,
		ParentPID:   bootstrap.ParentPID,
		ClientUID:   bootstrap.ClientUID,
		ClientGID:   bootstrap.ClientGID,
		IdleSeconds: bootstrap.IdleSeconds,
		IdleMillis:  bootstrap.IdleMillis,
	})
	if err != nil {
		cfgW.Close()
		readyR.Close()
		_ = cmd.Process.Kill()
		return err
	}
	_, writeErr := cfgW.Write(cfgData)
	closeErr := cfgW.Close()
	if writeErr != nil {
		readyR.Close()
		_ = cmd.Process.Kill()
		return writeErr
	}
	if closeErr != nil {
		readyR.Close()
		_ = cmd.Process.Kill()
		return closeErr
	}

	readyCh := make(chan error, 1)
	go func() {
		line, rerr := bufio.NewReader(readyR).ReadString('\n')
		if rerr != nil {
			readyCh <- rerr
			return
		}
		if line != "READY\n" {
			readyCh <- fmt.Errorf("unexpected helper readiness marker %q", line)
			return
		}
		readyCh <- nil
	}()

	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	defer readyR.Close()
	select {
	case err := <-readyCh:
		if err != nil {
			_ = cmd.Process.Kill()
			return err
		}
		return nil
	case <-timer.C:
		_ = cmd.Process.Kill()
		return errors.New("elevated save helper timed out before becoming ready")
	}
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
	if cfg.Token == "" || cfg.ParentPID <= 1 || !filepath.IsAbs(cfg.Socket) {
		return errors.New("invalid helper daemon configuration")
	}
	_ = os.Remove(cfg.Socket)
	listener, err := net.Listen("unix", cfg.Socket)
	if err != nil {
		return err
	}
	if err := os.Chmod(cfg.Socket, 0600); err != nil {
		_ = listener.Close()
		_ = os.Remove(cfg.Socket)
		return err
	}
	if os.Geteuid() == 0 {
		if err := os.Chown(cfg.Socket, cfg.ClientUID, cfg.ClientGID); err != nil {
			_ = listener.Close()
			_ = os.Remove(cfg.Socket)
			return err
		}
	}

	ready := os.NewFile(3, "ready")
	if ready != nil {
		_, _ = io.WriteString(ready, "READY\n")
		_ = ready.Close()
	}

	defer func() {
		_ = listener.Close()
		_ = os.Remove(cfg.Socket)
		removeSafeSessionDir(filepath.Dir(cfg.Socket))
	}()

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
		parentTick := time.NewTicker(500 * time.Millisecond)
		defer parentTick.Stop()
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
			case <-parentTick.C:
				if !parentAlive(cfg.ParentPID) {
					stop()
					return
				}
			}
		}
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
		handleUnixDaemonConn(conn, cfg, signalActivity, stop)
	}
}

func handleUnixDaemonConn(conn net.Conn, cfg helperConfig, signalActivity, stop func()) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	uconn, ok := conn.(*net.UnixConn)
	if !ok {
		return
	}
	if err := verifyPeerCred(uconn, cfg.ParentPID, cfg.ClientUID); err != nil {
		return
	}
	reader := bufio.NewReader(io.LimitReader(uconn, 64<<10))
	raw, err := reader.ReadBytes('\n')
	if len(raw) == 0 && err != nil {
		return
	}
	var req helperRPCRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return
	}
	if len(req.Token) != len(cfg.Token) || subtle.ConstantTimeCompare([]byte(req.Token), []byte(cfg.Token)) != 1 {
		writeUnixRPCResponse(uconn, helperRPCResponse{Error: "unauthorized helper request"})
		return
	}
	switch req.Action {
	case "shutdown":
		writeUnixRPCResponse(uconn, helperRPCResponse{OK: true})
		stop()
	case "save":
		signalActivity()
		if err := verifyPayloadUID(req.Request.Payload, cfg.ClientUID); err != nil {
			writeUnixRPCResponse(uconn, makeRPCResponse(err))
			return
		}
		writeUnixRPCResponse(uconn, makeRPCResponse(Apply(req.Request)))
	default:
		writeUnixRPCResponse(uconn, helperRPCResponse{Error: "unknown helper action"})
	}
}

func writeUnixRPCResponse(conn net.Conn, resp helperRPCResponse) {
	data, err := json.Marshal(resp)
	if err != nil {
		return
	}
	data = append(data, '\n')
	_, _ = conn.Write(data)
}

func parentAlive(pid int) bool {
	if pid <= 1 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
