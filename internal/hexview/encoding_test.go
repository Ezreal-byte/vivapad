package hexview

import (
	"bytes"
	"testing"
	"unicode/utf8"
)

func TestParseHexPattern(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  []byte
		bad   bool
	}{
		{"DE AD be ef", []byte{0xde, 0xad, 0xbe, 0xef}, false},
		{"deadbeef", []byte{0xde, 0xad, 0xbe, 0xef}, false},
		{"0xDE 0xAD", []byte{0xde, 0xad}, false},
		{"0Xde\t0XAD\n00", []byte{0xde, 0xad, 0}, false},
		{"0xdeadbeef", []byte{0xde, 0xad, 0xbe, 0xef}, false},
		{"  00 FF  ", []byte{0, 255}, false},
		{"00", []byte{0}, false},
		{"", nil, true}, {" \n", nil, true}, {"D", nil, true},
		{"DE A", nil, true}, {"0x", nil, true}, {"0xD", nil, true},
		{"GG", nil, true}, {"DE-AD", nil, true}, {"0x0x12", nil, true},
		{"D E", []byte{0xde}, false}, {"0xDEADZ0", nil, true},
		{"d e a d", []byte{0xde, 0xad}, false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := ParseHexPattern(tc.input)
			if (err != nil) != tc.bad || !bytes.Equal(got, tc.want) {
				t.Fatalf("%x, %v", got, err)
			}
		})
	}
}

func TestTextPattern(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		enc        Encoding
		want       []byte
		bad        bool
	}{
		{"utf8", "中A", UTF8, []byte{0xe4, 0xb8, 0xad, 'A'}, false},
		{"gb", "中A", GB18030, []byte{0xd6, 0xd0, 'A'}, false},
		{"gbFour", "😀", GB18030, []byte{0x94, 0x39, 0xfc, 0x36}, false},
		{"latin", "éÿ", Latin1, []byte{0xe9, 0xff}, false},
		{"ascii", "abc", ASCII, []byte("abc"), false},
		{"latinUnsupported", "中", Latin1, nil, true},
		{"asciiUnsupported", "é", ASCII, nil, true},
		{"unknown", "abc", Encoding(99), nil, true},
		{"invalidUtf8", "\xff", UTF8, nil, true},
		{"empty", "", UTF8, []byte{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := TextPattern(tc.text, tc.enc)
			if (err != nil) != tc.bad || !bytes.Equal(got, tc.want) {
				t.Fatalf("%x, %v", got, err)
			}
		})
	}
}

func TestDecode(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   []byte
		enc  Encoding
		want string
	}{
		{"ascii", []byte{0, 'A', 31, 32, 126, 127, 255}, ASCII, ".A. ~.."},
		{"utf8", []byte("中éA😀"), UTF8, "中··é·A😀···"},
		{"utf8Invalid", []byte{0xff, 0xe4, 0xb8, 'X', 0xc0, 0xaf}, UTF8, "...X.."},
		{"utf8Replacement", []byte("�"), UTF8, "�··"},
		{"utf8Control", []byte("\n\u0085\u200d\u0301"), UTF8, "........"},
		{"gb", []byte{0xd6, 0xd0, 'A', 0x94, 0x39, 0xfc, 0x36}, GB18030, "中·A😀···"},
		{"gbInvalid", []byte{0xff, 0x81, 0x30, 'A'}, GB18030, "..0A"},
		{"gbTruncated", []byte{0x81, 0x30, 0x81}, GB18030, ".0."},
		{"latin", []byte{0, 31, 32, 65, 127, 128, 159, 160, 233, 255}, Latin1, ".. A....éÿ"},
		{"unknown", []byte{65, 255}, Encoding(99), ".."},
		{"empty", nil, UTF8, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Decode(tc.in, tc.enc)
			if got != tc.want {
				t.Fatalf("%q; want %q", got, tc.want)
			}
			if utf8.RuneCountInString(got) != len(tc.in) {
				t.Fatalf("column count: %q", got)
			}
		})
	}
	for _, enc := range []Encoding{ASCII, UTF8, GB18030, Latin1} {
		all := make([]byte, 256)
		for i := range all {
			all[i] = byte(i)
		}
		if got := Decode(all, enc); utf8.RuneCountInString(got) != 256 || !utf8.ValidString(got) {
			t.Fatalf("unstable %s", enc)
		}
	}
}

func TestEncodingNames(t *testing.T) {
	for enc, want := range map[Encoding]string{ASCII: "ASCII", UTF8: "UTF-8", GB18030: "GB18030", Latin1: "Latin-1", Encoding(99): "Unknown"} {
		if enc.String() != want {
			t.Fatalf("%d: %s", enc, enc)
		}
	}
}

func TestGB18030LiteralReplacementCharacter(t *testing.T) {
	encoded, err := TextPattern("�", GB18030)
	if err != nil {
		t.Fatal(err)
	}
	if got := Decode(encoded, GB18030); got != "�"+string(bytes.Repeat([]byte("·"), len(encoded)-1)) {
		t.Fatalf("valid encoded U+FFFD became %q", got)
	}
}
