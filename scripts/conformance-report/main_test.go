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
