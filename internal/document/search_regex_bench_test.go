package document

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/text"
)

// Keep this sparse-hit 10 MiB ASCII fixture unchanged for before/after runs.
func BenchmarkDocumentRegex10MiB(b *testing.B) {
	line := strings.Repeat("a", 4088) + " needle\n"
	value := strings.Repeat(line, (10<<20)/len(line))
	options := SearchOptions{Regex: true, MatchCase: true}
	for _, operation := range []string{"FindAll", "ReplaceAll"} {
		b.Run(operation, func(b *testing.B) {
			doc := New("benchmark")
			doc.Editor.Insert(value)
			doc.Editor.ClearHistory()
			b.SetBytes(int64(len(value)))
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if operation == "FindAll" {
					matches, err := doc.MatchesWith("needle", options)
					if err != nil || len(matches) != 2560 {
						b.Fatalf("FindAll: %d matches, %v", len(matches), err)
					}
				} else {
					count, err := doc.ReplaceAllWith("needle", "thread", options)
					if err != nil || count != 2560 {
						b.Fatalf("ReplaceAll: %d replacements, %v", count, err)
					}
					b.StopTimer()
					// The editor's existing history budget is smaller than 10 MiB.
					// Reset outside the measured replacement operation.
					doc.Editor = text.NewEditor(value)
					doc.Editor.ClearHistory()
					b.StartTimer()
				}
			}
		})
	}
}
