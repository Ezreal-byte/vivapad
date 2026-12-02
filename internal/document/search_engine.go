package document

import (
	"context"
	"errors"
	"fmt"
	"regexp/syntax"
	"strings"
	"time"
	"unicode/utf8"

	pcresyntax "github.com/dlclark/regexp2/v2/syntax"
	"vivapad/internal/regexengine"
)

const searchUITimeout = 250 * time.Millisecond

var (
	// ErrPCREUnavailable means the document's size or file mode permits RE2 only.
	ErrPCREUnavailable = errors.New("this document is too large; only RE2 syntax is supported")
	// ErrSearchTimeout is deliberately short and contains no document input.
	ErrSearchTimeout = errors.New("search timed out")
)

// SearchEngine reports the syntax-selected engine for this document. A PCRE
// pattern over the size limit returns "RE2 Only" and ErrPCREUnavailable; it is
// never retried with different semantics. Empty queries report RE2 (or RE2 Only
// for a size-restricted document) and do not match anything.
func (doc *Document) SearchEngine(query string, options SearchOptions) (string, error) {
	expression, err := compileSearch(query, options)
	if err != nil {
		return "", err
	}
	value := doc.Editor.String()
	if pcreUnavailable(value) || doc.lightweight || doc.large != nil {
		if expression != nil && expression.engine.Engine() == regexengine.EnginePCRE {
			return "RE2 Only", ErrPCREUnavailable
		}
		return "RE2 Only", nil
	}
	if expression == nil {
		return "RE2", nil
	}
	return string(expression.engine.Engine()), nil
}

// File mode may have been selected before decoding/normalizing shrank the
// editor text. Keep its RE2-only contract even when the snapshot is now small.
func (doc *Document) checkDocumentSearch(query string, options SearchOptions) error {
	if !options.Regex || !doc.lightweight && doc.large == nil {
		return nil
	}
	_, err := doc.SearchEngine(query, options)
	return err
}

// uiSearchContext bounds interactive searches by searchUITimeout only when the
// expression needs the backtracking PCRE engine. RE2 is linear-time and cannot
// be interrupted once started, so a deadline would only make large documents
// fail spuriously on slow machines.
func uiSearchContext(expression *searchExpression) (context.Context, context.CancelFunc) {
	if expression != nil && expression.engine.Engine() == regexengine.EnginePCRE {
		return context.WithTimeout(context.Background(), searchUITimeout)
	}
	return context.WithCancel(context.Background())
}

func pcreUnavailable(value string) bool {
	return len(value) > regexengine.MaxPCREInputBytes || int64(len(value)) >= LightweightThreshold
}

func checkSearchEngine(value string, expression *searchExpression) error {
	if expression.engine.Engine() == regexengine.EnginePCRE && pcreUnavailable(value) {
		return ErrPCREUnavailable
	}
	return nil
}

func searchError(err error) error {
	if errors.Is(err, regexengine.ErrTimeout) || errors.Is(err, context.DeadlineExceeded) {
		return ErrSearchTimeout
	}
	if errors.Is(err, regexengine.ErrPCRETooLarge) {
		return ErrPCREUnavailable
	}
	return err
}

// Neither backend exposes a parser offset. RE2 does expose the offending
// fragment; report its location only when it is unambiguous. Do not echo Expr
// (which can contain the whole pattern), or format regexp2 runtime errors.
func searchCompileError(pattern string, err error) error {
	var re2 *syntax.Error
	if errors.As(err, &re2) {
		// Keep the "error parsing regexp:" prefix: the UI recognises it to localize notices.
		message := "error parsing regexp: " + re2.Code.String()
		if re2.Expr != "" && re2.Expr != pattern {
			if offset := strings.Index(pattern, re2.Expr); offset >= 0 && strings.LastIndex(pattern, re2.Expr) == offset {
				prefix := pattern[:offset]
				line := 1 + strings.Count(prefix, "\n")
				column := 1 + utf8.RuneCountInString(prefix[strings.LastIndexByte(prefix, '\n')+1:])
				return fmt.Errorf("%s at line %d, column %d", message, line, column)
			}
		}
		return errors.New(message)
	}
	var pcre *pcresyntax.Error
	if errors.As(err, &pcre) {
		// Args may contain arbitrarily long group names from the pattern.
		// Preserve useful details (e.g. an undefined capture number), but bound
		// strings and never include the complete pattern.
		args := make([]any, len(pcre.Args))
		for i, arg := range pcre.Args {
			if value, ok := arg.(string); ok {
				if value == pattern || len(value) > 64 {
					arg = "<redacted>"
				}
			}
			args[i] = arg
		}
		return errors.New("error parsing regexp: " + fmt.Sprintf(pcre.Code.String(), args...))
	}
	return err
}

// normalizeSearchPattern maps escaped physical EOLs to the editor's LF model.
// Classes, quoted literals and escaped backslashes keep their exact meaning.
func normalizeSearchPattern(pattern string) string {
	if !strings.Contains(pattern, `\r`) {
		return pattern
	}
	var out strings.Builder
	out.Grow(len(pattern))
	for i := 0; i < len(pattern); {
		start := i
		switch pattern[i] {
		case '[':
			i = searchClassEnd(pattern, i)
		case '\\':
			i++
			if i < len(pattern) {
				switch pattern[i] {
				case 'Q':
					if end := strings.Index(pattern[i+1:], `\E`); end >= 0 {
						i += end + 3
					} else {
						i = len(pattern)
					}
				case 'r':
					i++
					if strings.HasPrefix(pattern[i:], `\n`) {
						i += 2
					}
					out.WriteString(`\n`)
					continue
				default:
					i++
				}
			}
		default:
			i++
		}
		out.WriteString(pattern[start:i])
	}
	return out.String()
}

func searchClassEnd(pattern string, start int) int {
	i := start + 1
	if i < len(pattern) && pattern[i] == '^' {
		i++
	}
	if i < len(pattern) && pattern[i] == ']' {
		i++
	}
	for ; i < len(pattern); i++ {
		switch pattern[i] {
		case '\\':
			i++
		case '[':
			if i+1 < len(pattern) && pattern[i+1] == ':' {
				if end := strings.Index(pattern[i+2:], ":]"); end >= 0 {
					i += end + 3
				}
			} else if i > start && pattern[i-1] == '-' {
				i = searchClassEnd(pattern, i) - 1
			}
		case ']':
			return i + 1
		}
	}
	return len(pattern)
}

// Boost-style numeric references end before a following letter or underscore.
// The shared Expand currently uses Go's longest-name rule, so delimit these
// references before handing it the template. Dollar escapes stay literal.
func normalizeReplacementTemplate(template string) string {
	if !strings.Contains(template, "$") {
		return template
	}
	var out strings.Builder
	for i := 0; i < len(template); {
		start := i
		if template[i] == '\\' && i+1 < len(template) || template[i] == '$' && i+1 < len(template) && template[i+1] == '$' {
			i += 2
		} else if template[i] == '$' && i+1 < len(template) && template[i+1] >= '0' && template[i+1] <= '9' {
			i++
			for i < len(template) && template[i] >= '0' && template[i] <= '9' {
				i++
			}
			out.WriteString("${")
			out.WriteString(template[start+1 : i])
			out.WriteByte('}')
			continue
		} else {
			i++
		}
		out.WriteString(template[start:i])
	}
	return out.String()
}
