package lexer_test

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/pkg/diagnostics"
)

func TestUnexpectedCharacter(t *testing.T) {
	t.Parallel()
	f, res := lexSource(t, "x = $\n")
	requireErrorCode(t, res, lexer.CodeUnexpectedCharacter)
	d := findCode(t, res, lexer.CodeUnexpectedCharacter)
	if got := d.Span.Start; got.Line != 1 || got.Column != 5 {
		t.Errorf("span start = %v, want 1:5", got)
	}
	if !strings.Contains(d.Message, "$") {
		t.Errorf("message %q does not name the character", d.Message)
	}
	if got := string(f.Text()[d.Span.Start.Offset:d.Span.End.Offset]); got != "$" {
		t.Errorf("diagnostic covers %q, want $", got)
	}
}

func TestInvalidUnicodeCharacterIsRejected(t *testing.T) {
	t.Parallel()
	// CPython's tokenizer accepts some non-identifier Unicode as NAME and lets
	// the parser fail; the lexer reports the lexical problem directly.
	_, res := lexSource(t, "x = ¤\n")
	requireErrorCode(t, res, lexer.CodeUnexpectedCharacter)
}

func TestLineContinuationErrors(t *testing.T) {
	t.Parallel()
	t.Run("character after backslash", func(t *testing.T) {
		t.Parallel()
		_, res := lexSource(t, "x = 1 + \\ 2\n")
		requireErrorCode(t, res, lexer.CodeLineContinuation)
	})
	t.Run("backslash at EOF", func(t *testing.T) {
		t.Parallel()
		_, res := lexSource(t, "x = 1 + \\")
		requireErrorCode(t, res, lexer.CodeLineContinuation)
	})
}

func TestBracketErrors(t *testing.T) {
	t.Parallel()
	t.Run("unclosed", func(t *testing.T) {
		t.Parallel()
		_, res := lexSource(t, "x = (1\n")
		d := findCode(t, res, lexer.CodeEOFInStatement)
		if len(d.Notes) == 0 {
			t.Error("missing note pointing at the unmatched bracket")
		}
	})
	t.Run("unmatched close", func(t *testing.T) {
		t.Parallel()
		_, res := lexSource(t, "x = 1)\n")
		requireErrorCode(t, res, lexer.CodeBracket)
	})
	t.Run("mismatched", func(t *testing.T) {
		t.Parallel()
		_, res := lexSource(t, "x = ([)]\n")
		requireErrorCode(t, res, lexer.CodeBracket)
	})
}

func TestNestingLimit(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "x = "+strings.Repeat("(", 205)+"1"+strings.Repeat(")", 205)+"\n")
	requireErrorCode(t, res, lexer.CodeNesting)
}

func TestDiagnosticsAreOrdered(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "$ ? `\n")
	if len(res.Diagnostics) < 3 {
		t.Fatalf("diagnostics = %d, want at least 3", len(res.Diagnostics))
	}
	for i := 1; i < len(res.Diagnostics); i++ {
		if res.Diagnostics[i].Span.Start.Offset < res.Diagnostics[i-1].Span.Start.Offset {
			t.Errorf("diagnostics are not in source order: %+v", res.Diagnostics)
		}
	}
}

func findCode(t *testing.T, res lexer.Result, code diagnostics.Code) diagnostics.Diagnostic {
	t.Helper()
	for _, d := range res.Diagnostics {
		if d.Code == code {
			return d
		}
	}
	t.Fatalf("no %s diagnostic; got %+v", code, res.Diagnostics)
	return diagnostics.Diagnostic{}
}
