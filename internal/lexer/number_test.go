package lexer_test

import (
	"testing"

	"github.com/ddosian/scute/internal/lexer"
)

func TestNumericLiterals(t *testing.T) {
	t.Parallel()
	valid := []string{
		"0", "7", "123", "1_000", "0_0", "00",
		"0xFF", "0X_ff", "0o777", "0O_7", "0b1010", "0B_10",
		"1.0", "1.", ".5", "0.0", "1_0.0_1",
		"1e10", "1E-5", "1e+3", "1.5e-3", ".5e2",
		"1j", "1J", "1.5j", "1e5j", "1_0j", ".5j",
	}
	for _, lit := range valid {
		lit := lit
		t.Run(lit, func(t *testing.T) {
			t.Parallel()
			_, res := lexSource(t, "x = "+lit+"\n")
			requireNoDiagnostics(t, res)
			if got := res.Tokens[2]; got.Kind != lexer.KindNumber || got.Text != lit {
				t.Fatalf("literal %q tokenized as %s %q", lit, got.Kind, got.Text)
			}
		})
	}
}

func TestMalformedNumbers(t *testing.T) {
	t.Parallel()
	bad := []string{"0x", "0b", "0o", "1_", "1__0", "1e+", "0b102", "0o8", "1_.5", "0x1_"}
	for _, lit := range bad {
		lit := lit
		t.Run(lit, func(t *testing.T) {
			t.Parallel()
			_, res := lexSource(t, "x = "+lit+"\n")
			requireErrorCode(t, res, lexer.CodeInvalidNumber)
		})
	}
}

func TestNumberValueChecksAreNotLexerErrors(t *testing.T) {
	t.Parallel()
	// CPython's tokenizer emits a single NUMBER for these; leading zeros and
	// literals glued to names are rejected by later stages.
	for _, lit := range []string{"007", "09", "1if"} {
		lit := lit
		t.Run(lit, func(t *testing.T) {
			t.Parallel()
			_, res := lexSource(t, "x = "+lit+"\n")
			requireNoDiagnostics(t, res)
		})
	}
}

func TestMalformedBaseLiteralReportsOnce(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "x = 0b2\n")
	if len(res.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %+v, want exactly one", res.Diagnostics)
	}
	if res.Diagnostics[0].Code != lexer.CodeInvalidNumber {
		t.Errorf("code = %s, want LEX003", res.Diagnostics[0].Code)
	}
}

func TestNumberMaximalMunchSplits(t *testing.T) {
	t.Parallel()
	tests := []struct {
		src  string
		want []tok
	}{
		{"x = 1e\n", []tok{
			{lexer.KindName, "x"}, {lexer.KindOp, "="},
			{lexer.KindNumber, "1"}, {lexer.KindName, "e"}, {lexer.KindNewline, "\n"},
		}},
		{"x = 123abc\n", []tok{
			{lexer.KindName, "x"}, {lexer.KindOp, "="},
			{lexer.KindNumber, "123"}, {lexer.KindName, "abc"}, {lexer.KindNewline, "\n"},
		}},
		{"x = 0x1j\n", []tok{
			{lexer.KindName, "x"}, {lexer.KindOp, "="},
			{lexer.KindNumber, "0x1"}, {lexer.KindName, "j"}, {lexer.KindNewline, "\n"},
		}},
		{"x = 1.2.3\n", []tok{
			{lexer.KindName, "x"}, {lexer.KindOp, "="},
			{lexer.KindNumber, "1.2"}, {lexer.KindNumber, ".3"}, {lexer.KindNewline, "\n"},
		}},
		{"x = 1._5\n", []tok{
			{lexer.KindName, "x"}, {lexer.KindOp, "="},
			{lexer.KindNumber, "1."}, {lexer.KindName, "_5"}, {lexer.KindNewline, "\n"},
		}},
		{"x = 1e_5\n", []tok{
			{lexer.KindName, "x"}, {lexer.KindOp, "="},
			{lexer.KindNumber, "1"}, {lexer.KindName, "e_5"}, {lexer.KindNewline, "\n"},
		}},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.src, func(t *testing.T) {
			t.Parallel()
			_, res := lexSource(t, tt.src)
			requireNoDiagnostics(t, res)
			assertTokenPairs(t, tokenPairs(res), tt.want)
		})
	}
}
