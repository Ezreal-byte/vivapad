package extension

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	ProtocolVersion       = 1
	MaxInputBytes         = 16 << 20
	DefaultMaxOutputBytes = 32 << 20
	MaxStderrBytes        = 8 << 10
	DefaultTimeout        = 5 * time.Second
	MaxTimeout            = 60 * time.Second
	MaxConcurrentProcs    = 4
)

var maxOutputBytes = DefaultMaxOutputBytes

type InvokeContext struct {
	AppVersion string `json:"app_version"`
	Platform   string `json:"platform"`
	Language   string `json:"language,omitempty"`
	EOL        string `json:"eol,omitempty"`
	Encoding   string `json:"encoding,omitempty"`
	Path       string `json:"path,omitempty"`
}

type InvokeInput struct {
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

type InvokeRequest struct {
	V       int           `json:"v"`
	Type    string        `json:"type"`
	ID      string        `json:"id"`
	Command string        `json:"command"`
	Context InvokeContext `json:"context"`
	Input   InvokeInput   `json:"input"`
}

type TextEdit struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Text  string `json:"text"`
}

type InvokeResult struct {
	V           int          `json:"v"`
	Type        string       `json:"type"`
	ID          string       `json:"id"`
	Status      string       `json:"status"`
	Edits       []TextEdit   `json:"edits,omitempty"`
	ReplaceAll  *string      `json:"replace_all,omitempty"`
	Message     string       `json:"message,omitempty"`
	Decorations []Decoration `json:"decorations,omitempty"`
	Panel       *PanelOutput `json:"panel,omitempty"`
}

// SanitizeMessage removes control characters and bounds UI status messages.
func SanitizeMessage(msg string) string {
	var b strings.Builder
	count := 0
	for _, r := range strings.TrimSpace(msg) {
		if unicode.IsControl(r) && r != ' ' {
			continue
		}
		if count >= 240 {
			b.WriteRune('…')
			break
		}
		b.WriteRune(r)
		count++
	}
	return b.String()
}

// ApplyEdits atomically validates res against input and applies all edits,
// normalizing replacement line endings to docEOL ("\r\n", "\r", or "\n").
func ApplyEdits(input string, res InvokeResult, docEOL string) (string, bool, error) {
	if res.V != ProtocolVersion || res.Type != "result" {
		return "", false, fmt.Errorf("invalid extension result envelope (v=%d type=%q)", res.V, res.Type)
	}
	switch res.Status {
	case "noop":
		return input, false, nil
	case "error":
		msg := SanitizeMessage(res.Message)
		if msg == "" {
			msg = "extension reported an error"
		}
		return "", false, errors.New(msg)
	case "ok":
	default:
		return "", false, fmt.Errorf("unsupported extension status %q", res.Status)
	}

	if res.ReplaceAll != nil {
		replacement := *res.ReplaceAll
		if err := validateText(replacement); err != nil {
			return "", false, err
		}
		normalized := normalizeEOL(replacement, docEOL)
		return normalized, normalized != input, nil
	}

	if len(res.Edits) == 0 {
		return input, false, nil
	}

	prevEnd := 0
	for i, ed := range res.Edits {
		if ed.Start < 0 || ed.End < ed.Start || ed.End > len(input) {
			return "", false, fmt.Errorf("edit %d out of range [%d..%d]", i, ed.Start, ed.End)
		}
		if ed.Start < prevEnd {
			return "", false, fmt.Errorf("edit %d overlaps or is out of order", i)
		}
		if !validBoundary(input, ed.Start) || !validBoundary(input, ed.End) {
			return "", false, fmt.Errorf("edit %d does not lie on a UTF-8 rune boundary", i)
		}
		if err := validateText(ed.Text); err != nil {
			return "", false, fmt.Errorf("edit %d: %w", i, err)
		}
		prevEnd = ed.End
	}

	var out strings.Builder
	cursor := 0
	for _, ed := range res.Edits {
		out.WriteString(input[cursor:ed.Start])
		out.WriteString(normalizeEOL(ed.Text, docEOL))
		cursor = ed.End
	}
	out.WriteString(input[cursor:])
	result := out.String()
	return result, result != input, nil
}

func validateText(s string) error {
	if !utf8.ValidString(s) {
		return errors.New("extension returned invalid UTF-8")
	}
	if strings.ContainsRune(s, 0) {
		return errors.New("extension returned forbidden NUL byte")
	}
	return nil
}

func validBoundary(s string, offset int) bool {
	if offset == 0 || offset == len(s) {
		return true
	}
	return utf8.RuneStart(s[offset])
}

func normalizeEOL(s, docEOL string) string {
	unified := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
	if docEOL == "\r\n" || docEOL == "\r" {
		return strings.ReplaceAll(unified, "\n", docEOL)
	}
	return unified
}
