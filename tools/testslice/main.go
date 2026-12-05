// Command testslice partitions a Go package's top-level Test* functions into N
// balanced regex patterns suitable for `-run`.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, listPackageTests); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type listFunc func(pkg string) ([]string, error)

func run(args []string, stdout *os.File, lister listFunc) error {
	fs := flag.NewFlagSet("testslice", flag.ContinueOnError)
	total := fs.Int("n", 0, "total shard count (>= 1)")
	shard := fs.Int("i", -1, "zero-based shard index (0 <= i < n)")
	maxPattern := fs.Int("max-pattern", 24000, "maximum regex pattern byte length")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: testslice -n <total> -i <shard> [-max-pattern <bytes>] <package>")
	}
	if *total < 1 {
		return fmt.Errorf("invalid shard count -n=%d (must be >= 1)", *total)
	}
	if *shard < 0 || *shard >= *total {
		return fmt.Errorf("invalid shard index -i=%d for -n=%d", *shard, *total)
	}
	if *maxPattern < 16 {
		return fmt.Errorf("invalid -max-pattern=%d (must be >= 16)", *maxPattern)
	}

	tests, err := lister(fs.Arg(0))
	if err != nil {
		return err
	}
	pattern, err := buildShardPattern(tests, *total, *shard, *maxPattern)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, pattern)
	return err
}

func listPackageTests(pkg string) ([]string, error) {
	cmd := exec.Command("go", "test", "-list", ".", pkg)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go test -list . %s: %w\n%s", pkg, err, strings.TrimSpace(stderr.String()))
	}
	return parseTestList(out.String()), nil
}

func parseTestList(output string) []string {
	seen := make(map[string]struct{})
	var tests []string
	for _, raw := range strings.Split(output, "\n") {
		name := strings.TrimSpace(raw)
		if !strings.HasPrefix(name, "Test") {
			continue
		}
		// Exclude subtests or summary lines if any.
		if strings.ContainsAny(name, " \t/") {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		tests = append(tests, name)
	}
	slices.Sort(tests)
	return tests
}

func buildShardPattern(tests []string, total, shard, maxPattern int) (string, error) {
	sorted := slices.Clone(tests)
	slices.Sort(sorted)

	var selected []string
	for idx, name := range sorted {
		if idx%total == shard {
			selected = append(selected, regexp.QuoteMeta(name))
		}
	}
	if len(selected) == 0 {
		return "^$", nil
	}
	pattern := "^(" + strings.Join(selected, "|") + ")$"
	if maxPattern > 0 && len(pattern) > maxPattern {
		return "", fmt.Errorf("shard %d/%d pattern length %d exceeds max-pattern %d", shard, total, len(pattern), maxPattern)
	}
	return pattern, nil
}
