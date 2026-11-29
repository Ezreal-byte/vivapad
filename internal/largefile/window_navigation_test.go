package largefile

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFocusedWindowShowsCompleteTailMatch(t *testing.T) {
	prefix := strings.Repeat("界", 6000)
	marker := "TAIL_MARKER"
	file, err := Open(fixture(t, prefix, marker, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	indexed(t, file)
	lines, err := file.Window(1, 1, 1, int64(len(prefix)))
	if err != nil || len(lines) != 1 {
		t.Fatalf("window: %v, %v", lines, err)
	}
	line := lines[0]
	if !utf8.ValidString(line.Text) || !strings.Contains(line.Text, marker) {
		t.Fatalf("tail marker not visible in bounded UTF-8 window: offset=%d tail=%q", line.DisplayOffset, line.Text[max(0, len(line.Text)-32):])
	}
	if at := strings.Index(line.Text, marker); at > MaxLineBytes/2 {
		t.Fatalf("tail marker outside focused half of segment: position=%d window=%d", at, len(line.Text))
	}
}

func TestLongLineRuneNavigationAcrossPageBoundary(t *testing.T) {
	prefix := strings.Repeat("x", pageSize-1)
	line := prefix + "界z\n"
	file, err := Open(fixture(t, line))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	indexed(t, file)
	start := int64(len(prefix))
	end := int64(len(line) - 1)
	if count, err := file.CountRunes(0, end); err != nil || count != len(prefix)+2 {
		t.Fatalf("rune count across page boundary = %d, %v", count, err)
	}
	if next, err := file.StepRune(start, 0, end, false); err != nil || next != start+3 {
		t.Fatalf("right across page boundary = %d, %v", next, err)
	}
	if previous, err := file.StepRune(start+3, 0, end, true); err != nil || previous != start {
		t.Fatalf("left across page boundary = %d, %v", previous, err)
	}
}
