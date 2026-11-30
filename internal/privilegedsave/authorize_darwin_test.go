//go:build darwin

package privilegedsave

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuthorizationScriptQuotesUntrustedFileNames(t *testing.T) {
	target := filepath.Join(t.TempDir(), `hosts '; touch /tmp/unwanted; '`)
	command := shellQuote("/usr/bin/printf") + " '%s' " + shellQuote(target)
	output, err := exec.Command("sh", "-c", command).Output()
	if err != nil || string(output) != target {
		t.Fatalf("shell quote: %q, %v", output, err)
	}
	script := authorizationScript(command, target)
	if !strings.Contains(script, `with administrator privileges with prompt`) {
		t.Fatal("authorization prompt was omitted")
	}
	compiler := exec.Command("osacompile", "-e", script, "-o", filepath.Join(t.TempDir(), "authorization.scpt"))
	if output, err := compiler.CombinedOutput(); err != nil {
		t.Fatalf("AppleScript syntax: %v: %s", err, output)
	}
}
