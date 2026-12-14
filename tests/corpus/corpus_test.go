package corpus_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestCorpusManifest validates the checked-in corpus without running Python or
// clang. It catches a missing program, an unlisted directory, a stale
// multi-file marker or an expected failure that pins nothing.
func TestCorpusManifest(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatalf("resolving corpus root: %v", err)
	}
	config, err := loadManifest(filepath.Join(root, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if problems := validateCorpus(root, config); len(problems) > 0 {
		t.Fatalf("corpus manifest is invalid:\n  %s", strings.Join(problems, "\n  "))
	}
}

// TestRealWorldCorpus runs every corpus program under CPython and Scute and
// compares stdout, stderr and exit status. Programs without an expected
// failure must agree exactly. Expected failures are counted separately and
// must still exhibit their pinned symptom; a fixed program makes the
// expectation stale and fails the test.
func TestRealWorldCorpus(t *testing.T) {
	python := requireCPython(t)
	requireClang(t)

	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatalf("resolving corpus root: %v", err)
	}
	config, err := loadManifest(filepath.Join(root, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if problems := validateCorpus(root, config); len(problems) > 0 {
		t.Fatalf("corpus manifest is invalid:\n  %s", strings.Join(problems, "\n  "))
	}

	scute := buildScuteBinary(t)

	programs := append([]program(nil), config.Programs...)
	sort.Slice(programs, func(i, j int) bool { return programs[i].Name < programs[j].Name })

	var total tally
	byCategory := map[string]*tally{}
	for _, p := range programs {
		p := p
		t.Run(p.Name, func(t *testing.T) {
			outcome := runCorpusProgram(t, p, python, scute, root)
			total.add(outcome)
			if byCategory[p.Category] == nil {
				byCategory[p.Category] = &tally{}
			}
			byCategory[p.Category].add(outcome)
		})
	}

	t.Logf("corpus summary: total=%d pass=%d expected-failure=%d (boundary=%d defect=%d) unexpected-failure=%d skipped=0",
		total.pass+total.boundary+total.defect+total.failed,
		total.pass, total.boundary+total.defect, total.boundary, total.defect, total.failed)

	categories := make([]string, 0, len(byCategory))
	for category := range byCategory {
		categories = append(categories, category)
	}
	sort.Strings(categories)
	for _, category := range categories {
		counts := byCategory[category]
		t.Logf("corpus category %q: pass=%d expected-failure=%d unexpected-failure=%d",
			category, counts.pass, counts.boundary+counts.defect, counts.failed)
	}
	if total.failed > 0 {
		t.Errorf("corpus has %d unexpected failure(s); see the failing subtests above", total.failed)
	}
}

type outcome int

const (
	outcomePass outcome = iota
	outcomeExpectedBoundary
	outcomeExpectedDefect
	outcomeUnexpected
)

type tally struct {
	pass, boundary, defect, failed int
}

func (c *tally) add(outcome outcome) {
	switch outcome {
	case outcomePass:
		c.pass++
	case outcomeExpectedBoundary:
		c.boundary++
	case outcomeExpectedDefect:
		c.defect++
	default:
		c.failed++
	}
}

type runResult struct {
	stdout string
	stderr string
	exit   int
}

func runCorpusProgram(t *testing.T, p program, python, scute, root string) outcome {
	t.Helper()
	dir := filepath.Join(root, "programs", p.Name)

	want := runCPythonProgram(t, python, dir, p.Name)
	if want.exit != 0 || want.stderr != "" {
		t.Errorf("program %s is not CPython-clean (exit %d, stderr %q); the corpus baseline must exit 0 with empty stderr",
			p.Name, want.exit, want.stderr)
		return outcomeUnexpected
	}

	got := runScuteProgram(t, scute, dir, p.Name)
	matches := got.exit == want.exit && got.stdout == want.stdout && got.stderr == want.stderr

	if p.ExpectedFailure == nil {
		if !matches {
			t.Errorf("program %s disagrees with CPython\n%s", p.Name, describeMismatch(want, got))
			return outcomeUnexpected
		}
		t.Logf("pass: %s", p.Category)
		return outcomePass
	}

	if matches {
		t.Errorf("stale expected failure for %s: Scute now matches CPython; remove the expectation and update docs/PHASE7_REPORT.md", p.Name)
		return outcomeUnexpected
	}
	if problems := expectedFailureProblems(p.ExpectedFailure, got); len(problems) > 0 {
		t.Errorf("program %s no longer shows its pinned expected failure:\n  %s\n%s",
			p.Name, strings.Join(problems, "\n  "), describeRun(want, got))
		return outcomeUnexpected
	}
	t.Logf("expected failure (%s): %s", p.ExpectedFailure.Kind, p.ExpectedFailure.Reason)
	if p.ExpectedFailure.Kind == "boundary" {
		return outcomeExpectedBoundary
	}
	return outcomeExpectedDefect
}

func expectedFailureProblems(ef *expectedFailure, got runResult) []string {
	var problems []string
	if ef.ScuteExit != nil && got.exit != *ef.ScuteExit {
		problems = append(problems, fmt.Sprintf("exit = %d, want %d", got.exit, *ef.ScuteExit))
	}
	for _, want := range ef.ErrorContains {
		if !strings.Contains(got.stderr, want) {
			problems = append(problems, fmt.Sprintf("stderr does not contain %q", want))
		}
	}
	for _, want := range ef.StdoutContains {
		if !strings.Contains(got.stdout, want) {
			problems = append(problems, fmt.Sprintf("stdout does not contain %q", want))
		}
	}
	return problems
}

func describeMismatch(want, got runResult) string {
	return describeRun(want, got) + strings.Join([]string{
		"--- scute stdout ---",
		got.stdout,
		"--- CPython stdout ---",
		want.stdout,
	}, "\n")
}

func describeRun(want, got runResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "exit: scute=%d cpython=%d\n", got.exit, want.exit)
	if got.stderr != "" {
		fmt.Fprintf(&b, "--- scute stderr ---\n%s\n", got.stderr)
	}
	if want.stderr != "" {
		fmt.Fprintf(&b, "--- CPython stderr ---\n%s\n", want.stderr)
	}
	return b.String()
}

func runCPythonProgram(t *testing.T, python, dir, name string) runResult {
	t.Helper()
	cmd := exec.Command(python, "main.py")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"PYTHONHASHSEED=0",
		"PYTHONDONTWRITEBYTECODE=1",
		"PYTHONIOENCODING=utf-8",
	)
	return captureCommand(cmd, name, "CPython")
}

func runScuteProgram(t *testing.T, scute, dir, name string) runResult {
	t.Helper()
	cmd := exec.Command(scute, "run", "main.py")
	cmd.Dir = dir
	return captureCommand(cmd, name, "scute")
}

func captureCommand(cmd *exec.Cmd, name, tool string) runResult {
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	result := runResult{
		stdout: normalizeNewlines(stdout.String()),
		stderr: normalizeNewlines(stderr.String()),
	}
	if err == nil {
		return result
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok {
		result.exit = -1
		result.stderr += fmt.Sprintf("\n%s: running %s failed: %v\n", tool, name, err)
		return result
	}
	result.exit = exitErr.ExitCode()
	return result
}

// normalizeNewlines makes comparison platform-independent. Python's text-mode
// stdout uses CRLF on Windows; Scute emits LF.
func normalizeNewlines(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

// requireCPython finds CPython >= 3.12. An explicit SCUTE_PYTHON that cannot
// be used is a hard failure; an unset environment skips cleanly.
func requireCPython(t *testing.T) string {
	t.Helper()

	explicit := os.Getenv("SCUTE_PYTHON")
	candidates := []string{"python3"}
	if explicit != "" {
		candidates = []string{explicit}
	}

	var problems []string
	for _, candidate := range candidates {
		path, err := exec.LookPath(candidate)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: not found", candidate))
			continue
		}
		out, err := exec.Command(path, "-c", "import sys; print('%d.%d' % sys.version_info[:2])").Output()
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: cannot run (%v)", path, err))
			continue
		}
		version := strings.TrimSpace(string(out))
		major, minor, ok := parseMajorMinor(version)
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: unreadable version %q", path, version))
			continue
		}
		if major == 3 && minor >= 12 {
			return path
		}
		problems = append(problems, fmt.Sprintf("%s: Python %s is older than 3.12", path, version))
	}

	detail := strings.Join(problems, "; ")
	if explicit != "" {
		t.Fatalf("SCUTE_PYTHON=%q is not usable: %s", explicit, detail)
	}
	t.Skipf("no CPython >= 3.12 available (%s); set SCUTE_PYTHON to run the corpus", detail)
	return ""
}

func parseMajorMinor(version string) (major, minor int, ok bool) {
	parts := strings.Split(version, ".")
	if len(parts) != 2 {
		return 0, 0, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return major, minor, true
}

// requireClang skips the execution test when no compiler is available. The
// corpus cannot produce native evidence without one.
func requireClang(t *testing.T) {
	t.Helper()
	candidate := os.Getenv("SCUTE_CLANG")
	if candidate == "" {
		candidate = "clang"
	}
	if _, err := exec.LookPath(candidate); err != nil {
		t.Skipf("clang is required to run the native corpus: %v", err)
	}
}

// buildScuteBinary builds the CLI once for the whole corpus run.
func buildScuteBinary(t *testing.T) string {
	t.Helper()
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("resolving repository root: %v", err)
	}
	bin := filepath.Join(t.TempDir(), "scute")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/scute")
	cmd.Dir = repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building scute: %v\n%s", err, out)
	}
	return bin
}
