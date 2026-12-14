package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func testManifest() *manifestConfig {
	return &manifestConfig{
		Schema:      1,
		Description: "test corpus",
		Programs: []program{
			{Name: "alpha", Category: "text processing"},
			{Name: "boundary_thing", Category: "boundary: thing", ExpectedFailure: &expectedFailure{Kind: "boundary", Reason: "thing is unsupported"}},
			{Name: "defect_thing", Category: "defect", ExpectedFailure: &expectedFailure{Kind: "defect", Reason: "known disagreement"}},
			{Name: "broken", Category: "other"},
			{Name: "missing", Category: "other"},
		},
	}
}

func TestLoadCheckedInManifest(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	config, err := loadManifest(filepath.Join(root, "tests", "corpus", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if problems := validateManifest(config); len(problems) > 0 {
		t.Fatalf("checked-in manifest is invalid:\n  %s", strings.Join(problems, "\n  "))
	}
	if len(config.Programs) != 20 {
		t.Errorf("checked-in manifest has %d programs, want 20", len(config.Programs))
	}
}

func TestValidateManifest(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		edit func(*manifestConfig)
		want string
	}{
		{"valid", func(*manifestConfig) {}, ""},
		{"schema", func(c *manifestConfig) { c.Schema = 2 }, "manifest schema is 2"},
		{"empty programs", func(c *manifestConfig) { c.Programs = nil }, "lists no programs"},
		{"empty name", func(c *manifestConfig) { c.Programs[0].Name = "" }, "empty name"},
		{"duplicate", func(c *manifestConfig) { c.Programs[1].Name = "alpha" }, "duplicate program"},
		{"no category", func(c *manifestConfig) { c.Programs[0].Category = "" }, "has no category"},
		{"bad kind", func(c *manifestConfig) { c.Programs[1].ExpectedFailure.Kind = "weird" }, "invalid expected_failure kind"},
		{"no reason", func(c *manifestConfig) { c.Programs[1].ExpectedFailure.Reason = "" }, "has no reason"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			config := testManifest()
			tc.edit(config)
			problems := validateManifest(config)
			if tc.want == "" {
				if len(problems) != 0 {
					t.Fatalf("unexpected problems: %v", problems)
				}
				return
			}
			joined := strings.Join(problems, "\n")
			if !strings.Contains(joined, tc.want) {
				t.Fatalf("problems = %q, want substring %q", joined, tc.want)
			}
		})
	}
}

func TestBuildReportResultAndRender(t *testing.T) {
	t.Parallel()
	config := testManifest()
	results := map[string]*testResult{
		corpusTest:                     {action: "fail"},
		corpusTest + "/alpha":          {action: "pass", messages: []string{"pass: text processing"}},
		corpusTest + "/boundary_thing": {action: "pass", messages: []string{"expected failure (boundary): thing is unsupported"}},
		corpusTest + "/defect_thing":   {action: "pass", messages: []string{"expected failure (defect): known disagreement"}},
		corpusTest + "/broken":         {action: "fail", messages: []string{"program broken disagrees with CPython", "stale expected failure"}},
	}
	result := buildReportResult(config, results)
	counts := result.counts()
	wantCounts := corpusCounts{pass: 1, boundary: 1, defect: 1, unexpected: 1, notRun: 1}
	if counts != wantCounts {
		t.Fatalf("counts = %+v, want %+v", counts, wantCounts)
	}
	outcomes := map[string]string{}
	for _, o := range result.outcomes {
		outcomes[o.program.Name] = o.outcome
	}
	wantOutcomes := map[string]string{
		"alpha":          outcomePass,
		"boundary_thing": outcomeBoundary,
		"defect_thing":   outcomeDefect,
		"broken":         outcomeUnexpected,
		"missing":        outcomeNotRun,
	}
	for name, want := range wantOutcomes {
		if got := outcomes[name]; got != want {
			t.Errorf("outcome %s = %q, want %q", name, got, want)
		}
	}

	in := reportInput{
		root:          t.TempDir(),
		config:        config,
		pythonVersion: "3.12.16",
		pythonCommand: "python3.12",
		result:        result,
	}
	first := renderReport(in)
	second := renderReport(in)
	if first != second {
		t.Fatal("renderReport is not deterministic")
	}
	for _, want := range []string{
		"| Pass (exact CPython match) | 1 |",
		"| Expected failure (boundary) | 1 |",
		"| Expected failure (defect) | 1 |",
		"| Unexpected failure | 1 |",
		"| Not run | 1 |",
		"1 corpus program(s) had unexpected failures",
		"| `alpha` | text processing | pass | exact CPython match |",
		"| `boundary_thing` | boundary: thing | expected failure (boundary) | thing is unsupported |",
		"| `broken` | other | unexpected failure | disagrees with CPython",
		"- `broken` — program broken disagrees with CPython stale expected failure",
		"SCUTE_PYTHON=python3.12 go test ./tests/corpus -run TestRealWorldCorpus -v -count=1",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("report missing %q\n%s", want, first)
		}
	}
	if strings.Contains(first, "%") {
		t.Errorf("report should not compute a compatibility percentage:\n%s", first)
	}
}

func TestRenderReportNoFailures(t *testing.T) {
	t.Parallel()
	config := &manifestConfig{
		Schema: 1,
		Programs: []program{
			{Name: "alpha", Category: "text processing"},
		},
	}
	results := map[string]*testResult{
		corpusTest:            {action: "pass"},
		corpusTest + "/alpha": {action: "pass"},
	}
	in := reportInput{
		root:          t.TempDir(),
		config:        config,
		pythonVersion: "3.12.16",
		pythonCommand: "python3",
		result:        buildReportResult(config, results),
	}
	report := renderReport(in)
	if !strings.Contains(report, "**Status: no failures** — all 1 corpus programs matched CPython exactly.") {
		t.Errorf("report missing clean status:\n%s", report)
	}
	if strings.Contains(report, "## Unexpected failures") {
		t.Errorf("clean report has failure section:\n%s", report)
	}
}

func TestPrintFailures(t *testing.T) {
	t.Parallel()
	config := testManifest()
	results := map[string]*testResult{
		corpusTest + "/broken": {action: "fail", messages: []string{"program broken disagrees with CPython"}},
	}
	result := buildReportResult(config, results)
	var b strings.Builder
	printFailures(&b, config, result)
	if !strings.Contains(b.String(), "FAIL TestRealWorldCorpus/broken") {
		t.Errorf("printFailures output = %q", b.String())
	}
}

func TestCleanMessage(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"=== RUN   TestRealWorldCorpus/alpha\n":         "",
		"--- PASS: TestRealWorldCorpus/alpha (0.01s)\n": "",
		"PASS\n": "",
		"    corpus_test.go:25: program alpha disagrees with CPython\n": "program alpha disagrees with CPython",
		"    ordinary message: keep\n":                                  "ordinary message: keep",
	}
	for input, want := range cases {
		if got := cleanMessage(input); got != want {
			t.Errorf("cleanMessage(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestEscapeCell(t *testing.T) {
	t.Parallel()
	if got, want := escapeCell("a | b\nc"), `a \| b c`; got != want {
		t.Errorf("escapeCell = %q, want %q", got, want)
	}
}

func TestPublishReportsScriptUsage(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("publish-reports.sh is a POSIX shell script; CI checks it on Linux")
	}
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(repoRoot, "scripts", "publish-reports.sh")

	cmd := exec.Command("sh", script, "-h")
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "usage: scripts/publish-reports.sh") {
		t.Fatalf("publish-reports.sh -h = err %v out %q", err, out)
	}

	for _, args := range [][]string{{"-out"}, {"-unknown"}} {
		cmd := exec.Command("sh", append([]string{script}, args...)...)
		cmd.Dir = repoRoot
		err := cmd.Run()
		var exitErr *exec.ExitError
		if err == nil || !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
			t.Errorf("publish-reports.sh %v = err %v, want exit 2", args, err)
		}
	}
}
