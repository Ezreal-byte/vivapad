package privilegedsave

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"sync"
	"time"
)

// DefaultSessionIdleTimeout is how long an elevated save helper remains active
// after the most recent authorized write before shutting down automatically.
const DefaultSessionIdleTimeout = 10 * time.Minute

const (
	oneShotFlag      = "--vivapad-elevated-save"
	helperLaunchFlag = "--vivapad-elevated-helper-launch"
	helperDaemonFlag = "--vivapad-elevated-helper-daemon"
)

var (
	sessionMu          sync.Mutex
	sessionIdleTimeout = DefaultSessionIdleTimeout
	launchHelper       = authorizeHelper
	oneShotAuthorize   = authorize
	resolveExecutable  = os.Executable
)

type helperBootstrap struct {
	Socket       string  `json:"socket,omitempty"`
	ReadyFile    string  `json:"ready_file,omitempty"`
	Token        string  `json:"token"`
	ParentPID    int     `json:"parent_pid"`
	ClientUID    int     `json:"client_uid"`
	ClientGID    int     `json:"client_gid"`
	IdleSeconds  int     `json:"idle_seconds"`
	IdleMillis   int     `json:"idle_millis,omitempty"`
	FirstRequest Request `json:"first_request"`
}

type helperConfig struct {
	Socket      string `json:"socket,omitempty"`
	ReadyFile   string `json:"ready_file,omitempty"`
	Token       string `json:"token"`
	ParentPID   int    `json:"parent_pid"`
	ClientUID   int    `json:"client_uid"`
	ClientGID   int    `json:"client_gid"`
	IdleSeconds int    `json:"idle_seconds"`
	IdleMillis  int    `json:"idle_millis,omitempty"`
}

type helperRPCRequest struct {
	Token   string  `json:"token"`
	Action  string  `json:"action"`
	Request Request `json:"request,omitempty"`
}

type helperRPCResponse struct {
	OK         bool   `json:"ok"`
	Error      string `json:"error,omitempty"`
	Changed    bool   `json:"changed,omitempty"`
	Permission bool   `json:"permission,omitempty"`
}

// SetSessionIdleTimeout configures how long the elevated save session remains
// cached between saves. A non-positive duration disables session caching.
func SetSessionIdleTimeout(d time.Duration) {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	if d == sessionIdleTimeout {
		return
	}
	sessionIdleTimeout = d
	closeActiveSessionLocked()
}

// SessionIdleTimeout returns the current privileged save session idle timeout.
func SessionIdleTimeout() time.Duration {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	return sessionIdleTimeout
}

// CloseSession shuts down any cached privileged save helper immediately.
func CloseSession() {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	closeActiveSessionLocked()
}

// SessionActive reports whether a cached privileged save helper is alive.
func SessionActive() bool {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	return hasActiveSessionLocked()
}

// HandleCommandLine dispatches privileged-save helper invocations if args begin
// with a known elevated-save CLI flag.
func HandleCommandLine(args []string) (bool, error) {
	if len(args) == 0 {
		return false, nil
	}
	switch args[0] {
	case oneShotFlag:
		if len(args) != 2 {
			return true, errors.New("invalid authorized save request")
		}
		request, err := Decode(args[1])
		if err != nil {
			return true, err
		}
		return true, Apply(request)
	case helperLaunchFlag:
		if len(args) != 2 {
			return true, errors.New("invalid authorized helper launch request")
		}
		return true, runHelperLaunch(args[1])
	case helperDaemonFlag:
		if len(args) != 1 {
			return true, errors.New("invalid authorized helper daemon arguments")
		}
		return true, runHelperDaemon()
	default:
		return false, nil
	}
}

func authorizeWithSession(request Request) error {
	idle := SessionIdleTimeout()
	if idle <= 0 {
		return oneShotAuthorize(request)
	}
	return saveViaSession(request, idle)
}

func randomToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

func mapRPCError(resp helperRPCResponse) error {
	if resp.OK {
		return nil
	}
	if resp.Changed {
		return ErrChanged
	}
	if resp.Permission {
		return os.ErrPermission
	}
	if resp.Error != "" {
		return errors.New(resp.Error)
	}
	return errors.New("authorized helper failed")
}

func makeRPCResponse(err error) helperRPCResponse {
	if err == nil {
		return helperRPCResponse{OK: true}
	}
	return helperRPCResponse{
		Error:      err.Error(),
		Changed:    errors.Is(err, ErrChanged),
		Permission: errors.Is(err, os.ErrPermission),
	}
}

func idleFields(idle time.Duration) (seconds, millis int) {
	if idle <= 0 {
		return 0, 0
	}
	ms := int(idle / time.Millisecond)
	if ms <= 0 {
		ms = 1
	}
	secs := int(idle / time.Second)
	return secs, ms
}

func configIdleDuration(seconds, millis int) time.Duration {
	if millis > 0 {
		return time.Duration(millis) * time.Millisecond
	}
	if seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	return DefaultSessionIdleTimeout
}
