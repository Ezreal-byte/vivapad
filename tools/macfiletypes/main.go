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

const genericFileType = `{"CFBundleTypeName":"Generic files","CFBundleTypeRole":"Editor","LSHandlerRank":"Alternate","LSItemContentTypes":["public.data"]}`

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
		return fmt.Errorf("parse document types: %w", err)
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
