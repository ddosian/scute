package literal

import "testing"

// TestDecodeStringLiterals covers the source-level forms the literal decoder
// must accept: every quote style, prefixes, escapes, multiline triple-quoted
// values and implicitly concatenated chunks. Inputs are raw source spellings
// exactly as the parser and lexer retain them in Constant.Text.
func TestDecodeStringLiterals(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   string
		want string
	}{
		{"single quotes", `'abc'`, "abc"},
		{"double quotes", `"abc"`, "abc"},
		{"empty", `""`, ""},
		{"empty single", `''`, ""},
		{"triple double", `"""abc"""`, "abc"},
		{"triple single", `'''abc'''`, "abc"},
		{"empty triple", `""""""`, ""},
		{"triple with double quote", `"""a"b"""`, `a"b`},
		{"triple with single quote", `'''a'b'''`, `a'b`},
		{"triple multiline", "\"\"\"line1\nline2\"\"\"", "line1\nline2"},
		{"triple escaped delimiter", `"""escaped \""" delimiter"""`, `escaped """ delimiter`},
		{"triple ends with quote", `"""ends with " """`, `ends with " `},
		{"unicode prefix", `u"café"`, "café"},
		{"uppercase unicode prefix", `U"café"`, "café"},
		{"bytes prefix", `b"abc"`, "abc"},
		{"uppercase bytes prefix", `B"abc"`, "abc"},
		{"raw prefix", `r"\n"`, `\n`},
		{"uppercase raw prefix", `R"\n"`, `\n`},
		{"raw escaped quote", `r"a\"b"`, `a\"b`},
		{"raw triple", `r"""a\n"b"""`, "a\\n\"b"},
		{"raw bytes prefix", `br"\n"`, `\n`},
		{"reverse raw bytes prefix", `rb"\n"`, `\n`},
		{"newline escape", `"a\nb"`, "a\nb"},
		{"carriage return escape", `"a\rb"`, "a\rb"},
		{"tab escape", `"a\tb"`, "a\tb"},
		{"backslash escape", `"a\\b"`, `a\b`},
		{"escaped single quote", `"a\'b"`, "a'b"},
		{"escaped double quote", `'a\"b'`, `a"b`},
		{"hex escape", `"\x41\x42\x43"`, "ABC"},
		{"invalid hex escape preserved", `"a\xZZb"`, `a\xZZb`},
		{"unknown escape preserved", `"a\qb"`, `a\qb`},
		{"line continuation", "\"a\\\nb\"", "ab"},
		{"crlf line continuation", "\"a\\\r\nb\"", "ab"},
		{"unicode content", `"☃ é"`, "☃ é"},
		{"adjacent spaces", `"scute " "runs " "native"`, "scute runs native"},
		{"adjacent newlines", "\"scute \"\n       \"runs \"\n       \"native\"", "scute runs native"},
		{"adjacent comment", "\"a\"  # between\n       \"b\"", "ab"},
		{"adjacent line continuation", "\"a\" \\\n      \"b\"", "ab"},
		{"adjacent mixed quotes", `"a" 'b' """c""" '''d'''`, "abcd"},
		{"adjacent with escapes", "\"a\\n\" \"b\\t\" \"c\\x41\"", "a\nb\tcA"},
		{"adjacent raw then normal", `r"raw\n" "normal"`, `raw\nnormal`},
		{"adjacent normal then raw", `"normal\n" r"raw\n"`, "normal\nraw\\n"},
		{"adjacent prefix per chunk", `u"a" R"b\n" "c"`, "ab\\nc"},
		{"adjacent empties", `"" "" ""`, ""},
		{"adjacent multiline triples", "\"\"\"a\n\"\"\" '''b\n'''", "a\nb\n"},
		{"fstring literal chunk unchanged", `line\nbreak`, `line\nbreak`},
		{"bare text unchanged", `abc`, "abc"},
		{"prefix-like text unchanged", `runs native`, "runs native"},
		{"empty source unchanged", ``, ""},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := DecodeString(test.in); got != test.want {
				t.Errorf("DecodeString(%q) = %q, want %q", test.in, got, test.want)
			}
		})
	}
}
