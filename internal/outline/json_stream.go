package outline

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// ParseJSONStream streams tokens from r using json.Decoder.Token + InputOffset so
// huge JSON documents (including > 64 MiB paged large files) produce an indexed,
// jumpable tree outline without decoding the entire payload into memory.
func ParseJSONStream(r io.Reader, maxNodes, maxDepth int) ([]Node, bool, error) {
	if maxNodes <= 0 {
		maxNodes = 2000
	}
	if maxDepth <= 0 {
		maxDepth = 8
	}
	lr := &lineCountingReader{r: bufio.NewReaderSize(r, 64<<10), line: 1}
	dec := json.NewDecoder(lr)
	dec.UseNumber()

	var (
		nodes     []Node
		count     int
		truncated bool
	)
	var parseValue func(label, path string, depth int) (Node, bool, error)
	parseValue = func(label, path string, depth int) (Node, bool, error) {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return Node{}, false, nil
			}
			return Node{}, false, err
		}
		off := int(dec.InputOffset())
		line := lr.lineAt(dec.InputOffset())
		switch tv := tok.(type) {
		case json.Delim:
			switch tv {
			case '{':
				node := Node{
					Label:  label,
					Kind:   "object",
					Path:   path,
					Line:   line,
					Offset: max(0, off-1),
					Depth:  depth,
				}
				count++
				for dec.More() {
					ktok, kerr := dec.Token()
					if kerr != nil {
						return node, true, kerr
					}
					key, _ := ktok.(string)
					childPath := jsonChildPath(path, key)
					if count >= maxNodes || depth >= maxDepth {
						if err := skipJSONValue(dec); err != nil {
							return node, true, err
						}
						truncated = true
						continue
					}
					child, ok, cerr := parseValue(key, childPath, depth+1)
					if cerr != nil {
						return node, true, cerr
					}
					if ok {
						node.Children = append(node.Children, child)
					}
				}
				_, _ = dec.Token() // consume '}'
				node.EndOffset = int(dec.InputOffset())
				if node.Label == "" {
					node.Label = fmt.Sprintf("{object · %d keys}", len(node.Children))
				}
				return node, true, nil
			case '[':
				node := Node{
					Label:  label,
					Kind:   "array",
					Path:   path,
					Line:   line,
					Offset: max(0, off-1),
					Depth:  depth,
				}
				count++
				idx := 0
				for dec.More() {
					childLabel := fmt.Sprintf("[%d]", idx)
					childPath := fmt.Sprintf("%s[%d]", path, idx)
					if count >= maxNodes || depth >= maxDepth {
						if err := skipJSONValue(dec); err != nil {
							return node, true, err
						}
						truncated = true
						idx++
						continue
					}
					child, ok, cerr := parseValue(childLabel, childPath, depth+1)
					if cerr != nil {
						return node, true, cerr
					}
					if ok {
						node.Children = append(node.Children, child)
					}
					idx++
				}
				_, _ = dec.Token() // consume ']'
				node.EndOffset = int(dec.InputOffset())
				if node.Label == "" {
					node.Label = fmt.Sprintf("[array · %d items]", idx)
				}
				return node, true, nil
			}
		default:
			if depth > 2 && count >= maxNodes {
				truncated = true
				return Node{}, false, nil
			}
			count++
			preview := fmt.Sprint(tv)
			if tv == nil {
				preview = "null"
			}
			if len(preview) > 48 {
				preview = preview[:47] + "…"
			}
			display := preview
			if label != "" {
				display = label + ": " + preview
			}
			return Node{
				Label:     display,
				Kind:      scalarKind(tv),
				Path:      path,
				Line:      line,
				Offset:    max(0, off-len(preview)),
				EndOffset: off,
				Depth:     depth,
			}, true, nil
		}
		return Node{}, false, nil
	}

	root, ok, err := parseValue("$", "$", 0)
	if err != nil {
		return nil, truncated, err
	}
	if ok {
		if len(root.Children) > 0 {
			nodes = root.Children
		} else {
			nodes = []Node{root}
		}
	}
	return nodes, truncated, nil
}

func skipJSONValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	if d == '{' || d == '[' {
		depth := 1
		for depth > 0 {
			t, terr := dec.Token()
			if terr != nil {
				return terr
			}
			if td, isD := t.(json.Delim); isD {
				switch td {
				case '{', '[':
					depth++
				case '}', ']':
					depth--
				}
			}
		}
	}
	return nil
}

func scalarKind(v any) string {
	switch v.(type) {
	case string:
		return "string"
	case json.Number, float64:
		return "number"
	case bool:
		return "bool"
	case nil:
		return "null"
	default:
		return "value"
	}
}

type lineCountingReader struct {
	r        io.Reader
	offset   int64
	line     int
	newlines []int64 // byte offsets of '\n' (sampled loosely after 4096 lines)
}

func (l *lineCountingReader) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	for i := 0; i < n; i++ {
		if p[i] == '\n' {
			l.newlines = append(l.newlines, l.offset+int64(i))
			l.line++
		}
	}
	l.offset += int64(n)
	return n, err
}

func (l *lineCountingReader) lineAt(off int64) int {
	// Binary search newline offsets <= off.
	lo, hi := 0, len(l.newlines)
	for lo < hi {
		mid := (lo + hi) / 2
		if l.newlines[mid] < off {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo + 1
}

// ExtractSubtreeReaderAt reads the source slice covered by node from an io.ReaderAt
// (such as a >64 MiB paged LargeFile), capped at maxBytes.
func ExtractSubtreeReaderAt(r io.ReaderAt, totalSize int64, node Node, maxBytes int) string {
	if r == nil || node.Offset < 0 || int64(node.Offset) >= totalSize {
		return ""
	}
	if maxBytes <= 0 {
		maxBytes = 4 << 20
	}
	end := int64(node.EndOffset)
	if end <= int64(node.Offset) || end > totalSize {
		end = min(totalSize, int64(node.Offset)+int64(maxBytes))
	}
	span := end - int64(node.Offset)
	if span > int64(maxBytes) {
		span = int64(maxBytes)
	}
	buf := make([]byte, span)
	n, err := r.ReadAt(buf, int64(node.Offset))
	if n <= 0 && err != nil {
		return ""
	}
	return strings.TrimSpace(string(buf[:n]))
}

// ParseJSONStreamString is a convenience wrapper for string payloads.
func ParseJSONStreamString(src string, maxNodes, maxDepth int) ([]Node, bool, error) {
	return ParseJSONStream(strings.NewReader(src), maxNodes, maxDepth)
}
