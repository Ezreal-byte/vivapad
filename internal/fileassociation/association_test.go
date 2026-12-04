package fileassociation

import (
	"strings"
	"testing"
)

func TestExtensionlessCandidateDoesNotTakeOverDefault(t *testing.T) {
	entries := extensionlessEntries(`C:\Program Files\VivaPad\vivapad.exe`)
	if len(entries) != 3 {
		t.Fatalf("entries = %+v", entries)
	}
	for _, entry := range entries {
		if entry.Path == `Software\Classes\.` && entry.Name == "" {
			t.Fatal("registration must not change the user's default for extensionless files")
		}
	}
	if entries[0].Path != `Software\Classes\dev.vivapad.app.noext\shell\open\command` || entries[0].Value != `"C:\Program Files\VivaPad\vivapad.exe" "%1"` {
		t.Fatalf("open command = %+v", entries[0])
	}
	if !strings.Contains(entries[1].Path, `\.\OpenWithProgids`) || entries[1].Name != "dev.vivapad.app.noext" {
		t.Fatalf("extensionless candidate = %+v", entries[1])
	}
}

func TestExplorerContextAndDevExtensionsDoNotHijackDefaults(t *testing.T) {
	exe := `C:\Program Files\VivaPad\vivapad.exe`
	ctx := explorerContextEntries(exe)
	if len(ctx) != 3 || ctx[0].Value != "Edit with VivaPad" || ctx[2].Value != `"`+exe+`" "%1"` {
		t.Fatalf("explorerContextEntries = %+v", ctx)
	}
	devs := devExtensionEntries(exe)
	if len(devs) < 20 {
		t.Fatalf("expected expanded dev extensions, got %d entries", len(devs))
	}
	for _, entry := range devs {
		if entry.Name == "" && strings.HasPrefix(entry.Path, `Software\Classes\.`) && !strings.Contains(entry.Path, `OpenWithProgids`) {
			t.Fatalf("must not overwrite default association for %q", entry.Path)
		}
	}
}
