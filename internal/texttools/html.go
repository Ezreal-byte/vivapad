package texttools

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type htmlPart struct {
	raw   string
	node  *htmlElement
	space bool
}

type htmlElement struct {
	parent     *htmlElement
	name       string
	open, end  string
	parts      []htmlPart
	structural bool
	verbatim   bool
	rawBody    bool
}

var htmlVoidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "command": true,
	"embed": true, "hr": true, "img": true, "input": true, "keygen": true,
	"link": true, "meta": true, "menuitem": true, "param": true, "source": true,
	"track": true, "wbr": true,
}

var htmlRawTags = map[string]bool{
	"script": true, "style": true, "pre": true, "textarea": true,
}

// FormatHTML pretty-prints HTML documents while preserving void tags, mixed inline content, and raw <script>/<style>/<pre>/<textarea> bodies.
func FormatHTML(src, indent string) (string, error) {
	if len(src) > maxFormattedBytes {
		return "", fmt.Errorf("HTML exceeds the formatting size limit")
	}
	if !utf8.ValidString(src) {
		return "", positionError("HTML", src, 0, "expected decoded UTF-8 text")
	}
	if indent == "" {
		indent = "  "
	}
	bom := ""
	if strings.HasPrefix(src, "\xef\xbb\xbf") {
		bom, src = src[:3], src[3:]
	}
	if strings.TrimSpace(src) == "" {
		return bom + src, nil
	}

	var top []htmlPart
	var current *htmlElement
	appendPart := func(part htmlPart) {
		if current == nil {
			top = append(top, part)
		} else {
			current.parts = append(current.parts, part)
		}
	}

	for i := 0; i < len(src); {
		if src[i] != '<' {
			next := strings.IndexByte(src[i:], '<')
			var raw string
			if next < 0 {
				raw = src[i:]
				i = len(src)
			} else {
				raw = src[i : i+next]
				i += next
			}
			space := strings.Trim(raw, " \t\r\n") == ""
			if current == nil {
				if !space {
					appendPart(htmlPart{raw: strings.TrimSpace(raw)})
				}
			} else {
				if !space {
					current.verbatim = true
				}
				appendPart(htmlPart{raw: raw, space: space})
			}
			continue
		}

		// Comment <!-- ... -->
		if strings.HasPrefix(src[i:], "<!--") {
			end := strings.Index(src[i+4:], "-->")
			var raw string
			if end < 0 {
				raw = src[i:]
				i = len(src)
			} else {
				raw = src[i : i+4+end+3]
				i += 4 + end + 3
			}
			if current != nil {
				current.structural = true
			}
			appendPart(htmlPart{raw: raw})
			continue
		}

		// CDATA <![CDATA[ ... ]]>
		if strings.HasPrefix(src[i:], "<![CDATA[") {
			end := strings.Index(src[i+9:], "]]>")
			var raw string
			if end < 0 {
				raw = src[i:]
				i = len(src)
			} else {
				raw = src[i : i+9+end+3]
				i += 9 + end + 3
			}
			if current != nil {
				current.verbatim = true
			}
			appendPart(htmlPart{raw: raw})
			continue
		}

		// Processing instruction <? ... ?>
		if strings.HasPrefix(src[i:], "<?") {
			end := strings.Index(src[i+2:], "?>")
			var raw string
			if end < 0 {
				raw = src[i:]
				i = len(src)
			} else {
				raw = src[i : i+2+end+2]
				i += 2 + end + 2
			}
			if current != nil {
				current.structural = true
			}
			appendPart(htmlPart{raw: raw})
			continue
		}

		// Doctype or other <!...> declaration
		if i+1 < len(src) && src[i+1] == '!' {
			end := scanHTMLTagEnd(src, i+2)
			raw := src[i:end]
			i = end
			if current != nil {
				current.structural = true
			}
			appendPart(htmlPart{raw: raw})
			continue
		}

		// Closing tag </name ...>
		if i+1 < len(src) && src[i+1] == '/' {
			if i+2 < len(src) && isHTMLTagStart(src[i+2]) {
				nameStart := i + 2
				nameEnd := nameStart
				for nameEnd < len(src) && isHTMLTagChar(src[nameEnd]) {
					nameEnd++
				}
				name := strings.ToLower(src[nameStart:nameEnd])
				end := scanHTMLTagEnd(src, nameEnd)
				raw := src[i:end]
				i = end
				match := current
				for match != nil && match.name != name {
					match = match.parent
				}
				if match != nil {
					match.end = raw
					current = match.parent
				} else {
					appendPart(htmlPart{raw: raw})
				}
				continue
			}
			// Stray literal "</" not starting a tag
			if current != nil {
				current.verbatim = true
			}
			appendPart(htmlPart{raw: "</"})
			i += 2
			continue
		}

		// Opening tag <name ...>
		if i+1 < len(src) && isHTMLTagStart(src[i+1]) {
			nameStart := i + 1
			nameEnd := nameStart
			for nameEnd < len(src) && isHTMLTagChar(src[nameEnd]) {
				nameEnd++
			}
			name := strings.ToLower(src[nameStart:nameEnd])
			end := scanHTMLTagEnd(src, nameEnd)
			raw := src[i:end]
			i = end
			selfClosing := len(raw) >= 2 && raw[len(raw)-2] == '/' || htmlVoidTags[name]
			if current != nil {
				current.structural = true
			}
			if selfClosing {
				el := &htmlElement{parent: current, name: name, open: raw}
				appendPart(htmlPart{node: el})
				continue
			}
			if htmlRawTags[name] {
				closeIdx := findHTMLRawClose(src, i, name)
				var body, closeTag string
				if closeIdx < 0 {
					body = src[i:]
					i = len(src)
				} else {
					body = src[i:closeIdx]
					closeEnd := scanHTMLTagEnd(src, closeIdx+2+len(name))
					closeTag = src[closeIdx:closeEnd]
					i = closeEnd
				}
				el := &htmlElement{
					parent:  current,
					name:    name,
					open:    raw,
					end:     closeTag,
					rawBody: true,
					parts:   []htmlPart{{raw: body}},
				}
				appendPart(htmlPart{node: el})
				continue
			}
			el := &htmlElement{parent: current, name: name, open: raw}
			appendPart(htmlPart{node: el})
			current = el
			continue
		}

		// Literal '<' not starting a tag
		if current != nil {
			current.verbatim = true
		}
		appendPart(htmlPart{raw: "<"})
		i++
	}

	var out strings.Builder
	out.Grow(len(src) + len(bom))
	out.WriteString(bom)
	for index, part := range top {
		if index > 0 {
			out.WriteByte('\n')
		}
		if !part.write(&out, indent, 0, false) {
			return "", fmt.Errorf("formatted HTML exceeds the size limit")
		}
	}
	return out.String(), nil
}

func isHTMLTagStart(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func isHTMLTagChar(b byte) bool {
	return isHTMLTagStart(b) || b >= '0' && b <= '9' || b == '-' || b == ':' || b == '_'
}

func scanHTMLTagEnd(src string, from int) int {
	var quote byte
	for i := from; i < len(src); i++ {
		ch := src[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
		} else if ch == '>' {
			return i + 1
		}
	}
	return len(src)
}

func findHTMLRawClose(src string, from int, tag string) int {
	needleLen := len(tag)
	for i := from; i+2+needleLen < len(src); i++ {
		if src[i] == '<' && src[i+1] == '/' && strings.EqualFold(src[i+2:i+2+needleLen], tag) {
			after := src[i+2+needleLen]
			if after == '>' || after == ' ' || after == '\t' || after == '\r' || after == '\n' {
				return i
			}
		}
	}
	return -1
}

func (part htmlPart) write(out *strings.Builder, indent string, depth int, exact bool) bool {
	if part.node == nil {
		out.WriteString(part.raw)
		return out.Len() <= maxFormattedBytes
	}
	node := part.node
	out.WriteString(node.open)
	if node.rawBody {
		for _, child := range node.parts {
			out.WriteString(child.raw)
		}
		out.WriteString(node.end)
		return out.Len() <= maxFormattedBytes
	}
	exact = exact || node.verbatim || depth >= 256
	pretty := !exact && node.structural
	padding := func(level int) bool {
		if int64(out.Len())+1+int64(level)*int64(len(indent)) > maxFormattedBytes {
			return false
		}
		out.WriteByte('\n')
		for i := 0; i < level; i++ {
			out.WriteString(indent)
		}
		return true
	}
	for _, child := range node.parts {
		if pretty {
			if child.space {
				continue
			}
			if !padding(depth + 1) {
				return false
			}
		}
		if !child.write(out, indent, depth+1, exact) {
			return false
		}
	}
	if pretty && node.end != "" && !padding(depth) {
		return false
	}
	out.WriteString(node.end)
	return out.Len() <= maxFormattedBytes
}
