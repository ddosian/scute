package diagnostics_test

import (
	"bytes"
	"testing"

	"github.com/ddosian/scute/pkg/diagnostics"
)

// Reproducible command:
//
//	go test ./pkg/diagnostics -run='^$' -fuzz='^FuzzRender$' -fuzztime=10s

const renderFuzzMaxSourceBytes = 4096

// FuzzRender feeds arbitrary source text and malformed spans to Render. It
// checks that rendering never panics, is deterministic, and tolerates invalid
// UTF-8, out-of-range offsets and nonsensical line/column values.
func FuzzRender(f *testing.F) {
	f.Add([]byte("x = 1\nprint(x)\n"), 1, 5, 4, 1, 8, 7, uint8(4), uint8(0), false)
	f.Add([]byte("\tbad\r\nline2"), 1, 1, 0, 2, 6, 9, uint8(8), uint8(1), true)
	f.Add([]byte("\xff\xfe\x00"), -1, 0, -1, 999999, 999999, 999999, uint8(1), uint8(4), false)
	f.Add([]byte(""), 1, 1, 0, 1, 1, 0, uint8(0), uint8(0), false)

	f.Fuzz(func(t *testing.T, src []byte, startLine, startCol, startOffset, endLine, endCol, endOffset int, tabWidth, context uint8, color bool) {
		if len(src) > renderFuzzMaxSourceBytes {
			src = src[:renderFuzzMaxSourceBytes]
		}
		d := diagnostics.Diagnostic{
			Filename: "fuzz.py",
			Severity: diagnostics.SeverityError,
			Code:     "FUZ001",
			Message:  "malformed span",
			Span: diagnostics.Span{
				Start: diagnostics.Position{Offset: startOffset, Line: startLine, Column: startCol},
				End:   diagnostics.Position{Offset: endOffset, Line: endLine, Column: endCol},
			},
			Notes: []diagnostics.Note{
				{Message: "note", HasSpan: true, Span: diagnostics.Span{
					Start: diagnostics.Position{Offset: startOffset, Line: startLine, Column: startCol},
					End:   diagnostics.Position{Offset: endOffset, Line: endLine, Column: endCol},
				}},
			},
		}
		opts := diagnostics.RenderOptions{
			Filename: "fuzz.py",
			Color:    color,
			TabWidth: int(tabWidth % 17),
			Context:  int(context % 5),
		}
		var first, second bytes.Buffer
		if err := diagnostics.Render(&first, src, []diagnostics.Diagnostic{d}, opts); err != nil {
			t.Fatalf("Render returned error: %v", err)
		}
		if err := diagnostics.Render(&second, src, []diagnostics.Diagnostic{d}, opts); err != nil {
			t.Fatalf("second Render returned error: %v", err)
		}
		if first.String() != second.String() {
			t.Fatalf("Render output is not deterministic\n--- first ---\n%s\n--- second ---\n%s", first.String(), second.String())
		}
	})
}

// TestRenderMalformedSpans is the bounded smoke test for Render with extreme
// offsets, invalid positions and reversed/multiline ranges.
func TestRenderMalformedSpans(t *testing.T) {
	t.Parallel()
	src := []byte("first\r\n\tsecond\nthird\n")
	cases := []struct {
		name string
		span diagnostics.Span
		opts diagnostics.RenderOptions
	}{
		{"zero span", diagnostics.Span{}, diagnostics.RenderOptions{}},
		{"negative offset", diagnostics.Span{
			Start: diagnostics.Position{Offset: -5, Line: 1, Column: 1},
			End:   diagnostics.Position{Offset: -1, Line: 1, Column: 2},
		}, diagnostics.RenderOptions{}},
		{"start valid end invalid", diagnostics.Span{
			Start: diagnostics.Position{Offset: 2, Line: 1, Column: 3},
			End:   diagnostics.Position{Offset: 0, Line: 0, Column: 0},
		}, diagnostics.RenderOptions{}},
		{"past end of source", diagnostics.Span{
			Start: diagnostics.Position{Offset: 500, Line: 50, Column: 1},
			End:   diagnostics.Position{Offset: 501, Line: 50, Column: 2},
		}, diagnostics.RenderOptions{}},
		{"column zero", diagnostics.Span{
			Start: diagnostics.Position{Offset: 0, Line: 1, Column: 0},
			End:   diagnostics.Position{Offset: 2, Line: 1, Column: 0},
		}, diagnostics.RenderOptions{}},
		{"reversed columns", diagnostics.Span{
			Start: diagnostics.Position{Offset: 0, Line: 1, Column: 9},
			End:   diagnostics.Position{Offset: 0, Line: 1, Column: 2},
		}, diagnostics.RenderOptions{}},
		{"huge line and column", diagnostics.Span{
			Start: diagnostics.Position{Offset: 1 << 30, Line: 1 << 30, Column: 1 << 30},
			End:   diagnostics.Position{Offset: 1<<30 + 1, Line: 1 << 30, Column: (1 << 30) + 1},
		}, diagnostics.RenderOptions{}},
		{"huge context is clamped", diagnostics.Span{
			Start: diagnostics.Position{Offset: 7, Line: 2, Column: 2},
			End:   diagnostics.Position{Offset: 12, Line: 2, Column: 7},
		}, diagnostics.RenderOptions{Context: 1 << 20, TabWidth: 4}},
		{"multiline with tabs", diagnostics.Span{
			Start: diagnostics.Position{Offset: 2, Line: 1, Column: 3},
			End:   diagnostics.Position{Offset: 15, Line: 3, Column: 3},
		}, diagnostics.RenderOptions{Context: 1, TabWidth: 8, Color: true}},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := diagnostics.Diagnostic{
				Filename: "fuzz.py",
				Severity: diagnostics.SeverityError,
				Code:     "FUZ001",
				Message:  tc.name,
				Span:     tc.span,
			}
			var out bytes.Buffer
			if err := diagnostics.Render(&out, src, []diagnostics.Diagnostic{d}, tc.opts); err != nil {
				t.Fatalf("Render: %v", err)
			}
			if out.Len() == 0 {
				t.Fatal("Render produced no output")
			}
		})
	}
}
