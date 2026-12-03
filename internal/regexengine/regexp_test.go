package regexengine

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func mustCompile(t testing.TB, pattern string, opts Options) *Regexp {
	t.Helper()
	r, err := Compile(pattern, opts)
	if err != nil {
		t.Fatalf("Compile(%q): %v", pattern, err)
	}
	return r
}

func TestEngineSelection(t *testing.T) {
	cases := []struct {
		pattern string
		engine  Engine
	}{
		{`abc`, EngineRE2}, {``, EngineRE2}, {`a+`, EngineRE2},
		{`(a+)+$`, EngineRE2}, {`(?i)hello`, EngineRE2}, {`(?P<word>\w+)`, EngineRE2},
		{`(?-i)abc`, EngineRE2}, {`(?i-m:abc)`, EngineRE2}, {`a}+`, EngineRE2},
		{`a\{1}+`, EngineRE2},
		{`[(?=]`, EngineRE2}, {`\(?=`, EngineRE2}, {`[(?!]`, EngineRE2},
		{`[()<>?!=]+`, EngineRE2}, {`[a*+?]`, EngineRE2},
		{`\\1`, EngineRE2}, {`\\k<name>`, EngineRE2}, {`\(\?=x`, EngineRE2},
		{`\Q(?=a)\1*+\E`, EngineRE2}, {`[[:alpha:](?=]+`, EngineRE2},
		{`(?=x)`, EnginePCRE}, {`(?!x)`, EnginePCRE}, {`(?<=x)y`, EnginePCRE},
		{`(?<!x)y`, EnginePCRE}, {`(x)\1`, EnginePCRE},
		{`(?<x>a)\k<x>`, EnginePCRE}, {`(?>a|ab)c`, EnginePCRE},
		{`(a)?(?(1)b|c)`, EnginePCRE}, {`(?P<x>a)(?P=x)`, EnginePCRE},
	}
	for _, tc := range cases {
		t.Run(tc.pattern, func(t *testing.T) {
			r := mustCompile(t, tc.pattern, Options{})
			if r.Engine() != tc.engine {
				t.Fatalf("Engine = %s, want %s", r.Engine(), tc.engine)
			}
		})
	}
}

func TestUnsupportedSyntaxSelection(t *testing.T) {
	for _, pattern := range []string{`a*+`, `a++`, `a?+`, `a{1,3}+`, `a\Kb`, `(?R)`, `(?0)`, `(?1)`, `(?&name)`, `(?P>name)`, `(?-1)`, `(?+1)`} {
		t.Run(pattern, func(t *testing.T) {
			pcre, _, _ := scan(pattern, false)
			if !pcre {
				t.Fatal("must choose PCRE before compilation")
			}
			if _, err := Compile(pattern, Options{}); err == nil {
				t.Fatal("unsupported regexp2 syntax must fail explicitly")
			}
		})
	}
}

func TestScanClassEscapes(t *testing.T) {
	for _, pattern := range []string{`[\1]`, `[\k<name>]`, `[\K]`, `[](?=]`, `[a-z-[()(?=]]`} {
		t.Run(pattern, func(t *testing.T) {
			if pcre, _, _ := scan(pattern, false); pcre {
				t.Fatal("class contents triggered PCRE")
			}
		})
	}
}

func TestFindAll(t *testing.T) {
	cases := []struct {
		name, pattern, text string
		opts                Options
		want                [][]int
	}{
		{"ascii", `(a)(b)?`, "ab a", Options{}, [][]int{{0, 2, 0, 1, 1, 2}, {3, 4, 3, 4, -1, -1}}},
		{"no match", `z`, "abc", Options{}, nil},
		{"chinese RE2", `(中)(文)`, "甲中文乙", Options{}, [][]int{{3, 9, 3, 6, 6, 9}}},
		{"chinese PCRE", `(?<=(甲))(中)(文)`, "甲中文乙", Options{}, [][]int{{3, 9, 0, 3, 3, 6, 6, 9}}},
		{"emoji RE2", `(😀)`, "x😀y", Options{}, [][]int{{1, 5, 1, 5}}},
		{"emoji PCRE", `(?=(😀))(😀)`, "x😀y", Options{}, [][]int{{1, 5, 1, 5, 1, 5}}},
		{"combining RE2", `(e)(\p{M})`, "ée\u0301!", Options{}, [][]int{{2, 5, 2, 3, 3, 5}}},
		{"combining PCRE", `(?=(e\p{M}))(e)(\p{M})`, "ée\u0301!", Options{}, [][]int{{2, 5, 2, 5, 2, 3, 3, 5}}},
		{"non BMP backref", `(𐐀)\1`, "!𐐀𐐀!", Options{}, [][]int{{1, 9, 1, 5}}},
		{"named before unnamed", `(?=(.))(?<name>中)(😀)`, "中😀", Options{}, [][]int{{0, 7, 0, 3, 0, 3, 3, 7}}},
		{"unmatched PCRE group", `(?=a)(a)(b)?`, "a", Options{}, [][]int{{0, 1, 0, 1, -1, -1}}},
		{"empty participating group", `(?=a)()(a)`, "a", Options{}, [][]int{{0, 1, 0, 0, 0, 1}}},
		{"numeric backref", `(ab)\1`, "xabab ab", Options{}, [][]int{{1, 5, 1, 3}}},
		{"named backref", `(?<w>中)\k<w>`, "中文中中", Options{}, [][]int{{6, 12, 6, 9}}},
		{"negative lookahead", `a(?!b)`, "ab ac", Options{}, [][]int{{3, 4}}},
		{"negative lookbehind", `(?<!b)a`, "ba ca", Options{}, [][]int{{4, 5}}},
		{"lookahead capture", `(?=(中文))`, "甲中文", Options{}, [][]int{{3, 3, 3, 9}}},
		{"atomic", `(?>a|ab)c`, "abc ac", Options{}, [][]int{{4, 6}}},
		{"conditional", `(a)?(?(1)b|c)`, "ab c", Options{}, [][]int{{0, 2, 0, 1}, {3, 4, -1, -1}}},
		{"RE2 case insensitive", `abc`, "AbC", Options{CaseInsensitive: true}, [][]int{{0, 3}}},
		{"PCRE case insensitive", `(?=abc)abc`, "AbC", Options{CaseInsensitive: true}, [][]int{{0, 3}}},
		{"RE2 dot newline", `a.b`, "a\nb", Options{DotMatchesNewline: true}, [][]int{{0, 3}}},
		{"PCRE dot newline", `(?=a)a.b`, "a\nb", Options{DotMatchesNewline: true}, [][]int{{0, 3}}},
		{"RE2 dot default", `a.b`, "a\nb", Options{}, nil},
		{"PCRE dot default", `(?=a)a.b`, "a\nb", Options{}, nil},
		{"RE2 multiline", `^b$`, "a\nb\nc", Options{MultilineAnchors: true}, [][]int{{2, 3}}},
		{"PCRE multiline", `^(?=b)b$`, "a\nb\nc", Options{MultilineAnchors: true}, [][]int{{2, 3}}},
		{"RE2 anchors default", `^b$`, "a\nb\nc", Options{}, nil},
		{"PCRE anchors default", `^(?=b)b$`, "a\nb\nc", Options{}, nil},
		{"CRLF RE2 literal", `a\r\nb`, "a\r\nb", Options{}, [][]int{{0, 4}}},
		{"CRLF PCRE literal", `(?=a)a\r\nb`, "a\r\nb", Options{}, [][]int{{0, 4}}},
		{"CRLF not normalized", `(?=a)a\nb`, "a\r\nb", Options{}, nil},
		{"CRLF dollar literal", `(?=a)a$`, "a\r\n", Options{MultilineAnchors: true}, nil},
		{"CRLF dollar explicit CR", `(?=a)a\r$`, "a\r\n", Options{MultilineAnchors: true}, [][]int{{0, 2}}},
		{"dollar RE2 compatibility", `(?=a)a$`, "a\n", Options{}, nil},
		{"invalid UTF8 offsets", `(?=(.))`, "x\xff中", Options{}, [][]int{{0, 0, 0, 1}, {1, 1, 1, 2}, {2, 2, 2, 5}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := mustCompile(t, tc.pattern, tc.opts)
			got, err := r.FindAll(context.Background(), tc.text)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("FindAll = %v, %v; want %v", got, err, tc.want)
			}
			for _, match := range got {
				if len(match) != 2*(r.NumSubexp()+1) {
					t.Fatalf("incorrect group count: %v", match)
				}
			}
		})
	}
}

func TestEmptyMatchParity(t *testing.T) {
	for _, pattern := range []string{``, `a*`, `a?`, `.*?`, `a|`, `(?:ab)*`, `^|$`, `\b`, `(a*)`, `a*|b`} {
		for _, text := range []string{"", "a", "baaab", "中😀a", "a\nb\n"} {
			t.Run(fmt.Sprintf("%s/%q", pattern, text), func(t *testing.T) {
				want := regexp.MustCompile(pattern).FindAllStringSubmatchIndex(text, -1)
				for _, prefix := range []string{"", "(?=)"} {
					r := mustCompile(t, prefix+pattern, Options{})
					got, err := r.FindAll(context.Background(), text)
					expected := want
					// regexp2 retains Unicode boundaries even in RE2 mode. Assert
					// that dialect explicitly, separately from empty suppression.
					if prefix != "" && pattern == `\b` && text == "中😀a" {
						expected = [][]int{{0, 0}, {3, 3}, {7, 7}, {8, 8}}
					}
					if err != nil || !reflect.DeepEqual(got, expected) {
						t.Fatalf("%s: got %v, %v; want %v", r.Engine(), got, err, expected)
					}
				}
			})
		}
	}
}

func TestBlockBoundaries(t *testing.T) {
	prefix := strings.Repeat("x", pcreBlockBytes) + "\n"
	text := prefix + "中文😀tag\n中中\nlast\n"
	cases := []struct {
		pattern string
		opts    Options
	}{
		{`^(?=中)(中)(文)(😀)`, Options{MultilineAnchors: true}},
		{`(?<=😀)tag$`, Options{MultilineAnchors: true}},
		{`(?<=\n)中文`, Options{}},
		{`(?<=文)😀`, Options{}},
		{`(中)\1`, Options{}},
		{`(?<!x)中文`, Options{}},
		{`(?=)\btag`, Options{}},
		{`(?=)^`, Options{MultilineAnchors: true}},
		{`(?=)$`, Options{MultilineAnchors: true}},
		{`(?=)^中文`, Options{}},
		{`(?=)x$`, Options{}},
		{`(?=)\A中文`, Options{}},
		{`(?=)last\n\z`, Options{}},
		{`(?=中).*last`, Options{DotMatchesNewline: true}},
		{`(?s)(?=中).*last`, Options{}},
		{`(?<=x\n)中文`, Options{}},
		{`x\n(?=中)中文`, Options{}},
		{`x[\n](?=中)中文`, Options{}},
		{`x[[:ascii:]](?=中)中文`, Options{}},
		{`x\s(?=中)中文`, Options{}},
		{`x\x0a(?=中)中文`, Options{}},
		{`(?=)x[^x]+last`, Options{}},
	}
	for _, tc := range cases {
		t.Run(tc.pattern, func(t *testing.T) {
			// Race instrumentation slows backtracking substantially; this is a
			// correctness comparison, with timeout behavior tested separately.
			tc.opts.Timeout = 15 * time.Second
			chunked := mustCompile(t, tc.pattern, tc.opts)
			// The oracle uses identical syntax/options on the entire text,
			// independently of block iteration and global offset accounting.
			whole := mustCompile(t, tc.pattern, tc.opts)
			whole.whole = true
			got, err := chunked.FindAll(context.Background(), text)
			want, wantErr := whole.FindAll(context.Background(), text)
			if err != nil || wantErr != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("block = %v, %v; whole = %v, %v", got, err, want, wantErr)
			}
		})
	}
}

func TestBlockEmptyMatchParity(t *testing.T) {
	// A match at the next block's start must not be lost to artificial EOF.
	text := strings.Repeat("x", pcreBlockBytes) + "\n\nend\n"
	for _, pattern := range []string{`^`, `$`, `^|$`, `x*$`, `x*`, `\b`} {
		t.Run(pattern, func(t *testing.T) {
			r := mustCompile(t, "(?=)"+pattern, Options{MultilineAnchors: true, Timeout: 15 * time.Second})
			got, err := r.FindAll(context.Background(), text)
			want := regexp.MustCompile("(?m)"+pattern).FindAllStringSubmatchIndex(text, -1)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("block mismatch: got %d matches, %v; want %d", len(got), err, len(want))
			}
		})
	}
}

func TestCompileErrors(t *testing.T) {
	for _, pattern := range []string{`[`, `(`, `(?=`, `(a)\2`, `a**`} {
		t.Run(pattern, func(t *testing.T) {
			if _, err := Compile(pattern, Options{}); err == nil {
				t.Fatal("expected compilation error")
			}
		})
	}
	if _, err := Compile(`a`, Options{Timeout: -1}); err == nil {
		t.Fatal("negative timeout accepted")
	}
}

func TestBlockStrategy(t *testing.T) {
	cases := []struct {
		pattern string
		opts    Options
		whole   bool
	}{
		{`(?=a)a`, Options{}, false},
		{`(?<=中)文`, Options{}, false},
		{`^(?=a)a$`, Options{MultilineAnchors: true}, false},
		{`(?=a)a\nb`, Options{}, true},
		{`(?=a)a` + "\n" + `b`, Options{}, true},
		{`(?=a)a.b`, Options{DotMatchesNewline: true}, true},
		{`(?s)(?=a)a.b`, Options{}, true},
		{`(?=a)a[^x]b`, Options{}, true},
		{`(?=a)a[[:ascii:]]b`, Options{}, true},
		{`(?=a)a\sb`, Options{}, true},
		{`(?=a)a\x0ab`, Options{}, true},
		{`(?=a)a[\u000a]b`, Options{}, true},
		{`^(?=a)a$`, Options{}, true},
		{`\A(?=a)a\z`, Options{}, true},
	}
	for _, tc := range cases {
		t.Run(tc.pattern, func(t *testing.T) {
			r := mustCompile(t, tc.pattern, tc.opts)
			if r.whole != tc.whole {
				t.Fatalf("whole = %v, want %v", r.whole, tc.whole)
			}
		})
	}
}

func TestFindAllErrors(t *testing.T) {
	t.Run("cancel RE2", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := mustCompile(t, `a`, Options{}).FindAll(ctx, "a")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("cancel PCRE", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := mustCompile(t, `(?=a)a`, Options{}).FindAll(ctx, "a")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	})
	for _, deadline := range []bool{false, true} {
		t.Run(fmt.Sprintf("active cancellation deadline=%v", deadline), func(t *testing.T) {
			r := mustCompile(t, `(?=a)(a+)+$`, Options{Timeout: 50 * time.Millisecond})
			ctx, cancel := context.WithCancel(context.Background())
			want := context.Canceled
			if deadline {
				ctx, cancel = context.WithTimeout(context.Background(), 10*time.Millisecond)
				want = context.DeadlineExceeded
			} else {
				timer := time.AfterFunc(10*time.Millisecond, cancel)
				defer timer.Stop()
			}
			defer cancel()
			started := time.Now()
			_, err := r.FindAll(ctx, strings.Repeat("a", 4096)+"!")
			if !errors.Is(err, want) || time.Since(started) > time.Second {
				t.Fatalf("got %v after %v", err, time.Since(started))
			}
			waitForPCRE(t, r)
		})
	}
	t.Run("timeout redacted", func(t *testing.T) {
		r := mustCompile(t, `(?=a)(a+)+$`, Options{Timeout: 50 * time.Millisecond})
		_, err := r.FindAll(context.Background(), strings.Repeat("a", 32000)+"!PRIVATE-INPUT")
		if !errors.Is(err, ErrTimeout) || len(err.Error()) >= 200 || strings.Contains(err.Error(), "PRIVATE-INPUT") {
			t.Fatalf("expected short ErrTimeout, got %v", err)
		}
		waitForPCRE(t, r)
	})
	t.Run("backend timeout redacted", func(t *testing.T) {
		r := mustCompile(t, `(?=a)(a+)+$`, Options{Timeout: 50 * time.Millisecond})
		// Bypass the operation timer so this exercises regexp2 error mapping.
		_, err := r.findPCRE(context.Background(), strings.Repeat("a", 32000)+"!PRIVATE-INPUT")
		if !errors.Is(err, ErrTimeout) || len(err.Error()) >= 200 || strings.Contains(err.Error(), "PRIVATE-INPUT") {
			t.Fatalf("expected short ErrTimeout, got %v", err)
		}
	})
	t.Run("too large", func(t *testing.T) {
		r := mustCompile(t, `(?=a)a`, Options{})
		_, err := r.FindAll(context.Background(), strings.Repeat("a", MaxPCREInputBytes+1))
		if !errors.Is(err, ErrPCRETooLarge) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("limit inclusive", func(t *testing.T) {
		// This only proves that an input of exactly the limit is not refused for
		// being too large. Matching 16 MiB takes seconds under the race detector on
		// a slow runner, so allow plenty of time and accept a timeout: what must
		// never happen is ErrPCRETooLarge.
		r := mustCompile(t, `(?=Z)Z`, Options{Timeout: 5 * time.Minute})
		text := strings.Repeat("a\n", MaxPCREInputBytes/2)
		if len(text) != MaxPCREInputBytes {
			t.Fatalf("fixture is %d bytes, want exactly %d", len(text), MaxPCREInputBytes)
		}
		if _, err := r.FindAll(context.Background(), text); errors.Is(err, ErrPCRETooLarge) {
			t.Fatalf("an input of exactly the limit must be accepted: %v", err)
		} else if err != nil && !errors.Is(err, ErrTimeout) {
			t.Fatal(err)
		}
	})
	t.Run("RE2 has no size limit", func(t *testing.T) {
		r := mustCompile(t, `Z`, Options{})
		if _, err := r.FindAll(context.Background(), strings.Repeat("a", MaxPCREInputBytes+1)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("default timeout", func(t *testing.T) {
		r := mustCompile(t, `(?=a)a`, Options{})
		if r.limit != 2*time.Second || r.pcre.MatchTimeout != 2*time.Second {
			t.Fatal("default timeout is not two seconds")
		}
	})
	t.Run("RE2 ignores operation timeout", func(t *testing.T) {
		// RE2 is linear-time; only PCRE is bounded by Timeout. This must not
		// depend on clock resolution, so use an absurdly small timeout.
		r := mustCompile(t, `a`, Options{Timeout: time.Nanosecond})
		matches, err := r.FindAll(context.Background(), "aaa")
		if err != nil || len(matches) != 3 {
			t.Fatalf("matches=%d err=%v", len(matches), err)
		}
	})
	t.Run("RE2 honours caller cancellation", func(t *testing.T) {
		r := mustCompile(t, `a`, Options{})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := r.FindAll(ctx, "a"); !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	})
}

func waitForPCRE(t *testing.T, r *Regexp) {
	t.Helper()
	select {
	case r.wait <- struct{}{}:
		<-r.wait
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled regexp2 worker did not finish")
	}
}

func TestConcurrentUse(t *testing.T) {
	for _, pattern := range []string{`(中)(😀)`, `(?=中)(中)(😀)`} {
		t.Run(pattern, func(t *testing.T) {
			r := mustCompile(t, pattern, Options{})
			var wg sync.WaitGroup
			for range 8 {
				wg.Go(func() {
					got, err := r.FindAll(context.Background(), "x中😀")
					want := [][]int{{1, 8, 1, 4, 4, 8}}
					if err != nil || !reflect.DeepEqual(got, want) {
						t.Errorf("got %v, %v", got, err)
					}
				})
			}
			wg.Wait()
		})
	}
}

func BenchmarkFindAllRE2_10MiB(b *testing.B) {
	// A fixed, sparse-hit ASCII workload: 10 MiB, 2,560 matches. Keep this
	// fixture/pattern unchanged when measuring future integration overhead.
	line := strings.Repeat("a", 4088) + " needle\n"
	text := strings.Repeat(line, (10<<20)/len(line))
	r := mustCompile(b, `needle`, Options{})
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		matches, err := r.FindAll(context.Background(), text)
		if err != nil || len(matches) != 2560 {
			b.Fatalf("got %d matches, %v", len(matches), err)
		}
	}
}
