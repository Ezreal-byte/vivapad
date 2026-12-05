package markdown

import (
	"fmt"
	"html"
	"strings"
)

// RenderHTML converts Markdown source text into a standalone, styled HTML5 document
// with escaped text nodes and allowlisted link schemes.
func RenderHTML(title, src string, dark bool) string {
	normalized := strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	rawLines := strings.Split(normalized, "\n")
	blocks := Parse(normalized)

	if strings.TrimSpace(title) == "" {
		title = "VivaPad Markdown Export"
	}

	bg, fg, muted, surface, border, accent, codeBg := "#ffffff", "#1e293b", "#64748b", "#f8fafc", "#e2e8f0", "#2563eb", "#f1f5f9"
	if dark {
		bg, fg, muted, surface, border, accent, codeBg = "#141820", "#e2e8f0", "#94a3b8", "#1e2430", "#2e3646", "#60a5fa", "#1a202c"
	}

	var body strings.Builder
	inUL, inOL := false, false
	closeLists := func() {
		if inUL {
			body.WriteString("</ul>\n")
			inUL = false
		}
		if inOL {
			body.WriteString("</ol>\n")
			inOL = false
		}
	}

	rawRange := func(startLine, endLine int) string {
		if startLine < 1 || endLine < startLine || startLine > len(rawLines) {
			return ""
		}
		end := min(endLine, len(rawLines))
		return strings.Join(rawLines[startLine-1:end], "\n")
	}

	for _, b := range blocks {
		if b.Kind != ListItemBlock {
			closeLists()
		}
		switch b.Kind {
		case HeadingBlock:
			raw := rawRange(b.StartLine, b.EndLine)
			trimmed := strings.TrimSpace(raw)
			if len(trimmed) > b.Level && trimmed[b.Level] == ' ' {
				trimmed = strings.TrimRight(strings.TrimSpace(trimmed[b.Level+1:]), "# ")
			} else {
				trimmed = b.Text
			}
			lvl := min(max(b.Level, 1), 6)
			fmt.Fprintf(&body, "<h%d>%s</h%d>\n", lvl, renderInlineHTML(trimmed), lvl)

		case CodeBlock:
			langAttr := ""
			if b.Language != "" {
				langAttr = fmt.Sprintf(` class="language-%s"`, html.EscapeString(b.Language))
			}
			fmt.Fprintf(&body, "<pre><code%s>%s</code></pre>\n", langAttr, html.EscapeString(b.Text))

		case QuoteBlock:
			raw := rawRange(b.StartLine, b.EndLine)
			var parts []string
			for _, line := range strings.Split(raw, "\n") {
				t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), ">"))
				if t != "" {
					parts = append(parts, t)
				}
			}
			if len(parts) == 0 {
				parts = []string{b.Text}
			}
			fmt.Fprintf(&body, "<blockquote><p>%s</p></blockquote>\n", renderInlineHTML(strings.Join(parts, " ")))

		case ListItemBlock:
			isBullet := b.Language == "•"
			if isBullet {
				if inOL {
					body.WriteString("</ol>\n")
					inOL = false
				}
				if !inUL {
					body.WriteString("<ul>\n")
					inUL = true
				}
			} else {
				if inUL {
					body.WriteString("</ul>\n")
					inUL = false
				}
				if !inOL {
					body.WriteString("<ol>\n")
					inOL = true
				}
			}
			raw := strings.TrimSpace(rawRange(b.StartLine, b.EndLine))
			if isBullet && len(raw) >= 2 && raw[1] == ' ' {
				raw = strings.TrimSpace(raw[2:])
			} else if idx := strings.IndexByte(raw, ' '); !isBullet && idx > 0 {
				raw = strings.TrimSpace(raw[idx+1:])
			} else {
				raw = b.Text
			}
			fmt.Fprintf(&body, "<li>%s</li>\n", renderInlineHTML(raw))

		case RuleBlock:
			body.WriteString("<hr>\n")

		case TableBlock:
			if len(b.Rows) == 0 {
				continue
			}
			body.WriteString("<table>\n")
			for rIdx, row := range b.Rows {
				if rIdx == 0 {
					body.WriteString("<thead><tr>")
					for _, cell := range row {
						fmt.Fprintf(&body, "<th>%s</th>", renderInlineHTML(cell))
					}
					body.WriteString("</tr></thead>\n<tbody>\n")
					continue
				}
				body.WriteString("<tr>")
				for _, cell := range row {
					fmt.Fprintf(&body, "<td>%s</td>", renderInlineHTML(cell))
				}
				body.WriteString("</tr>\n")
			}
			body.WriteString("</tbody></table>\n")

		default:
			raw := rawRange(b.StartLine, b.EndLine)
			var parts []string
			for _, line := range strings.Split(raw, "\n") {
				t := strings.TrimSpace(line)
				if t != "" {
					parts = append(parts, t)
				}
			}
			text := b.Text
			if len(parts) > 0 {
				text = strings.Join(parts, " ")
			}
			fmt.Fprintf(&body, "<p>%s</p>\n", renderInlineHTML(text))
		}
	}
	closeLists()

	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title>
<style>
  :root { color-scheme: %s; }
  body { margin: 0; padding: 36px 24px 64px; background: %s; color: %s; font: 16px/1.68 -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "PingFang SC", "Microsoft YaHei", sans-serif; }
  main { max-width: 820px; margin: 0 auto; }
  h1, h2, h3, h4, h5, h6 { line-height: 1.3; margin: 1.4em 0 0.6em; font-weight: 600; }
  h1, h2 { padding-bottom: 0.3em; border-bottom: 1px solid %s; }
  p, ul, ol, blockquote, table, pre { margin: 0 0 1em; }
  code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 0.9em; background: %s; padding: 0.15em 0.38em; border-radius: 4px; }
  pre { background: %s; border: 1px solid %s; border-radius: 8px; padding: 14px 16px; overflow-x: auto; }
  pre code { background: transparent; padding: 0; font-size: 0.88em; line-height: 1.55; }
  blockquote { border-left: 4px solid %s; background: %s; color: %s; padding: 10px 16px; border-radius: 0 6px 6px 0; }
  blockquote p:last-child { margin-bottom: 0; }
  a { color: %s; text-decoration: none; }
  a:hover { text-decoration: underline; }
  hr { border: 0; border-top: 1px solid %s; margin: 1.5em 0; }
  table { width: 100%%; border-collapse: collapse; }
  th, td { border: 1px solid %s; padding: 8px 12px; text-align: left; }
  th { background: %s; font-weight: 600; }
</style>
</head>
<body>
<main>
%s</main>
</body>
</html>
`, html.EscapeString(title), boolScheme(dark), bg, fg, border, codeBg, surface, border, accent, surface, muted, accent, border, border, surface, body.String())
}

func boolScheme(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

func allowedLinkHref(href string) bool {
	trimmed := strings.TrimSpace(href)
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(trimmed)
	return strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") ||
		strings.HasPrefix(lower, "#")
}

func renderInlineHTML(src string) string {
	var out strings.Builder
	for i := 0; i < len(src); {
		switch src[i] {
		case '`':
			if end := strings.IndexByte(src[i+1:], '`'); end >= 0 {
				out.WriteString("<code>")
				out.WriteString(html.EscapeString(src[i+1 : i+1+end]))
				out.WriteString("</code>")
				i += end + 2
				continue
			}
		case '[':
			if mid := strings.Index(src[i+1:], "]("); mid >= 0 {
				labelEnd := i + 1 + mid
				if closeParen := strings.IndexByte(src[labelEnd+2:], ')'); closeParen >= 0 {
					label := src[i+1 : labelEnd]
					href := src[labelEnd+2 : labelEnd+2+closeParen]
					if allowedLinkHref(href) {
						fmt.Fprintf(&out, `<a href="%s" rel="noopener noreferrer">%s</a>`, html.EscapeString(strings.TrimSpace(href)), html.EscapeString(label))
					} else {
						out.WriteString(html.EscapeString(label))
					}
					i = labelEnd + 2 + closeParen + 1
					continue
				}
			}
		case '*':
			if i+1 < len(src) && src[i+1] == '*' {
				if end := strings.Index(src[i+2:], "**"); end > 0 {
					out.WriteString("<strong>")
					out.WriteString(renderInlineHTML(src[i+2 : i+2+end]))
					out.WriteString("</strong>")
					i += end + 4
					continue
				}
			}
			if end := strings.IndexByte(src[i+1:], '*'); end > 0 {
				out.WriteString("<em>")
				out.WriteString(html.EscapeString(src[i+1 : i+1+end]))
				out.WriteString("</em>")
				i += end + 2
				continue
			}
		}
		out.WriteString(html.EscapeString(src[i : i+1]))
		i++
	}
	return out.String()
}
