package outline

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseJSONStreamOffsetsAndNodeLimit(t *testing.T) {
	var b strings.Builder
	b.WriteString("{\n  \"service\": \"gateway\",\n  \"items\": [\n")
	for i := 0; i < 60; i++ {
		comma := ","
		if i == 59 {
			comma = ""
		}
		fmt.Fprintf(&b, "    {\"id\": %d, \"status\": \"ok\"}%s\n", i, comma)
	}
	b.WriteString("  ]\n}\n")

	nodes, truncated, err := ParseJSONStreamString(b.String(), 25, 6)
	if err != nil {
		t.Fatalf("ParseJSONStream: %v", err)
	}
	if !truncated {
		t.Fatal("expected truncated=true when maxNodes=25 on 60 objects")
	}
	if len(nodes) != 2 || nodes[1].Kind != "array" || nodes[1].Line != 3 {
		t.Fatalf("unexpected root children: %+v", nodes)
	}
	if len(nodes[1].Children) == 0 || nodes[1].Children[0].Offset <= 0 {
		t.Fatalf("expected non-zero byte offset for array element: %+v", nodes[1].Children)
	}
}
