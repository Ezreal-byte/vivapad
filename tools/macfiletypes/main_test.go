//go:build darwin

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRegisterGenericFilesPreservesExistingTypes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Info.plist")
	if err := os.WriteFile(path, []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleDocumentTypes</key><array><dict>
<key>CFBundleTypeName</key><string>Plain text</string>
<key>LSItemContentTypes</key><array><string>public.plain-text</string></array>
</dict></array></dict></plist>`), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := registerGenericFiles(path); err != nil {
			t.Fatal(err)
		}
	}
	output, err := exec.Command("plutil", "-extract", "CFBundleDocumentTypes", "json", "-o", "-", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	var types []struct {
		Name  string   `json:"CFBundleTypeName"`
		Role  string   `json:"CFBundleTypeRole"`
		Rank  string   `json:"LSHandlerRank"`
		Kinds []string `json:"LSItemContentTypes"`
	}
	if err := json.Unmarshal(output, &types); err != nil {
		t.Fatal(err)
	}
	if len(types) != 2 || types[0].Name != "Plain text" || types[1].Name != "Generic files" || types[1].Role != "Editor" || types[1].Rank != "Alternate" || len(types[1].Kinds) != 1 || types[1].Kinds[0] != "public.data" {
		t.Fatalf("document types after repeated registration: %+v", types)
	}
}
