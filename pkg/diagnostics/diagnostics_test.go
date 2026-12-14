package diagnostics_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/ddosian/scute/pkg/diagnostics"
)

func pos(offset, line, col int) diagnostics.Position {
	return diagnostics.Position{Offset: offset, Line: line, Column: col}
}

func TestSeverityString(t *testing.T) {
	t.Parallel()
	tests := []struct {
		sev  diagnostics.Severity
		want string
	}{
		{diagnostics.SeverityError, "error"},
		{diagnostics.SeverityWarning, "warning"},
		{diagnostics.SeverityNote, "note"},
	}
	for _, tt := range tests {
		if got := tt.sev.String(); got != tt.want {
			t.Errorf("Severity(%d).String() = %q, want %q", tt.sev, got, tt.want)
		}
	}
}

func TestSpanString(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		span diagnostics.Span
		want string
	}{
		{"zero", diagnostics.Span{}, "?"},
		{"point", diagnostics.Span{Start: pos(0, 1, 1), End: pos(0, 1, 1)}, "1:1"},
		{"same line", diagnostics.Span{Start: pos(4, 2, 3), End: pos(7, 2, 6)}, "2:3-6"},
		{"multi line", diagnostics.Span{Start: pos(4, 2, 3), End: pos(20, 4, 2)}, "2:3-4:2"},
	}
	for _, tt := range tests {
		if got := tt.span.String(); got != tt.want {
			t.Errorf("%s: Span.String() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestDiagnosticError(t *testing.T) {
	t.Parallel()
	d := diagnostics.Diagnostic{
		Filename: "hello.py",
		Severity: diagnostics.SeverityError,
		Code:     "SRC001",
		Message:  "invalid UTF-8 byte 0xFF",
		Span:     diagnostics.Span{Start: pos(3, 2, 1), End: pos(4, 2, 2)},
	}
	want := "hello.py:2:1: error[SRC001]: invalid UTF-8 byte 0xFF"
	if got := d.Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	var err error = d
	if !strings.Contains(err.Error(), "invalid UTF-8") {
		t.Errorf("diagnostic does not satisfy error usefully: %q", err)
	}
}

func TestBagCollectsAndSorts(t *testing.T) {
	t.Parallel()
	b := diagnostics.NewBag("sample.py")
	b.Errorf(diagnostics.Span{Start: pos(10, 2, 1), End: pos(11, 2, 2)}, "E2", "second")
	b.Warnf(diagnostics.Span{Start: pos(0, 1, 1), End: pos(1, 1, 2)}, "W1", "warning")
	b.Errorf(diagnostics.Span{Start: pos(0, 1, 1), End: pos(1, 1, 2)}, "E1", "first")

	all := b.All()
	if len(all) != 3 {
		t.Fatalf("All() returned %d diagnostics, want 3", len(all))
	}
	if all[0].Message != "first" || all[1].Message != "warning" || all[2].Message != "second" {
		t.Errorf("All() not sorted by position: %v, %v, %v", all[0].Message, all[1].Message, all[2].Message)
	}
	if got := b.Errors(); len(got) != 2 {
		t.Errorf("Errors() returned %d, want 2", len(got))
	}
	if !b.HasErrors() {
		t.Error("HasErrors() = false, want true")
	}
	if all[0].Filename != "sample.py" {
		t.Errorf("Filename = %q, want sample.py", all[0].Filename)
	}
}

func TestBagLimitTruncates(t *testing.T) {
	t.Parallel()
	b := diagnostics.NewBag("many.py")
	b.SetLimit(2)
	for i := 0; i < 5; i++ {
		b.Errorf(diagnostics.Span{}, "E", "error %d", i)
	}
	if !b.Truncated() {
		t.Error("Truncated() = false, want true")
	}
	all := b.All()
	if len(all) != 3 {
		t.Fatalf("All() returned %d diagnostics, want limit+note = 3", len(all))
	}
	if all[2].Message != "too many diagnostics; reporting at most 2" {
		t.Errorf("truncation note = %q", all[2].Message)
	}
	if all[2].Severity != diagnostics.SeverityNote {
		t.Errorf("truncation note severity = %v, want note", all[2].Severity)
	}
}

func TestBagDoesNotMutateFilename(t *testing.T) {
	t.Parallel()
	b := diagnostics.NewBag("given.py")
	b.Add(diagnostics.Diagnostic{Filename: "explicit.py", Severity: diagnostics.SeverityError})
	if got := b.All()[0].Filename; got != "explicit.py" {
		t.Errorf("explicit filename overwritten: %q", got)
	}
}

func TestHasErrors(t *testing.T) {
	t.Parallel()
	if diagnostics.HasErrors(nil) {
		t.Error("HasErrors(nil) = true")
	}
	ds := []diagnostics.Diagnostic{{Severity: diagnostics.SeverityWarning}}
	if diagnostics.HasErrors(ds) {
		t.Error("HasErrors(warnings) = true")
	}
	ds = append(ds, diagnostics.Diagnostic{Severity: diagnostics.SeverityError})
	if !diagnostics.HasErrors(ds) {
		t.Error("HasErrors(errors) = false")
	}
}

func TestRenderSingleLine(t *testing.T) {
	t.Parallel()
	src := []byte("x = 1\nprint(x\n")
	d := diagnostics.Diagnostic{
		Filename: "bad.py",
		Severity: diagnostics.SeverityError,
		Code:     "PAR001",
		Message:  "expected ')'",
		Span: diagnostics.Span{
			Start: pos(13, 2, 8),
			End:   pos(13, 2, 8),
		},
	}
	var out strings.Builder
	if err := diagnostics.Render(&out, src, []diagnostics.Diagnostic{d}, diagnostics.RenderOptions{}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	want := "error[PAR001]: expected ')'\n" +
		" --> bad.py:2:8\n" +
		"  |\n" +
		"2 | print(x\n" +
		"  |        ^\n"
	if got := out.String(); got != want {
		t.Errorf("Render mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestRenderMultiLineSpan(t *testing.T) {
	t.Parallel()
	src := []byte("a = (1 +\n     2)\n")
	d := diagnostics.Diagnostic{
		Severity: diagnostics.SeverityError,
		Message:  "expression spans lines",
		Span: diagnostics.Span{
			Start: pos(4, 1, 5),
			End:   pos(14, 2, 7),
		},
	}
	var out strings.Builder
	if err := diagnostics.Render(&out, src, []diagnostics.Diagnostic{d}, diagnostics.RenderOptions{Filename: "m.py"}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, " --> m.py:1:5") {
		t.Errorf("missing location header:\n%s", got)
	}
	if !strings.Contains(got, "1 | a = (1 +") || !strings.Contains(got, "2 |      2)") {
		t.Errorf("missing both span lines:\n%s", got)
	}
	if strings.Count(got, "^") < 2 {
		t.Errorf("expected carets on both lines:\n%s", got)
	}
}

func TestRenderNotesAndTabs(t *testing.T) {
	t.Parallel()
	src := []byte("\tbad\n")
	d := diagnostics.Diagnostic{
		Severity: diagnostics.SeverityWarning,
		Code:     "W",
		Message:  "tab used",
		Span:     diagnostics.Span{Start: pos(1, 1, 2), End: pos(4, 1, 5)},
		Notes: []diagnostics.Note{
			{Message: "use spaces", Span: diagnostics.Span{Start: pos(0, 1, 1)}, HasSpan: true},
		},
	}
	var out strings.Builder
	opts := diagnostics.RenderOptions{Filename: "tabs.py", TabWidth: 4}
	if err := diagnostics.Render(&out, src, []diagnostics.Diagnostic{d}, opts); err != nil {
		t.Fatalf("Render: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "1 |     bad") {
		t.Errorf("tab was not expanded:\n%s", got)
	}
	if !strings.Contains(got, "= note: use spaces (1:1)") {
		t.Errorf("note not rendered:\n%s", got)
	}
	if !strings.Contains(got, "warning[W]: tab used") {
		t.Errorf("header not rendered:\n%s", got)
	}
}

func TestRenderUnicodeColumns(t *testing.T) {
	t.Parallel()
	src := []byte("s = \"héllo\"\nx = ☃\n")
	// The snowman starts at byte 17 on line 2 and ends at byte 20.
	d := diagnostics.Diagnostic{
		Severity: diagnostics.SeverityError,
		Message:  "bad snowman",
		Span:     diagnostics.Span{Start: pos(17, 2, 5), End: pos(20, 2, 6)},
	}
	var out strings.Builder
	if err := diagnostics.Render(&out, src, []diagnostics.Diagnostic{d}, diagnostics.RenderOptions{Filename: "u.py"}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	want := "error: bad snowman\n" +
		" --> u.py:2:5\n" +
		"  |\n" +
		"2 | x = ☃\n" +
		"  |     ^\n"
	if got := out.String(); got != want {
		t.Errorf("Render mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestRenderEmptyAndInvalidSpan(t *testing.T) {
	t.Parallel()
	if err := diagnostics.Render(&strings.Builder{}, nil, nil, diagnostics.RenderOptions{}); err != nil {
		t.Fatalf("Render(nil) = %v", err)
	}
	var out strings.Builder
	d := diagnostics.Diagnostic{Severity: diagnostics.SeverityError, Message: "no location"}
	if err := diagnostics.Render(&out, nil, []diagnostics.Diagnostic{d}, diagnostics.RenderOptions{Filename: "x.py"}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if got, want := out.String(), "error: no location\n"; got != want {
		t.Errorf("Render = %q, want %q", got, want)
	}
}

func TestRenderZeroWidthSpan(t *testing.T) {
	t.Parallel()
	src := []byte("abcdef\n")
	d := diagnostics.Diagnostic{
		Severity: diagnostics.SeverityError,
		Message:  "insertion point",
		Span:     diagnostics.Span{Start: pos(2, 1, 3), End: pos(2, 1, 3)},
	}
	var out strings.Builder
	if err := diagnostics.Render(&out, src, []diagnostics.Diagnostic{d}, diagnostics.RenderOptions{Filename: "z.py"}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	want := "error: insertion point\n" +
		" --> z.py:1:3\n" +
		"  |\n" +
		"1 | abcdef\n" +
		"  |   ^\n"
	if got := out.String(); got != want {
		t.Errorf("zero-width span underlined incorrectly\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestRenderMissingTokenAtEOF(t *testing.T) {
	t.Parallel()
	src := []byte("x = (\n")
	d := diagnostics.Diagnostic{
		Severity: diagnostics.SeverityError,
		Message:  "unexpected end of file",
		Span:     diagnostics.Span{Start: pos(6, 2, 1), End: pos(6, 2, 1)},
	}
	var out strings.Builder
	if err := diagnostics.Render(&out, src, []diagnostics.Diagnostic{d}, diagnostics.RenderOptions{Filename: "eof.py"}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, " --> eof.py:2:1") {
		t.Errorf("end-of-file position not on the line after the last newline:\n%s", got)
	}
	if !strings.Contains(got, "2 | ") {
		t.Errorf("missing empty final source line:\n%s", got)
	}
	if strings.Count(got, "^") != 1 {
		t.Errorf("expected one caret:\n%s", got)
	}
}

func TestRenderSortsAndSeparates(t *testing.T) {
	t.Parallel()
	src := []byte("abcdef\n")
	ds := []diagnostics.Diagnostic{
		{Severity: diagnostics.SeverityError, Message: "second", Span: diagnostics.Span{Start: pos(4, 1, 5), End: pos(5, 1, 6)}},
		{Severity: diagnostics.SeverityError, Message: "first", Span: diagnostics.Span{Start: pos(0, 1, 1), End: pos(1, 1, 2)}},
	}
	var out strings.Builder
	if err := diagnostics.Render(&out, src, ds, diagnostics.RenderOptions{}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	got := out.String()
	if strings.Index(got, "first") > strings.Index(got, "second") {
		t.Errorf("diagnostics not sorted:\n%s", got)
	}
	if ds[0].Message != "second" {
		t.Error("Render mutated its input slice")
	}
}

func TestRenderPropagatesWriteError(t *testing.T) {
	t.Parallel()
	d := diagnostics.Diagnostic{Severity: diagnostics.SeverityError, Message: "x"}
	err := diagnostics.Render(failingWriter{}, nil, []diagnostics.Diagnostic{d}, diagnostics.RenderOptions{})
	if err == nil {
		t.Fatal("Render returned nil error for a failing writer")
	}
}

func TestSuggest(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		input      string
		candidates []string
		want       string
		ok         bool
	}{
		{"single edit", "prnt", []string{"print", "input"}, "print", true},
		{"transposition", "pirnt", []string{"print"}, "print", true},
		{"tie prefers lexical order", "helo", []string{"help", "hello"}, "hello", true},
		{"tie is independent of order", "helo", []string{"hello", "help"}, "hello", true},
		{"no close match", "totally_unrelated", []string{"value", "helper", "print"}, "", false},
		{"short names are not guessed", "xy", []string{"xz"}, "", false},
		{"short name one edit", "abc", []string{"abd"}, "abd", true},
		{"short name two edits rejected", "abc", []string{"axy"}, "", false},
		{"distance two accepted for long name", "abcdef", []string{"abxyef"}, "abxyef", true},
		{"distance three rejected for long name", "abcdef", []string{"abxyzf"}, "", false},
		{"exact name is not suggested", "value", []string{"value"}, "", false},
		{"empty candidates", "value", nil, "", false},
		{"empty name", "", []string{"value"}, "", false},
		{"unicode", "näme", []string{"nämes"}, "nämes", true},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := diagnostics.Suggest(tt.input, tt.candidates)
			if got != tt.want || ok != tt.ok {
				t.Errorf("Suggest(%q, %v) = (%q, %v), want (%q, %v)",
					tt.input, tt.candidates, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestSuggestDeterministic(t *testing.T) {
	t.Parallel()
	// Two candidates tie at distance one from "value": "valued" (insertion)
	// and "vague" (substitution? no: distance 2). Use explicit equal-distance
	// candidates and permute them to check lexical tie-breaking.
	candidates := []string{"valued", "valuer", "valuex", "other"}
	first, ok := diagnostics.Suggest("value", candidates)
	if !ok {
		t.Fatal("Suggest returned no match")
	}
	for i := 0; i < 8; i++ {
		rotated := append(append([]string{}, candidates[i%len(candidates):]...), candidates[:i%len(candidates)]...)
		got, gotOK := diagnostics.Suggest("value", rotated)
		if got != first || gotOK != ok {
			t.Fatalf("order changed suggestion: %q/%v vs %q/%v", got, gotOK, first, ok)
		}
	}
}

func TestRenderJSON(t *testing.T) {
	t.Parallel()
	ds := []diagnostics.Diagnostic{
		{
			Filename: "bad.py",
			Severity: diagnostics.SeverityError,
			Code:     "SEM001",
			Message:  "duplicate argument \"a\" in function definition",
			Span: diagnostics.Span{
				Start: pos(14, 1, 15),
				End:   pos(15, 1, 16),
			},
			Notes: []diagnostics.Note{{
				Message: "did you mean \"b\"?",
				Span:    diagnostics.Span{Start: pos(4, 1, 5), End: pos(5, 1, 6)},
				HasSpan: true,
			}},
		},
		{
			Filename: "bad.py",
			Severity: diagnostics.SeverityNote,
			Code:     "SEM001",
			Message:  "first \"a\" defined here",
			Span:     diagnostics.Span{Start: pos(7, 1, 8), End: pos(8, 1, 9)},
		},
	}
	var out strings.Builder
	if err := diagnostics.RenderJSON(&out, ds, diagnostics.JSONOptions{Filename: "fallback.py"}); err != nil {
		t.Fatalf("RenderJSON: %v", err)
	}
	got := out.String()
	// The note at the earlier offset sorts before the error.
	if strings.Index(got, `"first \"a\" defined here"`) > strings.Index(got, `"duplicate argument`) {
		t.Errorf("diagnostics not sorted by source position:\n%s", got)
	}
	if ds[0].Filename != "bad.py" {
		t.Error("RenderJSON mutated its input")
	}
	for _, want := range []string{
		`"schema": "scute.diagnostics"`,
		`"version": 1`,
		`"file": "bad.py"`,
		`"severity": "note"`,
		`"severity": "error"`,
		`"offset": 14`,
		`"line": 1`,
		`"column": 15`,
		`"notes": []`,
		`"message": "did you mean \"b\"?"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("RenderJSON output missing %q:\n%s", want, got)
		}
	}
	// Field order is deterministic and stable.
	for _, pair := range [][2]string{
		{`"schema"`, `"version"`},
		{`"version"`, `"diagnostics"`},
		{`"file"`, `"severity"`},
		{`"severity"`, `"code"`},
		{`"code"`, `"message"`},
		{`"message"`, `"range"`},
		{`"range"`, `"notes"`},
		{`"start"`, `"end"`},
	} {
		if strings.Index(got, pair[0]) > strings.Index(got, pair[1]) {
			t.Errorf("field %s appeared after %s:\n%s", pair[0], pair[1], got)
		}
	}

	var decoded struct {
		Schema      string `json:"schema"`
		Version     int    `json:"version"`
		Diagnostics []struct {
			File     string `json:"file"`
			Severity string `json:"severity"`
			Code     string `json:"code"`
			Message  string `json:"message"`
			Range    *struct {
				Start struct {
					Offset int `json:"offset"`
					Line   int `json:"line"`
					Column int `json:"column"`
				} `json:"start"`
				End struct {
					Offset int `json:"offset"`
					Line   int `json:"line"`
					Column int `json:"column"`
				} `json:"end"`
			} `json:"range"`
			Notes []struct {
				Message string `json:"message"`
				Range   *struct {
					Start struct {
						Offset int `json:"offset"`
					} `json:"start"`
				} `json:"range"`
			} `json:"notes"`
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("JSON output is invalid: %v\n%s", err, got)
	}
	if decoded.Schema != diagnostics.JSONSchema || decoded.Version != diagnostics.JSONSchemaVersion {
		t.Errorf("schema/version = %q/%d", decoded.Schema, decoded.Version)
	}
	if len(decoded.Diagnostics) != 2 {
		t.Fatalf("diagnostics = %d, want 2", len(decoded.Diagnostics))
	}
	note := decoded.Diagnostics[0]
	if note.Severity != "note" || note.Code != "SEM001" || note.Range == nil {
		t.Errorf("note diagnostic = %+v", note)
	}
	errDiag := decoded.Diagnostics[1]
	if errDiag.Range == nil || errDiag.Range.Start.Offset != 14 || errDiag.Range.Start.Column != 15 {
		t.Errorf("error range = %+v", errDiag.Range)
	}
	if len(errDiag.Notes) != 1 || errDiag.Notes[0].Range == nil || errDiag.Notes[0].Range.Start.Offset != 4 {
		t.Errorf("error notes = %+v", errDiag.Notes)
	}
}

func TestRenderJSONEmptyAndInvalidSpan(t *testing.T) {
	t.Parallel()
	var empty strings.Builder
	if err := diagnostics.RenderJSON(&empty, nil, diagnostics.JSONOptions{}); err != nil {
		t.Fatalf("RenderJSON(nil): %v", err)
	}
	wantEmpty := "{\n  \"schema\": \"scute.diagnostics\",\n  \"version\": 1,\n  \"diagnostics\": []\n}\n"
	if empty.String() != wantEmpty {
		t.Errorf("empty JSON mismatch\n--- got ---\n%s\n--- want ---\n%s", empty.String(), wantEmpty)
	}

	var out strings.Builder
	d := diagnostics.Diagnostic{Severity: diagnostics.SeverityWarning, Message: "no location"}
	if err := diagnostics.RenderJSON(&out, []diagnostics.Diagnostic{d}, diagnostics.JSONOptions{Filename: "x.py"}); err != nil {
		t.Fatalf("RenderJSON: %v", err)
	}
	got := out.String()
	for _, want := range []string{`"file": "x.py"`, `"severity": "warning"`, `"code": ""`, `"range": null`, `"notes": []`} {
		if !strings.Contains(got, want) {
			t.Errorf("JSON output missing %q:\n%s", want, got)
		}
	}
}

func TestRenderJSONPropagatesWriteError(t *testing.T) {
	t.Parallel()
	d := diagnostics.Diagnostic{Severity: diagnostics.SeverityError, Message: "x"}
	if err := diagnostics.RenderJSON(failingWriter{}, []diagnostics.Diagnostic{d}, diagnostics.JSONOptions{}); err == nil {
		t.Fatal("RenderJSON returned nil error for a failing writer")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}
