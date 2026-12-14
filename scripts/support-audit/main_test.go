package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeAuditRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeTestFile(t, root, "tests/fixtures/semantics/a.py", "print('a')\n")
	writeTestFile(t, root, "tests/fixtures/semantics/b.py", "print('b')\n")
	writeTestFile(t, root, "internal/native/foo_test.go", "package native\n\nfunc TestFoo(t *testing.T) {}\n\nfunc FuzzBar(f *testing.F) {}\n")
	return root
}

func supportTable(rows string) string {
	return "# Language Support\n\n## Native backend status\n\n" +
		"Intro paragraph.\n\n" +
		"| Feature | Status | Notes | Evidence |\n" +
		"|---------|--------|-------|----------|\n" +
		rows
}

func TestAuditMarkdownCases(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		row      string
		want     string
		wantRows int
		wantSup  int
	}{
		{
			name:     "valid path and test function",
			row:      "| Feature | Tested | notes | `tests/fixtures/semantics/a.py`, `internal/native/foo_test.go::TestFoo` |\n",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "valid fuzz function",
			row:      "| Feature | Fully supported | notes | `internal/native/foo_test.go::FuzzBar` |\n",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "valid glob",
			row:      "| Feature | Tested | notes | `tests/fixtures/semantics/*.py` |\n",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "non-claim without evidence",
			row:      "| Feature | In progress | notes | — |\n",
			wantRows: 1,
		},
		{
			name:     "unsupported without evidence",
			row:      "| Feature | Unsupported | notes |  |\n",
			wantRows: 1,
		},
		{
			name:     "explicit error without evidence",
			row:      "| Feature | Explicit error | notes | — |\n",
			wantRows: 1,
		},
		{
			name:     "missing evidence",
			row:      "| Feature | Tested | notes | — |\n",
			want:     "requires at least one evidence reference",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "empty evidence for supported row",
			row:      "| Feature | Tested (limited) | notes |  |\n",
			want:     "requires at least one evidence reference",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "nonexistent path",
			row:      "| Feature | Tested | notes | `tests/fixtures/semantics/missing.py` |\n",
			want:     `evidence path "tests/fixtures/semantics/missing.py" does not exist`,
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "nonexistent test function",
			row:      "| Feature | Tested | notes | `internal/native/foo_test.go::TestMissing` |\n",
			want:     "test function TestMissing not found in internal/native/foo_test.go",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "nonexistent test file",
			row:      "| Feature | Tested | notes | `internal/native/missing_test.go::TestFoo` |\n",
			want:     `evidence path "internal/native/missing_test.go" does not exist`,
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "invalid status",
			row:      "| Feature | Verified | notes | `tests/fixtures/semantics/a.py` |\n",
			want:     "invalid status",
			wantRows: 1,
		},
		{
			name:     "malformed status",
			row:      "| Feature | Testedish | notes | `tests/fixtures/semantics/a.py` |\n",
			want:     "invalid status",
			wantRows: 1,
		},
		{
			name:     "unbackticked evidence",
			row:      "| Feature | Tested | notes | tests/fixtures/semantics/a.py |\n",
			want:     "must be backticked",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "unterminated backtick",
			row:      "| Feature | Tested | notes | `tests/fixtures/semantics/a.py |\n",
			want:     "unterminated backtick",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "malformed test reference",
			row:      "| Feature | Tested | notes | `internal/native/foo_test.go::tester` |\n",
			want:     "invalid test function name",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "test function must be in test file",
			row:      "| Feature | Tested | notes | `tests/fixtures/semantics/a.py::TestFoo` |\n",
			want:     "must name a *_test.go file",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "directory evidence",
			row:      "| Feature | Tested | notes | `tests/fixtures` |\n",
			want:     "is a directory",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "parent traversal rejected",
			row:      "| Feature | Tested | notes | `../outside.py` |\n",
			want:     "must stay within the repository root",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "absolute path rejected",
			row:      "| Feature | Tested | notes | `/etc/passwd` |\n",
			want:     "must be relative to the repository root",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "glob without matches",
			row:      "| Feature | Tested | notes | `tests/fixtures/semantics/missing_*.py` |\n",
			want:     "matches no regular files",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "mixed separator rejected",
			row:      "| Feature | Tested | notes | `tests/fixtures/semantics/a.py` `tests/fixtures/semantics/b.py` |\n",
			want:     "expected ',' between evidence references",
			wantRows: 1,
			wantSup:  1,
		},
		{
			name:     "escaped pipe in notes",
			row:      "| Feature | Tested | union \\| rebind | `tests/fixtures/semantics/a.py` |\n",
			wantRows: 1,
			wantSup:  1,
		},
	}

	root := makeAuditRoot(t)
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res, err := auditMarkdown(root, supportTable(tc.row))
			if err != nil {
				t.Fatalf("auditMarkdown returned structural error: %v", err)
			}
			if res.rows != tc.wantRows {
				t.Errorf("rows = %d, want %d", res.rows, tc.wantRows)
			}
			if res.supported != tc.wantSup {
				t.Errorf("supported = %d, want %d", res.supported, tc.wantSup)
			}
			joined := strings.Join(res.problems, "\n")
			if tc.want == "" {
				if len(res.problems) != 0 {
					t.Fatalf("unexpected problems: %v", res.problems)
				}
				return
			}
			if !strings.Contains(joined, tc.want) {
				t.Errorf("problems = %v, want substring %q", res.problems, tc.want)
			}
		})
	}
}

func TestSplitTableRow(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		line string
		want []string
	}{
		{
			name: "plain row",
			line: "| a | b | c |",
			want: []string{"a", "b", "c"},
		},
		{
			name: "narrow columns",
			line: "|a|b|",
			want: []string{"a", "b"},
		},
		{
			name: "escaped pipe stays in cell",
			line: `| d | union \| rebind | ` + "`a`" + ` |`,
			want: []string{"d", "union | rebind", "`a`"},
		},
		{
			name: "without outer pipes",
			line: "a | b",
			want: []string{"a", "b"},
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := splitTableRow(tc.line)
			if strings.Join(got, "\x00") != strings.Join(tc.want, "\x00") {
				t.Errorf("splitTableRow(%q) = %q, want %q", tc.line, got, tc.want)
			}
		})
	}
}

func TestParseNativeStatusTableAcceptsVariableColumns(t *testing.T) {
	t.Parallel()
	markdown := "# Docs\n\n## Native backend status\n\n" +
		"| Evidence | Feature | Status | Notes |\n" +
		"|:---|:---|:---|:---|\n" +
		"| `tests/fixtures/semantics/a.py` | Thing | Tested | note \\| here |\n"
	rows, err := parseNativeStatusTable(markdown)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if rows[0].feature != "Thing" || rows[0].status != "Tested" ||
		rows[0].evidence != "`tests/fixtures/semantics/a.py`" {
		t.Errorf("row = %+v", rows[0])
	}
	if rows[0].line != 7 {
		t.Errorf("line = %d, want 7", rows[0].line)
	}
}

func TestParseNativeStatusTableStructuralErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		markdown string
		want     string
	}{
		{
			name:     "missing heading",
			markdown: "# Docs\n",
			want:     "heading",
		},
		{
			name:     "missing table",
			markdown: "## Native backend status\n\nno table\n",
			want:     "no table found",
		},
		{
			name:     "missing required column",
			markdown: "## Native backend status\n\n| Feature | Status |\n|---------|--------|\n| a | Tested |\n",
			want:     `missing required column "Evidence"`,
		},
		{
			name:     "invalid separator",
			markdown: "## Native backend status\n\n| Feature | Status | Evidence |\n|--|--|--|\n| a | Tested | `x` |\n",
			want:     "invalid table separator cell",
		},
		{
			name:     "column count mismatch",
			markdown: "## Native backend status\n\n| Feature | Status | Evidence |\n|---------|--------|----------|\n| a | Tested |\n",
			want:     "row has 2 columns, want 3",
		},
		{
			name:     "no data rows",
			markdown: "## Native backend status\n\n| Feature | Status | Evidence |\n|---------|--------|----------|\n",
			want:     "no data rows",
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := parseNativeStatusTable(tc.markdown)
			if err == nil {
				t.Fatal("parseNativeStatusTable succeeded, want error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want substring %q", err, tc.want)
			}
		})
	}
}

func TestRunUsesRootAndDoc(t *testing.T) {
	t.Parallel()
	root := makeAuditRoot(t)
	writeTestFile(t, root, "go.mod", "module example\n")
	writeTestFile(t, root, "docs/LANGUAGE_SUPPORT.md", supportTable(
		"| Feature | Tested | notes | `tests/fixtures/semantics/a.py`, `internal/native/foo_test.go::TestFoo` |\n"))
	if err := run(options{root: root}); err != nil {
		t.Fatalf("run: %v", err)
	}

	writeTestFile(t, root, "docs/LANGUAGE_SUPPORT.md", supportTable(
		"| Feature | Tested | notes | `tests/fixtures/semantics/missing.py` |\n"))
	err := run(options{root: root})
	if err == nil {
		t.Fatal("run succeeded with missing evidence, want error")
	}
	if !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("run error = %q, want missing path detail", err)
	}
}

func TestCheckedInLanguageSupportPasses(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "docs", "LANGUAGE_SUPPORT.md"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := auditMarkdown(root, string(data))
	if err != nil {
		t.Fatalf("parsing checked-in language support matrix: %v", err)
	}
	if len(res.problems) > 0 {
		t.Fatalf("checked-in language support matrix has audit problems:\n  %s",
			strings.Join(res.problems, "\n  "))
	}
	if res.rows > 0 && res.supported == 0 {
		t.Fatal("checked-in matrix has no supported claims; parser likely missed the table")
	}
	if res.rows == 0 {
		t.Fatal("checked-in matrix has no rows")
	}
}
