package markdown

import (
	"strings"
	"testing"
)

func TestRenderHTMLSupportsCommonBlocksAndEscapesXSS(t *testing.T) {
	src := strings.Join([]string{
		"# VivaPad Release Notes",
		"",
		"Supports **bold**, *italic*, `inline()`, [Docs](https://example.com/docs), and [Bad](javascript:alert(1)).",
		"",
		"- item one",
		"- item two",
		"",
		"> quote <script>alert(1)</script>",
		"",
		"```go",
		`fmt.Println("hi")`,
		"```",
		"",
		"---",
		"",
		"| Col1 | Col2 |",
		"| ---- | ---- |",
		"| A    | B    |",
	}, "\n")

	light := RenderHTML("Notes <tag>", src, false)
	for _, want := range []string{
		"<!doctype html>",
		"<title>Notes &lt;tag&gt;</title>",
		"<h1>VivaPad Release Notes</h1>",
		"<strong>bold</strong>",
		"<em>italic</em>",
		"<code>inline()</code>",
		`<a href="https://example.com/docs" rel="noopener noreferrer">Docs</a>`,
		"<ul>",
		"<li>item one</li>",
		"<blockquote><p>quote &lt;script&gt;alert(1)&lt;/script&gt;</p></blockquote>",
		`<pre><code class="language-go">fmt.Println(&#34;hi&#34;)</code></pre>`,
		"<hr>",
		"<table>",
		"<th>Col1</th>",
		"<td>A</td>",
	} {
		if !strings.Contains(light, want) {
			t.Fatalf("light HTML missing %q", want)
		}
	}
	if strings.Contains(light, "javascript:alert") || strings.Contains(light, "<script>") {
		t.Fatalf("rendered HTML kept unsafe content: %s", light)
	}

	dark := RenderHTML("Dark", "# Hello", true)
	if !strings.Contains(dark, "color-scheme: dark") || !strings.Contains(dark, "#141820") {
		t.Fatalf("dark HTML missing dark stylesheet: %s", dark)
	}
}
