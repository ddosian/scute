package source_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

func TestPosition(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("p.py", []byte("alpha\nbeta\r\ngamma ☃\n"))
	tests := []struct {
		name      string
		offset    int
		line, col int
	}{
		{"start", 0, 1, 1},
		{"middle of first line", 3, 1, 4},
		{"start of second line", 6, 2, 1},
		{"after CR", 10, 2, 5},
		{"third line", 12, 3, 1},
		{"after snowman", 21, 3, 8},
		{"past end clamps", 500, 4, 1},
		{"negative clamps", -5, 1, 1},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := f.Position(tt.offset)
			if got.Line != tt.line || got.Column != tt.col {
				t.Errorf("Position(%d) = %d:%d, want %d:%d", tt.offset, got.Line, got.Column, tt.line, tt.col)
			}
		})
	}
}

func TestSpan(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("s.py", []byte("one\ntwo\n"))
	span := f.Span(4, 7)
	if got, want := span.String(), "2:1-4"; got != want {
		t.Errorf("Span(4,7) = %q, want %q", got, want)
	}
	// Reversed ranges are normalised.
	span = f.Span(7, 4)
	if got, want := span.String(), "2:1-4"; got != want {
		t.Errorf("Span(7,4) = %q, want %q", got, want)
	}
}

func TestUniversalNewlines(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("nl.py", []byte("a\rb\r\nc\n"))
	tests := []struct {
		offset    int
		line, col int
	}{
		{0, 1, 1},
		{1, 1, 2}, // CR terminates line 1
		{2, 2, 1},
		{3, 2, 2},
		{4, 2, 3}, // LF of CRLF terminates line 2
		{5, 3, 1},
		{6, 3, 2},
		{7, 4, 1}, // trailing newline starts an empty line
	}
	for _, tt := range tests {
		got := f.Position(tt.offset)
		if got.Line != tt.line || got.Column != tt.col {
			t.Errorf("Position(%d) = %d:%d, want %d:%d", tt.offset, got.Line, got.Column, tt.line, tt.col)
		}
	}
}

func TestPositionAtEOF(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("eof.py", []byte("x = 1\n"))
	got := f.Position(f.Len())
	if got.Line != 2 || got.Column != 1 {
		t.Errorf("Position(len) = %d:%d, want 2:1", got.Line, got.Column)
	}
}

func TestRange(t *testing.T) {
	t.Parallel()
	r := source.Range{Start: 2, End: 7}
	if r.IsEmpty() {
		t.Error("IsEmpty() = true")
	}
	if got := r.Len(); got != 5 {
		t.Errorf("Len() = %d, want 5", got)
	}
	if got := r.String(); got != "2:7" {
		t.Errorf("String() = %q, want 2:7", got)
	}
	if !(source.Range{Start: 3, End: 3}).IsEmpty() {
		t.Error("zero-width range not empty")
	}
	if got := (source.Range{Start: 9, End: 4}).Len(); got != 0 {
		t.Errorf("reversed range Len() = %d, want 0", got)
	}
}

func TestDiagnosticSpan(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("d.py", []byte("a\nbc\n"))
	got := f.DiagnosticSpan(source.Range{Start: 2, End: 4}).String()
	if want := "2:1-3"; got != want {
		t.Errorf("DiagnosticSpan = %q, want %q", got, want)
	}
}

func TestLineBounds(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("l.py", []byte("a\nbb\r\nccc"))
	tests := []struct {
		line       int
		wantText   string
		wantOK     bool
		wantBounds [2]int
	}{
		{1, "a", true, [2]int{0, 1}},
		{2, "bb", true, [2]int{2, 4}},
		{3, "ccc", true, [2]int{6, 9}},
		{4, "", false, [2]int{0, 0}},
		{0, "", false, [2]int{0, 0}},
	}
	for _, tt := range tests {
		start, end, ok := f.LineBounds(tt.line)
		if ok != tt.wantOK {
			t.Errorf("LineBounds(%d) ok = %v, want %v", tt.line, ok, tt.wantOK)
			continue
		}
		if !ok {
			continue
		}
		if got := string(f.Text()[start:end]); got != tt.wantText {
			t.Errorf("LineBounds(%d) text = %q, want %q", tt.line, got, tt.wantText)
		}
		if [2]int{start, end} != tt.wantBounds {
			t.Errorf("LineBounds(%d) = %v, want %v", tt.line, [2]int{start, end}, tt.wantBounds)
		}
	}
}

func TestNumLines(t *testing.T) {
	t.Parallel()
	tests := []struct {
		src  string
		want int
	}{
		{"", 1},
		{"x", 1},
		{"x\n", 2},
		{"x\ny", 2},
		{"x\ny\n", 3},
		{"\n", 2},
	}
	for _, tt := range tests {
		f := source.FromBytes("n.py", []byte(tt.src))
		if got := f.NumLines(); got != tt.want {
			t.Errorf("NumLines(%q) = %d, want %d", tt.src, got, tt.want)
		}
	}
}

func TestBOMIsStripped(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("bom.py", []byte("\xef\xbb\xbfprint(1)\n"))
	if !f.HadBOM() {
		t.Error("HadBOM() = false, want true")
	}
	if got := string(f.Text()); got != "print(1)\n" {
		t.Errorf("Text() = %q, want BOM stripped", got)
	}
	if pos := f.Position(0); pos.Line != 1 || pos.Column != 1 {
		t.Errorf("Position(0) after BOM = %v", pos)
	}
}

func TestFromBytesCopiesInput(t *testing.T) {
	t.Parallel()
	src := []byte("original")
	f := source.FromBytes("copy.py", src)
	src[0] = 'X'
	if got := string(f.Text()); got != "original" {
		t.Errorf("File aliased caller memory: %q", got)
	}
}

func TestValidateInvalidUTF8(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("bad.py", []byte("ok\n\xff\n"))
	ds := f.Validate()
	if len(ds) != 1 {
		t.Fatalf("Validate returned %d diagnostics, want 1: %v", len(ds), ds)
	}
	d := ds[0]
	if d.Code != source.CodeInvalidUTF8 {
		t.Errorf("code = %q, want %q", d.Code, source.CodeInvalidUTF8)
	}
	if !d.Span.IsValid() || d.Span.Start.Line != 2 || d.Span.Start.Column != 1 {
		t.Errorf("span = %v, want 2:1", d.Span)
	}
	if !diagnostics.HasErrors(ds) {
		t.Error("HasErrors = false, want true")
	}
	if d.Filename != "bad.py" {
		t.Errorf("filename = %q, want bad.py", d.Filename)
	}
}

func TestValidateNUL(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("nul.py", []byte("a\x00b"))
	ds := f.Validate()
	if len(ds) != 1 {
		t.Fatalf("Validate returned %d diagnostics, want 1", len(ds))
	}
	if ds[0].Code != source.CodeNULByte {
		t.Errorf("code = %q, want %q", ds[0].Code, source.CodeNULByte)
	}
	if got := ds[0].Span.Start.Column; got != 2 {
		t.Errorf("column = %d, want 2", got)
	}
}

func TestEncodingDeclarations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		code diagnostics.Code
	}{
		{"utf8 first line", "# -*- coding: utf-8 -*-\nx = 1\n", ""},
		{"utf8 second line", "#!/usr/bin/env python3\n# coding: UTF-8\nx = 1\n", ""},
		{"utf8 underscore spelling", "# coding: utf_8\nx = 1\n", ""},
		{"latin1 first line", "# coding: latin-1\nx = 'caf\xe9'\n", source.CodeUnsupportedEncoding},
		{"latin1 second line", "#!/usr/bin/env python3\n# coding=latin1\nx = 1\n", source.CodeUnsupportedEncoding},
		{"cookie not in comment", "x = 'coding: latin-1'\n", ""},
		{"cookie on third line ignored", "# a\n# b\n# coding: latin-1\nx = 1\n", ""},
		{"second line after code ignored", "x = 1\n# coding: latin-1\n", ""},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := source.FromBytes("enc.py", []byte(tt.src))
			ds := f.Validate()
			if tt.code == "" {
				if len(ds) != 0 {
					t.Fatalf("unexpected diagnostics: %+v", ds)
				}
				return
			}
			if len(ds) != 1 || ds[0].Code != tt.code {
				t.Fatalf("diagnostics = %+v, want one %s", ds, tt.code)
			}
			if !strings.Contains(ds[0].Message, "unsupported source encoding") {
				t.Errorf("message = %q", ds[0].Message)
			}
		})
	}
}

func TestValidateCleanSource(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("clean.py", []byte("def f(x):\n    return x * 2  # ☃\n"))
	if ds := f.Validate(); len(ds) != 0 {
		t.Errorf("Validate returned %v, want none", ds)
	}
}

func TestValidateLimitBoundsBinaryInput(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("binary.py", bytes.Repeat([]byte{0xff}, 50_000))
	ds := f.Validate()
	if got, want := len(ds), diagnostics.DefaultLimit+1; got != want {
		t.Fatalf("Validate returned %d diagnostics, want %d", got, want)
	}
	first := ds[0]
	if first.Span.Start.Line != 1 || first.Span.Start.Column != 1 {
		t.Errorf("first diagnostic at %v, want 1:1", first.Span.Start)
	}
	last := ds[len(ds)-1]
	if last.Severity != diagnostics.SeverityNote {
		t.Errorf("last diagnostic severity = %v, want note", last.Severity)
	}
	if !strings.Contains(last.Message, "too many diagnostics") {
		t.Errorf("last diagnostic = %q, want truncation note", last.Message)
	}
	if !last.Span.IsValid() {
		t.Error("truncation note lost its anchor span")
	}
}

func TestValidateLimitCountsRunesIncrementally(t *testing.T) {
	t.Parallel()
	// Two-byte runes before each invalid byte must advance the column by one
	// per rune, and newlines must reset it.
	f := source.FromBytes("mix.py", []byte("☃☃\xff\n☃\x00\n"))
	ds := f.ValidateLimit(10)
	if len(ds) != 2 {
		t.Fatalf("Validate returned %d diagnostics, want 2: %v", len(ds), ds)
	}
	if got := ds[0].Span.Start; got.Line != 1 || got.Column != 3 {
		t.Errorf("invalid byte at %v, want 1:3", got)
	}
	if got := ds[1].Span.Start; got.Line != 2 || got.Column != 2 {
		t.Errorf("NUL byte at %v, want 2:2", got)
	}
}

func TestValidateTracksUniversalNewlinePositions(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("cr.py", []byte("a\r\xff\r\n\x00"))
	ds := f.ValidateLimit(10)
	if len(ds) != 2 {
		t.Fatalf("diagnostics = %+v, want 2", ds)
	}
	if got := ds[0].Span.Start; got.Line != 2 || got.Column != 1 {
		t.Errorf("invalid byte at %v, want 2:1", got)
	}
	if got := ds[1].Span.Start; got.Line != 3 || got.Column != 1 {
		t.Errorf("NUL byte at %v, want 3:1", got)
	}
}

func TestValidateLimitAcceptsCustomLimit(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("many.py", bytes.Repeat([]byte{0xff}, 10))
	ds := f.ValidateLimit(3)
	if got, want := len(ds), 4; got != want {
		t.Fatalf("ValidateLimit(3) returned %d diagnostics, want %d", got, want)
	}
	if !strings.Contains(ds[3].Message, "at most 3") {
		t.Errorf("truncation note = %q", ds[3].Message)
	}
}

func TestValidateAllocationsAreBounded(t *testing.T) {
	// AllocsPerRun must not run in a parallel test.
	f := source.FromBytes("binary.py", bytes.Repeat([]byte{0xff}, 20_000))
	allocs := testing.AllocsPerRun(3, func() { _ = f.Validate() })
	if allocs > 1000 {
		t.Errorf("Validate allocated %.0f objects for 20k invalid bytes, want a bounded count", allocs)
	}
}

func BenchmarkValidateBinary(b *testing.B) {
	f := source.FromBytes("binary.py", bytes.Repeat([]byte{0xff}, 200_000))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = f.Validate()
	}
}

func TestLoad(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "prog.py")
	if err := os.WriteFile(path, []byte("print('hi')\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := source.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if f.Name() != path || f.Path() != path {
		t.Errorf("Name/Path = %q/%q, want %q", f.Name(), f.Path(), path)
	}
	if got := string(f.Text()); got != "print('hi')\n" {
		t.Errorf("Text() = %q", got)
	}

	if _, err := source.Load(filepath.Join(dir, "missing.py")); err == nil {
		t.Error("Load(missing) returned nil error")
	}
}

// TestLineStarts pins the line table copied into IR module metadata: element i
// is the byte offset of line i+1, and callers cannot mutate the file index.
func TestLineStarts(t *testing.T) {
	t.Parallel()
	f := source.FromBytes("lines.py", []byte("one\ntwo\r\nthree\n"))
	got := f.LineStarts()
	want := []int{0, 4, 9, 15}
	if len(got) != len(want) {
		t.Fatalf("LineStarts() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("LineStarts()[%d] = %d, want %d", i, got[i], want[i])
		}
	}
	got[0] = 99
	if again := f.LineStarts(); again[0] != 0 {
		t.Errorf("mutating the returned slice changed the file: %v", again)
	}
}
