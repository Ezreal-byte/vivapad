package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"vivapad/internal/document"
)

func BenchmarkEditableSingleLineOperations(bench *testing.B) {
	path := filepath.Join(bench.TempDir(), "single-line.txt")
	value := "HEAD_" + strings.Repeat("x", 24<<20) + "_TAIL\n"
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		bench.Fatal(err)
	}
	bench.Run("open", func(bench *testing.B) {
		bench.ReportAllocs()
		for bench.Loop() {
			doc, err := document.Open(path)
			if err != nil {
				bench.Fatal(err)
			}
			_ = doc.Close()
		}
	})
	doc, err := document.Open(path)
	if err != nil {
		bench.Fatal(err)
	}
	defer doc.Close()
	bench.Run("find", func(bench *testing.B) {
		bench.ReportAllocs()
		for bench.Loop() {
			doc.Editor.MoveTo(0, false)
			if found, err := doc.FindWith("_TAIL", document.SearchOptions{}, false); err != nil || !found {
				bench.Fatalf("find: %v, %v", found, err)
			}
		}
	})
	bench.Run("replace", func(bench *testing.B) {
		bench.ReportAllocs()
		for bench.Loop() {
			if found, err := doc.FindWith("_TAIL", document.SearchOptions{}, false); err != nil || !found {
				bench.Fatalf("find before replace: %v, %v", found, err)
			}
			if changed, _, err := doc.ReplaceCurrentWithEdit("_TAIL", "_DONE", document.SearchOptions{}); err != nil || !changed {
				bench.Fatalf("replace: %v, %v", changed, err)
			}
			bench.StopTimer()
			if found, err := doc.FindWith("_DONE", document.SearchOptions{}, false); err != nil || !found {
				bench.Fatalf("restore find: %v, %v", found, err)
			}
			if changed, _, err := doc.ReplaceCurrentWithEdit("_DONE", "_TAIL", document.SearchOptions{}); err != nil || !changed {
				bench.Fatalf("restore replace: %v, %v", changed, err)
			}
			bench.StartTimer()
		}
	})
	bench.Run("save", func(bench *testing.B) {
		bench.ReportAllocs()
		for bench.Loop() {
			if err := doc.Save(""); err != nil {
				bench.Fatal(err)
			}
		}
	})
}

func BenchmarkEditableSingleLineFirstPaint(bench *testing.B) {
	path := filepath.Join(bench.TempDir(), "single-line.txt")
	if err := os.WriteFile(path, []byte("HEAD_"+strings.Repeat("x", 24<<20)+"_TAIL\n"), 0600); err != nil {
		bench.Fatal(err)
	}
	bench.ReportAllocs()
	for bench.Loop() {
		state := newModel()
		driver, err := app.NewDriver(newConfig(state), nil)
		if err != nil {
			bench.Fatal(err)
		}
		if !state.openDocumentPaths([]string{path}) {
			bench.Fatal(state.notice)
		}
		if err := driver.Pump(); err != nil {
			bench.Fatal(err)
		}
		driver.Close()
	}
}
