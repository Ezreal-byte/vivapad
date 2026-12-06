package extension

import (
	"strings"
	"testing"
)

func TestOfficialAPIv1Examples(t *testing.T) {
	// 1. json-stats
	r1, ok := RunOfficialExample("json-stats", `{"a":[1,2,{"b":true}],"c":"hi"}`)
	if !ok || r1.Status != "ok" || r1.Panel == nil || r1.Panel.Kind != "table" || len(r1.Panel.Rows) != 5 {
		t.Fatalf("json-stats failed: %+v", r1)
	}

	// 2. log-error-summary
	logSample := "INFO ok\nERROR db timeout\nWARN slow query\nERROR db timeout\n"
	r2, ok := RunOfficialExample("log-error-summary", logSample)
	if !ok || r2.Status != "ok" || len(r2.Decorations) != 3 || r2.Panel == nil || len(r2.Panel.Rows) != 1 || r2.Panel.Rows[0][0] != "2" {
		t.Fatalf("log-error-summary failed: %+v", r2)
	}

	// 3. env-masker
	envSample := "APP_ENV=prod\nAPI_SECRET=supersecret123\nDB_PASSWORD=hunter2\nPORT=8080\n"
	r3, ok := RunOfficialExample("env-masker", envSample)
	if !ok || r3.Status != "ok" || r3.ReplaceAll == nil {
		t.Fatalf("env-masker failed: %+v", r3)
	}
	if strings.Contains(*r3.ReplaceAll, "supersecret123") || strings.Contains(*r3.ReplaceAll, "hunter2") {
		t.Fatalf("secret leaked: %s", *r3.ReplaceAll)
	}
	if !strings.Contains(*r3.ReplaceAll, "APP_ENV=prod") || !strings.Contains(*r3.ReplaceAll, "PORT=8080") {
		t.Fatalf("non-secret line modified: %s", *r3.ReplaceAll)
	}
}
