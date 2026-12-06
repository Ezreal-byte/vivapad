package texttools

import (
	"strings"
	"testing"
)

func TestDisplayWidthAndAlignCSVCJKColumns(t *testing.T) {
	if got := DisplayWidth("Alice"); got != 5 {
		t.Fatalf("DisplayWidth(Alice) = %d, want 5", got)
	}
	if got := DisplayWidth("张三"); got != 4 {
		t.Fatalf("DisplayWidth(张三) = %d, want 4", got)
	}
	if got := DisplayWidth("全角ＡＢ"); got != 8 {
		t.Fatalf("DisplayWidth(全角ＡＢ) = %d, want 8", got)
	}

	raw := "姓名,职位,城市\n张三,高级架构师,上海\nAlice,Engineer,Hangzhou\n"
	aligned, err := AlignCSV(raw, ',')
	if err != nil {
		t.Fatalf("AlignCSV failed: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(aligned, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 aligned lines, got %d: %q", len(lines), aligned)
	}
	// Every line's first and second comma must land on the exact same visual column!
	var col1, col2 int
	for i, line := range lines {
		parts := strings.Split(line, ",")
		if len(parts) != 3 {
			t.Fatalf("line %d split mismatch: %q", i, line)
		}
		w1 := DisplayWidth(parts[0])
		w2 := DisplayWidth(parts[0] + "," + parts[1])
		if i == 0 {
			col1, col2 = w1, w2
		} else if w1 != col1 || w2 != col2 {
			t.Fatalf("line %d CJK visual column mismatch: got (%d, %d), want (%d, %d)\n%s", i, w1, w2, col1, col2, aligned)
		}
	}
}
