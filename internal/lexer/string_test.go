package lexer_test

import (
	"testing"

	"github.com/ddosian/scute/internal/lexer"
)

func TestStringForms(t *testing.T) {
	t.Parallel()
	tests := []struct {
		src     string
		want    string
		flags   lexer.StringInfo
		noError bool
	}{
		{`x = 'a'` + "\n", "'a'", lexer.StringInfo{Quote: '\''}, true},
		{`x = "a"` + "\n", `"a"`, lexer.StringInfo{Quote: '"'}, true},
		{`x = r'\n'` + "\n", `r'\n'`, lexer.StringInfo{Prefix: "r", Quote: '\'', Raw: true}, true},
		{`x = R"a"` + "\n", `R"a"`, lexer.StringInfo{Prefix: "R", Quote: '"', Raw: true}, true},
		{`x = b'abc'` + "\n", `b'abc'`, lexer.StringInfo{Prefix: "b", Quote: '\'', Bytes: true}, true},
		{`x = Rb'abc'` + "\n", `Rb'abc'`, lexer.StringInfo{Prefix: "Rb", Quote: '\'', Raw: true, Bytes: true}, true},
		{`x = u'a'` + "\n", `u'a'`, lexer.StringInfo{Prefix: "u", Quote: '\'', Unicode: true}, true},
		{`x = '''a` + "\n" + `b'''` + "\n", "'''a\nb'''", lexer.StringInfo{Quote: '\'', Triple: true}, true},
		{`x = r"""a\b"""` + "\n", `r"""a\b"""`, lexer.StringInfo{Prefix: "r", Quote: '"', Triple: true, Raw: true}, true},
		{`x = b"""a` + "\n" + `b"""` + "\n", "b\"\"\"a\nb\"\"\"", lexer.StringInfo{Prefix: "b", Quote: '"', Triple: true, Bytes: true}, true},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.src, func(t *testing.T) {
			t.Parallel()
			_, res := lexSource(t, tt.src)
			if tt.noError {
				requireNoDiagnostics(t, res)
			}
			str := res.Tokens[2]
			if str.Kind != lexer.KindString || str.Text != tt.want {
				t.Fatalf("string = %s %q, want STRING %q", str.Kind, str.Text, tt.want)
			}
			if str.Str != tt.flags {
				t.Errorf("StringInfo = %+v, want %+v", str.Str, tt.flags)
			}
		})
	}
}

func TestAdjacentStringsAreSeparateTokens(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, `x = "a" 'b' r"c"`+"\n")
	requireNoDiagnostics(t, res)
	assertTokenPairs(t, tokenPairs(res), []tok{
		{lexer.KindName, "x"},
		{lexer.KindOp, "="},
		{lexer.KindString, `"a"`},
		{lexer.KindString, `'b'`},
		{lexer.KindString, `r"c"`},
		{lexer.KindNewline, "\n"},
	})
}

func TestStringEscapeDiagnostics(t *testing.T) {
	t.Parallel()
	valid := []string{
		`"\n\t\r\\\'\"\a\b\f\v"`,
		`"\0\12\377"`,
		`"\x41\u1234\U0001F600"`,
		`"\N{SNOWMAN}"`,
		`r"\q"`,
	}
	for _, src := range valid {
		src := src
		t.Run("valid "+src, func(t *testing.T) {
			t.Parallel()
			_, res := lexSource(t, "x = "+src+"\n")
			requireNoDiagnostics(t, res)
		})
	}

	_, res := lexSource(t, `x = "\q"`+"\n")
	if len(res.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %+v, want one warning", res.Diagnostics)
	}
	if d := res.Diagnostics[0]; d.Code != lexer.CodeInvalidEscape || d.Severity.String() != "warning" {
		t.Errorf("diagnostic = %+v, want LEX004 warning", d)
	}

	for _, src := range []string{`"\x1"`, `"\u12"`, `"\U0001"`, `"\N{}"`} {
		src := src
		t.Run("malformed "+src, func(t *testing.T) {
			t.Parallel()
			_, res := lexSource(t, "x = "+src+"\n")
			requireErrorCode(t, res, lexer.CodeInvalidEscape)
		})
	}
}

func TestBytesRejectNonASCII(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, `x = b"é"`+"\n")
	requireErrorCode(t, res, lexer.CodeInvalidString)
}

func TestUnterminatedStrings(t *testing.T) {
	t.Parallel()
	tests := []string{
		`x = "abc`,
		"x = \"abc\n",
		`x = '''abc`,
		`x = r"abc\`,
	}
	for _, src := range tests {
		src := src
		t.Run(src, func(t *testing.T) {
			t.Parallel()
			_, res := lexSource(t, src)
			requireErrorCode(t, res, lexer.CodeUnterminatedString)
		})
	}
}

func TestInvalidStringPrefixIsNameThenString(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, `x = bf"a"`+"\n")
	requireNoDiagnostics(t, res)
	assertTokenPairs(t, tokenPairs(res), []tok{
		{lexer.KindName, "x"},
		{lexer.KindOp, "="},
		{lexer.KindName, "bf"},
		{lexer.KindString, `"a"`},
		{lexer.KindNewline, "\n"},
	})
}

func TestStringLineContinuation(t *testing.T) {
	t.Parallel()
	_, res := lexSource(t, "x = \"a\\\nb\"\n")
	requireNoDiagnostics(t, res)
	if got := res.Tokens[2]; got.Kind != lexer.KindString || got.Text != "\"a\\\nb\"" {
		t.Errorf("token = %s %q", got.Kind, got.Text)
	}
	if got := res.Tokens[3]; got.Kind != lexer.KindNewline {
		t.Errorf("after string got %s, want NEWLINE", got.Kind)
	}
}
