package texttools

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"go/scanner"
	"strings"
	"unicode/utf8"
)

// ErrUnsupportedLanguage reports that no formatter is registered for the document's language mode.
var ErrUnsupportedLanguage = errors.New("no formatter available for language")

// CanonicalFormatLanguage normalizes a language mode or file extension to the
// canonical mode key used by FormatLanguage and SupportsLanguage.
func CanonicalFormatLanguage(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ".json":
		return ".json"
	case ".json5", ".jsonc":
		return ".json5"
	case ".xml", ".svg", ".xhtml", ".plist", ".xsl", ".xslt", ".xsd", ".wsdl", ".csproj", ".pom", ".config":
		return ".xml"
	case ".go":
		return ".go"
	case ".html", ".htm":
		return ".html"
	case ".css":
		return ".css"
	case ".sql", ".tsql":
		return ".sql"
	case ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts":
		return ".js"
	default:
		return ""
	}
}

// SupportsLanguage reports whether FormatLanguage supports the given language mode or extension.
func SupportsLanguage(mode string) bool {
	return CanonicalFormatLanguage(mode) != ""
}

// FormatLanguage formats src according to the given language mode or file extension.
func FormatLanguage(mode, src, indent string) (string, error) {
	if indent == "" {
		indent = "  "
	}
	switch CanonicalFormatLanguage(mode) {
	case ".json":
		return FormatJSON(src, indent)
	case ".json5":
		return FormatJSON5(src, indent)
	case ".xml":
		return FormatXML(src, indent)
	case ".go":
		return FormatGo(src)
	case ".html":
		return FormatHTML(src, indent)
	case ".css":
		return FormatCSS(src, indent)
	case ".sql":
		return FormatSQL(src, indent)
	case ".js":
		return FormatJS(src, indent)
	default:
		return "", ErrUnsupportedLanguage
	}
}

// FormatGo formats Go source code using go/format.
func FormatGo(src string) (string, error) {
	if len(src) > maxFormattedBytes {
		return "", fmt.Errorf("Go source exceeds the formatting size limit")
	}
	if !utf8.ValidString(src) {
		return "", positionError("Go", src, 0, "expected decoded UTF-8 text")
	}
	bom := ""
	if strings.HasPrefix(src, "\xef\xbb\xbf") {
		bom, src = src[:3], src[3:]
	}
	normalized := strings.ReplaceAll(src, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	formatted, err := format.Source([]byte(normalized))
	if err != nil {
		var list scanner.ErrorList
		if errors.As(err, &list) && len(list) > 0 {
			first := list[0]
			return "", fmt.Errorf("Go at line %d, column %d: %s", first.Pos.Line, first.Pos.Column, first.Msg)
		}
		return "", err
	}
	if len(bom)+len(formatted) > maxFormattedBytes {
		return "", fmt.Errorf("formatted Go source exceeds the size limit")
	}
	if bom == "" {
		return string(formatted), nil
	}
	var out bytes.Buffer
	out.Grow(len(bom) + len(formatted))
	out.WriteString(bom)
	out.Write(formatted)
	return out.String(), nil
}
