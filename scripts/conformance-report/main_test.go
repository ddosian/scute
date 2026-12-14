package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseMajorMinor(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in           string
		major, minor int
		ok           bool
	}{
		{"3.12", 3, 12, true},
		{"3.15.2", 3, 15, true},
		{"2.7", 2, 7, true},
		{"3", 0, 0, false},
		{"three.twelve", 0, 0, false},
	}
	for _, tc := range cases {
		major, minor, ok := parseMajorMinor(tc.in)
		if major != tc.major || minor != tc.minor || ok != tc.ok {
			t.Errorf("parseMajorMinor(%q) = (%d, %d, %v), want (%d, %d, %v)",
				tc.in, major, minor, ok, tc.major, tc.minor, tc.ok)
		}
	}
}

func TestCleanMessage(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"=== RUN   TestThing\n":                          "",
		"=== PAUSE TestThing\n":                          "",
		"--- SKIP: TestThing (0.01s)\n":                  "",
		"PASS\n":                                         "",
		"    harness_test.go:110: native: no support\n":  "native: no support",
		"    some_test.go:9: want 1, got 2\n":            "want 1, got 2",
		"    ordinary output with a colon: still kept\n": "ordinary output with a colon: still kept",
	}
	for input, want := range cases {
		if got := cleanMessage(input); got != want {
			t.Errorf("cleanMessage(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSuiteCounts(t *testing.T) {
	t.Parallel()
	fixtures := []string{"a.py", "b.py", "c.py", "d.py"}
	results := map[string]*testResult{
		nativeTest:           {action: "pass"},
		nativeTest + "/a.py": {action: "pass"},
		nativeTest + "/b.py": {action: "skip", messages: []string{"unsupported"}},
		nativeTest + "/c.py": {action: "fail", messages: []string{"wrong output"}},
	}
	s := newSuite(nativeTest, fixtures, results)

	if got, want := s.resultLabel(), "pass"; got != want {
		t.Errorf("resultLabel = %q, want %q", got, want)
	}
	if got, want := s.statusOf("d.py"), "not run"; got != want {
		t.Errorf("statusOf(d.py) = %q, want %q", got, want)
	}
	c := s.counts()
	if c.pass != 1 || c.skip != 1 || c.fail != 1 || c.notRun != 1 || c.total() != 4 {
		t.Errorf("counts = %+v, want pass=1 skip=1 fail=1 not-run=1 total=4", c)
	}
}

func TestAreaAndCounts(t *testing.T) {
	t.Parallel()
	fixtures := []string{"semantics/a.py", "semantics/b.py", "exceptions/c.py", "root.py"}
	if got, want := strings.Join(fixtureAreas(fixtures), ","), "(root),exceptions,semantics"; got != want {
		t.Fatalf("fixtureAreas = %q, want %q", got, want)
	}
	results := map[string]*testResult{
		nativeTest:                      {action: "pass"},
		nativeTest + "/semantics/a.py":  {action: "pass"},
		nativeTest + "/semantics/b.py":  {action: "skip", messages: []string{"unsupported"}},
		nativeTest + "/exceptions/c.py": {action: "fail"},
	}
	s := newSuite(nativeTest, fixtures, results)
	if got := s.areaCounts(fixtures, "semantics"); got.pass != 1 || got.skip != 1 || got.total() != 2 {
		t.Errorf("semantics counts = %+v, want pass=1 skip=1 total=2", got)
	}
	if got := s.areaCounts(fixtures, "exceptions"); got.fail != 1 || got.total() != 1 {
		t.Errorf("exceptions counts = %+v, want fail=1 total=1", got)
	}
	if got := s.areaCounts(fixtures, "(root)"); got.notRun != 1 || got.total() != 1 {
		t.Errorf("root counts = %+v, want not-run=1 total=1", got)
	}
}

func TestOverallStatement(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		goldens []*testResult
		native  []*testResult
		want    string
	}{
		{
			name:    "failure",
			goldens: []*testResult{{action: "pass"}},
			native:  []*testResult{{action: "fail"}},
			want:    "**Status: FAIL**",
		},
		{
			name:    "incomplete",
			goldens: []*testResult{{action: "pass"}},
			native:  []*testResult{{action: "skip"}, {}},
			want:    "**Status: incomplete**",
		},
		{
			name:    "all skipped",
			goldens: []*testResult{{action: "pass"}},
			native:  []*testResult{{action: "skip"}, {action: "skip"}},
			want:    "no evidence of execution compatibility",
		},
		{
			name:    "mixed",
			goldens: []*testResult{{action: "pass"}},
			native:  []*testResult{{action: "pass"}, {action: "skip"}},
			want:    "1 of 2 fixtures ran natively",
		},
		{
			name:    "all passed",
			goldens: []*testResult{{action: "pass"}},
			native:  []*testResult{{action: "pass"}, {action: "pass"}},
			want:    "all 2 fixtures ran natively",
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fixtures := []string{"a.py", "b.py"}
			goldenResults := map[string]*testResult{goldenTest: {action: "pass"}}
			nativeResults := map[string]*testResult{nativeTest: {action: "pass"}}
			for _, fixture := range fixtures {
				goldenResults[goldenTest+"/"+fixture] = &testResult{action: "pass"}
			}
			for i, r := range tc.goldens {
				goldenResults[goldenTest+"/"+fixtures[i]] = r
			}
			for i, r := range tc.native {
				nativeResults[nativeTest+"/"+fixtures[i]] = r
			}
			g := newSuite(goldenTest, fixtures, goldenResults)
			n := newSuite(nativeTest, fixtures, nativeResults)
			if got := overallStatement(g, n, nil); !strings.Contains(got, tc.want) {
				t.Errorf("overallStatement = %q, want substring %q", got, tc.want)
			}
		})
	}
}

func TestFindFixtures(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, "tests", "fixtures", "semantics")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"b.py", "a.py"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("pass\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "a.out"), []byte("pass\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hidden := filepath.Join(root, "tests", "fixtures", ".hidden")
	if err := os.MkdirAll(hidden, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hidden, "ignored.py"), []byte("pass\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := findFixtures(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"semantics/a.py", "semantics/b.py"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("findFixtures = %v, want %v", got, want)
	}
}

func TestRenderReportIsDeterministic(t *testing.T) {
	t.Parallel()
	fixtures := []string{"a.py", "b.py"}
	goldenResults := map[string]*testResult{
		goldenTest:           {action: "pass"},
		goldenTest + "/a.py": {action: "pass"},
		goldenTest + "/b.py": {action: "pass"},
	}
	nativeResults := map[string]*testResult{
		nativeTest:           {action: "pass"},
		nativeTest + "/a.py": {action: "pass"},
		nativeTest + "/b.py": {action: "skip", messages: []string{"unsupported"}},
	}
	in := reportInput{
		root:          t.TempDir(),
		fixtures:      fixtures,
		pythonVersion: "3.12.0",
		pythonCommand: "python3",
		goldens:       newSuite(goldenTest, fixtures, goldenResults),
		native:        newSuite(nativeTest, fixtures, nativeResults),
		packages: []workPackage{
			{ID: "P7.00", Title: "Baseline", Fixtures: fixtures, Evidence: "test evidence"},
		},
	}
	first := renderReport(in)
	second := renderReport(in)
	if first != second {
		t.Fatal("renderReport is not deterministic")
	}
	for _, want := range []string{
		"| `a.py` | pass | pass |",
		"| `b.py` | pass | skip |",
		"1 of 2 fixtures ran natively",
		"unsupported",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("report missing %q", want)
		}
	}
}

func TestSortedPackages(t *testing.T) {
	t.Parallel()
	packages := []workPackage{
		{ID: "P7.10"},
		{ID: "P7.04b"},
		{ID: "P7.00"},
		{ID: "P7.04a"},
	}
	var ids []string
	for _, pkg := range sortedPackages(packages) {
		ids = append(ids, pkg.ID)
	}
	if got, want := strings.Join(ids, ","), "P7.00,P7.04a,P7.04b,P7.10"; got != want {
		t.Errorf("sortedPackages = %s, want %s", got, want)
	}
}

func TestValidatePackageManifest(t *testing.T) {
	t.Parallel()
	fixtures := []string{"semantics/a.py", "semantics/b.py"}
	valid := func() []workPackage {
		return []workPackage{
			{ID: "P7.00", Title: "Baseline", Fixtures: []string{"semantics/a.py"}, Evidence: "a"},
			{ID: "P7.01", Title: "Next", Fixtures: []string{"semantics/b.py"}, Evidence: "b"},
		}
	}
	cases := []struct {
		name     string
		packages []workPackage
		fixtures []string
		shared   map[string]string
		want     string
	}{
		{
			name:     "valid",
			packages: valid(),
			fixtures: fixtures,
		},
		{
			name: "duplicate package id",
			packages: append(valid(), workPackage{
				ID: "P7.00", Title: "Duplicate", Evidence: "duplicate",
			}),
			fixtures: fixtures,
			want:     "duplicate package id P7.00",
		},
		{
			name: "package outside range",
			packages: append(valid(), workPackage{
				ID: "P7.35", Title: "Future", Evidence: "future",
			}),
			fixtures: fixtures,
			want:     "outside P7.00-P7.34",
		},
		{
			name: "malformed package id",
			packages: append(valid(), workPackage{
				ID: "P7.4", Title: "Malformed", Evidence: "malformed",
			}),
			fixtures: fixtures,
			want:     "not a P7.NN id",
		},
		{
			name: "missing fixture",
			packages: []workPackage{
				{ID: "P7.00", Title: "Baseline", Fixtures: []string{"semantics/a.py", "semantics/missing.py"}, Evidence: "a"},
				{ID: "P7.01", Title: "Next", Fixtures: []string{"semantics/b.py"}, Evidence: "b"},
			},
			fixtures: fixtures,
			want:     "maps missing fixture semantics/missing.py",
		},
		{
			name: "fixture listed twice",
			packages: []workPackage{
				{ID: "P7.00", Title: "Baseline", Fixtures: []string{"semantics/a.py", "semantics/a.py"}, Evidence: "a"},
				{ID: "P7.01", Title: "Next", Fixtures: []string{"semantics/b.py"}, Evidence: "b"},
			},
			fixtures: fixtures,
			want:     "lists fixture semantics/a.py twice",
		},
		{
			name: "unmapped fixture",
			packages: []workPackage{
				{ID: "P7.00", Title: "Baseline", Fixtures: []string{"semantics/a.py"}, Evidence: "a"},
			},
			fixtures: fixtures,
			want:     "fixture semantics/b.py is not mapped",
		},
		{
			name: "duplicate ownership without intent",
			packages: []workPackage{
				{ID: "P7.00", Title: "Baseline", Fixtures: []string{"semantics/a.py"}, Evidence: "a"},
				{ID: "P7.01", Title: "Next", Fixtures: []string{"semantics/a.py", "semantics/b.py"}, Evidence: "b"},
			},
			fixtures: fixtures,
			want:     "without an intentional-sharing entry",
		},
		{
			name: "intentional duplicate ownership",
			packages: []workPackage{
				{ID: "P7.00", Title: "Baseline", Fixtures: []string{"semantics/a.py"}, Evidence: "a"},
				{ID: "P7.01", Title: "Next", Fixtures: []string{"semantics/a.py", "semantics/b.py"}, Evidence: "b"},
			},
			fixtures: fixtures,
			shared:   map[string]string{"semantics/a.py": "shared evidence"},
		},
		{
			name: "stale shared entry",
			packages: []workPackage{
				{ID: "P7.00", Title: "Baseline", Fixtures: []string{"semantics/a.py"}, Evidence: "a"},
				{ID: "P7.01", Title: "Next", Fixtures: []string{"semantics/b.py"}, Evidence: "b"},
			},
			fixtures: fixtures,
			shared:   map[string]string{"semantics/a.py": "shared evidence"},
			want:     "listed as shared but owned by 1",
		},
		{
			name: "missing title",
			packages: []workPackage{
				{ID: "P7.00", Fixtures: []string{"semantics/a.py"}, Evidence: "a"},
				{ID: "P7.01", Title: "Next", Fixtures: []string{"semantics/b.py"}, Evidence: "b"},
			},
			fixtures: fixtures,
			want:     "has no title",
		},
		{
			name: "missing evidence",
			packages: []workPackage{
				{ID: "P7.00", Title: "Baseline", Fixtures: []string{"semantics/a.py"}},
				{ID: "P7.01", Title: "Next", Fixtures: []string{"semantics/b.py"}, Evidence: "b"},
			},
			fixtures: fixtures,
			want:     "has no acceptance evidence note",
		},
		{
			name: "package without fixtures is valid",
			packages: []workPackage{
				{ID: "P7.12", Title: "Gap", Evidence: "no differential fixture yet"},
			},
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			shared := tc.shared
			if shared == nil {
				shared = map[string]string{}
			}
			problems := validatePackageManifestWithShared(tc.packages, tc.fixtures, shared)
			if tc.want == "" {
				if len(problems) != 0 {
					t.Fatalf("unexpected problems: %v", problems)
				}
				return
			}
			if !strings.Contains(strings.Join(problems, "\n"), tc.want) {
				t.Errorf("problems = %v, want substring %q", problems, tc.want)
			}
		})
	}
}

func TestPhase7ManifestMatchesFixtures(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	fixtures, err := findFixtures(root)
	if err != nil {
		t.Fatal(err)
	}
	if problems := validatePackageManifest(phase7Packages, fixtures); len(problems) > 0 {
		t.Fatalf("work-package manifest is invalid:\n  %s", strings.Join(problems, "\n  "))
	}
}

func TestPhase7ManifestCoversEveryPackageNumber(t *testing.T) {
	t.Parallel()
	seen := make(map[int]bool, len(phase7Packages))
	for _, pkg := range phase7Packages {
		number, _, ok := parsePackageID(pkg.ID)
		if !ok {
			t.Fatalf("package id %q is malformed", pkg.ID)
		}
		if number < 0 || number > 34 {
			t.Errorf("package %s is outside P7.00-P7.34", pkg.ID)
		}
		seen[number] = true
	}
	for number := 0; number <= 34; number++ {
		if !seen[number] {
			t.Errorf("manifest has no work package with number P7.%02d", number)
		}
	}
}

func TestRenderReportWorkPackageSection(t *testing.T) {
	t.Parallel()
	fixtures := []string{"semantics/a.py", "semantics/b.py"}
	packages := []workPackage{
		{ID: "P7.01", Title: "Second", Fixtures: []string{"semantics/b.py"}, Evidence: "second evidence"},
		{ID: "P7.00", Title: "Baseline", Fixtures: []string{"semantics/a.py"}, Evidence: "baseline evidence"},
		{ID: "P7.02", Title: "Empty", Evidence: "no differential fixture yet"},
	}
	goldenResults := map[string]*testResult{
		goldenTest:                     {action: "pass"},
		goldenTest + "/semantics/a.py": {action: "pass"},
		goldenTest + "/semantics/b.py": {action: "fail"},
	}
	nativeResults := map[string]*testResult{
		nativeTest:                     {action: "pass"},
		nativeTest + "/semantics/a.py": {action: "pass"},
		nativeTest + "/semantics/b.py": {action: "skip", messages: []string{"unsupported"}},
	}
	in := reportInput{
		root:          t.TempDir(),
		fixtures:      fixtures,
		pythonVersion: "3.12.0",
		pythonCommand: "python3",
		goldens:       newSuite(goldenTest, fixtures, goldenResults),
		native:        newSuite(nativeTest, fixtures, nativeResults),
		packages:      packages,
	}
	report := renderReport(in)
	for _, want := range []string{
		"## Results by work package",
		"| P7.00 | Baseline | semantics | 1 | 1/0/0/0 | 1/0/0/0 | baseline evidence |",
		"| P7.01 | Second | semantics | 1 | 0/1/0/0 | 0/0/1/0 | second evidence |",
		"| P7.02 | Empty | — | no fixtures | — | — | no differential fixture yet |",
		"**No differential fixtures yet:** P7.02.",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report missing %q", want)
		}
	}
	if strings.Index(report, "| P7.00 |") > strings.Index(report, "| P7.01 |") {
		t.Error("work-package rows are not sorted by package id")
	}
}

func TestEscapeCell(t *testing.T) {
	t.Parallel()
	if got, want := escapeCell("a|b\nc"), `a\|b c`; got != want {
		t.Errorf("escapeCell = %q, want %q", got, want)
	}
}

func TestCodeFence(t *testing.T) {
	t.Parallel()
	if got, want := codeFence("a\n```\nb"), "a\n'''\nb"; got != want {
		t.Errorf("codeFence = %q, want %q", got, want)
	}
}
