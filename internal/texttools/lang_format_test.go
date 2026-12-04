package texttools

import (
	"errors"
	"strings"
	"testing"
)

func TestSupportsAndCanonicalFormatLanguage(t *testing.T) {
	supported := []string{
		".json", ".JSON", ".json5", ".jsonc",
		".xml", ".svg", ".xhtml", ".plist", ".xsl", ".xslt", ".xsd", ".wsdl", ".csproj", ".pom", ".config",
		".go", ".html", ".htm", ".css", ".sql", ".tsql",
		".js", ".mjs", ".cjs", ".ts", ".mts", ".cts",
	}
	for _, mode := range supported {
		if !SupportsLanguage(mode) {
			t.Errorf("expected %q to be supported", mode)
		}
	}
	for _, unsupported := range []string{"", ".txt", ".py", ".md", ".yaml", "udl:nginx", "lang:matlab"} {
		if SupportsLanguage(unsupported) {
			t.Errorf("expected %q to be unsupported", unsupported)
		}
		if _, err := FormatLanguage(unsupported, "hello", "  "); !errors.Is(err, ErrUnsupportedLanguage) {
			t.Errorf("FormatLanguage(%q) err = %v, want ErrUnsupportedLanguage", unsupported, err)
		}
	}
}

func TestFormatGo(t *testing.T) {
	src := "package main\nfunc main(){println(\"hi\")}\n"
	want := "package main\n\nfunc main() { println(\"hi\") }\n"
	got, err := FormatLanguage(".go", src, "  ")
	if err != nil || got != want {
		t.Fatalf("FormatGo = %q, %v; want %q", got, err, want)
	}
	// BOM preservation
	gotBOM, err := FormatLanguage(".go", "\xef\xbb\xbf"+src, "  ")
	if err != nil || gotBOM != "\xef\xbb\xbf"+want {
		t.Fatalf("FormatGo BOM = %q, %v", gotBOM, err)
	}
	// Syntax error includes line/column
	if _, err := FormatLanguage(".go", "package main\nfunc {", "  "); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("expected line/column error, got %v", err)
	}
}

func TestFormatJSON5PreservesCommentsTrailingCommasAndLiterals(t *testing.T) {
	src := `// header
{unquoted:0x10,'single':'a\'b',/* mid */arr:[1,2,],nested:{},empty:[]}`
	want := "// header\n{\n  unquoted: 0x10,\n  'single': 'a\\'b',\n  /* mid */\n  arr: [\n    1,\n    2,\n  ],\n  nested: {},\n  empty: []\n}"
	got, err := FormatLanguage(".json5", src, "  ")
	if err != nil || got != want {
		t.Fatalf("FormatJSON5 = %q, %v; want %q", got, err, want)
	}
	if re, err := FormatJSON5(got, "  "); err != nil || re != want {
		t.Fatalf("FormatJSON5 not idempotent:\n%s\nvs\n%s", re, want)
	}
	// Inline trailing comment stays on same line
	inlineSrc := `{a:1,// keep inline
b:2}`
	inlineGot, err := FormatJSON5(inlineSrc, "  ")
	if err != nil || !strings.Contains(inlineGot, "a: 1, // keep inline\n") {
		t.Fatalf("FormatJSON5 inline comment = %q, %v", inlineGot, err)
	}
	// Invalid JSON5 returns position error
	for _, invalid := range []string{"", "{a:1", "{a 1}", "{'unterminated", "/* unclosed"} {
		if _, err := FormatJSON5(invalid, "  "); err == nil || !strings.Contains(err.Error(), "line ") {
			t.Errorf("invalid JSON5 %q accepted or missing line: %v", invalid, err)
		}
	}
}

func TestFormatHTMLPreservesVoidRawAndInlineContent(t *testing.T) {
	src := `<!DOCTYPE html><html><head><meta charset="utf-8"><title>Demo</title><style>body{color:red}</style></head><body><div class="card"><p>Hello <b>world</b>!</p><br><pre>  keep
    indent</pre><script>if(a<b){x()}</script></div></body></html>`
	want := strings.Join([]string{
		`<!DOCTYPE html>`,
		`<html>`,
		`  <head>`,
		`    <meta charset="utf-8">`,
		`    <title>Demo</title>`,
		`    <style>body{color:red}</style>`,
		`  </head>`,
		`  <body>`,
		`    <div class="card">`,
		`      <p>Hello <b>world</b>!</p>`,
		`      <br>`,
		`      <pre>  keep` + "\n" + `    indent</pre>`,
		`      <script>if(a<b){x()}</script>`,
		`    </div>`,
		`  </body>`,
		`</html>`,
	}, "\n")
	got, err := FormatLanguage(".html", src, "  ")
	if err != nil || got != want {
		t.Fatalf("FormatHTML:\n%s\nwant:\n%s\nerr=%v", got, want, err)
	}
	if re, err := FormatHTML(got, "  "); err != nil || re != want {
		t.Fatalf("FormatHTML not idempotent:\n%s", re)
	}
}

func TestFormatCSSPreservesSelectorsCommentsAndURLs(t *testing.T) {
	src := `/* head */body{margin:0;padding:10px 20px}a.btn:hover,.link::before{color:#fff;background:url(https://example.com/a:b.png)}@media (min-width:768px){.box{width:calc(100% - 20px)}}.empty{}`
	want := strings.Join([]string{
		`/* head */`,
		`body {`,
		`  margin: 0;`,
		`  padding: 10px 20px;`,
		`}`,
		`a.btn:hover, .link::before {`,
		`  color: #fff;`,
		`  background: url(https://example.com/a:b.png);`,
		`}`,
		`@media (min-width: 768px) {`,
		`  .box {`,
		`    width: calc(100% - 20px);`,
		`  }`,
		`}`,
		`.empty {}`,
	}, "\n")
	got, err := FormatLanguage(".css", src, "  ")
	if err != nil || got != want {
		t.Fatalf("FormatCSS:\n%s\nwant:\n%s\nerr=%v", got, want, err)
	}
	if re, err := FormatCSS(got, "  "); err != nil || re != want {
		t.Fatalf("FormatCSS not idempotent:\n%s", re)
	}
}

func TestFormatSQLQueriesAndClauses(t *testing.T) {
	src := `select u.id,count(o.id) from users u inner join orders o on o.user_id=u.id where u.active=1 and o.amount between 10 and 20 and u.name='from where' group by u.id order by u.id desc;`
	want := strings.Join([]string{
		`SELECT u.id, COUNT(o.id)`,
		`FROM users u`,
		`INNER JOIN orders o ON o.user_id = u.id`,
		`WHERE u.active = 1`,
		`  AND o.amount BETWEEN 10 AND 20`,
		`  AND u.name = 'from where'`,
		`GROUP BY u.id`,
		`ORDER BY u.id DESC;`,
	}, "\n")
	got, err := FormatLanguage(".sql", src, "  ")
	if err != nil || got != want {
		t.Fatalf("FormatSQL:\n%s\nwant:\n%s\nerr=%v", got, want, err)
	}
	if re, err := FormatSQL(got, "  "); err != nil || re != want {
		t.Fatalf("FormatSQL not idempotent:\n%s", re)
	}

	sub := `select * from (select id from t where x=1) sub;`
	gotSub, err := FormatSQL(sub, "  ")
	if err != nil || !strings.Contains(gotSub, "FROM (\n  SELECT id\n  FROM t\n  WHERE x = 1\n) sub;") {
		t.Fatalf("FormatSQL subquery:\n%s\nerr=%v", gotSub, err)
	}
}

func TestFormatJSAndTSPreservesRegexTemplatesGenericsAndASI(t *testing.T) {
	src := `import {readFile,writeFile} from "fs";function demo(a:Array<string>,b?:number){const re=/a\/[b/]+/g;const msg=` + "`hi ${a[0]}`" + `;for(let i=0;i<2;i++){if(a.length>0){return {ok:true,re:re,msg:msg};}else{return {ok:false};}}}`
	got, err := FormatLanguage(".ts", src, "  ")
	if err != nil {
		t.Fatalf("FormatJS error: %v", err)
	}
	for _, wantSub := range []string{
		`import { readFile, writeFile } from "fs";`,
		`function demo(a: Array<string>, b?: number) {`,
		`const re = /a\/[b/]+/g;`,
		"const msg = `hi ${a[0]}`;",
		`for (let i = 0; i < 2; i++) {`,
		`} else {`,
		`ok: true,`,
	} {
		if !strings.Contains(got, wantSub) {
			t.Errorf("FormatJS missing %q in:\n%s", wantSub, got)
		}
	}
	if re, err := FormatJS(got, "  "); err != nil || re != got {
		t.Fatalf("FormatJS not idempotent:\n%s\nvs\n%s", re, got)
	}

	// ASI safety: return\n{a: 1} must NOT pull {a: 1} onto return line
	asi := "function f() {\nreturn\n{a: 1}\n}"
	gotASI, err := FormatJS(asi, "  ")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gotASI, "return {") {
		t.Fatalf("FormatJS broke ASI newline:\n%s", gotASI)
	}
}
