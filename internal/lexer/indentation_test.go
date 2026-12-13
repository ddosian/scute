package lexer_test

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/lexer"
)

func TestIndentationStructure(t *testing.T) {
	t.Parallel()
	src := "if x:\n    if y:\n        pass\n    z = 1\nw = 2\n"
	_, res := lexSource(t, src)
	requireNoDiagnostics(t, res)
	assertTokenPairs(t, tokenPairs(res), []tok{
		{lexer.KindName, "if"},
		{lexer.KindName, "x"},
		{lexer.KindOp, ":"},
		{lexer.KindNewline, "\n"},
		{lexer.KindIndent, "    "},
		{lexer.KindName, "if"},
		{lexer.KindName, "y"},
		{lexer.KindOp, ":"},
		{lexer.KindNewline, "\n"},
		{lexer.KindIndent, "        "},
		{lexer.KindName, "pass"},
		{lexer.KindNewline, "\n"},
		{lexer.KindDedent, ""},
		{lexer.KindName, "z"},
		{lexer.KindOp, "="},
		{lexer.KindNumber, "1"},
		{lexer.KindNewline, "\n"},
		{lexer.KindDedent, ""},
		{lexer.KindName, "w"},
		{lexer.KindOp, "="},
		{lexer.KindNumber, "2"},
		{lexer.KindNewline, "\n"},
	})
}

func TestIndentTokenCoversWhitespace(t *testing.T) {
	t.Parallel()
	f, res := lexSource(t, "if x:\n \t pass\n")
	requireNoDiagnostics(t, res)
	var indent *lexer.Token
	for i := range res.Tokens {
		if res.Tokens[i].Kind == lexer.KindIndent {
			indent = &res.Tokens[i]
			break
		}
	}
	if indent == nil {
		t.Fatal("no INDENT token")
	}
	if indent.Text != " \t " {
		t.Errorf("INDENT text = %q, want %q", indent.Text, " \t ")
	}
	if got := string(f.Text()[indent.Range.Start:indent.Range.End]); got != indent.Text {
		t.Errorf("INDENT range covers %q", got)
	}
}

func TestTabsAndSpacesEquivalentAtLevels(t *testing.T) {
	t.Parallel()
	// A tab and eight spaces at different lines represent the same level, and
	// dedenting back to column zero is unambiguous.
	_, res := lexSource(t, "if x:\n\tpass\nif y:\n        pass\n")
	requireNoDiagnostics(t, res)
}

func TestMixedTabsAndSpacesIsTabError(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "if x:\n\tpass\n        pass\n")
	requireErrorCode(t, res, lexer.CodeTabError)
}

func TestInconsistentDedent(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "if x:\n        pass\n    pass\n")
	requireErrorCode(t, res, lexer.CodeIndentation)
}

func TestUnexpectedIndentIsNotALexerError(t *testing.T) {
	t.Parallel()
	// CPython's tokenizer emits INDENT and the parser rejects it.
	_, res := lexSource(t, "x = 1\n  y = 2\n")
	requireNoDiagnostics(t, res)
	assertTokenPairs(t, tokenPairs(res), []tok{
		{lexer.KindName, "x"},
		{lexer.KindOp, "="},
		{lexer.KindNumber, "1"},
		{lexer.KindNewline, "\n"},
		{lexer.KindIndent, "  "},
		{lexer.KindName, "y"},
		{lexer.KindOp, "="},
		{lexer.KindNumber, "2"},
		{lexer.KindNewline, "\n"},
		{lexer.KindDedent, ""},
	})
}

func TestBlankAndCommentLinesDoNotDedent(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "if x:\n    pass\n\n# comment\n    pass\n")
	requireNoDiagnostics(t, res)
	kinds := tokenPairs(res)
	var sawDedentEarly bool
	for _, tok := range kinds {
		if tok.kind == lexer.KindDedent {
			sawDedentEarly = true
		}
		if tok.kind == lexer.KindName && tok.text == "pass" && sawDedentEarly {
			t.Fatal("comment/blank line caused a premature DEDENT")
		}
	}
}

func TestOneLineSuiteHasNoIndent(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "if x: pass\n")
	requireNoDiagnostics(t, res)
	for _, tok := range res.Tokens {
		if tok.Kind == lexer.KindIndent || tok.Kind == lexer.KindDedent {
			t.Errorf("unexpected %s token", tok.Kind)
		}
	}
}

func TestIndentationDepthLimit(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	for i := 0; i < 100; i++ {
		b.WriteString(strings.Repeat(" ", 4*i))
		b.WriteString("if 1:\n")
	}
	b.WriteString(strings.Repeat(" ", 400))
	b.WriteString("pass\n")
	_, res := lexSource(t, b.String())
	requireErrorCode(t, res, lexer.CodeIndentation)
}

func TestFormFeedResetsIndentationColumns(t *testing.T) {
	t.Parallel()
	// \f resets the column count in CPython's tokenizer, so this line is at
	// column four.
	_, res := lexSource(t, "if x:\n\f    pass\n")
	requireNoDiagnostics(t, res)
	var indent string
	for _, tok := range res.Tokens {
		if tok.Kind == lexer.KindIndent {
			indent = tok.Text
		}
	}
	if indent != "\f    " {
		t.Errorf("INDENT text = %q", indent)
	}
}
