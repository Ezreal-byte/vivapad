package extension

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSampleCommandsImportAndRemove(t *testing.T) {
	// 1. RunSampleCommand sql-format, cron-explain, curl-format
	req := InvokeRequest{
		V:       ProtocolVersion,
		Type:    "invoke",
		ID:      "1",
		Command: "sql-format",
		Input:   InvokeInput{Kind: "document", Text: "select id, name from users where active = 1 and role = 'admin'"},
	}
	raw, _ := json.Marshal(req)
	var out bytes.Buffer
	if err := RunSampleCommand("", bytes.NewReader(raw), &out); err != nil {
		t.Fatal(err)
	}
	var res InvokeResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Status != "ok" || res.ReplaceAll == nil || !bytes.Contains([]byte(*res.ReplaceAll), []byte("\nFROM ")) {
		t.Fatalf("unexpected sql-format result: %+v", res)
	}

	req.Command = "cron-explain"
	req.Input.Text = "*/5 * * * *"
	raw, _ = json.Marshal(req)
	out.Reset()
	if err := RunSampleCommand("", bytes.NewReader(raw), &out); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(out.Bytes(), &res)
	if res.Status != "ok" || !bytes.Contains([]byte(res.Message), []byte("minute=*/5")) {
		t.Fatalf("unexpected cron-explain result: %+v", res)
	}

	req.Command = "curl-format"
	req.Input.Text = "curl -X POST -H 'Content-Type: application/json' https://example.com"
	raw, _ = json.Marshal(req)
	out.Reset()
	if err := RunSampleCommand("", bytes.NewReader(raw), &out); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(out.Bytes(), &res)
	if res.Status != "ok" || res.ReplaceAll == nil || !bytes.Contains([]byte(*res.ReplaceAll), []byte("\\\n")) {
		t.Fatalf("unexpected curl-format result: %+v", res)
	}

	// 2. InstallSamples, Discover, ImportExtension, RemoveExtension
	extRoot := filepath.Join(t.TempDir(), "extensions")
	selfExe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := InstallSamples(extRoot, selfExe); err != nil {
		t.Fatalf("InstallSamples error: %v", err)
	}
	exts, errs := Discover(extRoot)
	if len(errs) != 0 || len(exts) != 1 || len(exts[0].Manifest.Commands) != 3 {
		t.Fatalf("Discover = %d exts, %d errs: %+v", len(exts), len(errs), errs)
	}

	// Import another extension dir and remove samples.
	srcExt := filepath.Join(t.TempDir(), "custom-ext")
	if err := os.MkdirAll(filepath.Join(srcExt, "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := copyExecutableFile(selfExe, filepath.Join(srcExt, "bin", "runner"+filepath.Ext(selfExe))); err != nil {
		t.Fatal(err)
	}
	manifest := `{"schema":1,"id":"com.test.imp","name":"Imported Ext","version":"1.0.0","runtime":{"command":["./bin/runner` + filepath.Ext(selfExe) + `"]},"commands":[{"id":"ping","title":"Ping"}]}`
	if err := os.WriteFile(filepath.Join(srcExt, "manifest.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	impID, err := ImportExtension(extRoot, filepath.Join(srcExt, "manifest.json"))
	if err != nil || impID != "com.test.imp" {
		t.Fatalf("ImportExtension = %q, %v", impID, err)
	}
	if err := RemoveExtension(extRoot, SamplesExtensionID); err != nil {
		t.Fatalf("RemoveExtension error: %v", err)
	}
	exts, errs = Discover(extRoot)
	if len(errs) != 0 || len(exts) != 1 || exts[0].Manifest.ID != "com.test.imp" {
		t.Fatalf("after remove Discover = %+v, errs=%+v", exts, errs)
	}
}
