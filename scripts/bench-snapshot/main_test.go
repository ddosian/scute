package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseBenchmarkOutput(t *testing.T) {
	t.Parallel()
	input := `goos: darwin
goarch: arm64
pkg: github.com/ddosian/scute/internal/optimizer
cpu: Apple M4
BenchmarkCompile/hello/optimized-10         100   1000 ns/op   200 B/op   10 allocs/op
BenchmarkCompile/hello/optimized-10         100   1200 ns/op   220 B/op   12 allocs/op
BenchmarkNativeRun/hello-10                  50  2000000 ns/op     0 B/op    0 allocs/op
PASS
ok  	github.com/ddosian/scute/internal/optimizer	1.234s
`
	samples, header, err := parseBenchmarkOutput([]byte(input))
	if err != nil {
		t.Fatalf("parseBenchmarkOutput: %v", err)
	}
	if header.goos != "darwin" || header.goarch != "arm64" || header.cpu != "Apple M4" {
		t.Errorf("header = %+v, want darwin/arm64 Apple M4", header)
	}
	if len(samples) != 3 {
		t.Fatalf("got %d samples, want 3", len(samples))
	}
	if samples[0].name != "BenchmarkCompile/hello/optimized" {
		t.Errorf("first sample name = %q, want -GOMAXPROCS suffix stripped", samples[0].name)
	}

	benchmarks := aggregateSamples(samples)
	if len(benchmarks) != 2 {
		t.Fatalf("got %d aggregated benchmarks, want 2", len(benchmarks))
	}
	if benchmarks[0].Name != "BenchmarkCompile/hello/optimized" ||
		benchmarks[1].Name != "BenchmarkNativeRun/hello" {
		t.Fatalf("benchmarks are not sorted by name: %+v", benchmarks)
	}
	compile := benchmarks[0]
	if compile.Samples != 2 {
		t.Errorf("samples = %d, want 2", compile.Samples)
	}
	if compile.Iterations != 100 || compile.NsPerOp != 1100 || compile.BytesPerOp != 210 || compile.AllocsPerOp != 11 {
		t.Errorf("median aggregate = %+v, want iterations=100 ns=1100 bytes=210 allocs=11", compile)
	}
	run := benchmarks[1]
	if run.Samples != 1 || run.Iterations != 50 || run.NsPerOp != 2000000 {
		t.Errorf("single aggregate = %+v, want iterations=50 ns=2000000 samples=1", run)
	}
}

func TestParseBenchmarkOutputErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "no records",
			in:   "PASS\nok pkg 0.1s\n",
			want: "no benchmark records",
		},
		{
			name: "missing ns/op",
			in:   "BenchmarkThing-4 10 5 B/op 1 allocs/op\n",
			want: "no ns/op metric",
		},
		{
			name: "bad metric value",
			in:   "BenchmarkThing-4 10 nope ns/op\n",
			want: "malformed metric",
		},
		{
			name: "conflicting headers",
			in:   "goos: darwin\ngoos: linux\nBenchmarkThing-4 10 5 ns/op\n",
			want: "conflicting goos",
		},
		{
			name: "malformed benchmark line",
			in:   "BenchmarkThing-4 nope\n",
			want: "malformed benchmark line",
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := parseBenchmarkOutput([]byte(tc.in))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func testSnapshot() Snapshot {
	return Snapshot{
		SchemaVersion: schemaVersion,
		Metadata: Metadata{
			Date:      "2026-12-14",
			Commit:    "69c9524",
			GoVersion: "go1.27.4",
			GOOS:      "darwin",
			GOARCH:    "arm64",
			CPU:       "Apple M4",
			Command:   "go test -run '^$' -bench . -benchmem ./internal/optimizer",
		},
		Benchmarks: []Benchmark{
			{Name: "BenchmarkA", Iterations: 100, Samples: 1, NsPerOp: 100, BytesPerOp: 10, AllocsPerOp: 1},
			{Name: "BenchmarkB", Iterations: 200, Samples: 1, NsPerOp: 200, BytesPerOp: 20, AllocsPerOp: 2},
		},
	}
}

func TestSnapshotEncodeDecodeRoundTrip(t *testing.T) {
	t.Parallel()
	snapshot := testSnapshot()
	first, err := encodeSnapshot(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	second, err := encodeSnapshot(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("encodeSnapshot is not deterministic")
	}
	if !bytes.HasSuffix(first, []byte("\n")) {
		t.Error("encoded snapshot does not end with a newline")
	}
	decoded, err := decodeSnapshot(first)
	if err != nil {
		t.Fatalf("decodeSnapshot: %v", err)
	}
	if decoded.SchemaVersion != snapshot.SchemaVersion || decoded.Metadata != snapshot.Metadata {
		t.Errorf("round trip changed metadata: %+v != %+v", decoded.Metadata, snapshot.Metadata)
	}
	if len(decoded.Benchmarks) != len(snapshot.Benchmarks) {
		t.Fatalf("round trip benchmarks length = %d, want %d", len(decoded.Benchmarks), len(snapshot.Benchmarks))
	}
	for i := range snapshot.Benchmarks {
		if decoded.Benchmarks[i] != snapshot.Benchmarks[i] {
			t.Errorf("benchmark %d = %+v, want %+v", i, decoded.Benchmarks[i], snapshot.Benchmarks[i])
		}
	}
}

func TestSnapshotValidation(t *testing.T) {
	t.Parallel()
	mutations := []struct {
		name string
		edit func(*Snapshot)
		want string
	}{
		{
			name: "schema version",
			edit: func(s *Snapshot) { s.SchemaVersion = 2 },
			want: "unsupported snapshot schema_version 2",
		},
		{
			name: "schema version zero",
			edit: func(s *Snapshot) { s.SchemaVersion = 0 },
			want: "unsupported snapshot schema_version 0",
		},
		{
			name: "invalid date",
			edit: func(s *Snapshot) { s.Metadata.Date = "14/12/2026" },
			want: "invalid metadata date",
		},
		{
			name: "empty commit",
			edit: func(s *Snapshot) { s.Metadata.Commit = " " },
			want: "metadata commit is empty",
		},
		{
			name: "empty command",
			edit: func(s *Snapshot) { s.Metadata.Command = "" },
			want: "metadata command is empty",
		},
		{
			name: "empty cpu",
			edit: func(s *Snapshot) { s.Metadata.CPU = "" },
			want: "metadata cpu is empty",
		},
		{
			name: "no benchmarks",
			edit: func(s *Snapshot) { s.Benchmarks = nil },
			want: "no benchmarks",
		},
		{
			name: "empty name",
			edit: func(s *Snapshot) { s.Benchmarks[0].Name = "" },
			want: "empty name",
		},
		{
			name: "duplicate name",
			edit: func(s *Snapshot) { s.Benchmarks[1].Name = s.Benchmarks[0].Name },
			want: "duplicate benchmark",
		},
		{
			name: "iterations",
			edit: func(s *Snapshot) { s.Benchmarks[0].Iterations = 0 },
			want: "invalid iterations",
		},
		{
			name: "samples",
			edit: func(s *Snapshot) { s.Benchmarks[0].Samples = 0 },
			want: "invalid samples",
		},
		{
			name: "negative ns",
			edit: func(s *Snapshot) { s.Benchmarks[0].NsPerOp = -1 },
			want: "invalid ns_per_op",
		},
		{
			name: "negative bytes",
			edit: func(s *Snapshot) { s.Benchmarks[0].BytesPerOp = -1 },
			want: "invalid bytes_per_op",
		},
		{
			name: "negative allocs",
			edit: func(s *Snapshot) { s.Benchmarks[0].AllocsPerOp = -1 },
			want: "invalid allocs_per_op",
		},
	}
	for _, tc := range mutations {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			snapshot := testSnapshot()
			tc.edit(&snapshot)
			data, err := json.Marshal(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			_, err = decodeSnapshot(data)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("decodeSnapshot error = %v, want substring %q", err, tc.want)
			}
		})
	}

	t.Run("unknown field", func(t *testing.T) {
		t.Parallel()
		_, err := decodeSnapshot([]byte(`{"schema_version":1,"extra":true}`))
		if err == nil || !strings.Contains(err.Error(), "unknown field") {
			t.Fatalf("error = %v, want unknown field", err)
		}
	})
	t.Run("trailing data", func(t *testing.T) {
		t.Parallel()
		data, err := encodeSnapshot(testSnapshot())
		if err != nil {
			t.Fatal(err)
		}
		_, err = decodeSnapshot(append(data, []byte("{}")...))
		if err == nil || !strings.Contains(err.Error(), "trailing data") {
			t.Fatalf("error = %v, want trailing data", err)
		}
	})
}

func TestCheckedInBaselineSnapshot(t *testing.T) {
	t.Parallel()
	path := filepath.Join("..", "..", "benchmarks", "snapshots", "baseline.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading checked-in baseline: %v", err)
	}
	snapshot, err := decodeSnapshot(data)
	if err != nil {
		t.Fatalf("checked-in baseline is invalid: %v", err)
	}
	if snapshot.SchemaVersion != schemaVersion {
		t.Errorf("schema_version = %d, want %d", snapshot.SchemaVersion, schemaVersion)
	}
	if len(snapshot.Benchmarks) == 0 {
		t.Fatal("baseline has no benchmarks")
	}
	for i := 1; i < len(snapshot.Benchmarks); i++ {
		if snapshot.Benchmarks[i-1].Name >= snapshot.Benchmarks[i].Name {
			t.Errorf("baseline benchmarks are not sorted: %q before %q",
				snapshot.Benchmarks[i-1].Name, snapshot.Benchmarks[i].Name)
		}
	}
	if snapshot.Metadata.Commit == "" || snapshot.Metadata.CPU == "" || snapshot.Metadata.Command == "" {
		t.Errorf("baseline metadata is incomplete: %+v", snapshot.Metadata)
	}
}

func TestMetricChange(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name            string
		base, next, pct float64
		wantRegression  bool
		wantImprovement bool
	}{
		{"equal", 100, 100, 10, false, false},
		{"within up", 100, 109, 10, false, false},
		{"threshold boundary", 100, 110, 10, false, false},
		{"regression", 100, 111, 10, true, false},
		{"within down", 100, 91, 10, false, false},
		{"improvement", 100, 89, 10, false, true},
		{"zero baseline increase", 0, 1, 10, true, false},
		{"zero baseline equal", 0, 0, 10, false, false},
		{"drop to zero", 100, 0, 10, false, true},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, i := metricChange(tc.base, tc.next, tc.pct)
			if r != tc.wantRegression || i != tc.wantImprovement {
				t.Fatalf("metricChange(%v, %v, %v) = (%v, %v), want (%v, %v)",
					tc.base, tc.next, tc.pct, r, i, tc.wantRegression, tc.wantImprovement)
			}
		})
	}
}

func TestCompareSnapshots(t *testing.T) {
	t.Parallel()
	base := testSnapshot()
	base.Benchmarks = []Benchmark{
		{Name: "BenchmarkRegress", Iterations: 100, Samples: 1, NsPerOp: 100, BytesPerOp: 10, AllocsPerOp: 1},
		{Name: "BenchmarkWithin", Iterations: 100, Samples: 1, NsPerOp: 100, BytesPerOp: 10, AllocsPerOp: 1},
		{Name: "BenchmarkImprove", Iterations: 100, Samples: 1, NsPerOp: 100, BytesPerOp: 10, AllocsPerOp: 1},
		{Name: "BenchmarkRemoved", Iterations: 100, Samples: 1, NsPerOp: 100, BytesPerOp: 10, AllocsPerOp: 1},
		{Name: "BenchmarkZeroBase", Iterations: 100, Samples: 1, NsPerOp: 10, BytesPerOp: 0, AllocsPerOp: 0},
	}
	next := testSnapshot()
	next.Benchmarks = []Benchmark{
		{Name: "BenchmarkRegress", Iterations: 100, Samples: 1, NsPerOp: 111, BytesPerOp: 10, AllocsPerOp: 1},
		{Name: "BenchmarkWithin", Iterations: 100, Samples: 1, NsPerOp: 109, BytesPerOp: 10, AllocsPerOp: 1},
		{Name: "BenchmarkImprove", Iterations: 100, Samples: 1, NsPerOp: 80, BytesPerOp: 10, AllocsPerOp: 1},
		{Name: "BenchmarkAdded", Iterations: 100, Samples: 1, NsPerOp: 50, BytesPerOp: 5, AllocsPerOp: 1},
		{Name: "BenchmarkZeroBase", Iterations: 100, Samples: 1, NsPerOp: 10, BytesPerOp: 0, AllocsPerOp: 2},
	}

	result := compareSnapshots(&base, &next, 10)
	wantCounts := statusCounts{regressions: 2, improvements: 1, within: 1, added: 1, removed: 1}
	if result.counts != wantCounts {
		t.Errorf("counts = %+v, want %+v", result.counts, wantCounts)
	}
	statusByName := map[string]string{}
	for _, row := range result.rows {
		statusByName[row.name] = row.status
	}
	wantStatuses := map[string]string{
		"BenchmarkAdded":    statusAdded,
		"BenchmarkImprove":  statusImprovement,
		"BenchmarkRegress":  statusRegression,
		"BenchmarkRemoved":  statusRemoved,
		"BenchmarkWithin":   statusWithin,
		"BenchmarkZeroBase": statusRegression,
	}
	for name, want := range wantStatuses {
		if got := statusByName[name]; got != want {
			t.Errorf("status of %s = %q, want %q", name, got, want)
		}
	}
	if len(result.envDiffs) != 0 {
		t.Errorf("unexpected environment differences: %v", result.envDiffs)
	}

	report := renderComparison(result)
	if again := renderComparison(result); report != again {
		t.Fatal("renderComparison is not deterministic")
	}
	for _, want := range []string{
		"Threshold: 10.0%",
		"2 regression(s), 1 improvement(s), 1 within threshold, 1 added, 1 removed",
		"| `BenchmarkRegress` | regression | 100 → 111 (+11 (+11.0%)) |",
		"| `BenchmarkAdded` | added | — → 50 |",
		"| `BenchmarkRemoved` | removed | 100 → — |",
		"| `BenchmarkZeroBase` | regression | 10 → 10 (0) | 0 → 0 (0) | 0 → 2 (+2 (from zero)) |",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report missing %q\n%s", want, report)
		}
	}

	// A custom threshold reclassifies a smaller regression as within threshold.
	loose := compareSnapshots(&base, &next, 15)
	if got := loose.counts.regressions; got != 1 {
		t.Errorf("with 15%% threshold regressions = %d, want 1", got)
	}
	if got := loose.counts.within; got != 2 {
		t.Errorf("with 15%% threshold within = %d, want 2", got)
	}
}

func TestRenderComparisonEnvironmentWarning(t *testing.T) {
	t.Parallel()
	base := testSnapshot()
	next := testSnapshot()
	next.Metadata.GOOS = "linux"
	next.Metadata.CPU = "Other CPU"
	result := compareSnapshots(&base, &next, 10)
	if len(result.envDiffs) != 2 {
		t.Fatalf("envDiffs = %v, want 2 entries", result.envDiffs)
	}
	report := renderComparison(result)
	if !strings.Contains(report, "Environment differs between snapshots") ||
		!strings.Contains(report, "goos: darwin vs linux") {
		t.Errorf("report is missing the environment warning:\n%s", report)
	}
}

func TestRecordFromFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "bench.txt")
	input := `goos: darwin
goarch: arm64
pkg: github.com/ddosian/scute/internal/optimizer
cpu: Apple M4
BenchmarkCompile/hello/optimized-10   100   1000 ns/op   200 B/op   10 allocs/op
BenchmarkCompile/hello/optimized-10   100   1200 ns/op   220 B/op   12 allocs/op
PASS
`
	if err := os.WriteFile(inputPath, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "snapshot.json")
	args := []string{
		"record",
		"-root", root,
		"-from", inputPath,
		"-out", outPath,
		"-commit", "abc1234",
		"-date", "2026-12-14",
		"-go-version", "go1.27.4",
		"-command", "go test -run '^$' -bench . -benchmem ./internal/optimizer",
	}
	var stdout, stderr bytes.Buffer
	if code, err := execute(args, &stdout, &stderr); code != 0 || err != nil {
		t.Fatalf("record failed: code=%d err=%v stderr=%s", code, err, stderr.String())
	}
	first, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeSnapshot(first)
	if err != nil {
		t.Fatalf("decoded snapshot: %v", err)
	}
	if decoded.Metadata.Commit != "abc1234" || decoded.Metadata.Date != "2026-12-14" ||
		decoded.Metadata.GOOS != "darwin" || decoded.Metadata.CPU != "Apple M4" ||
		decoded.Metadata.GoVersion != "go1.27.4" {
		t.Errorf("metadata = %+v", decoded.Metadata)
	}
	if len(decoded.Benchmarks) != 1 || decoded.Benchmarks[0].Samples != 2 ||
		decoded.Benchmarks[0].NsPerOp != 1100 {
		t.Errorf("benchmarks = %+v", decoded.Benchmarks)
	}

	// Re-running with the same inputs produces byte-identical output.
	if code, err := execute(args, &stdout, &stderr); code != 0 || err != nil {
		t.Fatalf("second record failed: code=%d err=%v", code, err)
	}
	second, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Error("snapshot record output is not deterministic")
	}
}

func TestCompareCLI(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	base := testSnapshot()
	base.Benchmarks = []Benchmark{{Name: "BenchmarkA", Iterations: 10, Samples: 1, NsPerOp: 100, BytesPerOp: 10, AllocsPerOp: 1}}
	next := testSnapshot()
	next.Metadata.Commit = "def5678"
	next.Benchmarks = []Benchmark{{Name: "BenchmarkA", Iterations: 10, Samples: 1, NsPerOp: 120, BytesPerOp: 10, AllocsPerOp: 1}}
	basePath := filepath.Join(dir, "base.json")
	nextPath := filepath.Join(dir, "next.json")
	for path, snapshot := range map[string]Snapshot{basePath: base, nextPath: next} {
		data, err := encodeSnapshot(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var stdout, stderr bytes.Buffer
	code, err := execute([]string{"compare", "-base", basePath, "-new", nextPath}, &stdout, &stderr)
	if code != 0 || err != nil {
		t.Fatalf("informational compare failed: code=%d err=%v", code, err)
	}
	if !strings.Contains(stdout.String(), "| `BenchmarkA` | regression | 100 → 120 (+20 (+20.0%)) |") {
		t.Errorf("compare output missing regression row:\n%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "informational") {
		t.Errorf("compare stderr missing informational note: %s", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code, err = execute([]string{"compare", "-base", basePath, "-new", nextPath, "-fail-on-regression", "-threshold", "25"}, &stdout, &stderr)
	if code != 0 || err != nil {
		// 20% is below a 25% threshold, so this must succeed.
		t.Fatalf("comparison below threshold failed: code=%d err=%v", code, err)
	}
	stdout.Reset()
	stderr.Reset()
	code, err = execute([]string{"compare", "-base", basePath, "-new", nextPath, "-fail-on-regression"}, &stdout, &stderr)
	if code != 1 || err == nil || !strings.Contains(err.Error(), "regression") {
		t.Fatalf("fail-on-regression = code %d err %v, want code 1 regression error", code, err)
	}
}

func TestRecordErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.txt")
	var stdout, stderr bytes.Buffer
	if code, err := execute([]string{"record", "-from", missing}, &stdout, &stderr); code != 1 || err == nil {
		t.Fatalf("missing -from input = code %d err %v, want failure", code, err)
	}
	if code, err := execute([]string{"record", "-count", "0"}, &stdout, &stderr); code != 1 || err == nil {
		t.Fatalf("zero count = code %d err %v, want failure", code, err)
	}
	if code, err := execute([]string{"unknown"}, &stdout, &stderr); code != 2 || err != nil {
		t.Fatalf("unknown subcommand = code %d err %v, want code 2", code, err)
	}
}

// TestBenchReportCompatibility exercises the existing bench-report.sh script,
// which must keep its behavior while snapshots are added alongside it.
func TestBenchReportCompatibility(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("bench-report.sh is a POSIX shell script; CI checks it on Linux")
	}
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(repoRoot, "scripts", "bench-report.sh")

	missing := filepath.Join(t.TempDir(), "absent.txt")
	cmd := exec.Command("sh", script, "-in", missing)
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bench-report.sh missing input failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "No benchmark input found") {
		t.Errorf("missing-input output = %q", out)
	}

	input := "BenchmarkZ-8 10 20 ns/op 0 B/op 0 allocs/op\nnot a record\nBenchmarkA-8 5 100 ns/op 16 B/op 2 allocs/op\n"
	cmd = exec.Command("sh", script, "-in", "-")
	cmd.Dir = repoRoot
	cmd.Stdin = strings.NewReader(input)
	out, err = cmd.Output()
	if err != nil {
		t.Fatalf("bench-report.sh stdin failed: %v", err)
	}
	text := string(out)
	a := strings.Index(text, "| `BenchmarkA-8` | 5 | 100 | 16 | 2 |")
	z := strings.Index(text, "| `BenchmarkZ-8` | 10 | 20 | 0 | 0 |")
	if a < 0 || z < 0 {
		t.Errorf("bench-report.sh rows missing:\n%s", text)
	}
	if a > z {
		t.Errorf("bench-report.sh rows are not sorted:\n%s", text)
	}
}
