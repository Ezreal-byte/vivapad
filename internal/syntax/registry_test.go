package syntax

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v2"
)

func TestRegistryReusesAndSwitchesHighlighters(t *testing.T) {
	reg := DefaultRegistry()
	var shared Highlighter

	goH := reg.Acquire(".go", nil, &shared)
	if goH == nil {
		t.Fatal("expected Go highlighter")
	}
	if same := reg.Acquire(".go", goH, &shared); same != goH {
		t.Fatal("expected registry to reuse same Go highlighter instance")
	}
	jsH := reg.Acquire(".tsx", goH, &shared)
	if jsH == nil || jsH == goH {
		t.Fatal("expected distinct multiline highlighter for .tsx")
	}
	for _, mode := range []string{".json5", ".jsonc", ".iss", ".mib", ".kix", ".orc", ".reb", ".avs", ".bas", ".osx", ".pb", ".gui", ".t2t", ".hws", ".pro", ".src", ".bc", ".asp", ".jsp", ".rc"} {
		if h := reg.Acquire(mode, nil, &shared); h == nil {
			t.Fatalf("missing registered highlighter for mode %s", mode)
		}
	}
	if !IsObscureLanguageMode(".mms") || !IsObscureLanguageMode(".gui") || IsObscureLanguageMode(".go") {
		t.Fatal("unexpected IsObscureLanguageMode classification")
	}
}

func TestAsyncLineHighlighterPopulatesNonBlocking(t *testing.T) {
	var shared Highlighter
	ready := make(chan struct{}, 4)
	async := NewAsyncLineHighlighter(".go", &shared, func() {
		select {
		case ready <- struct{}{}:
		default:
		}
	})
	defer async.Close()

	var b strings.Builder
	for i := 0; i < 4500; i++ {
		b.WriteString("func sample() int { return 42 }\n")
	}
	src := b.String()
	async.Update(".go", 1, src)

	// First call must not block and returns empty runs when cache cold.
	initial := async.HighlightLine(".go", 2500, "func sample() int { return 42 }", nil)
	if len(initial) != 0 {
		t.Fatalf("expected cold non-blocking empty runs, got %d", len(initial))
	}
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("async highlighter did not finish scanning window")
	}
	runs := async.HighlightLine(".go", 2500, "func sample() int { return 42 }", nil)
	if len(runs) == 0 {
		t.Fatal("expected cached syntax runs after async completion")
	}
	if async.CheckpointCount() < 2 {
		t.Fatalf("expected >= 2 checkpoints for 4500 lines, got %d", async.CheckpointCount())
	}
}

func TestInstallAndLoadChromaXMLLanguagePack(t *testing.T) {
	srcDir := t.TempDir()
	packDir := t.TempDir()
	xmlSample := `<lexer>
  <config>
    <name>VivaDSL</name>
    <alias>vivadsl</alias>
    <filename>*.vdsl</filename>
  </config>
  <rules>
    <state name="root">
      <rule pattern="\b(rule|match|emit)\b">
        <token type="Keyword"/>
      </rule>
      <rule pattern="#[^\n]*">
        <token type="CommentSingle"/>
      </rule>
      <rule pattern="\d+">
        <token type="LiteralNumberInteger"/>
      </rule>
      <rule pattern=".">
        <token type="Text"/>
      </rule>
    </state>
  </rules>
</lexer>`
	src := filepath.Join(srcDir, "vivadsl.xml")
	if err := os.WriteFile(src, []byte(xmlSample), 0o600); err != nil {
		t.Fatal(err)
	}
	pack, err := InstallLanguagePack(src, packDir)
	if err != nil {
		t.Fatalf("InstallLanguagePack: %v", err)
	}
	if pack.Name != "VivaDSL" || pack.Mode != ".vdsl" {
		t.Fatalf("unexpected pack meta: %+v", pack)
	}
	runs, ok := HighlightWithLanguagePack(".vdsl", "rule 42 # ok", nil)
	if !ok || len(runs) < 3 {
		t.Fatalf("expected >= 3 runs from external XML pack, ok=%v runs=%+v", ok, runs)
	}
	t.Cleanup(func() { _, _ = LoadLanguagePacks("") })
}

func TestSemanticTokenColorHierarchy(t *testing.T) {
	kw, _ := tokenColor(chroma.Keyword)
	fn, _ := tokenColor(chroma.NameFunction)
	ty, _ := tokenColor(chroma.KeywordType)
	cn, _ := tokenColor(chroma.NameConstant)
	if kw == ty || fn == ty || kw == cn || ty == cn {
		t.Fatalf("expected distinct hues: kw=%v fn=%v ty=%v cn=%v", kw, fn, ty, cn)
	}
}
