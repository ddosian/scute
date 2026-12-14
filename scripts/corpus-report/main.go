// Command corpus-report runs Scute's real-world corpus differential test and
// writes a deterministic Markdown report.
//
// The report records the measured corpus outcome: exact CPython matches,
// documented expected failures (boundaries and defects) and unexpected
// failures are kept separate. Expected failures are never counted as passes.
// Output omits timestamps and elapsed times so runs of the same commit with the
// same toolchains produce the same file.
//
// Use scripts/corpus-report.sh as the supported entry point. See
// docs/CONFORMANCE.md and docs/PHASE7_REPORT.md.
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
	"strconv"
	"strings"
)

const corpusTest = "TestRealWorldCorpus"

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
		fmt.Fprintln(os.Stderr, "corpus-report:", err)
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
	config, err := loadManifest(filepath.Join(root, "tests", "corpus", "manifest.json"))
	if err != nil {
		return err
	}
	if problems := validateManifest(config); len(problems) > 0 {
		return fmt.Errorf("corpus manifest is invalid:\n  %s", strings.Join(problems, "\n  "))
	}

	results, harnessLog, harnessErr := runCorpus(root, pythonPath)
	reportResult := buildReportResult(config, results)
	if harnessErr != nil && reportResult.counts().unexpected == 0 && reportResult.counts().notRun == 0 {
		harnessErr = nil
	}

	report := renderReport(reportInput{
		root:          root,
		config:        config,
		pythonVersion: pythonVersion,
		pythonCommand: python,
		result:        reportResult,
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

	c := reportResult.counts()
	summary := fmt.Sprintf(
		"corpus pass=%d expected-boundary=%d expected-defect=%d unexpected=%d not-run=%d -> %s",
		c.pass, c.boundary, c.defect, c.unexpected, c.notRun, displayPath(opts.out),
	)
	fmt.Fprintln(os.Stderr, summary)
	printFailures(os.Stderr, config, reportResult)

	if harnessErr != nil {
		return fmt.Errorf("corpus harness failed: %w", harnessErr)
	}
	if c.unexpected > 0 {
		return errors.New("corpus has unexpected failures; see the report")
	}
	if c.notRun > 0 {
		return errors.New("some corpus programs did not report a result; see the report")
	}
	return nil
}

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

type jsonEvent struct {
	Action string
	Test   string
	Output string
}

type testResult struct {
	action   string
	messages []string
}

func runCorpus(root, pythonPath string) (map[string]*testResult, string, error) {
	cmd := exec.Command("go", "test", "-json", "-count=1", "-run", "^"+corpusTest+"$", "./tests/corpus")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "SCUTE_PYTHON="+pythonPath)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	results := make(map[string]*testResult)
	var packageLog strings.Builder
	dec := json.NewDecoder(bytes.NewReader(stdout.Bytes()))
	for {
		var ev jsonEvent
		if err := dec.Decode(&ev); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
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

func escapeCell(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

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
		return "not found (corpus cannot run without clang)"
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
