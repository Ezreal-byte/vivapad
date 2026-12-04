package texttools

import "testing"

func TestAlignCSVAndDeduplicateCSV(t *testing.T) {
	input := "id,name,role\n1,Alice,admin\n100,Bob,\"dev, ops\"\n1,Alice,admin\n"
	aligned, err := AlignCSV(input, ',')
	if err != nil {
		t.Fatalf("AlignCSV error: %v", err)
	}
	wantAligned := "id , name , role\n1  , Alice, admin\n100, Bob  , \"dev, ops\"\n1  , Alice, admin\n"
	if aligned != wantAligned {
		t.Fatalf("AlignCSV:\n%s\nwant:\n%s", aligned, wantAligned)
	}

	deduped, err := DeduplicateCSV(input, ',')
	if err != nil {
		t.Fatalf("DeduplicateCSV error: %v", err)
	}
	wantDedup := "id,name,role\n1,Alice,admin\n100,Bob,\"dev, ops\"\n"
	if deduped != wantDedup {
		t.Fatalf("DeduplicateCSV:\n%q\nwant:\n%q", deduped, wantDedup)
	}

	if d := DetectDelimitedRune("a\tb\tc\n1\t2\t3\n"); d != '\t' {
		t.Fatalf("DetectDelimitedRune = %q, want tab", d)
	}
}
