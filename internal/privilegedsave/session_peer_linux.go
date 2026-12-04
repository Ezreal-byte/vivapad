//go:build linux

package privilegedsave

import (
	"fmt"
	"net"

	"golang.org/x/sys/unix"
)

func verifyPeerCred(conn *net.UnixConn, expectedPID, expectedUID int) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var verifyErr error
	if err := raw.Control(func(fd uintptr) {
		cred, err := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		if err != nil {
			verifyErr = err
			return
		}
		if cred.Pid != int32(expectedPID) || cred.Uid != uint32(expectedUID) {
			verifyErr = fmt.Errorf("unexpected peer pid=%d uid=%d", cred.Pid, cred.Uid)
			return
		}
	}); err != nil {
		return err
	}
	return verifyErr
}
