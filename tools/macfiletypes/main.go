package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
)

const (
	genericFileType   = `{"CFBundleTypeName":"Generic files","CFBundleTypeRole":"Editor","LSHandlerRank":"Alternate","LSItemContentTypes":["public.data"]}`
	infoPlistStrings  = "\"CFBundleName\" = \"VivaPad\";\n\"CFBundleDisplayName\" = \"VivaPad\";\n"
	bundleLocalesJSON = `["en","zh-Hans","zh_CN"]`
)

func main() {
	app := flag.String("app", "", "macOS app bundle to update before signing")
	flag.Parse()
	if *app == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: macfiletypes -app VivaPad.app")
		os.Exit(2)
	}
	if err := registerGenericFiles(filepath.Join(*app, "Contents", "Info.plist")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := configureBundleLocalizations(*app); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func configureBundleLocalizations(appDir string) error {
	plistPath := filepath.Join(appDir, "Contents", "Info.plist")
	if output, err := exec.Command("plutil", "-replace", "CFBundleLocalizations", "-json", bundleLocalesJSON, plistPath).CombinedOutput(); err != nil {
		return fmt.Errorf("set CFBundleLocalizations: %w: %s", err, output)
	}
	if output, err := exec.Command("plutil", "-replace", "CFBundleAllowMixedLocalizations", "-bool", "true", plistPath).CombinedOutput(); err != nil {
		return fmt.Errorf("set CFBundleAllowMixedLocalizations: %w: %s", err, output)
	}
	for _, lang := range []string{"en", "zh-Hans"} {
		dir := filepath.Join(appDir, "Contents", "Resources", lang+".lproj")
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create %s.lproj: %w", lang, err)
		}
		target := filepath.Join(dir, "InfoPlist.strings")
		if err := os.WriteFile(target, []byte(infoPlistStrings), 0644); err != nil {
			return fmt.Errorf("write %s: %w", target, err)
		}
	}
	return nil
}

func registerGenericFiles(path string) error {
	output, err := exec.Command("plutil", "-extract", "CFBundleDocumentTypes", "json", "-o", "-", path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("read document types: %w: %s", err, output)
	}
	var types []struct {
		Kinds []string `json:"LSItemContentTypes"`
	}
	if err := json.Unmarshal(output, &types); err != nil {
		return fmt.Errorf("parse document types: %w: %s", err, output)
	}
	for _, kind := range types {
		if slices.Contains(kind.Kinds, "public.data") {
			return nil
		}
	}
	output, err = exec.Command("plutil", "-insert", "CFBundleDocumentTypes", "-json", genericFileType, "-append", path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("register generic files: %w: %s", err, output)
	}
	return nil
}
