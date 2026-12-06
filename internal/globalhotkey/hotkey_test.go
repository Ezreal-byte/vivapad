package globalhotkey

import "testing"

func TestParseAndCanonicalFormat(t *testing.T) {
	spec, err := Parse("ctrl+opt+space")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if spec.String() != "Ctrl+Alt+Space" {
		t.Fatalf("String() = %q", spec.String())
	}
	for _, bad := range []string{"", "Space", "Ctrl+", "Ctrl+A+B", "Ctrl+UnknownKey"} {
		if _, err := Parse(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
	_, en, zh := PlatformStatus()
	if en == "" || zh == "" {
		t.Fatal("expected bilingual platform status hint")
	}
}
