//go:build darwin || linux

package extension

import (
	"os/exec"
	"syscall"
	"time"
)

var killGracePeriod = 1 * time.Second

type processHandle struct {
	pgid int
}

func configureProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func startProcess(cmd *exec.Cmd) (processHandle, error) {
	if err := cmd.Start(); err != nil {
		return processHandle{}, err
	}
	return processHandle{pgid: cmd.Process.Pid}, nil
}

func killProcessTree(h processHandle) {
	if h.pgid <= 0 {
		return
	}
	_ = syscall.Kill(-h.pgid, syscall.SIGTERM)
	deadline := time.Now().Add(killGracePeriod)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(-h.pgid, 0); err != nil {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	_ = syscall.Kill(-h.pgid, syscall.SIGKILL)
}

func cleanupProcessHandle(processHandle) {}
