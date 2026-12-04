package privilegedsave

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("VIVAPAD_PRIVILEGEDSAVE_TEST_HELPER") == "1" {
		if handled, err := HandleCommandLine(os.Args[1:]); handled {
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			os.Exit(0)
		}
	}
	os.Exit(m.Run())
}

func installTestHelperSeam(t *testing.T) *int {
	t.Helper()
	t.Setenv("VIVAPAD_PRIVILEGEDSAVE_TEST_HELPER", "1")
	origLaunch := launchHelper
	origResolve := resolveExecutable
	origOneShot := oneShotAuthorize
	origTimeout := SessionIdleTimeout()

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	resolveExecutable = func() (string, error) { return exe, nil }
	launchHelper = func(bootstrapPath, _ string, _ time.Duration) error {
		calls++
		cmd := exec.Command(exe, helperLaunchFlag, bootstrapPath)
		output, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("test helper launch failed: %w: %s", err, output)
		}
		return nil
	}
	t.Cleanup(func() {
		CloseSession()
		launchHelper = origLaunch
		resolveExecutable = origResolve
		oneShotAuthorize = origOneShot
		SetSessionIdleTimeout(origTimeout)
	})
	return &calls
}

func TestSessionCachesHelperAcrossSavesAndShutsDownCleanly(t *testing.T) {
	calls := installTestHelperSeam(t)
	SetSessionIdleTimeout(30 * time.Second)

	target := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(target, []byte("v1"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Save(target, []byte("v1"), []byte("v2")); err != nil {
		t.Fatalf("first Save failed: %v", err)
	}
	if *calls != 1 || !SessionActive() {
		t.Fatalf("after first save: calls=%d active=%v", *calls, SessionActive())
	}

	// Second save reuses cached daemon without launching helper again.
	if err := Save(target, []byte("v2"), []byte("v3")); err != nil {
		t.Fatalf("second Save failed: %v", err)
	}
	if *calls != 1 {
		t.Fatalf("expected helper launch once across two saves, got %d", *calls)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "v3" {
		t.Fatalf("target content = %q, err=%v", data, err)
	}

	// Wrong token is rejected by daemon without modifying file.
	resp, err := sendActiveRawRPC(helperRPCRequest{
		Token:  "wrong-token",
		Action: "save",
		Request: Request{
			Target:  target,
			Payload: target,
			Before:  sha256.Sum256([]byte("v3")),
			After:   sha256.Sum256([]byte("v4")),
		},
	})
	if err != nil || resp.OK {
		t.Fatalf("expected unauthorized response, got resp=%+v err=%v", resp, err)
	}

	// Mismatched baseline returns ErrChanged directly without relaunching helper.
	if err := Save(target, []byte("stale"), []byte("v4")); !errors.Is(err, ErrChanged) {
		t.Fatalf("stale baseline err = %v, want ErrChanged", err)
	}
	if *calls != 1 {
		t.Fatalf("domain error should not trigger relaunch, calls=%d", *calls)
	}

	CloseSession()
	if SessionActive() {
		t.Fatal("expected SessionActive() == false after CloseSession()")
	}
}

func TestSessionIdleTimeoutExpiresAndOneShotModeBypassesCache(t *testing.T) {
	calls := installTestHelperSeam(t)
	SetSessionIdleTimeout(250 * time.Millisecond)

	target := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(target, []byte("a"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Save(target, []byte("a"), []byte("b")); err != nil {
		t.Fatalf("first Save failed: %v", err)
	}
	if *calls != 1 {
		t.Fatalf("calls = %d, want 1", *calls)
	}

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && SessionActive() {
		time.Sleep(40 * time.Millisecond)
	}
	if SessionActive() {
		t.Fatal("cached helper session did not expire after idle timeout")
	}

	if err := Save(target, []byte("b"), []byte("c")); err != nil {
		t.Fatalf("save after expiry failed: %v", err)
	}
	if *calls != 2 {
		t.Fatalf("expected relaunch after idle timeout, calls=%d", *calls)
	}

	// Disabling cache shuts down daemon and invokes oneShotAuthorize.
	oneShotCalls := 0
	oneShotAuthorize = func(req Request) error {
		oneShotCalls++
		return Apply(req)
	}
	SetSessionIdleTimeout(0)
	if SessionActive() {
		t.Fatal("expected SessionActive() == false when cache disabled")
	}
	if err := Save(target, []byte("c"), []byte("d")); err != nil {
		t.Fatalf("one-shot Save failed: %v", err)
	}
	if oneShotCalls != 1 || *calls != 2 || SessionActive() {
		t.Fatalf("oneShotCalls=%d helperCalls=%d active=%v", oneShotCalls, *calls, SessionActive())
	}
}
