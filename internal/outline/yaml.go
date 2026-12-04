package outline

import (
	"fmt"
	"strconv"
	"strings"
)

// parseYAMLOutline builds an indentation-aware outline for YAML mappings and sequences.
func parseYAMLOutline(src string) ([]Node, error) {
	lines := strings.SplitAfter(src, "\n")
	type frame struct {
		indent int
		node   Node
		seqIdx int
	}
	var stack []frame
	var roots []Node
	offset := 0
	count := 0

	closeAbove := func(indent int, endOff int) {
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			done := stack[len(stack)-1].node
			if done.EndOffset < endOff {
				done.EndOffset = endOff
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				roots = append(roots, done)
			} else {
				parent := &stack[len(stack)-1].node
				parent.Children = append(parent.Children, done)
			}
		}
	}

	for lineIdx, raw := range lines {
		lineNum := lineIdx + 1
		lineLen := len(raw)
		trimmedRight := strings.TrimRight(raw, "\r\n")
		trimmed := strings.TrimSpace(trimmedRight)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || trimmed == "---" || trimmed == "..." {
			offset += lineLen
			continue
		}
		if count >= maxOutlineNodes {
			break
		}
		indent := 0
		for indent < len(trimmedRight) && trimmedRight[indent] == ' ' {
			indent++
		}
		// Trim trailing inline comments when outside quotes.
		content := stripYAMLComment(trimmed)
		if content == "" {
			offset += lineLen
			continue
		}
		closeAbove(indent, offset)

		parentPath := "$"
		depth := len(stack)
		if depth > 0 {
			parentPath = stack[depth-1].node.Path
		}

		if strings.HasPrefix(content, "- ") || content == "-" {
			if depth > 0 {
				parent := &stack[depth-1]
				seqLabel := "[" + strconv.Itoa(parent.seqIdx) + "]"
				parent.seqIdx++
				rest := strings.TrimSpace(strings.TrimPrefix(content, "-"))
				label := seqLabel
				if rest != "" {
					label = seqLabel + " " + rest
				}
				if len(label) > 48 {
					label = label[:45] + "…"
				}
				n := Node{
					Label:     label,
					Kind:      "item",
					Path:      parentPath + seqLabel,
					Line:      lineNum,
					Offset:    offset + indent,
					EndOffset: offset + len(trimmedRight),
					Depth:     depth,
				}
				stack = append(stack, frame{indent: indent, node: n})
				count++
			}
			offset += lineLen
			continue
		}

		if colon := strings.IndexByte(content, ':'); colon > 0 {
			key := strings.TrimSpace(content[:colon])
			val := strings.TrimSpace(content[colon+1:])
			path := jsonChildPath(parentPath, strings.Trim(key, `"'`))
			label := key
			kind := "object"
			if val != "" {
				kind = "scalar"
				preview := val
				if len(preview) > 36 {
					preview = preview[:36] + "…"
				}
				label = fmt.Sprintf("%s: %s", key, preview)
			}
			n := Node{
				Label:     label,
				Kind:      kind,
				Path:      path,
				Line:      lineNum,
				Offset:    offset + indent,
				EndOffset: offset + len(trimmedRight),
				Depth:     depth,
			}
			stack = append(stack, frame{indent: indent, node: n})
			count++
		}
		offset += lineLen
	}
	closeAbove(-1, len(src))
	return roots, nil
}

func stripYAMLComment(s string) string {
	inSingle, inDouble := false, false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
				return strings.TrimSpace(s[:i])
			}
		}
	}
	return s
}
