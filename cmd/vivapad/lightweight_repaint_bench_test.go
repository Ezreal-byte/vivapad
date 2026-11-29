package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func BenchmarkLightweightPaneRepeatedPaint(bench *testing.B) {
	for _, sizeMiB := range []int{24, 48} {
		bench.Run(fmt.Sprintf("%dMiB", sizeMiB), func(bench *testing.B) {
			path := filepath.Join(bench.TempDir(), "single-line.txt")
			if err := os.WriteFile(path, []byte(strings.Repeat("x", sizeMiB<<20)), 0600); err != nil {
				bench.Fatal(err)
			}
			state := newModel()
			if !state.openDocumentPaths([]string{path}) {
				bench.Fatal(state.notice)
			}
			doc := state.space.Current()
			bench.Cleanup(func() { _ = doc.Close() })
			if !doc.Lightweight() || doc.LargeFile() != nil {
				bench.Fatal("fixture must use the lightweight editable path")
			}
			var canvas gfx.Canvas
			bounds := gfx.Rect{Width: 1280, Height: 800}
			state.paintPane(&canvas, bounds, 0, doc)
			bench.ReportAllocs()
			bench.ResetTimer()
			for bench.Loop() {
				canvas.Reset()
				state.paintPane(&canvas, bounds, 0, doc)
			}
		})
	}
}

func BenchmarkLightweightPaneEditAndPaint(bench *testing.B) {
	for _, sizeMiB := range []int{24, 48} {
		bench.Run(fmt.Sprintf("%dMiB", sizeMiB), func(bench *testing.B) {
			path := filepath.Join(bench.TempDir(), "typing.txt")
			if err := os.WriteFile(path, []byte(strings.Repeat("x", sizeMiB<<20)), 0600); err != nil {
				bench.Fatal(err)
			}
			state := newModel()
			if !state.openDocumentPaths([]string{path}) {
				bench.Fatal(state.notice)
			}
			doc := state.space.Current()
			bench.Cleanup(func() { _ = doc.Close() })
			if !doc.Lightweight() || doc.LargeFile() != nil {
				bench.Fatal("fixture must use the lightweight editable path")
			}
			var canvas gfx.Canvas
			bounds := gfx.Rect{Width: 1280, Height: 800}
			state.paintPane(&canvas, bounds, 0, doc)
			bench.ReportAllocs()
			bench.ResetTimer()
			for bench.Loop() {
				doc.Editor.Insert("x")
				canvas.Reset()
				state.paintPane(&canvas, bounds, 0, doc)
			}
		})
	}
}

func BenchmarkLightweightPanePaintAfterEdit(bench *testing.B) {
	for _, sizeMiB := range []int{24, 48} {
		bench.Run(fmt.Sprintf("%dMiB", sizeMiB), func(bench *testing.B) {
			path := filepath.Join(bench.TempDir(), "typing.txt")
			if err := os.WriteFile(path, []byte(strings.Repeat("x", sizeMiB<<20)), 0600); err != nil {
				bench.Fatal(err)
			}
			state := newModel()
			if !state.openDocumentPaths([]string{path}) {
				bench.Fatal(state.notice)
			}
			doc := state.space.Current()
			bench.Cleanup(func() { _ = doc.Close() })
			if !doc.Lightweight() || doc.LargeFile() != nil {
				bench.Fatal("fixture must use the lightweight editable path")
			}
			var canvas gfx.Canvas
			bounds := gfx.Rect{Width: 1280, Height: 800}
			state.paintPane(&canvas, bounds, 0, doc)
			bench.ReportAllocs()
			bench.ResetTimer()
			for bench.Loop() {
				bench.StopTimer()
				doc.Editor.Insert("x")
				_ = doc.Editor.String()
				canvas.Reset()
				bench.StartTimer()
				state.paintPane(&canvas, bounds, 0, doc)
			}
		})
	}
}
