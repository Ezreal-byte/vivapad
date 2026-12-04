package markdown

import "testing"

func TestParseMarkdownBlocks(t *testing.T) {
	src := "# Title\n\nHello **world** text.\n\n- item one\n1. ordered\n\n> quoted note\n\n```go\nfmt.Println(1)\n```\n\n| ColA | ColB |\n| ---- | ---- |\n| x    | y    |\n\n---\n"
	blocks := Parse(src)
	if len(blocks) != 8 {
		t.Fatalf("got %d blocks, want 8: %+v", len(blocks), blocks)
	}
	if blocks[0].Kind != HeadingBlock || blocks[0].Level != 1 || blocks[0].Text != "Title" {
		t.Fatalf("heading = %+v", blocks[0])
	}
	if blocks[1].Kind != ParagraphBlock || blocks[1].Text != "Hello world text." {
		t.Fatalf("paragraph = %+v", blocks[1])
	}
	if blocks[2].Kind != ListItemBlock || blocks[2].Language != "•" {
		t.Fatalf("bullet = %+v", blocks[2])
	}
	if blocks[3].Kind != ListItemBlock || blocks[3].Language != "1." {
		t.Fatalf("ordered = %+v", blocks[3])
	}
	if blocks[4].Kind != QuoteBlock || blocks[4].Text != "quoted note" {
		t.Fatalf("quote = %+v", blocks[4])
	}
	if blocks[5].Kind != CodeBlock || blocks[5].Language != "go" {
		t.Fatalf("code = %+v", blocks[5])
	}
	if blocks[6].Kind != TableBlock || len(blocks[6].Rows) != 2 {
		t.Fatalf("table = %+v", blocks[6])
	}
	if blocks[7].Kind != RuleBlock {
		t.Fatalf("rule = %+v", blocks[7])
	}
}
