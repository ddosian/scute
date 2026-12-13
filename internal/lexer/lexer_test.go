package lexer_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// lexSource lexes src and fails the test on panics. It returns the source file
// for position assertions.
func lexSource(t *testing.T, src string) (*source.File, lexer.Result) {
	t.Helper()
	f := source.FromBytes("test.py", []byte(src))
	return f, lexer.Lex(f)
}

type tok struct {
	kind lexer.Kind
	text string
}

// tokenPairs returns (kind, text) for every token except ENDMARKER. Synthetic
// INDENT/DEDENT/NEWLINE tokens are included so line-structure tests can see
// them.
func tokenPairs(res lexer.Result) []tok {
	var out []tok
	for _, t := range res.Tokens {
		if t.Kind == lexer.KindEndMarker {
			continue
		}
		out = append(out, tok{kind: t.Kind, text: t.Text})
	}
	return out
}

func assertTokenPairs(t *testing.T, got []tok, want []tok) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d tokens, want %d\n got: %v\nwant: %v", len(got), len(want), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("token %d = (%s %q), want (%s %q)", i, got[i].kind, got[i].text, want[i].kind, want[i].text)
		}
	}
}

func requireNoDiagnostics(t *testing.T, res lexer.Result) {
	t.Helper()
	if len(res.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", res.Diagnostics)
	}
}

func requireErrorCode(t *testing.T, res lexer.Result, code diagnostics.Code) {
	t.Helper()
	for _, d := range res.Diagnostics {
		if d.Severity == diagnostics.SeverityError && d.Code == code {
			return
		}
	}
	t.Fatalf("no %s error diagnostic; got %+v", code, res.Diagnostics)
}

func TestBasicTokens(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "x = 1 + 2\n")
	requireNoDiagnostics(t, res)
	assertTokenPairs(t, tokenPairs(res), []tok{
		{lexer.KindName, "x"},
		{lexer.KindOp, "="},
		{lexer.KindNumber, "1"},
		{lexer.KindOp, "+"},
		{lexer.KindNumber, "2"},
		{lexer.KindNewline, "\n"},
	})
	if got := res.Tokens[len(res.Tokens)-1].Kind; got != lexer.KindEndMarker {
		t.Errorf("last token kind = %s, want ENDMARKER", got)
	}
}

func TestKeywordsAndSoftKeywords(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "def if match case type _ async await\n")
	requireNoDiagnostics(t, res)
	toks := res.Tokens
	want := []struct {
		text    string
		keyword lexer.Keyword
		soft    bool
	}{
		{"def", lexer.KwDef, false},
		{"if", lexer.KwIf, false},
		{"match", "", true},
		{"case", "", true},
		{"type", "", true},
		{"_", "", true},
		{"async", lexer.KwAsync, false},
		{"await", lexer.KwAwait, false},
	}
	for i, w := range want {
		tok := toks[i]
		if tok.Kind != lexer.KindName || tok.Text != w.text {
			t.Fatalf("token %d = %s %q, want NAME %q", i, tok.Kind, tok.Text, w.text)
		}
		if tok.Keyword != w.keyword {
			t.Errorf("%q keyword = %q, want %q", w.text, tok.Keyword, w.keyword)
		}
		if tok.IsSoftKeyword() != w.soft {
			t.Errorf("%q IsSoftKeyword = %v, want %v", w.text, tok.IsSoftKeyword(), w.soft)
		}
	}
}

func TestEveryHardKeyword(t *testing.T) {
	t.Parallel()
	words := []string{
		"False", "None", "True", "and", "as", "assert", "async", "await",
		"break", "class", "continue", "def", "del", "elif", "else", "except",
		"finally", "for", "from", "global", "if", "import", "in", "is",
		"lambda", "nonlocal", "not", "or", "pass", "raise", "return", "try",
		"while", "with", "yield",
	}
	for _, w := range words {
		if got := lexer.LookupKeyword(w); got == "" {
			t.Errorf("LookupKeyword(%q) = empty", w)
		}
	}
	if got := lexer.LookupKeyword("match"); got != "" {
		t.Errorf("match classified as hard keyword %q", got)
	}
}

func TestEveryOperator(t *testing.T) {
	t.Parallel()
	ops := []string{
		"**=", "//=", ">>=", "<<=", "...", "**", "//", ">>", "<<", "<=",
		">=", "==", "!=", ":=", "->", "+=", "-=", "*=", "/=", "%=", "&=",
		"|=", "^=", "@=", "<>", "+", "-", "*", "/", "%", "@", "&", "|", "^",
		"~", "<", ">", "=", ",", ":", ".", "!", ";", "(", ")", "[", "]", "{", "}",
	}
	for _, op := range ops {
		src := "x " + op + " y\n"
		if op == "(" || op == "[" || op == "{" || op == ")" || op == "]" || op == "}" {
			src = "x " + op + "\n"
		}
		_, res := lexSource(t, src)
		found := false
		for _, tok := range res.Tokens {
			if tok.Kind == lexer.KindOp && tok.Text == op {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("operator %q not tokenized as one OP; tokens=%v", op, tokenPairs(res))
		}
	}
}

func TestTokenRanges(t *testing.T) {
	t.Parallel()
	src := "def f(α):\n\treturn \"x\" + 0x_FF  # c\n"
	f, res := lexSource(t, src)
	requireNoDiagnostics(t, res)
	prevEnd := 0
	for i, tok := range res.Tokens {
		if tok.Range.Start < prevEnd {
			t.Errorf("token %d (%s %q) starts at %d before previous end %d", i, tok.Kind, tok.Text, tok.Range.Start, prevEnd)
		}
		if tok.Range.End < tok.Range.Start || tok.Range.End > len(src) {
			t.Errorf("token %d range %v out of bounds", i, tok.Range)
		}
		if tok.Range.Start > prevEnd {
			// Gaps are insignificant whitespace; nothing to assert.
		}
		prevEnd = tok.Range.End
		if tok.Kind == lexer.KindFStringMiddle {
			continue
		}
		if got := string(f.Text()[tok.Range.Start:tok.Range.End]); got != tok.Text {
			t.Errorf("token %d text %q does not match source slice %q", i, tok.Text, got)
		}
	}
}

func TestPositionsAreRunesNotBytes(t *testing.T) {
	t.Parallel()
	f, res := lexSource(t, "α = '☃'\n")
	requireNoDiagnostics(t, res)
	alpha := res.Tokens[0]
	pos := f.Position(alpha.Range.Start)
	if pos.Line != 1 || pos.Column != 1 {
		t.Errorf("alpha starts at %v, want 1:1", pos)
	}
	str := res.Tokens[2]
	pos = f.Position(str.Range.Start)
	if pos.Column != 5 {
		t.Errorf("string starts at column %d, want 5", pos.Column)
	}
	if got, want := utf8.RuneCount(f.Text()[str.Range.Start:str.Range.End]), 3; got != want {
		t.Errorf("string rune count = %d, want %d", got, want)
	}
}

func TestCommentsAndBlankLines(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "# one\n\n  \n# two\nx = 1  # inline\n")
	requireNoDiagnostics(t, res)
	assertTokenPairs(t, tokenPairs(res), []tok{
		{lexer.KindComment, "# one"},
		{lexer.KindNL, "\n"},
		{lexer.KindNL, "\n"},
		{lexer.KindNL, "\n"},
		{lexer.KindComment, "# two"},
		{lexer.KindNL, "\n"},
		{lexer.KindName, "x"},
		{lexer.KindOp, "="},
		{lexer.KindNumber, "1"},
		{lexer.KindComment, "# inline"},
		{lexer.KindNewline, "\n"},
	})
}

func TestLogicalAndPhysicalLines(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "x = (1 +\n     2)  # c\n")
	requireNoDiagnostics(t, res)
	assertTokenPairs(t, tokenPairs(res), []tok{
		{lexer.KindName, "x"},
		{lexer.KindOp, "="},
		{lexer.KindOp, "("},
		{lexer.KindNumber, "1"},
		{lexer.KindOp, "+"},
		{lexer.KindNL, "\n"},
		{lexer.KindNumber, "2"},
		{lexer.KindOp, ")"},
		{lexer.KindComment, "# c"},
		{lexer.KindNewline, "\n"},
	})
}

func TestExplicitLineContinuation(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "x = 1 + \\\n    2\n")
	requireNoDiagnostics(t, res)
	assertTokenPairs(t, tokenPairs(res), []tok{
		{lexer.KindName, "x"},
		{lexer.KindOp, "="},
		{lexer.KindNumber, "1"},
		{lexer.KindOp, "+"},
		{lexer.KindNumber, "2"},
		{lexer.KindNewline, "\n"},
	})
}

func TestContinuationFollowedByBlankOrCommentLine(t *testing.T) {
	t.Parallel()
	t.Run("blank line ends logical line", func(t *testing.T) {
		t.Parallel()
		_, res := lexSource(t, "x = 1 \\\n\n")
		requireNoDiagnostics(t, res)
		toks := tokenPairs(res)
		last := toks[len(toks)-1]
		if last.kind != lexer.KindNewline || last.text != "\n" {
			t.Fatalf("last token = %s %q, want NEWLINE", last.kind, last.text)
		}
	})
	t.Run("comment line is valid", func(t *testing.T) {
		t.Parallel()
		_, res := lexSource(t, "x = 1 \\\n# comment")
		requireNoDiagnostics(t, res)
		toks := tokenPairs(res)
		want := []tok{
			{lexer.KindName, "x"},
			{lexer.KindOp, "="},
			{lexer.KindNumber, "1"},
			{lexer.KindComment, "# comment"},
			{lexer.KindNewline, ""},
		}
		assertTokenPairs(t, toks, want)
	})
	t.Run("trailing whitespace is valid", func(t *testing.T) {
		t.Parallel()
		_, res := lexSource(t, "x = 1 \\\n   ")
		requireNoDiagnostics(t, res)
	})
	t.Run("nothing after continuation is an error", func(t *testing.T) {
		t.Parallel()
		_, res := lexSource(t, "x = 1 + \\\n")
		requireErrorCode(t, res, lexer.CodeEOFInStatement)
	})
}

func TestCRLF(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "x = 1\r\nif x:\r\n\tpass\r\n")
	requireNoDiagnostics(t, res)
	assertTokenPairs(t, tokenPairs(res), []tok{
		{lexer.KindName, "x"},
		{lexer.KindOp, "="},
		{lexer.KindNumber, "1"},
		{lexer.KindNewline, "\r\n"},
		{lexer.KindName, "if"},
		{lexer.KindName, "x"},
		{lexer.KindOp, ":"},
		{lexer.KindNewline, "\r\n"},
		{lexer.KindIndent, "\t"},
		{lexer.KindName, "pass"},
		{lexer.KindNewline, "\r\n"},
		{lexer.KindDedent, ""},
	})
}

func TestLoneCRIsANewline(t *testing.T) {
	t.Parallel()
	f, res := lexSource(t, "x=1\ry=2\r")
	requireNoDiagnostics(t, res)
	assertTokenPairs(t, tokenPairs(res), []tok{
		{lexer.KindName, "x"},
		{lexer.KindOp, "="},
		{lexer.KindNumber, "1"},
		{lexer.KindNewline, "\r"},
		{lexer.KindName, "y"},
		{lexer.KindOp, "="},
		{lexer.KindNumber, "2"},
		{lexer.KindNewline, "\r"},
	})
	if got := f.Position(8).Line; got != 3 {
		t.Errorf("position after CR newline is on line %d, want 3", got)
	}
}

func TestEOFWithoutNewline(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "x = 1")
	requireNoDiagnostics(t, res)
	assertTokenPairs(t, tokenPairs(res), []tok{
		{lexer.KindName, "x"},
		{lexer.KindOp, "="},
		{lexer.KindNumber, "1"},
		{lexer.KindNewline, ""},
	})
}

func TestEmptyAndTriviaOnlyFiles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		want []tok
	}{
		{"empty", "", nil},
		{"spaces", "   ", []tok{{lexer.KindNL, ""}}},
		{"blank line", "\n", []tok{{lexer.KindNL, "\n"}}},
		{"comment no newline", "# c", []tok{{lexer.KindComment, "# c"}, {lexer.KindNL, ""}}},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, res := lexSource(t, tt.src)
			requireNoDiagnostics(t, res)
			assertTokenPairs(t, tokenPairs(res), tt.want)
		})
	}
}

func TestDumpIsDeterministic(t *testing.T) {
	t.Parallel()
	f, res := lexSource(t, "x = f'{y!r:>3}'\n")
	a := lexer.Dump(f, res.Tokens)
	b := lexer.Dump(f, res.Tokens)
	if a != b {
		t.Fatal("Dump is not deterministic")
	}
	if !strings.Contains(a, "FSTRING_START") || !strings.Contains(a, "FSTRING_END") {
		t.Errorf("dump does not mention f-string tokens:\n%s", a)
	}
}
