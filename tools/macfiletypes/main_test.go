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

func TestConfigureBundleLocalizationsWritesPlistAndLproj(t *testing.T) {
	bundle := t.TempDir()
	contents := filepath.Join(bundle, "Contents")
	if err := os.MkdirAll(contents, 0755); err != nil {
		t.Fatal(err)
	}
	plist := filepath.Join(contents, "Info.plist")
	if err := os.WriteFile(plist, []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleName</key><string>VivaPad</string></dict></plist>`), 0644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := configureBundleLocalizations(bundle); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("plutil", "-lint", plist).CombinedOutput(); err != nil {
		t.Fatalf("plutil -lint failed: %v: %s", err, out)
	}
	localesRaw, err := exec.Command("plutil", "-extract", "CFBundleLocalizations", "json", "-o", "-", plist).Output()
	if err != nil {
		t.Fatal(err)
	}
	var locales []string
	if err := json.Unmarshal(localesRaw, &locales); err != nil {
		t.Fatal(err)
	}
	if len(locales) != 3 || locales[0] != "en" || locales[1] != "zh-Hans" || locales[2] != "zh_CN" {
		t.Fatalf("unexpected CFBundleLocalizations: %+v", locales)
	}
	mixedRaw, err := exec.Command("plutil", "-extract", "CFBundleAllowMixedLocalizations", "raw", "-o", "-", plist).Output()
	if err != nil || string(mixedRaw) != "true\n" {
		t.Fatalf("CFBundleAllowMixedLocalizations = %q (%v)", string(mixedRaw), err)
	}
	for _, lang := range []string{"en", "zh-Hans"} {
		path := filepath.Join(contents, "Resources", lang+".lproj", "InfoPlist.strings")
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing %s: %v", path, err)
		}
	}
}
