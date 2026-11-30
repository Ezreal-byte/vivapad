package privilegedsave

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestApplyChecksSnapshotAndPreservesMode(t *testing.T) {
	root := t.TempDir()
	target, payload := filepath.Join(root, "hosts"), filepath.Join(root, "payload")
	if err := os.WriteFile(target, []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(payload, []byte("updated"), 0600); err != nil {
		t.Fatal(err)
	}
	originalInfo, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	request := Request{Target: target, Payload: payload, Before: sha256.Sum256([]byte("original")), After: sha256.Sum256([]byte("updated"))}
	if err := Apply(request); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	info, statErr := os.Stat(target)
	if err != nil || statErr != nil || string(data) != "updated" || info.Mode().Perm() != originalInfo.Mode().Perm() {
		t.Fatalf("save = %q, read=%v, stat=%v, mode=%v", data, err, statErr, info.Mode())
	}
	if err := Apply(request); !errors.Is(err, ErrChanged) {
		t.Fatalf("stale snapshot = %v", err)
	}
}

func TestApplyRefusesSymlinksReadOnlyAndChangedPayload(t *testing.T) {
	root := t.TempDir()
	target, payload := filepath.Join(root, "hosts"), filepath.Join(root, "payload")
	if err := os.WriteFile(target, []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(payload, []byte("updated"), 0600); err != nil {
		t.Fatal(err)
	}
	request := Request{Target: target, Payload: payload, Before: sha256.Sum256([]byte("original")), After: sha256.Sum256([]byte("updated"))}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(target, alias); err != nil {
		t.Skip(err)
	}
	request.Target = alias
	if err := Apply(request); err == nil {
		t.Fatal("followed target symlink")
	}
	request.Target = target
	if err := os.Chmod(target, 0400); err != nil {
		t.Fatal(err)
	}
	if err := Apply(request); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("read-only target = %v", err)
	}
	if err := os.Chmod(target, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(payload, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Apply(request); !errors.Is(err, ErrChanged) {
		t.Fatalf("tampered payload = %v", err)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "original" {
		t.Fatalf("original changed: %q %v", data, err)
	}
}
