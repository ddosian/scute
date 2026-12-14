package main

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const defaultThresholdPercent = 10.0

const (
	statusRegression  = "regression"
	statusImprovement = "improvement"
	statusWithin      = "within threshold"
	statusAdded       = "added"
	statusRemoved     = "removed"
)

type compareOptions struct {
	base             string
	new              string
	out              string
	threshold        float64
	failOnRegression bool
}

type comparisonRow struct {
	name    string
	status  string
	base    Benchmark
	new     Benchmark
	hasBase bool
	hasNew  bool
}

type statusCounts struct {
	regressions  int
	improvements int
	within       int
	added        int
	removed      int
}

type comparison struct {
	base      *Snapshot
	new       *Snapshot
	threshold float64
	rows      []comparisonRow
	counts    statusCounts
	envDiffs  []string
}

func runCompare(args []string, stdout, stderr io.Writer) error {
	var opts compareOptions
	fs := flag.NewFlagSet("bench-snapshot compare", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.base, "base", "benchmarks/snapshots/baseline.json", "base snapshot file")
	fs.StringVar(&opts.new, "new", "-", "new snapshot file, or - for stdin")
	fs.StringVar(&opts.out, "out", "-", "Markdown output file, or - for standard output")
	fs.Float64Var(&opts.threshold, "threshold", defaultThresholdPercent, "regression/improvement threshold in percent")
	fs.BoolVar(&opts.failOnRegression, "fail-on-regression", false, "exit non-zero when any benchmark exceeds the threshold (off by default)")
	fs.Usage = func() {
		fmt.Fprint(stderr, `usage: scripts/bench-snapshot.sh compare [flags]

Compares two versioned benchmark snapshots and renders a deterministic Markdown
table. Comparison is informational: regressions are reported but exit status is
zero unless -fail-on-regression is passed.
`)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if opts.threshold < 0 || math.IsNaN(opts.threshold) || math.IsInf(opts.threshold, 0) {
		return fmt.Errorf("-threshold must be a finite number >= 0 (got %v)", opts.threshold)
	}

	base, err := loadSnapshotFile(opts.base)
	if err != nil {
		return err
	}
	var newSnapshot *Snapshot
	if opts.new == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("reading new snapshot from stdin: %w", err)
		}
		newSnapshot, err = decodeSnapshot(data)
		if err != nil {
			return fmt.Errorf("reading new snapshot from stdin: %w", err)
		}
	} else {
		newSnapshot, err = loadSnapshotFile(opts.new)
		if err != nil {
			return err
		}
	}

	result := compareSnapshots(base, newSnapshot, opts.threshold)
	report := renderComparison(result)

	if opts.out == "-" {
		if _, err := io.WriteString(stdout, report); err != nil {
			return err
		}
	} else {
		if dir := filepath.Dir(opts.out); dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return fmt.Errorf("creating output directory: %w", err)
			}
		}
		if err := os.WriteFile(opts.out, []byte(report), 0o644); err != nil {
			return fmt.Errorf("writing comparison report: %w", err)
		}
		fmt.Fprintf(stderr, "bench-snapshot: wrote %s\n", opts.out)
	}
	fmt.Fprintf(stderr,
		"bench-snapshot: regressions=%d improvements=%d within=%d added=%d removed=%d (threshold %.1f%%, informational)\n",
		result.counts.regressions, result.counts.improvements, result.counts.within,
		result.counts.added, result.counts.removed, opts.threshold)
	if opts.failOnRegression && result.counts.regressions > 0 {
		return fmt.Errorf("%d benchmark regression(s) exceed the %.1f%% threshold", result.counts.regressions, opts.threshold)
	}
	return nil
}

func loadSnapshotFile(path string) (*Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading snapshot: %w", err)
	}
	snapshot, err := decodeSnapshot(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return snapshot, nil
}

func compareSnapshots(base, newSnapshot *Snapshot, threshold float64) comparison {
	baseByName := make(map[string]Benchmark, len(base.Benchmarks))
	for _, b := range base.Benchmarks {
		baseByName[b.Name] = b
	}
	newByName := make(map[string]Benchmark, len(newSnapshot.Benchmarks))
	for _, b := range newSnapshot.Benchmarks {
		newByName[b.Name] = b
	}
	nameSet := make(map[string]bool, len(baseByName)+len(newByName))
	for name := range baseByName {
		nameSet[name] = true
	}
	for name := range newByName {
		nameSet[name] = true
	}
	names := make([]string, 0, len(nameSet))
	for name := range nameSet {
		names = append(names, name)
	}
	sort.Strings(names)

	result := comparison{
		base:      base,
		new:       newSnapshot,
		threshold: threshold,
		envDiffs:  environmentDifferences(base.Metadata, newSnapshot.Metadata),
	}
	for _, name := range names {
		baseBench, hasBase := baseByName[name]
		newBench, hasNew := newByName[name]
		row := comparisonRow{
			name:    name,
			base:    baseBench,
			new:     newBench,
			hasBase: hasBase,
			hasNew:  hasNew,
		}
		switch {
		case !hasBase:
			row.status = statusAdded
			result.counts.added++
		case !hasNew:
			row.status = statusRemoved
			result.counts.removed++
		default:
			row.status = classifyBenchmarks(baseBench, newBench, threshold)
			switch row.status {
			case statusRegression:
				result.counts.regressions++
			case statusImprovement:
				result.counts.improvements++
			default:
				result.counts.within++
			}
		}
		result.rows = append(result.rows, row)
	}
	return result
}

func classifyBenchmarks(base, next Benchmark, threshold float64) string {
	regression := false
	improvement := false
	for _, pair := range [][2]float64{
		{base.NsPerOp, next.NsPerOp},
		{base.BytesPerOp, next.BytesPerOp},
		{base.AllocsPerOp, next.AllocsPerOp},
	} {
		r, i := metricChange(pair[0], pair[1], threshold)
		regression = regression || r
		improvement = improvement || i
	}
	if regression {
		return statusRegression
	}
	if improvement {
		return statusImprovement
	}
	return statusWithin
}

// metricChange classifies one metric. An increase from a zero baseline has no
// meaningful percentage, so any non-zero value there is a regression.
func metricChange(base, next, threshold float64) (regression, improvement bool) {
	if next == base {
		return false, false
	}
	if base == 0 {
		return next > 0, false
	}
	changePercent := (next - base) / base * 100
	if changePercent > threshold+1e-9 {
		return true, false
	}
	if -changePercent > threshold+1e-9 {
		return false, true
	}
	return false, false
}

func environmentDifferences(base, next Metadata) []string {
	var diffs []string
	add := func(field, a, b string) {
		if a != b {
			diffs = append(diffs, fmt.Sprintf("%s: %s vs %s", field, a, b))
		}
	}
	add("goos", base.GOOS, next.GOOS)
	add("goarch", base.GOARCH, next.GOARCH)
	add("cpu", base.CPU, next.CPU)
	add("go_version", base.GoVersion, next.GoVersion)
	return diffs
}

func renderComparison(c comparison) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }

	w("# Scute benchmark snapshot comparison\n\n")
	w("Generated by `scripts/bench-snapshot.sh compare` from two recorded snapshots. ")
	w("Comparison is informational by default: regressions are reported for review ")
	w("and do not fail unless `-fail-on-regression` is passed. See ")
	w("`docs/PERFORMANCE_TRACKING.md` for the snapshot schema and policy.\n\n")

	w("| Field | Base | New |\n")
	w("|-------|------|-----|\n")
	writeCompareRow(w, "Date", c.base.Metadata.Date, c.new.Metadata.Date)
	writeCompareRow(w, "Commit", c.base.Metadata.Commit, c.new.Metadata.Commit)
	writeCompareRow(w, "Go", c.base.Metadata.GoVersion, c.new.Metadata.GoVersion)
	writeCompareRow(w, "Host",
		c.base.Metadata.GOOS+"/"+c.base.Metadata.GOARCH,
		c.new.Metadata.GOOS+"/"+c.new.Metadata.GOARCH)
	writeCompareRow(w, "CPU", c.base.Metadata.CPU, c.new.Metadata.CPU)
	writeCompareRow(w, "Command", c.base.Metadata.Command, c.new.Metadata.Command)
	writeCompareRow(w, "Benchmarks",
		strconv.Itoa(len(c.base.Benchmarks)),
		strconv.Itoa(len(c.new.Benchmarks)))
	w("\n")

	if len(c.envDiffs) > 0 {
		w("**Environment differs between snapshots:** %s. Measurements from "+
			"different hosts, CPUs or toolchains are not directly comparable.\n\n",
			escapeCell(strings.Join(c.envDiffs, "; ")))
	}

	w("Threshold: %.1f%%\n\n", c.threshold)
	w("**Result:** %d regression(s), %d improvement(s), %d within threshold, %d added, %d removed.\n\n",
		c.counts.regressions, c.counts.improvements, c.counts.within,
		c.counts.added, c.counts.removed)

	w("## Summary\n\n")
	w("| Status | Count |\n")
	w("|--------|------:|\n")
	w("| %s | %d |\n", statusRegression, c.counts.regressions)
	w("| %s | %d |\n", statusImprovement, c.counts.improvements)
	w("| %s | %d |\n", statusWithin, c.counts.within)
	w("| %s | %d |\n", statusAdded, c.counts.added)
	w("| %s | %d |\n", statusRemoved, c.counts.removed)
	w("\n")

	w("## Benchmarks\n\n")
	w("| Benchmark | Status | ns/op (base → new, delta) | B/op (base → new, delta) | allocs/op (base → new, delta) |\n")
	w("|-----------|--------|---------------------------|--------------------------|-------------------------------|\n")
	for _, row := range c.rows {
		w("| `%s` | %s | %s | %s | %s |\n",
			escapeCell(row.name), row.status,
			metricCell(row.hasBase, row.base.NsPerOp, row.hasNew, row.new.NsPerOp),
			metricCell(row.hasBase, row.base.BytesPerOp, row.hasNew, row.new.BytesPerOp),
			metricCell(row.hasBase, row.base.AllocsPerOp, row.hasNew, row.new.AllocsPerOp),
		)
	}
	return b.String()
}

func writeCompareRow(w func(string, ...any), label, base, next string) {
	w("| %s | %s | %s |\n", label, escapeCell(base), escapeCell(next))
}

func metricCell(hasBase bool, base float64, hasNew bool, next float64) string {
	switch {
	case hasBase && hasNew:
		return fmt.Sprintf("%s → %s (%s)", formatValue(base), formatValue(next), formatDelta(base, next))
	case hasNew:
		return fmt.Sprintf("— → %s", formatValue(next))
	case hasBase:
		return fmt.Sprintf("%s → —", formatValue(base))
	default:
		return "—"
	}
}

func formatValue(v float64) string {
	if v == 0 {
		return "0"
	}
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func formatSigned(v float64) string {
	if v == 0 {
		return "0"
	}
	if v > 0 {
		return "+" + formatValue(v)
	}
	return formatValue(v)
}

func formatDelta(base, next float64) string {
	if next == base {
		return "0"
	}
	absolute := next - base
	if base == 0 {
		return formatSigned(absolute) + " (from zero)"
	}
	percent := absolute / base * 100
	return fmt.Sprintf("%s (%s%%)", formatSigned(absolute), formatSignedPercent(percent))
}

func formatSignedPercent(v float64) string {
	if v == 0 {
		return "0.0"
	}
	formatted := strconv.FormatFloat(v, 'f', 1, 64)
	if v > 0 {
		return "+" + formatted
	}
	return formatted
}

func escapeCell(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}
