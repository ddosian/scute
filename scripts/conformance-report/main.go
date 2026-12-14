// Command conformance-report runs Scute's CPython differential fixture harness
// and writes a deterministic Markdown report.
//
// The report records the real result of the harness: it never infers counts
// from documentation and never treats a skipped fixture as a pass. Its output
// deliberately omits timestamps and elapsed times so that two runs of the same
// commit with the same toolchains produce the same file.
//
// Use scripts/conformance-report.sh as the supported entry point.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	goldenTest = "TestFixturesMatchCPythonGoldens"
	nativeTest = "TestScuteMatchesCPython"

	// runPattern restricts the harness to the execution fixtures. The lexer,
	// parser, semantic and lowering differential suites are separate tests and
	// are not part of this report's scope.
	runPattern = "^(" + goldenTest + "|" + nativeTest + ")$"
)

type options struct {
	root   string
	python string
	out    string
}

func main() {
	var opts options
	flag.StringVar(&opts.root, "root", "", "repository root (default: discovered from the working directory)")
	flag.StringVar(&opts.python, "python", "", "CPython >= 3.12 interpreter (default: $SCUTE_PYTHON or python3)")
	flag.StringVar(&opts.out, "out", "-", "output file, or - for standard output")
	flag.Parse()

	if err := run(opts); err != nil {
		fmt.Fprintln(os.Stderr, "conformance-report:", err)
		os.Exit(1)
	}
}

func run(opts options) error {
	root, err := resolveRoot(opts.root)
	if err != nil {
		return err
	}
	python := opts.python
	if python == "" {
		python = os.Getenv("SCUTE_PYTHON")
	}
	if python == "" {
		python = "python3"
	}

	pythonVersion, pythonPath, err := probePython(python)
	if err != nil {
		return err
	}
	fixtures, err := findFixtures(root)
	if err != nil {
		return err
	}
	if problems := validatePackageManifest(phase7Packages, fixtures); len(problems) > 0 {
		return fmt.Errorf("work-package manifest is invalid:\n  %s", strings.Join(problems, "\n  "))
	}

	suiteResults, harnessLog, harnessErr := runHarness(root, pythonPath)
	goldens := newSuite(goldenTest, fixtures, suiteResults)
	native := newSuite(nativeTest, fixtures, suiteResults)

	// A test failure makes `go test` exit non-zero even though the harness
	// completed. That is a fixture result, not a harness error; only treat the
	// exit status as fatal when some fixture never reported a status.
	if harnessErr != nil && goldens.counts().notRun == 0 && native.counts().notRun == 0 {
		harnessErr = nil
	}

	report := renderReport(reportInput{
		root:          root,
		fixtures:      fixtures,
		pythonVersion: pythonVersion,
		pythonCommand: python,
		goldens:       goldens,
		native:        native,
		packages:      phase7Packages,
		harnessErr:    harnessErr,
		harnessLog:    harnessLog,
	})

	if opts.out == "-" {
		fmt.Print(report)
	} else {
		if dir := filepath.Dir(opts.out); dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return fmt.Errorf("creating report directory: %w", err)
			}
		}
		if err := os.WriteFile(opts.out, []byte(report), 0o644); err != nil {
			return fmt.Errorf("writing report: %w", err)
		}
	}

	summary := fmt.Sprintf(
		"goldens %s, native differential %s -> %s",
		goldens.shortSummary(), native.shortSummary(), displayPath(opts.out),
	)
	fmt.Fprintln(os.Stderr, summary)

	// Failing fixtures are printed so a CI log explains the report without
	// requiring the artifact to be downloaded first.
	printFailures(os.Stderr, goldens, native)

	if harnessErr != nil {
		return fmt.Errorf("differential harness failed: %w", harnessErr)
	}
	if goldens.counts().fail > 0 || native.counts().fail > 0 {
		return errors.New("differential fixtures failed; see the report")
	}
	if goldens.counts().notRun > 0 || native.counts().notRun > 0 {
		return errors.New("some fixtures did not report a result; see the report")
	}
	return nil
}

// resolveRoot finds the repository root by walking up from the working
// directory until it finds go.mod.
func resolveRoot(explicit string) (string, error) {
	if explicit != "" {
		abs, err := filepath.Abs(explicit)
		if err != nil {
			return "", fmt.Errorf("resolving -root: %w", err)
		}
		if _, err := os.Stat(filepath.Join(abs, "go.mod")); err != nil {
			return "", fmt.Errorf("%s is not a repository root: %w", abs, err)
		}
		return abs, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("working directory: %w", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("could not find go.mod above the working directory; pass -root")
		}
		dir = parent
	}
}

// probePython resolves and version-checks the interpreter. A broken explicit
// SCUTE_PYTHON is a hard error, matching the harness's own policy, so a
// misconfigured environment cannot silently produce an empty report.
func probePython(requested string) (version, path string, err error) {
	path, err = exec.LookPath(requested)
	if err != nil {
		return "", "", fmt.Errorf("CPython interpreter %q not found: %w (set SCUTE_PYTHON)", requested, err)
	}
	out, err := exec.Command(path, "-c", "import sys; print(sys.version.split()[0])").Output()
	if err != nil {
		return "", "", fmt.Errorf("running %s: %w", requested, err)
	}
	version = strings.TrimSpace(string(out))
	major, minor, ok := parseMajorMinor(version)
	if !ok {
		return "", "", fmt.Errorf("unreadable CPython version %q from %s", version, requested)
	}
	if major < 3 || (major == 3 && minor < 12) {
		return "", "", fmt.Errorf("CPython %s is older than 3.12 (set SCUTE_PYTHON)", version)
	}
	return version, path, nil
}

func parseMajorMinor(version string) (major, minor int, ok bool) {
	parts := strings.Split(version, ".")
	if len(parts) < 2 {
		return 0, 0, false
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, false
	}
	minor, err = strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, false
	}
	return major, minor, true
}

// findFixtures lists tests/fixtures/**.py exactly like the harness does, so a
// fixture that never reported a result still appears in the report as "not run".
func findFixtures(root string) ([]string, error) {
	fixtureRoot := filepath.Join(root, "tests", "fixtures")
	var fixtures []string
	err := filepath.WalkDir(fixtureRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && path != fixtureRoot {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".py") {
			return nil
		}
		rel, err := filepath.Rel(fixtureRoot, path)
		if err != nil {
			return err
		}
		fixtures = append(fixtures, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walking fixtures: %w", err)
	}
	sort.Strings(fixtures)
	if len(fixtures) == 0 {
		return nil, errors.New("no .py fixtures found under tests/fixtures")
	}
	return fixtures, nil
}

type jsonEvent struct {
	Action string
	Test   string
	Output string
}

type testResult struct {
	action   string
	messages []string
}

// runHarness executes the Go test harness with -json so results are machine
// readable, then returns the per-test results keyed by full test name (for
// example "TestScuteMatchesCPython/semantics/strings.py").
func runHarness(root, pythonPath string) (map[string]*testResult, string, error) {
	cmd := exec.Command("go", "test", "-json", "-count=1", "-run", runPattern, "./tests/conformance/")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "SCUTE_PYTHON="+pythonPath)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	results := make(map[string]*testResult)
	// Package-level output (build errors, panics outside a test) has no Test
	// field; keep it for the harness-error section.
	var packageLog strings.Builder
	dec := json.NewDecoder(bytes.NewReader(stdout.Bytes()))
	for {
		var ev jsonEvent
		if err := dec.Decode(&ev); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			// A truncated stream can happen when the package fails to build.
			return results, truncate(stderr.String() + packageLog.String()), fmt.Errorf("decoding go test output: %w", err)
		}
		if ev.Test == "" {
			if ev.Action == "output" {
				packageLog.WriteString(ev.Output)
			}
			continue
		}
		result := results[ev.Test]
		if result == nil {
			result = &testResult{}
			results[ev.Test] = result
		}
		switch ev.Action {
		case "pass", "fail", "skip":
			result.action = ev.Action
		case "output":
			if msg := cleanMessage(ev.Output); msg != "" {
				result.messages = append(result.messages, msg)
			}
		}
	}
	if runErr != nil {
		return results, truncate(stderr.String() + packageLog.String()), runErr
	}
	return results, "", nil
}

// cleanMessage strips test-framework framing so the report keeps only the
// diagnostic the harness or a fixture produced.
func cleanMessage(output string) string {
	line := strings.TrimSpace(strings.TrimSuffix(output, "\n"))
	if line == "" {
		return ""
	}
	frames := []string{
		"=== RUN", "=== PAUSE", "=== CONT", "=== NAME",
		"--- PASS:", "--- FAIL:", "--- SKIP:", "PASS", "FAIL", "ok ", "? ",
	}
	for _, frame := range frames {
		if strings.HasPrefix(line, frame) {
			return ""
		}
	}
	// Drop the Go test log location ("harness_test.go:110: "). It is noise in
	// the report and would make the output churn when the harness is edited.
	if idx := strings.Index(line, ": "); idx >= 0 && strings.Contains(line[:idx], "_test.go:") {
		line = line[idx+2:]
	}
	return line
}

func truncate(s string) string {
	s = strings.TrimSpace(s)
	const maxLines = 40
	lines := strings.Split(s, "\n")
	if len(lines) > maxLines {
		lines = append(lines[:maxLines], fmt.Sprintf("... (%d more lines)", len(lines)-maxLines))
	}
	return strings.Join(lines, "\n")
}

type counts struct {
	pass, fail, skip, notRun int
}

func (c counts) total() int { return c.pass + c.fail + c.skip + c.notRun }

type suite struct {
	test     string
	fixtures []string
	status   map[string]string
	messages map[string][]string
	result   string
}

func newSuite(test string, fixtures []string, results map[string]*testResult) *suite {
	s := &suite{
		test:     test,
		fixtures: fixtures,
		status:   make(map[string]string, len(fixtures)),
		messages: make(map[string][]string, len(fixtures)),
	}
	if top := results[test]; top != nil {
		s.result = top.action
	}
	prefix := test + "/"
	for name, result := range results {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		fixture := strings.TrimPrefix(name, prefix)
		s.status[fixture] = result.action
		s.messages[fixture] = result.messages
	}
	return s
}

func (s *suite) statusOf(fixture string) string {
	if action, ok := s.status[fixture]; ok {
		return action
	}
	return "not run"
}

func (s *suite) counts() counts {
	return s.countsFor(s.fixtures)
}

// countsFor counts the measured results for a subset of fixtures, which is how
// the per-work-package table is derived.
func (s *suite) countsFor(fixtures []string) counts {
	var c counts
	for _, fixture := range fixtures {
		switch s.statusOf(fixture) {
		case "pass":
			c.pass++
		case "fail":
			c.fail++
		case "skip":
			c.skip++
		default:
			c.notRun++
		}
	}
	return c
}

// areaOf reports the feature area a fixture belongs to, which is the first
// path segment under tests/fixtures. Root-level fixtures form their own area.
func areaOf(fixture string) string {
	if i := strings.IndexByte(fixture, '/'); i >= 0 {
		return fixture[:i]
	}
	return "(root)"
}

// fixtureAreas lists the distinct feature areas in deterministic order.
func fixtureAreas(fixtures []string) []string {
	seen := make(map[string]bool, len(fixtures))
	var areas []string
	for _, fixture := range fixtures {
		area := areaOf(fixture)
		if seen[area] {
			continue
		}
		seen[area] = true
		areas = append(areas, area)
	}
	sort.Strings(areas)
	return areas
}

// areaCounts counts the results for the fixtures in one feature area.
func (s *suite) areaCounts(fixtures []string, area string) counts {
	var selected []string
	for _, fixture := range fixtures {
		if areaOf(fixture) == area {
			selected = append(selected, fixture)
		}
	}
	return s.countsFor(selected)
}

func (s *suite) shortSummary() string {
	c := s.counts()
	return fmt.Sprintf("pass=%d fail=%d skip=%d not-run=%d", c.pass, c.fail, c.skip, c.notRun)
}

func (s *suite) resultLabel() string {
	if s.result != "" {
		return s.result
	}
	return "not run"
}

type reportInput struct {
	root          string
	fixtures      []string
	pythonVersion string
	pythonCommand string
	goldens       *suite
	native        *suite
	packages      []workPackage
	harnessErr    error
	harnessLog    string
}

func renderReport(in reportInput) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }

	w("# Scute conformance report\n\n")
	w("Generated by `scripts/conformance-report.sh` from `tests/fixtures/`. ")
	w("It records the actual output of the differential harness; skipped fixtures are ")
	w("reported as skipped, never as passes. Percentages are deliberately not computed: ")
	w("the fixture corpus is a bootstrap subset, not a measure of Python compatibility.\n\n")

	w("| Field | Value |\n")
	w("|-------|-------|\n")
	writeRow(w, "Commit", gitDescribe(in.root))
	writeRow(w, "Go", goVersion())
	writeRow(w, "CPython", fmt.Sprintf("%s (`%s`)", in.pythonVersion, in.pythonCommand))
	writeRow(w, "Host", hostPlatform())
	writeRow(w, "clang", clangVersion())
	w("\n")

	w("## Summary\n\n")
	w("| Suite | Result | Passed | Failed | Skipped | Not run | Total |\n")
	w("|-------|--------|-------:|-------:|--------:|--------:|------:|\n")
	writeSuiteRow(w, "CPython goldens", in.goldens)
	writeSuiteRow(w, "Native differential", in.native)
	w("\n")
	w("%s\n\n", overallStatement(in.goldens, in.native, in.harnessErr))

	w("## Results by feature area\n\n")
	w("| Area | Passed | Failed | Skipped | Not run | Total |\n")
	w("|------|-------:|-------:|--------:|--------:|------:|\n")
	for _, area := range fixtureAreas(in.fixtures) {
		c := in.native.areaCounts(in.fixtures, area)
		w("| %s | %d | %d | %d | %d | %d |\n",
			area, c.pass, c.fail, c.skip, c.notRun, c.total())
	}
	w("\n")

	writeWorkPackageSection(w, in)

	w("## Per-fixture results\n\n")
	w("| Fixture | CPython golden | Native differential |\n")
	w("|---------|----------------|---------------------|\n")
	for _, fixture := range in.fixtures {
		w("| `%s` | %s | %s |\n",
			fixture, in.goldens.statusOf(fixture), in.native.statusOf(fixture))
	}
	w("\n")

	writeReasons(w, "Skipped fixtures", in.native, "skip")
	writeReasons(w, "Failing fixtures", in.native, "fail")
	writeReasons(w, "Golden failures", in.goldens, "fail")

	if in.harnessErr != nil {
		w("## Harness error\n\n")
		w("The Go test command failed before producing a complete result set:\n\n")
		w("```\n%s\n```\n\n", codeFence(in.harnessLog))
	}

	w("## Reproduce\n\n")
	w("```sh\n")
	w("SCUTE_PYTHON=%s scripts/conformance-report.sh\n", shellQuote(in.pythonCommand))
	w("```\n")
	return b.String()
}

// writeWorkPackageSection renders the measured per-work-package table. Counts
// come from the fixtures the manifest maps to each package; a package with no
// mapped fixture is reported as "no fixtures", never as a pass.
func writeWorkPackageSection(w func(string, ...any), in reportInput) {
	packages := sortedPackages(in.packages)

	w("## Results by work package\n\n")
	w("Each row maps a Phase 7 work package to the differential fixtures that ")
	w("provide its acceptance evidence. The mapping is checked in at ")
	w("`scripts/conformance-report/packages.go`; a fixture that is not mapped to a ")
	w("package fails manifest validation. Counts are measured harness results for ")
	w("those fixtures; `no fixtures` means no differential family is mapped yet, ")
	w("which is a gap and never a pass. A passing row does not by itself complete ")
	w("a package; the roadmap's acceptance criteria still apply.\n\n")

	w("| Package | Title | Area | Fixtures | Goldens pass/fail/skip/not-run | Native pass/fail/skip/not-run | Acceptance evidence |\n")
	w("|---------|-------|------|---------:|--------------------------------|-------------------------------|---------------------|\n")
	var gaps []string
	for _, pkg := range packages {
		title := escapeCell(pkg.Title)
		evidence := escapeCell(pkg.Evidence)
		if len(pkg.Fixtures) == 0 {
			gaps = append(gaps, pkg.ID)
			w("| %s | %s | — | no fixtures | — | — | %s |\n",
				pkg.ID, title, evidence)
			continue
		}
		gc := in.goldens.countsFor(pkg.Fixtures)
		nc := in.native.countsFor(pkg.Fixtures)
		w("| %s | %s | %s | %d | %d/%d/%d/%d | %d/%d/%d/%d | %s |\n",
			pkg.ID, title, packageAreas(pkg.Fixtures), len(pkg.Fixtures),
			gc.pass, gc.fail, gc.skip, gc.notRun,
			nc.pass, nc.fail, nc.skip, nc.notRun,
			evidence)
	}
	w("\n")
	if len(gaps) > 0 {
		w("**No differential fixtures yet:** %s. These rows are gaps, not evidence of support.\n\n",
			strings.Join(gaps, ", "))
	}
}

func writeRow(w func(string, ...any), label, value string) {
	w("| %s | %s |\n", label, escapeCell(value))
}

func writeSuiteRow(w func(string, ...any), label string, s *suite) {
	c := s.counts()
	w("| %s (`%s`) | %s | %d | %d | %d | %d | %d |\n",
		label, s.test, s.resultLabel(), c.pass, c.fail, c.skip, c.notRun, c.total())
}

func overallStatement(goldens, native *suite, harnessErr error) string {
	gc := goldens.counts()
	nc := native.counts()
	if harnessErr != nil {
		return "**Status: FAIL** — the harness did not complete; see the harness error below."
	}
	if gc.fail > 0 || nc.fail > 0 {
		return fmt.Sprintf(
			"**Status: FAIL** — %d golden and %d differential fixture(s) failed.",
			gc.fail, nc.fail,
		)
	}
	if gc.notRun > 0 || nc.notRun > 0 {
		return fmt.Sprintf(
			"**Status: incomplete** — %d golden and %d differential fixture(s) did not report a result.",
			gc.notRun, nc.notRun,
		)
	}
	if nc.pass == 0 && nc.skip > 0 {
		return fmt.Sprintf(
			"**Status: no failures** — all %d native differential fixtures were skipped, "+
				"so this report contains no evidence of execution compatibility.",
			nc.skip,
		)
	}
	if nc.skip > 0 {
		return fmt.Sprintf(
			"**Status: no failures** — %d of %d fixtures ran natively; %d were skipped "+
				"with explicit unsupported diagnostics and are not passes.",
			nc.pass, nc.total(), nc.skip,
		)
	}
	return fmt.Sprintf("**Status: no failures** — all %d fixtures ran natively.", nc.total())
}

// writeReasons lists per-fixture messages for a status so the report explains
// why a fixture did not pass. Reasons are sorted with the fixtures.
func writeReasons(w func(string, ...any), title string, s *suite, status string) {
	var lines []string
	for _, fixture := range s.fixtures {
		if s.statusOf(fixture) != status {
			continue
		}
		message := "no reason reported"
		if messages := s.messages[fixture]; len(messages) > 0 {
			message = strings.Join(messages, " ")
		}
		lines = append(lines, fmt.Sprintf("- `%s` — %s", fixture, message))
	}
	if len(lines) == 0 {
		return
	}
	w("## %s\n\n", title)
	for _, line := range lines {
		w("%s\n", line)
	}
	w("\n")
}

func printFailures(w io.Writer, suites ...*suite) {
	for _, s := range suites {
		for _, fixture := range s.fixtures {
			if s.statusOf(fixture) != "fail" {
				continue
			}
			fmt.Fprintf(w, "FAIL %s/%s\n", s.test, fixture)
			for _, message := range s.messages[fixture] {
				fmt.Fprintf(w, "  %s\n", message)
			}
		}
	}
}

func escapeCell(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

// codeFence prevents harness output from terminating the surrounding fence.
func codeFence(s string) string {
	return strings.ReplaceAll(s, "```", "'''")
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	if !strings.ContainsAny(s, " \t\n'\"\\$`") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func displayPath(path string) string {
	if path == "-" {
		return "stdout"
	}
	return path
}

func gitDescribe(root string) string {
	out, err := exec.Command("git", "-C", root, "describe", "--tags", "--always", "--dirty").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

func goVersion() string {
	out, err := exec.Command("go", "version").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(strings.TrimPrefix(string(out), "go version "))
}

func clangVersion() string {
	out, err := exec.Command("clang", "--version").Output()
	if err != nil {
		return "not found (native differential cannot run without clang)"
	}
	line, _, _ := strings.Cut(string(out), "\n")
	return strings.TrimSpace(line)
}

func hostPlatform() string {
	out, err := exec.Command("go", "env", "GOOS", "GOARCH").Output()
	if err != nil {
		return "unknown"
	}
	fields := strings.Fields(string(out))
	if len(fields) != 2 {
		return "unknown"
	}
	return fields[0] + "/" + fields[1]
}
