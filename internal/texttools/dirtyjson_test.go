package texttools

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUnescapeAndRepairJSON(t *testing.T) {
	t.Run("escaped stringified JSON", func(t *testing.T) {
		raw := `{\"code\":200,\"message\":\"ok\",\"items\":[1,2]}`
		got, err := UnescapeAndFormatJSON(raw, "  ")
		if err != nil {
			t.Fatal(err)
		}
		if !json.Valid([]byte(got)) || !strings.Contains(got, `"code": 200`) {
			t.Fatalf("unexpected formatted JSON:\n%s", got)
		}
	})

	t.Run("log line with embedded JSON", func(t *testing.T) {
		raw := `2026-12-05 23:45:00 ERROR [order-svc] payload={"orderId":"ORD-9","retry":true}`
		got, err := UnescapeAndFormatJSON(raw, "  ")
		if err != nil {
			t.Fatal(err)
		}
		if !json.Valid([]byte(got)) || !strings.Contains(got, `"orderId": "ORD-9"`) {
			t.Fatalf("unexpected embedded extraction:\n%s", got)
		}
	})

	t.Run("dirty JS/Python dict JSON repair", func(t *testing.T) {
		dirty := `{
			// server config
			host: 'localhost',
			enabled: True,
			extra: None,
			ports: [8080, 8443,],
		}`
		got, err := RepairAndFormatJSON(dirty, "  ")
		if err != nil {
			t.Fatal(err)
		}
		if !json.Valid([]byte(got)) || !strings.Contains(got, `"enabled": true`) || !strings.Contains(got, `"extra": null`) {
			t.Fatalf("unexpected repaired JSON:\n%s", got)
		}
	})

	t.Run("unicode escape decoder", func(t *testing.T) {
		got, ok := UnescapeUnicode(`msg=\u670d\u52a1\u5f02\u5e38`)
		if !ok || got != "msg=服务异常" {
			t.Fatalf("got %q, ok=%v", got, ok)
		}
	})

	t.Run("multi-line JSONL is not truncated as dirty JSON", func(t *testing.T) {
		jsonl := "{\"id\":1,\"ok\":true}\n{\"id\":2,\"ok\":false}\n"
		if _, err := RepairAndFormatJSON(jsonl, "  "); err == nil {
			t.Fatal("expected multi-line JSONL stream not to be truncated into single JSON object")
		}
	})
}
