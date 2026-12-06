package document

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAtomicSaveSurvivesSuddenKill launches a child process that repeatedly writes
// versioned payloads using writeAtomic and abruptly terminates it with Process.Kill
// (SIGKILL on Unix, TerminateProcess on Windows). After killing, the target file
// must always match either the original seed or a complete child payload — never
// a truncated or corrupted half-write.
func TestAtomicSaveSurvivesSuddenKill(t *testing.T) {
	if target := os.Getenv("VIVAPAD_CHAOS_SAVE_TARGET"); target != "" {
		payloadA := bytes.Repeat([]byte("ALPHA-0123456789\n"), 8192)
		payloadB := bytes.Repeat([]byte("BRAVO-9876543210\n"), 8192)
		readyFile := os.Getenv("VIVAPAD_CHAOS_READY_FILE")
		for i := 0; ; i++ {
			data := payloadA
			if i%2 == 1 {
				data = payloadB
			}
			if err := writeAtomic(target, data); err != nil {
				fmt.Fprintf(os.Stderr, "writeAtomic(%d): %v\n", i, err)
				os.Exit(3)
			}
			if i == 1 && readyFile != "" {
				_ = os.WriteFile(readyFile, []byte("ready"), 0o600)
			}
		}
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "important.txt")
	seed := bytes.Repeat([]byte("SEED-INIT-VALUE!\n"), 4096)
	payloadA := bytes.Repeat([]byte("ALPHA-0123456789\n"), 8192)
	payloadB := bytes.Repeat([]byte("BRAVO-9876543210\n"), 8192)
	if err := os.WriteFile(target, seed, 0o600); err != nil {
		t.Fatalf("write seed: %v", err)
	}

	for round := 0; round < 3; round++ {
		ready := filepath.Join(dir, fmt.Sprintf("ready-%d", round))
		cmd := exec.Command(exe, "-test.run=^TestAtomicSaveSurvivesSuddenKill$")
		cmd.Env = append(os.Environ(),
			"VIVAPAD_CHAOS_SAVE_TARGET="+target,
			"VIVAPAD_CHAOS_READY_FILE="+ready,
		)
		if err := cmd.Start(); err != nil {
			t.Fatalf("round %d start: %v", round, err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if _, statErr := os.Stat(ready); statErr == nil {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		// Give the worker a couple milliseconds so the kill overlaps mid-write.
		time.Sleep(time.Duration(round+1) * 3 * time.Millisecond)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()

		got, err := os.ReadFile(target)
		if err != nil {
			t.Fatalf("round %d target unreadable after kill: %v", round, err)
		}
		if !bytes.Equal(got, seed) && !bytes.Equal(got, payloadA) && !bytes.Equal(got, payloadB) {
			t.Fatalf("round %d corrupted target file after sudden kill (len=%d)", round, len(got))
		}
		// Any leftover temp sibling files must be cleanable without error.
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("readdir: %v", err)
		}
		for _, e := range entries {
			name := e.Name()
			if name == "important.txt" || strings.HasPrefix(name, "ready-") {
				continue
			}
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				t.Fatalf("round %d leftover temp %s not removable: %v", round, name, err)
			}
		}
	}
}
