//go:build darwin

package privilegedsave

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAuthorizationScriptQuotesUntrustedFileNames(t *testing.T) {
	target := filepath.Join(t.TempDir(), `hosts '; touch /tmp/unwanted; '`)
	command := shellQuote("/usr/bin/printf") + " '%s' " + shellQuote(target)
	output, err := exec.Command("sh", "-c", command).Output()
	if err != nil || string(output) != target {
		t.Fatalf("shell quote: %q, %v", output, err)
	}
	for _, script := range []string{
		authorizationScript(command, target),
		authorizationHelperScript(command, target, 10*time.Minute),
	} {
		if !strings.Contains(script, `with administrator privileges with prompt`) {
			t.Fatal("authorization prompt was omitted")
		}
		compiler := exec.Command("osacompile", "-e", script, "-o", filepath.Join(t.TempDir(), "authorization.scpt"))
		if output, err := compiler.CombinedOutput(); err != nil {
			t.Fatalf("AppleScript syntax: %v: %s", err, output)
		}
	}
	if !strings.Contains(authorizationHelperScript(command, target, 10*time.Minute), "10 min") {
		t.Fatal("helper prompt did not mention idle window")
	}
}
