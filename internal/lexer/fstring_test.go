package lexer_test

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/pkg/diagnostics"
)

func fstringTokens(t *testing.T, src string) []tok {
	t.Helper()
	_, res := lexSource(t, src)
	requireNoDiagnostics(t, res)
	return tokenPairs(res)
}

func TestFStringBasics(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		want []tok
	}{
		{
			"plain", `f"abc"` + "\n",
			[]tok{
				{lexer.KindFStringStart, `f"`},
				{lexer.KindFStringMiddle, "abc"},
				{lexer.KindFStringEnd, `"`},
				{lexer.KindNewline, "\n"},
			},
		},
		{
			"field", `f"a{b}c"` + "\n",
			[]tok{
				{lexer.KindFStringStart, `f"`},
				{lexer.KindFStringMiddle, "a"},
				{lexer.KindOp, "{"},
				{lexer.KindName, "b"},
				{lexer.KindOp, "}"},
				{lexer.KindFStringMiddle, "c"},
				{lexer.KindFStringEnd, `"`},
				{lexer.KindNewline, "\n"},
			},
		},
		{
			"escaped braces", `f"a{{b}}c"` + "\n",
			[]tok{
				{lexer.KindFStringStart, `f"`},
				{lexer.KindFStringMiddle, "a{"},
				{lexer.KindFStringMiddle, "b}"},
				{lexer.KindFStringMiddle, "c"},
				{lexer.KindFStringEnd, `"`},
				{lexer.KindNewline, "\n"},
			},
		},
		{
			"conversion and nested format field", `f"{x!r:>{w}}"` + "\n",
			[]tok{
				{lexer.KindFStringStart, `f"`},
				{lexer.KindOp, "{"},
				{lexer.KindName, "x"},
				{lexer.KindOp, "!"},
				{lexer.KindName, "r"},
				{lexer.KindOp, ":"},
				{lexer.KindFStringMiddle, ">"},
				{lexer.KindOp, "{"},
				{lexer.KindName, "w"},
				{lexer.KindOp, "}"},
				{lexer.KindFStringMiddle, ""},
				{lexer.KindOp, "}"},
				{lexer.KindFStringEnd, `"`},
				{lexer.KindNewline, "\n"},
			},
		},
		{
			"debug equals", `f"{x=}"` + "\n",
			[]tok{
				{lexer.KindFStringStart, `f"`},
				{lexer.KindOp, "{"},
				{lexer.KindName, "x"},
				{lexer.KindOp, "="},
				{lexer.KindOp, "}"},
				{lexer.KindFStringEnd, `"`},
				{lexer.KindNewline, "\n"},
			},
		},
		{
			"nested same quote", `f"{f"{x}"}"` + "\n",
			[]tok{
				{lexer.KindFStringStart, `f"`},
				{lexer.KindOp, "{"},
				{lexer.KindFStringStart, `f"`},
				{lexer.KindOp, "{"},
				{lexer.KindName, "x"},
				{lexer.KindOp, "}"},
				{lexer.KindFStringEnd, `"`},
				{lexer.KindOp, "}"},
				{lexer.KindFStringEnd, `"`},
				{lexer.KindNewline, "\n"},
			},
		},
		{
			"escaped quote", `f"a\"b{x}"` + "\n",
			[]tok{
				{lexer.KindFStringStart, `f"`},
				{lexer.KindFStringMiddle, `a\"b`},
				{lexer.KindOp, "{"},
				{lexer.KindName, "x"},
				{lexer.KindOp, "}"},
				{lexer.KindFStringEnd, `"`},
				{lexer.KindNewline, "\n"},
			},
		},
		{
			"raw backslash before field", `rf"\{x}"` + "\n",
			[]tok{
				{lexer.KindFStringStart, `rf"`},
				{lexer.KindFStringMiddle, `\`},
				{lexer.KindOp, "{"},
				{lexer.KindName, "x"},
				{lexer.KindOp, "}"},
				{lexer.KindFStringEnd, `"`},
				{lexer.KindNewline, "\n"},
			},
		},
		{
			"empty field", `f"{}"` + "\n",
			[]tok{
				{lexer.KindFStringStart, `f"`},
				{lexer.KindOp, "{"},
				{lexer.KindOp, "}"},
				{lexer.KindFStringEnd, `"`},
				{lexer.KindNewline, "\n"},
			},
		},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := fstringTokens(t, tt.src)
			assertTokenPairs(t, got, tt.want)
		})
	}
}

func TestFStringMultiline(t *testing.T) {
	t.Parallel()
	got := fstringTokens(t, "f\"\"\"a\n{x}\n\"\"\"\n")
	want := []tok{
		{lexer.KindFStringStart, `f"""`},
		{lexer.KindFStringMiddle, "a\n"},
		{lexer.KindOp, "{"},
		{lexer.KindName, "x"},
		{lexer.KindOp, "}"},
		{lexer.KindFStringMiddle, "\n"},
		{lexer.KindFStringEnd, `"""`},
		{lexer.KindNewline, "\n"},
	}
	assertTokenPairs(t, got, want)
}

func TestFStringExpressionCanSpanLines(t *testing.T) {
	t.Parallel()
	got := fstringTokens(t, "f\"{1 +\n2}\"\n")
	want := []tok{
		{lexer.KindFStringStart, `f"`},
		{lexer.KindOp, "{"},
		{lexer.KindNumber, "1"},
		{lexer.KindOp, "+"},
		{lexer.KindNL, "\n"},
		{lexer.KindNumber, "2"},
		{lexer.KindOp, "}"},
		{lexer.KindFStringEnd, `"`},
		{lexer.KindNewline, "\n"},
	}
	assertTokenPairs(t, got, want)
}

func TestFStringFieldComment(t *testing.T) {
	t.Parallel()
	got := fstringTokens(t, "f\"{x # comment\n}\"\n")
	want := []tok{
		{lexer.KindFStringStart, `f"`},
		{lexer.KindOp, "{"},
		{lexer.KindName, "x"},
		{lexer.KindComment, "# comment"},
		{lexer.KindNL, "\n"},
		{lexer.KindOp, "}"},
		{lexer.KindFStringEnd, `"`},
		{lexer.KindNewline, "\n"},
	}
	assertTokenPairs(t, got, want)
}

func TestFStringNamedEscapeIsLiteral(t *testing.T) {
	t.Parallel()
	got := fstringTokens(t, `f'\N{BULLET}'`+"\n")
	want := []tok{
		{lexer.KindFStringStart, `f'`},
		{lexer.KindFStringMiddle, `\N{BULLET}`},
		{lexer.KindFStringEnd, `'`},
		{lexer.KindNewline, "\n"},
	}
	assertTokenPairs(t, got, want)
}

func TestFStringMiddleKeepsSourceRange(t *testing.T) {
	t.Parallel()
	f, res := lexSource(t, `f"a{{b"`)
	requireNoDiagnostics(t, res)
	middle := res.Tokens[1]
	if middle.Kind != lexer.KindFStringMiddle || middle.Text != "a{" {
		t.Fatalf("middle = %s %q", middle.Kind, middle.Text)
	}
	if got, want := string(f.Text()[middle.Range.Start:middle.Range.End]), "a{{"; got != want {
		t.Errorf("middle source range covers %q, want %q", got, want)
	}
}

func TestFStringErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		src  string
		code diagnostics.Code
	}{
		{`f"}"`, lexer.CodeFString},
		{`f"{"`, lexer.CodeFString},
		{`f"abc`, lexer.CodeUnterminatedString},
		{`f"{x:>5}`, lexer.CodeUnterminatedString},
		{`f"{x:>5"`, lexer.CodeFString},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.src, func(t *testing.T) {
			t.Parallel()
			_, res := lexSource(t, tt.src)
			requireErrorCode(t, res, tt.code)
		})
	}
}

func TestFStringFlags(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, `rf"x"`+"\n")
	requireNoDiagnostics(t, res)
	for _, tok := range res.Tokens {
		if tok.Kind == lexer.KindFStringStart {
			if !tok.Str.Format || !tok.Str.Raw || tok.Str.Prefix != "rf" || tok.Str.Quote != '"' {
				t.Errorf("start flags = %+v", tok.Str)
			}
		}
	}
	if !strings.HasPrefix(res.Tokens[0].Text, "rf") {
		t.Errorf("start text = %q", res.Tokens[0].Text)
	}
}
