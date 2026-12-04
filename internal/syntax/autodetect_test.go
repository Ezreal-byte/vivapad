package syntax

import "testing"

func TestDetectContentLanguage(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"empty", "", ""},
		{"plain prose", "hello world\nthis is a note\nwith three lines", ""},
		{"json valid", "{\n  \"\": \"\"\n}", ".json"},
		{"json partial", "{\n  \"name\": \"vivapad\",", ".json"},
		{"xml", "<?xml version=\"1.0\"?>\n<root><item/></root>", ".xml"},
		{"html", "<!DOCTYPE html>\n<html><body>hi</body></html>", ".html"},
		{"shell shebang", "#!/usr/bin/env bash\necho ok\n", ".sh"},
		{"sql select", "SELECT id, name FROM users WHERE active = 1;", ".sql"},
		{"yaml frontmatter", "---\nname: vivapad\nversion: 1\n", ".yaml"},
		{"yaml plain", "host: 127.0.0.1\nport: 8080\ntls: true\n", ".yaml"},
		{"markdown", "# Title\n\n```go\nfunc main() {}\n```\n", ".md"},
		{"log", "2026-12-04 10:00:01 INFO boot ok\n2026-12-04 10:00:02 ERROR failed\n", ".log"},
		{"csv", "id,name,role\n1,alice,admin\n2,bob,user\n", ".csv"},
	}
	for _, tc := range cases {
		if got := DetectContentLanguage(tc.input); got != tc.want {
			t.Errorf("%s: DetectContentLanguage() = %q, want %q", tc.name, got, tc.want)
		}
	}
}
