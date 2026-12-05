package main

import (
	"regexp"
	"slices"
	"strconv"
	"testing"
)

func TestParseTestList(t *testing.T) {
	raw := `
TestZeta
TestAlpha
BenchmarkFast
FuzzInput
TestAlpha
ok  	vivapad/cmd/vivapad	0.001s
TestBeta
`
	got := parseTestList(raw)
	want := []string{"TestAlpha", "TestBeta", "TestZeta"}
	if !slices.Equal(got, want) {
		t.Fatalf("parseTestList() = %v, want %v", got, want)
	}
}

func TestBuildShardPatternBalancedCoverage(t *testing.T) {
	var all []string
	for i := 0; i < 42; i++ {
		all = append(all, "TestCase"+strconv.Itoa(i))
	}

	const total = 4
	covered := make(map[string]int)
	counts := make([]int, total)

	for shard := 0; shard < total; shard++ {
		pat, err := buildShardPattern(all, total, shard, 24000)
		if err != nil {
			t.Fatalf("shard %d unexpected error: %v", shard, err)
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			t.Fatalf("shard %d invalid regex %q: %v", shard, pat, err)
		}
		for _, name := range all {
			if re.MatchString(name) {
				covered[name]++
				counts[shard]++
			}
		}
	}

	if len(covered) != len(all) {
		t.Fatalf("covered %d tests, want %d", len(covered), len(all))
	}
	for _, name := range all {
		if covered[name] != 1 {
			t.Fatalf("test %q matched %d shards, want 1", name, covered[name])
		}
	}
	minCount, maxCount := slices.Min(counts), slices.Max(counts)
	if maxCount-minCount > 1 {
		t.Fatalf("shards unbalanced: %v", counts)
	}
}

func TestBuildShardPatternEmptyAndLimit(t *testing.T) {
	empty, err := buildShardPattern([]string{"TestOnly"}, 4, 3, 24000)
	if err != nil {
		t.Fatalf("empty shard error: %v", err)
	}
	if empty != "^$" {
		t.Fatalf("empty shard = %q, want ^$", empty)
	}

	if _, err := buildShardPattern([]string{"TestAlpha", "TestBeta"}, 1, 0, 10); err == nil {
		t.Fatal("expected max-pattern error, got nil")
	}
}
