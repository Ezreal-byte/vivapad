package regexengine

import (
	"context"
	"testing"
)

func TestExpand(t *testing.T) {
	cases := []struct{ name, template, want string }{
		{"numbered", `$1/${1}/\1`, "AbÇ/AbÇ/AbÇ"},
		{"named", `${word}`, "AbÇ"},
		{"dollar dollar", `$$1 $${word} $$$1`, "$1 ${word} $AbÇ"},
		{"whole match", `$0/${0}`, "AbÇ-中😀/AbÇ-中😀"},
		{"second capture", `$2/${2}/\2`, "中😀/中😀/中😀"},
		{"missing capture", `$9/${missing}/\9`, "//"},
		{"optional capture", `$3/${3}/\3`, "//"},
		{"escapes", `\n\r\t\\`, "\n\r\t\\"},
		{"uppercase capture", `\U$1\E`, "ABÇ"},
		{"lowercase capture", `\L$1\E`, "abç"},
		{"switch case", `\U$1\L$1\E$1`, "ABÇabçAbÇ"},
		{"uppercase next", `\u\L$1\E`, "Abç"},
		{"lowercase next", `\l\U$1\E`, "aBÇ"},
		{"uppercase literal", `\Uhello\E World`, "HELLO World"},
		{"lowercase literal", `\LHELLO\E World`, "hello World"},
		{"next literal", `\uworld \lHELLO`, "World hELLO"},
		{"empty capture keeps pending case", `\u${3}abc`, "Abc"},
		{"E resets next", `\u\Eabc`, "abc"},
		{"unicode simple case", `\Ué中😀\LÉ\E`, "É中😀é"},
		{"escaped reference", `\\1`, `\1`},
		{"unknown escape", `\q`, `\q`},
		{"trailing slash", `abc\`, `abc\`},
		{"trailing dollar", `abc$`, `abc$`},
		{"malformed braced", `${word`, `${word`},
		{"empty braced", `${}`, ""},
		{"dollar punctuation", `$!`, `$!`},
		{"unbraced name", `$word!`, "AbÇ!"},
		{"longest reference", `$1suffix`, ""},
		{"braced delimiter", `${1}suffix`, "AbÇsuffix"},
		{"numeric overflow", `${999999999999999999999999}`, ""},
		{"next unicode literal", `\ué\lÇ`, "Éç"},
	}
	for _, prefix := range []string{"", "(?=)"} {
		for _, tc := range cases {
			t.Run(prefix+tc.name, func(t *testing.T) {
				r := mustCompile(t, prefix+`(?P<word>AbÇ)-(中😀)(optional)?`, Options{})
				text := "AbÇ-中😀"
				matches, err := r.FindAll(context.Background(), text)
				if err != nil || len(matches) != 1 {
					t.Fatalf("FindAll = %v, %v", matches, err)
				}
				if got := r.Expand(text, matches[0], tc.template); got != tc.want {
					t.Fatalf("Expand(%q) = %q, want %q", tc.template, got, tc.want)
				}
			})
		}
	}
}

func TestExpandAllNumberedCaptures(t *testing.T) {
	r := mustCompile(t, `(a)(b)(c)(d)(e)(f)(g)(h)(i)`, Options{})
	text := "abcdefghi"
	matches, err := r.FindAll(context.Background(), text)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Expand(text, matches[0], `\9\8\7\6\5\4\3\2\1`); got != "ihgfedcba" {
		t.Fatalf("got %q", got)
	}
}

func TestExpandInvalidIndices(t *testing.T) {
	r := mustCompile(t, `(a)`, Options{})
	for _, match := range [][]int{nil, {0}, {0, 1, -1, -1}, {0, 1, 3, 4}, {0, 1, 1, 0}} {
		if got := r.Expand("a", match, `$1`); got != "" {
			t.Fatalf("invalid indices %v expanded to %q", match, got)
		}
	}
}
