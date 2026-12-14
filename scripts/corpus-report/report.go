package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

type manifestConfig struct {
	Schema      int       `json:"schema"`
	Description string    `json:"description"`
	Programs    []program `json:"programs"`
}

type program struct {
	Name            string           `json:"name"`
	Category        string           `json:"category"`
	MultiFile       bool             `json:"multi_file,omitempty"`
	ExpectedFailure *expectedFailure `json:"expected_failure,omitempty"`
}

type expectedFailure struct {
	Kind           string   `json:"kind"`
	Reason         string   `json:"reason"`
	ScuteExit      *int     `json:"scute_exit"`
	ErrorContains  []string `json:"error_contains,omitempty"`
	StdoutContains []string `json:"stdout_contains,omitempty"`
}

func loadManifest(path string) (*manifestConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading corpus manifest: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var config manifestConfig
	if err := decoder.Decode(&config); err != nil {
		return nil, fmt.Errorf("decoding corpus manifest: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("corpus manifest has trailing data")
	}
	return &config, nil
}

func validateManifest(config *manifestConfig) []string {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}
	if config.Schema != 1 {
		add("manifest schema is %d, want 1", config.Schema)
	}
	if len(config.Programs) == 0 {
		add("manifest lists no programs")
	}
	seen := make(map[string]bool, len(config.Programs))
	for _, p := range config.Programs {
		if strings.TrimSpace(p.Name) == "" {
			add("program has an empty name")
			continue
		}
		if seen[p.Name] {
			add("duplicate program %q", p.Name)
		}
		seen[p.Name] = true
		if strings.TrimSpace(p.Category) == "" {
			add("program %s has no category", p.Name)
		}
		if p.ExpectedFailure != nil {
			kind := p.ExpectedFailure.Kind
			if kind != "boundary" && kind != "defect" {
				add("program %s has invalid expected_failure kind %q", p.Name, kind)
			}
			if strings.TrimSpace(p.ExpectedFailure.Reason) == "" {
				add("program %s expected_failure has no reason", p.Name)
			}
		}
	}
	return problems
}

const (
	outcomePass       = "pass"
	outcomeBoundary   = "expected failure (boundary)"
	outcomeDefect     = "expected failure (defect)"
	outcomeUnexpected = "unexpected failure"
	outcomeNotRun     = "not run"
)

type corpusCounts struct {
	pass       int
	boundary   int
	defect     int
	unexpected int
	notRun     int
}

func (c corpusCounts) total() int {
	return c.pass + c.boundary + c.defect + c.unexpected + c.notRun
}

type programOutcome struct {
	program  program
	outcome  string
	reason   string
	messages []string
}

type reportResult struct {
	outcomes []programOutcome
	byName   map[string]programOutcome
}

func (r reportResult) counts() corpusCounts {
	var c corpusCounts
	for _, o := range r.outcomes {
		switch o.outcome {
		case outcomePass:
			c.pass++
		case outcomeBoundary:
			c.boundary++
		case outcomeDefect:
			c.defect++
		case outcomeUnexpected:
			c.unexpected++
		default:
			c.notRun++
		}
	}
	return c
}

func buildReportResult(config *manifestConfig, results map[string]*testResult) reportResult {
	sortedPrograms := append([]program(nil), config.Programs...)
	sort.SliceStable(sortedPrograms, func(i, j int) bool {
		if sortedPrograms[i].Name != sortedPrograms[j].Name {
			return sortedPrograms[i].Name < sortedPrograms[j].Name
		}
		return sortedPrograms[i].Category < sortedPrograms[j].Category
	})

	result := reportResult{
		outcomes: make([]programOutcome, 0, len(sortedPrograms)),
		byName:   make(map[string]programOutcome, len(sortedPrograms)),
	}
	for _, p := range sortedPrograms {
		sub := results[corpusTest+"/"+p.Name]
		outcome := programOutcome{program: p, outcome: outcomeNotRun, reason: "no result reported"}
		if sub != nil {
			outcome.messages = sub.messages
			switch sub.action {
			case "pass":
				switch {
				case p.ExpectedFailure == nil:
					outcome.outcome = outcomePass
					outcome.reason = "exact CPython match"
				case p.ExpectedFailure.Kind == "boundary":
					outcome.outcome = outcomeBoundary
					outcome.reason = p.ExpectedFailure.Reason
				default:
					outcome.outcome = outcomeDefect
					outcome.reason = p.ExpectedFailure.Reason
				}
			case "fail":
				outcome.outcome = outcomeUnexpected
				outcome.reason = "disagrees with CPython or expectation is stale; see failure output"
			case "skip":
				outcome.outcome = outcomeNotRun
				outcome.reason = "skipped by the corpus runner"
			default:
				outcome.outcome = outcomeNotRun
				outcome.reason = "no result reported"
			}
		}
		result.outcomes = append(result.outcomes, outcome)
		result.byName[p.Name] = outcome
	}
	return result
}

type reportInput struct {
	root          string
	config        *manifestConfig
	pythonVersion string
	pythonCommand string
	result        reportResult
	harnessErr    error
	harnessLog    string
}

func renderReport(in reportInput) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }

	w("# Scute real-world corpus report\n\n")
	w("Generated by `scripts/corpus-report.sh` from `tests/corpus/`. It records the ")
	w("actual output of the corpus differential runner. Expected failures are ")
	w("documented boundaries or defects, not passes, and no compatibility percentage ")
	w("is computed; see `docs/PHASE7_REPORT.md` and `docs/CONFORMANCE.md`.\n\n")

	w("| Field | Value |\n")
	w("|-------|-------|\n")
	writeRow(w, "Commit", gitDescribe(in.root))
	writeRow(w, "Go", goVersion())
	writeRow(w, "CPython", fmt.Sprintf("%s (`%s`)", in.pythonVersion, in.pythonCommand))
	writeRow(w, "Host", hostPlatform())
	writeRow(w, "clang", clangVersion())
	w("\n")

	counts := in.result.counts()
	w("## Summary\n\n")
	w("| Outcome | Count |\n")
	w("|---------|------:|\n")
	w("| Pass (exact CPython match) | %d |\n", counts.pass)
	w("| Expected failure (boundary) | %d |\n", counts.boundary)
	w("| Expected failure (defect) | %d |\n", counts.defect)
	w("| Unexpected failure | %d |\n", counts.unexpected)
	w("| Not run | %d |\n", counts.notRun)
	w("| Total | %d |\n\n", counts.total())
	w("%s\n\n", overallStatement(counts, in.harnessErr))

	writeCategoryTable(w, in.result)
	writeProgramTable(w, in.result)
	writeFailureSection(w, in.result)

	if in.harnessErr != nil {
		w("## Harness error\n\n")
		w("The Go test command failed before producing a complete result set:\n\n")
		w("```\n%s\n```\n\n", codeFence(in.harnessLog))
	}

	w("## Reproduce\n\n")
	w("```sh\n")
	w("SCUTE_PYTHON=%s go test ./tests/corpus -run %s -v -count=1\n",
		shellQuote(in.pythonCommand), corpusTest)
	w("```\n")
	return b.String()
}

func writeRow(w func(string, ...any), label, value string) {
	w("| %s | %s |\n", label, escapeCell(value))
}

func overallStatement(c corpusCounts, harnessErr error) string {
	if harnessErr != nil {
		return "**Status: FAIL** — the corpus harness did not complete; see the harness error below."
	}
	if c.unexpected > 0 {
		return fmt.Sprintf("**Status: FAIL** — %d corpus program(s) had unexpected failures.", c.unexpected)
	}
	if c.notRun > 0 {
		return fmt.Sprintf("**Status: incomplete** — %d corpus program(s) did not report a result.", c.notRun)
	}
	if c.boundary+c.defect > 0 {
		return fmt.Sprintf(
			"**Status: no unexpected failures** — %d of %d programs matched CPython exactly; "+
				"%d documented boundary and %d documented defect expected failures are not passes.",
			c.pass, c.total(), c.boundary, c.defect)
	}
	return fmt.Sprintf("**Status: no failures** — all %d corpus programs matched CPython exactly.", c.total())
}

func writeCategoryTable(w func(string, ...any), result reportResult) {
	type categoryCounts struct {
		pass, boundary, defect, unexpected, notRun int
	}
	byCategory := make(map[string]*categoryCounts)
	for _, o := range result.outcomes {
		key := o.program.Category
		c := byCategory[key]
		if c == nil {
			c = &categoryCounts{}
			byCategory[key] = c
		}
		switch o.outcome {
		case outcomePass:
			c.pass++
		case outcomeBoundary:
			c.boundary++
		case outcomeDefect:
			c.defect++
		case outcomeUnexpected:
			c.unexpected++
		default:
			c.notRun++
		}
	}
	categories := make([]string, 0, len(byCategory))
	for category := range byCategory {
		categories = append(categories, category)
	}
	sort.Strings(categories)

	w("## Results by category\n\n")
	w("| Category | Pass | Expected boundary | Expected defect | Unexpected | Not run | Total |\n")
	w("|----------|-----:|------------------:|----------------:|-----------:|--------:|------:|\n")
	for _, category := range categories {
		c := byCategory[category]
		total := c.pass + c.boundary + c.defect + c.unexpected + c.notRun
		w("| %s | %d | %d | %d | %d | %d | %d |\n",
			escapeCell(category), c.pass, c.boundary, c.defect, c.unexpected, c.notRun, total)
	}
	w("\n")
}

func writeProgramTable(w func(string, ...any), result reportResult) {
	w("## Per-program results\n\n")
	w("| Program | Category | Outcome | Reason |\n")
	w("|---------|----------|---------|--------|\n")
	for _, o := range result.outcomes {
		reason := o.reason
		if reason == "" {
			reason = "—"
		}
		w("| `%s` | %s | %s | %s |\n",
			o.program.Name, escapeCell(o.program.Category), o.outcome, escapeCell(reason))
	}
	w("\n")
}

func writeFailureSection(w func(string, ...any), result reportResult) {
	var lines []string
	for _, o := range result.outcomes {
		if o.outcome != outcomeUnexpected {
			continue
		}
		message := strings.Join(o.messages, " ")
		if message == "" {
			message = "no failure output captured"
		}
		lines = append(lines, fmt.Sprintf("- `%s` — %s", o.program.Name, message))
	}
	if len(lines) == 0 {
		return
	}
	w("## Unexpected failures\n\n")
	for _, line := range lines {
		w("%s\n", line)
	}
	w("\n")
}

func printFailures(w io.Writer, config *manifestConfig, result reportResult) {
	names := make([]string, 0, len(config.Programs))
	for _, p := range config.Programs {
		names = append(names, p.Name)
	}
	sort.Strings(names)
	for _, name := range names {
		o, ok := result.byName[name]
		if !ok || o.outcome != outcomeUnexpected {
			continue
		}
		fmt.Fprintf(w, "FAIL %s/%s\n", corpusTest, name)
		for _, message := range o.messages {
			fmt.Fprintf(w, "  %s\n", message)
		}
	}
}
