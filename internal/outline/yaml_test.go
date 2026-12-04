package outline

import (
	"strings"
	"testing"
)

func TestParseYAMLOutlineAndSubtree(t *testing.T) {
	yamlSrc := strings.Join([]string{
		"server:",
		"  host: localhost",
		"  ports:",
		"    - 8080",
		"    - 8443",
		"logging:",
		"  level: info",
	}, "\n")
	if !Supports(".yaml", yamlSrc) {
		t.Fatal("Supports(.yaml) returned false")
	}
	nodes, err := Parse(".yaml", yamlSrc)
	if err != nil {
		t.Fatalf("Parse(.yaml) error: %v", err)
	}
	if len(nodes) != 2 || nodes[0].Path != "$.server" || len(nodes[0].Children) != 2 {
		t.Fatalf("unexpected YAML roots: %+v", nodes)
	}
	if nodes[0].Children[1].Path != "$.server.ports" || len(nodes[0].Children[1].Children) != 2 {
		t.Fatalf("unexpected ports children: %+v", nodes[0].Children[1])
	}
	sub := ExtractSubtree(yamlSrc, nodes[0])
	if !strings.Contains(sub, "server:") || !strings.Contains(sub, "- 8443") || strings.Contains(sub, "logging:") {
		t.Fatalf("ExtractSubtree(.yaml) = %q", sub)
	}
	total, depth := CountStats(nodes)
	if total != 7 || depth != 3 {
		t.Fatalf("CountStats = (%d, %d), want (7, 3)", total, depth)
	}
}

func TestJSONExtractSubtreeAndExpandMap(t *testing.T) {
	src := `{"a":{"x":1,"y":2},"b":[10,20]}`
	nodes, err := Parse(".json", src)
	if err != nil {
		t.Fatal(err)
	}
	sub := ExtractSubtree(src, nodes[0].Children[1])
	if sub != `"b":[10,20]` && !strings.Contains(sub, `[10,20]`) {
		t.Fatalf("ExtractSubtree(.json) = %q", sub)
	}
	exp := ExpandMap(nodes, true)
	if !exp["$"] || !exp["$.a"] || !exp["$.b"] {
		t.Fatalf("ExpandMap(true) = %+v", exp)
	}
}
