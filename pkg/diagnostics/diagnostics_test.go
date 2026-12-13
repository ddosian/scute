package diagnostics_test

import (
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

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}
