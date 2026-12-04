//go:build darwin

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
		pid, err := unix.GetsockoptInt(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERPID)
		if err != nil {
			verifyErr = err
			return
		}
		if pid != expectedPID {
			verifyErr = fmt.Errorf("unexpected peer pid %d", pid)
			return
		}
		cred, err := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
		if err != nil {
			verifyErr = err
			return
		}
		if cred.Uid != uint32(expectedUID) {
			verifyErr = fmt.Errorf("unexpected peer uid %d", cred.Uid)
			return
		}
	}); err != nil {
		return err
	}
	return verifyErr
}
