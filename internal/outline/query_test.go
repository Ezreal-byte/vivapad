package outline

import (
	"strings"
	"testing"
)

func TestQueryJSONPaths(t *testing.T) {
	src := `{
  "service": "vivapad",
  "ports": [8080, 8443, 9090],
  "users": [
    {"id": 1, "name": "Alice", "role": "admin"},
    {"id": 2, "name": "Bob", "role": "editor"},
    {"id": 3, "name": "Carol", "role": "viewer"}
  ],
  "meta-info": {"region": "cn-hangzhou"}
}`
	res, err := Query(src, ".json", "$.users[*].name")
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 3 || !strings.Contains(res.Formatted, "Alice") || !strings.Contains(res.Formatted, "Carol") {
		t.Fatalf("users[*].name = %+v", res)
	}

	res, err = Query(src, ".json", ".users[1:3].role")
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 2 || !strings.Contains(res.Formatted, "editor") || !strings.Contains(res.Formatted, "viewer") {
		t.Fatalf("slice query = %+v", res)
	}

	res, err = Query(src, ".json", "$['meta-info'].region")
	if err != nil || res.Count != 1 || !strings.Contains(res.Formatted, "cn-hangzhou") {
		t.Fatalf("bracket key query = %+v, err=%v", res, err)
	}

	res, err = Query(src, ".json", "$.ports[-1]")
	if err != nil || res.Count != 1 || strings.TrimSpace(res.Formatted) != "9090" {
		t.Fatalf("negative index = %+v, err=%v", res, err)
	}
}

func TestQueryYAMLRecursiveAndSequences(t *testing.T) {
	src := `app:
  name: vivapad
services:
  - name: gateway
    port: 8080
  - name: auth
    port: 9001
`
	res, err := Query(src, ".yaml", "..port")
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 2 || !strings.Contains(res.Formatted, "8080") || !strings.Contains(res.Formatted, "9001") {
		t.Fatalf("recursive YAML ..port = %+v", res)
	}

	res, err = Query(src, ".yaml", "$.services[1].name")
	if err != nil || res.Count != 1 || strings.TrimSpace(res.Formatted) != `"auth"` {
		t.Fatalf("YAML sequence path = %+v, err=%v", res, err)
	}
}
