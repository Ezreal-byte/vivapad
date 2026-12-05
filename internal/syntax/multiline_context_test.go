package syntax

import (
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"
)

func TestMultilineHighlighterTracksCommentsStringsAndFences(t *testing.T) {
	var shared Highlighter
	commentColor, _ := tokenColor(chroma.Comment)
	stringColor, _ := tokenColor(chroma.LiteralString)
	keywordColor, _ := tokenColor(chroma.Keyword)

	t.Run("TypeScript multiline comment and template literal", func(t *testing.T) {
		src := strings.Join([]string{
			"/* start block comment",
			"const fakeKeyword = 42;",
			"end comment */ const real = 1;",
			"const tpl = `hello",
			"const insideTemplate = 99;",
			"done`;",
		}, "\n")
		lines := strings.Split(src, "\n")
		h := NewMultilineHighlighter(".ts", &shared)
		paint := h.ForText(src)

		runs1 := paint(".ts", 1, lines[1], nil)
		if len(runs1) == 0 || runs1[0].Color != commentColor {
			t.Fatalf("line 1 inside /* */ got runs=%+v, want comment color %v", runs1, commentColor)
		}

		runs2 := paint(".ts", 2, lines[2], nil)
		hasComment, hasKeyword := false, false
		for _, r := range runs2 {
			if r.Color == commentColor {
				hasComment = true
			}
			if r.Color == keywordColor && lines[2][r.Start:r.End] == "const" {
				hasKeyword = true
			}
		}
		if !hasComment || !hasKeyword {
			t.Fatalf("line 2 closing comment + code got runs=%+v", runs2)
		}

		runs4 := paint(".ts", 4, lines[4], nil)
		if len(runs4) == 0 || runs4[0].Color != stringColor {
			t.Fatalf("line 4 inside template literal got runs=%+v, want string color %v", runs4, stringColor)
		}
	})

	t.Run("Python triple-quoted docstring", func(t *testing.T) {
		src := strings.Join([]string{
			`def greet():`,
			`    """Docstring head`,
			`    def not_a_keyword(): pass`,
			`    end doc"""`,
			`    return 1`,
		}, "\n")
		lines := strings.Split(src, "\n")
		h := NewMultilineHighlighter(".py", &shared)
		paint := h.ForText(src)

		runs2 := paint(".py", 2, lines[2], nil)
		if len(runs2) == 0 || runs2[0].Color != stringColor {
			t.Fatalf("Python docstring body got runs=%+v, want string color", runs2)
		}
		runs4 := paint(".py", 4, lines[4], nil)
		foundReturn := false
		for _, r := range runs4 {
			if r.Color == keywordColor && strings.TrimSpace(lines[4][r.Start:r.End]) == "return" {
				foundReturn = true
			}
		}
		if !foundReturn {
			t.Fatalf("Python after docstring did not highlight return keyword: %+v", runs4)
		}
	})

	t.Run("SQL multiline comment and string", func(t *testing.T) {
		src := strings.Join([]string{
			"/* header",
			"SELECT * FROM ignored_table",
			"*/",
			"SELECT 'multi",
			"SELECT not_keyword",
			"' FROM users;",
		}, "\n")
		lines := strings.Split(src, "\n")
		h := NewMultilineHighlighter(".sql", &shared)
		paint := h.ForText(src)

		if runs := paint(".sql", 1, lines[1], nil); len(runs) == 0 || runs[0].Color != commentColor {
			t.Fatalf("SQL multiline comment line got %+v", runs)
		}
		if runs := paint(".sql", 4, lines[4], nil); len(runs) == 0 || runs[0].Color != stringColor {
			t.Fatalf("SQL multiline string line got %+v", runs)
		}
	})

	t.Run("Markdown fenced Go code block", func(t *testing.T) {
		src := strings.Join([]string{
			"# Title",
			"```go",
			"func main() { return }",
			"```",
		}, "\n")
		lines := strings.Split(src, "\n")
		h := NewMultilineHighlighter(".md", &shared)
		paint := h.ForText(src)

		runs := paint(".md", 2, lines[2], nil)
		foundFunc := false
		for _, r := range runs {
			if r.Color == keywordColor && lines[2][r.Start:r.End] == "func" {
				foundFunc = true
			}
		}
		if !foundFunc {
			t.Fatalf("Markdown fenced Go block did not highlight func keyword: %+v", runs)
		}
	})

	t.Run("Modern filename and extension lexers", func(t *testing.T) {
		if got := InferModeFromFilename("/app/Dockerfile"); got != ".dockerfile" {
			t.Fatalf("Dockerfile mode = %q", got)
		}
		for _, tc := range []struct{ mode, sample string }{
			{".kt", "fun main() { val x = 42 }"},
			{".tsx", "export const App = () => <div>Hello</div>;"},
			{".dockerfile", "FROM golang:1.25-alpine"},
			{".proto", "message User { string name = 1; }"},
			{".tf", `resource "aws_s3_bucket" "b" {}`},
		} {
			if runs := shared.Highlight(tc.mode, tc.sample, nil); len(runs) == 0 {
				t.Fatalf("modern mode %s produced no runs for %q", tc.mode, tc.sample)
			}
		}
	})
}
