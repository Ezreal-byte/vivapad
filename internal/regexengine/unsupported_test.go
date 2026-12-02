package regexengine

import (
	"errors"
	"strings"
	"testing"
)

func TestUnsupportedFeatureGuidance(t *testing.T) {
	for _, tc := range []struct{ pattern, feature, suggestion string }{
		{`a\Kb`, `\K`, `(?<=...)`},
		{`(?R)`, "recursion", "split into multiple patterns"},
		{`(?1)`, "recursion", "split into multiple patterns"},
		{`(?&name)`, "recursion", "split into multiple patterns"},
		{`(?P>name)`, "recursion", "split into multiple patterns"},
		{`a*+`, "possessive quantifier", `(?>...)`},
		{`a++`, "possessive quantifier", `(?>...)`},
		{`a?+`, "possessive quantifier", `(?>...)`},
		{`a{1,3}+`, "possessive quantifier", `(?>...)`},
		{`a{2}+`, "possessive quantifier", `(?>...)`},
	} {
		t.Run(tc.pattern, func(t *testing.T) {
			r, err := Compile(tc.pattern, Options{})
			var unsupported *UnsupportedFeatureError
			if r != nil || !errors.As(err, &unsupported) || !errors.Is(err, ErrUnsupportedFeature) {
				t.Fatalf("Compile = %v, %v; want typed unsupported error", r, err)
			}
			if unsupported.Feature != tc.feature || !strings.HasPrefix(err.Error(), "error parsing regexp:") || !strings.Contains(err.Error(), tc.suggestion) {
				t.Fatalf("guidance = %+v", unsupported)
			}
		})
	}
}

func TestRequiresPCREIgnoresLiteralSyntax(t *testing.T) {
	for _, pattern := range []string{`(?=a)`, `(?<=a)b`, `(a)\1`, `(?>a)`, `\K`, `(?R)`, `a++`} {
		if !RequiresPCRE(pattern) {
			t.Errorf("RequiresPCRE(%q) = false", pattern)
		}
	}
	for _, pattern := range []string{`[a*+?]`, `\Q(?R)\K*+\E`, `\\K`, `a\{1}+`, `a}+`, `abc`, `(?P<name>a)`} {
		if RequiresPCRE(pattern) {
			t.Errorf("RequiresPCRE(%q) = true for RE2 syntax", pattern)
		}
	}
}
