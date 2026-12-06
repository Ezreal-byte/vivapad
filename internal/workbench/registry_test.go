package workbench

import "testing"

type fakeCtx struct{ toasted string }

func (f *fakeCtx) ActiveText() string                    { return "hello" }
func (f *fakeCtx) ActiveSelection() string               { return "he" }
func (f *fakeCtx) ActiveLanguage() string                { return ".go" }
func (f *fakeCtx) ActiveFilePath() string                { return "a.go" }
func (f *fakeCtx) ReplaceActiveText(string) error        { return nil }
func (f *fakeCtx) OpenScratchTab(string, string, string) {}
func (f *fakeCtx) ShowToast(m string)                    { f.toasted = m }
func (f *fakeCtx) ShowNotice(string)                     {}
func (f *fakeCtx) ExecuteCommand(string) bool            { return false }

func TestRegistryLifecycleAndSourceRemoval(t *testing.T) {
	reg := NewRegistry()
	if err := reg.RegisterCommand(Command{
		ID:       "ext.demo.hello",
		TitleEN:  "Say Hello",
		TitleZH:  "打招呼",
		Category: "Tools",
		Source:   "ext:demo",
		Run:      func(ctx CommandContext) { ctx.ShowToast("hi") },
	}); err != nil {
		t.Fatal(err)
	}
	reg.SetDecorations("a.go", "ext:demo", []LineDecoration{{Line: 3, Badge: "ERR", Color: "#ef4444"}})

	ctx := &fakeCtx{}
	if !reg.Execute("ext.demo.hello", ctx) || ctx.toasted != "hi" {
		t.Fatalf("execute failed: toasted=%q", ctx.toasted)
	}
	if len(reg.Decorations("a.go")) != 1 {
		t.Fatal("expected decorations present")
	}

	reg.RemoveSource("ext:demo")
	if _, ok := reg.Command("ext.demo.hello"); ok {
		t.Fatal("command not removed with source")
	}
	if len(reg.Decorations("a.go")) != 0 {
		t.Fatal("expected all source contributions removed")
	}
	reg.SetDecorations("scratch", "ext:other", []LineDecoration{{Line: 1, Color: "#22c55e"}})
	reg.ClearDocumentDecorations("scratch")
	if len(reg.Decorations("scratch")) != 0 {
		t.Fatal("expected ClearDocumentDecorations to drop document decorations")
	}
}
