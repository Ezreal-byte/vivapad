package syntax

import (
	"strings"
	"sync"
	"testing"

	"github.com/vivaui/viva/components"
)

func TestAsyncLineHighlighterConcurrentRevisionsNoDataRace(t *testing.T) {
	var shared Highlighter
	h1 := NewAsyncLineHighlighter(".go", &shared, func() {})
	h2 := NewAsyncLineHighlighter(".json", &shared, func() {})
	defer h1.Close()
	defer h2.Close()

	goSrc := strings.Repeat("package main\nfunc work(x int) int { return x + 1 }\n", 80)
	jsonSrc := strings.Repeat("{\"status\": 200, \"ok\": true}\n", 80)

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		var buf []components.CodeEditorRun
		for rev := uint64(1); rev <= 40; rev++ {
			h1.Update(".go", rev, goSrc)
			buf = h1.HighlightLine(".go", int(rev%60), "func work(x int) int { return x + 1 }", buf[:0])
		}
	}()
	go func() {
		defer wg.Done()
		var buf []components.CodeEditorRun
		for rev := uint64(1); rev <= 40; rev++ {
			h2.Update(".json", rev, jsonSrc)
			buf = h2.HighlightLine(".json", int(rev%60), "{\"status\": 200, \"ok\": true}", buf[:0])
		}
	}()
	go func() {
		defer wg.Done()
		var buf []components.CodeEditorRun
		for i := 0; i < 40; i++ {
			buf = shared.Highlight(".go", "func main() {}", buf[:0])
		}
	}()
	wg.Wait()
}
