package texttools

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestDecodeJWTAndTimestamps(t *testing.T) {
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	pay := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"u1","iat":1700000000,"exp":1700003600}`))
	token := hdr + "." + pay + ".sig"
	got, err := DecodeJWT(token)
	if err != nil {
		t.Fatalf("DecodeJWT failed: %v", err)
	}
	if !strings.Contains(got, `"HS256"`) || !strings.Contains(got, `"u1"`) || !strings.Contains(got, `"timestamps_utc"`) || !strings.Contains(got, "2023-11-14T22:13:20Z") {
		t.Fatalf("unexpected JWT decode output:\n%s", got)
	}
	if _, err := DecodeJWT("not-a-jwt"); err == nil {
		t.Fatal("expected invalid JWT error")
	}
}

func TestJSONToYAMLAndYAMLToJSONRoundTrip(t *testing.T) {
	srcJSON := `{
  "service": "vivapad",
  "port": 8080,
  "enabled": true,
  "tags": ["fast", "native"],
  "nested": {"mode": "dark"}
}`
	yamlText, err := JSONToYAML(srcJSON)
	if err != nil {
		t.Fatalf("JSONToYAML failed: %v", err)
	}
	if !strings.Contains(yamlText, "service: vivapad") || !strings.Contains(yamlText, "  - fast") {
		t.Fatalf("unexpected YAML:\n%s", yamlText)
	}
	backJSON, err := YAMLToJSON(yamlText)
	if err != nil {
		t.Fatalf("YAMLToJSON failed: %v", err)
	}
	if !strings.Contains(backJSON, `"port": 8080`) || !strings.Contains(backJSON, `"enabled": true`) || !strings.Contains(backJSON, `"native"`) {
		t.Fatalf("unexpected round-trip JSON:\n%s", backJSON)
	}

	// Sequence of maps in YAML
	seqYAML := "items:\n  - id: 1\n    name: \"a:b\"\n  - id: 2\n    name: two\n"
	seqJSON, err := YAMLToJSON(seqYAML)
	if err != nil || !strings.Contains(seqJSON, `"a:b"`) || !strings.Contains(seqJSON, `"id": 2`) {
		t.Fatalf("YAMLToJSON sequence of maps failed: %v\n%s", err, seqJSON)
	}
}

func TestLineFrequencyAndExtractRegexMatches(t *testing.T) {
	freq := LineFrequency("b\na\nb\nc\na\nb\n\n")
	if freq != "3\tb\n2\ta\n1\tc" {
		t.Fatalf("LineFrequency = %q", freq)
	}

	extracted, err := ExtractRegexMatches("id=101 ok\nid=202 err\n", `id=(\d+)`)
	if err != nil || extracted != "101\n202" {
		t.Fatalf("ExtractRegexMatches group = %q err=%v", extracted, err)
	}
	full, err := ExtractRegexMatches("10.0.0.1 -> 10.0.0.2", `\d+\.\d+\.\d+\.\d+`)
	if err != nil || full != "10.0.0.1\n10.0.0.2" {
		t.Fatalf("ExtractRegexMatches full = %q err=%v", full, err)
	}
	if _, err := ExtractRegexMatches("abc", `[`); err == nil {
		t.Fatal("expected invalid regex error")
	}
}
