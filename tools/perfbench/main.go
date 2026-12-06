package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Report holds deterministic performance metrics matching plan.md Quality Bar.
type Report struct {
	SchemaVersion int               `json:"schema_version"`
	GeneratedAt   string            `json:"generated_at"`
	Mode          string            `json:"mode"`
	Platform      string            `json:"platform"`
	GoVersion     string            `json:"go_version"`
	CPUs          int               `json:"cpus"`
	Rounds        int               `json:"rounds"`
	Metrics       map[string]Metric `json:"metrics"`
}

// Metric records summary statistics for a single Quality Bar metric.
type Metric struct {
	Unit   string    `json:"unit"`
	Median float64   `json:"median"`
	P95    float64   `json:"p95,omitempty"`
	P99    float64   `json:"p99,omitempty"`
	Target float64   `json:"target,omitempty"`
	Values []float64 `json:"values,omitempty"`
}

var metricOrder = []struct {
	key    string
	label  string
	unit   string
	target float64
}{
	{"cold_start_ms", "Cold start to first paint", "ms", 300},
	{"key_10mb_p99_ms", "Keypress to repaint p99 (10 MB)", "ms", 16},
	{"key_30mb_p99_ms", "Keypress to repaint p99 (30 MB)", "ms", 33},
	{"scroll_1m_p95_ms", "Scroll frame p95 (1M-line log)", "ms", 8},
	{"open_1gb_sparse_ms", "1 GB sparse file first paint", "ms", 100},
	{"search_literal_ms", "Large literal full-text search", "ms", 1500},
	{"idle_rss_mb", "Idle memory footprint", "MB", 120},
	{"recovery_flush_ms", "Crash recovery flush latency", "ms", 1000},
}

func main() {
	quick := flag.Bool("quick", false, "Run fast scaled benchmark suite (~1 min)")
	full := flag.Bool("full", false, "Run full Quality Bar benchmark suite")
	rounds := flag.Int("rounds", 0, "Override measurement rounds (default 1 quick, 5 full)")
	outPath := flag.String("out", "", "Write JSON report to this path")
	comparePath := flag.String("compare", "", "Compare current report against baseline JSON")
	headPath := flag.String("head", "", "Compare two existing JSON files (-compare base.json -head head.json)")
	threshold := flag.Float64("threshold", 0.15, "Maximum allowed median regression fraction (e.g. 0.15 = 15%)")
	markdown := flag.Bool("markdown", false, "Print Markdown table summary")
	flag.Parse()

	if *comparePath != "" && *headPath != "" {
		base, err := loadReport(*comparePath)
		if err != nil {
			fatal("load baseline: %v", err)
		}
		head, err := loadReport(*headPath)
		if err != nil {
			fatal("load head: %v", err)
		}
		regressed := printComparison(base, head, *threshold, *markdown)
		if regressed {
			os.Exit(1)
		}
		return
	}

	mode := "quick"
	if *full && !*quick {
		mode = "full"
	}
	numRounds := *rounds
	if numRounds <= 0 {
		if mode == "full" {
			numRounds = 5
		} else {
			numRounds = 1
		}
	}

	// Isolate TMPDIR to avoid colliding with stale sessions on shared machines.
	tmpRoot, err := os.MkdirTemp("", "vivapad-perfbench-*")
	if err != nil {
		fatal("mkdtemp: %v", err)
	}
	defer os.RemoveAll(tmpRoot)

	binPath := filepath.Join(tmpRoot, "vivapad_perf.test")
	if runtime.GOOS == "windows" {
		binPath += ".exe"
	}
	buildCmd := exec.Command("go", "test", "-tags", "vivahead", "-p", "1", "-c", "-o", binPath, "./cmd/vivapad")
	buildCmd.Env = append(os.Environ(), "GOWORK=off", "TMPDIR="+tmpRoot)
	var buildOut bytes.Buffer
	buildCmd.Stdout = &buildOut
	buildCmd.Stderr = &buildOut
	if err := buildCmd.Run(); err != nil {
		fatal("build headless driver: %v\n%s", err, buildOut.String())
	}

	collected := make(map[string][]float64)
	for r := 0; r < numRounds; r++ {
		roundFile := filepath.Join(tmpRoot, fmt.Sprintf("round-%d.json", r))
		runCmd := exec.Command(binPath, "-test.run=^TestPerfBenchSuite$", "-test.count=1", "-test.timeout=180s")
		runCmd.Env = append(os.Environ(),
			"TMPDIR="+tmpRoot,
			"VIVAPAD_PERFBENCH_OUT="+roundFile,
			"VIVAPAD_PERFBENCH_MODE="+mode,
		)
		var out bytes.Buffer
		runCmd.Stdout = &out
		runCmd.Stderr = &out
		if err := runCmd.Run(); err != nil {
			fatal("round %d failed: %v\n%s", r+1, err, out.String())
		}
		raw, err := os.ReadFile(roundFile)
		if err != nil {
			fatal("read round %d output: %v", r+1, err)
		}
		var sample map[string]float64
		if err := json.Unmarshal(raw, &sample); err != nil {
			fatal("parse round %d output: %v", r+1, err)
		}
		for k, v := range sample {
			collected[k] = append(collected[k], v)
		}
	}

	report := Report{
		SchemaVersion: 1,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Mode:          mode,
		Platform:      runtime.GOOS + "/" + runtime.GOARCH,
		GoVersion:     runtime.Version(),
		CPUs:          runtime.NumCPU(),
		Rounds:        numRounds,
		Metrics:       make(map[string]Metric, len(collected)),
	}
	for _, spec := range metricOrder {
		vals := collected[spec.key]
		if len(vals) == 0 {
			continue
		}
		sorted := append([]float64(nil), vals...)
		sort.Float64s(sorted)
		report.Metrics[spec.key] = Metric{
			Unit:   spec.unit,
			Median: round2(percentile(sorted, 0.50)),
			P95:    round2(percentile(sorted, 0.95)),
			P99:    round2(percentile(sorted, 0.99)),
			Target: spec.target,
			Values: roundSlice(vals),
		}
	}

	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fatal("marshal report: %v", err)
	}
	encoded = append(encoded, '\n')
	if *outPath != "" {
		if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
			fatal("mkdir out: %v", err)
		}
		if err := os.WriteFile(*outPath, encoded, 0o644); err != nil {
			fatal("write out: %v", err)
		}
	}

	if *comparePath != "" {
		base, err := loadReport(*comparePath)
		if err != nil {
			fatal("load baseline: %v", err)
		}
		if printComparison(base, report, *threshold, *markdown) {
			os.Exit(1)
		}
		return
	}

	if *markdown {
		printReportTable(report)
	} else if *outPath == "" {
		_, _ = os.Stdout.Write(encoded)
	} else {
		printReportTable(report)
		fmt.Printf("\nSaved report to %s\n", *outPath)
	}
}

func loadReport(path string) (Report, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Report{}, err
	}
	var r Report
	return r, json.Unmarshal(raw, &r)
}

func printReportTable(r Report) {
	fmt.Printf("### VivaPad PerfBench (%s · %s · %d round(s))\n\n", r.Mode, r.Platform, r.Rounds)
	fmt.Println("| Metric | Median | P95 | P99 | Target |")
	fmt.Println("| :--- | ---: | ---: | ---: | ---: |")
	for _, spec := range metricOrder {
		m, ok := r.Metrics[spec.key]
		if !ok {
			continue
		}
		fmt.Printf("| %s | %.2f %s | %.2f %s | %.2f %s | < %.0f %s |\n",
			spec.label, m.Median, m.Unit, m.P95, m.Unit, m.P99, m.Unit, m.Target, m.Unit)
	}
}

func printComparison(base, head Report, threshold float64, md bool) bool {
	regressed := false
	var b strings.Builder
	fmt.Fprintf(&b, "### VivaPad Performance Gate (threshold: +%.0f%%)\n\n", threshold*100)
	b.WriteString("| Metric | Base | Head | Delta | Status |\n")
	b.WriteString("| :--- | ---: | ---: | ---: | :--- |\n")
	for _, spec := range metricOrder {
		bm, okB := base.Metrics[spec.key]
		hm, okH := head.Metrics[spec.key]
		if !okB || !okH {
			continue
		}
		delta := 0.0
		if bm.Median > 0 {
			delta = (hm.Median - bm.Median) / bm.Median
		}
		status := "PASS"
		// Ignore sub-millisecond noise (< 0.5 ms absolute drift).
		if delta > threshold && (spec.unit != "ms" || hm.Median-bm.Median > 0.5) {
			status = "FAIL"
			regressed = true
		} else if delta < -0.05 {
			status = "FASTER"
		}
		fmt.Fprintf(&b, "| %s | %.2f %s | %.2f %s | %+.1f%% | %s |\n",
			spec.label, bm.Median, spec.unit, hm.Median, spec.unit, delta*100, status)
	}
	_ = md
	fmt.Print(b.String())
	return regressed
}

func percentile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if len(sorted) == 1 {
		return sorted[0]
	}
	idx := int(math.Ceil(q*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func roundSlice(vals []float64) []float64 {
	out := make([]float64, len(vals))
	for i, v := range vals {
		out[i] = round2(v)
	}
	return out
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "perfbench: "+format+"\n", args...)
	os.Exit(2)
}
