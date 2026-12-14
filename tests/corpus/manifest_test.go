package corpus_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// manifestConfig is the checked-in description of the real-world corpus.
//
// Every program is a directory under programs/ with a main.py entry point. A
// program either matches CPython exactly or carries an explicit expected
// failure pinning why Scute currently disagrees. An expected failure is not a
// pass: it records a known boundary or a known defect so the disagreement is
// visible, reproducible and removed deliberately once fixed.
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
	// Kind is "boundary" for a documented unsupported construct and "defect"
	// for a bug the corpus exposed. Both are reported as expected failures.
	Kind string `json:"kind"`
	// Reason explains the disagreement in one sentence.
	Reason string `json:"reason"`
	// ScuteExit is the exact exit status Scute must produce.
	ScuteExit *int `json:"scute_exit"`
	// ErrorContains and StdoutContains pin the observable symptom so a fix
	// makes the expectation stale instead of silently reclassifying it.
	ErrorContains  []string `json:"error_contains,omitempty"`
	StdoutContains []string `json:"stdout_contains,omitempty"`
}

var programNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// loadManifest decodes the manifest strictly: unknown fields and trailing data
// are errors so a typo cannot silently disable an expectation.
func loadManifest(path string) (*manifestConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading manifest: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var config manifestConfig
	if err := decoder.Decode(&config); err != nil {
		return nil, fmt.Errorf("decoding manifest: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("manifest has trailing data")
	}
	return &config, nil
}

// validateCorpus checks the manifest against the directories on disk and
// returns deterministic, human-readable problems. An empty result means the
// corpus and its expectations are structurally valid.
func validateCorpus(root string, config *manifestConfig) []string {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}

	if config.Schema != 1 {
		add("manifest schema is %d, want 1", config.Schema)
	}
	if strings.TrimSpace(config.Description) == "" {
		add("manifest has no description")
	}
	if len(config.Programs) == 0 {
		add("manifest lists no programs")
	}

	programsDir := filepath.Join(root, "programs")
	entries, err := os.ReadDir(programsDir)
	if err != nil {
		add("reading programs directory: %v", err)
		return sortedStrings(problems)
	}

	onDisk := map[string]bool{}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if !entry.IsDir() {
			add("programs/%s is not a program directory", entry.Name())
			continue
		}
		onDisk[entry.Name()] = true
	}

	seen := map[string]bool{}
	for _, p := range config.Programs {
		if !programNamePattern.MatchString(p.Name) {
			add("program name %q must match %s", p.Name, programNamePattern)
		}
		if seen[p.Name] {
			add("duplicate program %q", p.Name)
		}
		seen[p.Name] = true
		if strings.TrimSpace(p.Category) == "" {
			add("program %s has no category", p.Name)
		}
		if !onDisk[p.Name] {
			add("manifest lists program %s but programs/%s is missing", p.Name, p.Name)
			continue
		}
		problems = append(problems, validateProgramDir(root, p)...)
	}
	for name := range onDisk {
		if !seen[name] {
			add("programs/%s is not listed in the manifest", name)
		}
	}

	return sortedStrings(problems)
}

func validateProgramDir(root string, p program) []string {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}
	dir := filepath.Join(root, "programs", p.Name)
	mainPath := filepath.Join(dir, "main.py")
	if info, err := os.Stat(mainPath); err != nil || !info.Mode().IsRegular() {
		add("program %s has no main.py", p.Name)
	}

	otherFiles := 0
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "__pycache__" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".py") && path != mainPath {
			otherFiles++
		}
		return nil
	})
	if err != nil {
		add("walking program %s: %v", p.Name, err)
	}

	if p.MultiFile {
		if otherFiles == 0 {
			add("program %s is marked multi_file but has no modules besides main.py", p.Name)
		}
	} else if otherFiles > 0 {
		add("program %s is marked single-file but has %d other .py file(s)", p.Name, otherFiles)
	}

	if p.ExpectedFailure == nil {
		if strings.HasPrefix(p.Category, "boundary:") || strings.HasPrefix(p.Category, "defect:") {
			add("program %s has a boundary/defect category but no expected_failure", p.Name)
		}
		return problems
	}

	problems = append(problems, validateExpectedFailure(p)...)
	return problems
}

func validateExpectedFailure(p program) []string {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}
	ef := p.ExpectedFailure
	switch ef.Kind {
	case "boundary":
		if !strings.HasPrefix(p.Category, "boundary:") {
			add("program %s is a boundary failure but its category does not start with \"boundary:\"", p.Name)
		}
	case "defect":
		if !strings.HasPrefix(p.Category, "defect:") {
			add("program %s is a defect failure but its category does not start with \"defect:\"", p.Name)
		}
	default:
		add("program %s has expected_failure kind %q, want \"boundary\" or \"defect\"", p.Name, ef.Kind)
	}
	if strings.TrimSpace(ef.Reason) == "" {
		add("program %s has an expected failure with no reason", p.Name)
	}
	if ef.ScuteExit == nil {
		add("program %s has an expected failure with no scute_exit", p.Name)
	} else if ef.Kind == "boundary" && *ef.ScuteExit == 0 {
		add("program %s is a boundary failure but expects exit 0", p.Name)
	}
	if len(ef.ErrorContains)+len(ef.StdoutContains) == 0 {
		add("program %s has an expected failure with no pinned diagnostic", p.Name)
	}
	for _, want := range ef.ErrorContains {
		if strings.TrimSpace(want) == "" {
			add("program %s has an empty error_contains pin", p.Name)
		}
	}
	for _, want := range ef.StdoutContains {
		if strings.TrimSpace(want) == "" {
			add("program %s has an empty stdout_contains pin", p.Name)
		}
	}
	return problems
}

func sortedStrings(values []string) []string {
	sort.Strings(values)
	return values
}
