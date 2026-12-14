package native_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

// TestNativeStringLiteralForms covers triple-quoted literals, implicitly
// concatenated literals, prefixes and escapes end to end. Expected output was
// cross-checked against CPython 3.12.
func TestNativeStringLiteralForms(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `message = """scute
runs native"""
print(message)
print(len(message))
print(repr(message))
joined = ("scute "
          "runs "
          "native")
print(joined)
print("a" 'b' """c""" '''d''')
print(r"raw\n" "normal\n")
print("tab\tend")
print("""quote " and ' inside""")
print("""escaped \""" delimiter""")
print("line \
continued")
print("hex:\x41\x42")
`
	want := "scute\nruns native\n17\n'scute\\nruns native'\nscute runs native\nabcd\nraw\\nnormal\n\ntab\tend\nquote \" and ' inside\nescaped \"\"\" delimiter\nline continued\nhex:AB\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

// TestNativeStrings covers string concatenation, repetition and the unchanged
// comparison path. Expected output was cross-checked against CPython.
func TestNativeStrings(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "concatenation",
			source: `print("a" + "b")
print("" + "")
print("x" + "")
print("" + "y")
print(len("a" + "bc"))
print(("a" + "b") * 2)
`,
			want: "ab\n\nx\ny\n3\nabab\n",
		},
		{
			name: "repetition",
			source: `print("ab" * 3)
print(3 * "ab")
print("ab" * 0)
print(0 * "ab")
print("ab" * -2)
print(-2 * "ab")
print("ab" * True)
print(True * "ab")
print("ab" * False)
print("" * 4)
print("aé" * 2)
`,
			want: "ababab\nababab\n\n\n\n\nab\nab\n\n\naéaé\n",
		},
		{
			name: "comparison unchanged",
			source: `print("a" == "a")
print("a" == "b")
print("a" != "b")
print("a" < "b")
print("b" >= "a")
print("abc" == "ab" + "c")
print("b" in "abc")
print(len("a" + "bc"))
`,
			want: "True\nFalse\nTrue\nTrue\nTrue\nTrue\nTrue\n3\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status != 0 {
				t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, test.want)
			}
		})
	}
}

// TestNativeFStrings covers literal parts, formatted values, nested quotes
// (PEP 701), conversions, nested f-strings and formatting inside a loop.
func TestNativeFStrings(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "fields and literal braces",
			source: `x = 42
name = "world"
print(f"hello {name}")
print(f"{x} and {x + 1}")
print(f"{{literal}} {x}")
print(f"{"nested"} {name}")
print(f"{name!s} {name!r}")
print(f"{[1, "a"]!r}")
print(f"{x!s}-{x!r}")
print(f"{1.5} {True} {None}")
print(f"{x:}")
print(f"{'q'!r:}")
`,
			want: "hello world\n42 and 43\n{literal} 42\nnested world\nworld 'world'\n[1, 'a']\n42-42\n1.5 True None\n42\n'q'\n",
		},
		{
			name: "literal escapes and quotes",
			source: `print(f"line\nbreak")
print(f'"abc"')
print(f"\ttab")
print(rf"raw\nkeep")
`,
			want: "line\nbreak\n\"abc\"\n\ttab\nraw\\nkeep\n",
		},
		{
			name: "empty f-string and adjacent fields",
			source: `print(f"")
print(f"a{1}b{2}c{3}")
print(f"{""}{""}")
`,
			want: "\na1b2c3\n\n",
		},
		{
			name: "loop",
			source: `total = 0
for i in range(4):
    total = total + i
    print(f"i={i} total={total}")
print(f"done: {total}")
`,
			want: "i=0 total=0\ni=1 total=1\ni=2 total=3\ni=3 total=6\ndone: 6\n",
		},
		{
			name: "nested f-strings",
			source: `inner = f"<{3}>"
print(f"[{inner}]")
print(f"{f"{1}"}")
print(f"{ {"k": 1}!r}")
`,
			want: "[<3>]\n1\n{'k': 1}\n",
		},
		{
			name: "ascii conversion",
			source: `print(f"{'é'!a}")
print(f"{'👍'!a}")
print(f"{'abc'!a}")
`,
			want: "'\\xe9'\n'\\U0001f44d'\n'abc'\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status != 0 {
				t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, test.want)
			}
		})
	}
}

// TestNativeConversionBuiltins checks str, repr, bool, int and float for every
// supported argument type, including truncation of negative floats.
func TestNativeConversionBuiltins(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "str",
			source: `print(str(), str(5), str(-3), str(True), str(None), str(1.5))
print(str("raw"), str(""))
print(str([1, "a"]), str((1, 2)), str({"k": [1]}))
`,
			want: " 5 -3 True None 1.5\nraw \n[1, 'a'] (1, 2) {'k': [1]}\n",
		},
		{
			name: "repr",
			source: `print(repr("a'b"), repr('a"b'), repr(5), repr(True), repr(None), repr(1.5))
print(repr([1, "a"]), repr((1,)))
print(repr("a\\b"))
`,
			want: "\"a'b\" 'a\"b' 5 True None 1.5\n[1, 'a'] (1,)\n'a\\\\b'\n",
		},
		{
			name: "bool",
			source: `print(bool(), bool(0), bool(1), bool(""), bool("x"))
print(bool([]), bool([0]), bool(()), bool((0,)), bool({}), bool(set()))
`,
			want: "False False True False True\nFalse True False True False False\n",
		},
		{
			name: "int",
			source: `print(int(), int(7), int(-7), int(True), int(False))
print(int(3.9), int(-3.9), int(0.5), int(-0.5), int(2.0))
print(int("42"), int(" -17 "), int("+8"), int("0"))
`,
			want: "0 7 -7 1 0\n3 -3 0 0 2\n42 -17 8 0\n",
		},
		{
			name: "float",
			source: `print(float(), float(3), float(-2), float(True), float(False))
print(float(1.5), float("2.5"), float("-1.25e2"), float(".5"), float("1e-7"))
print(float("  7  "), float("5."), float("-0.0"))
`,
			want: "0.0 3.0 -2.0 1.0 0.0\n1.5 2.5 -125.0 0.5 1e-07\n7.0 5.0 -0.0\n",
		},
		{
			name: "inside f-strings",
			source: `print(f"{str(3)} {repr(["a"])} {bool(1)} {int(2.9)} {float(1)}")
print(f"{int("4") + int(5.5)}")
`,
			want: "3 ['a'] True 2 1.0\n9\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status != 0 {
				t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, test.want)
			}
		})
	}
}

// TestNativeStringErrors covers the explicit runtime failures: cross-type
// concatenation, oversized repetition and conversion inputs the backend
// refuses by name. Unsupported literal format specs are compile-time
// rejections covered elsewhere.
func TestNativeStringErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "str plus int",
			source:  "print(\"a\" + 1)\n",
			message: "TypeError: unsupported operand type(s) for arithmetic",
		},
		{
			name:    "int plus str",
			source:  "print(1 + \"a\")\n",
			message: "TypeError: unsupported operand type(s) for arithmetic",
		},
		{
			name:    "str times str",
			source:  "print(\"a\" * \"b\")\n",
			message: "TypeError: unsupported operand type(s) for arithmetic",
		},
		{
			name:    "repetition overflow",
			source:  "print(\"ab\" * 1099511627776)\n",
			message: "OverflowError: sequence repetition is too large",
		},
		{
			name:    "large output exhausts representation buffer",
			source:  "print(\"ab\" * 1000000)\n",
			message: "MemoryError: representation buffer exhausted",
		},
		{
			name:    "int of non-numeric string",
			source:  "print(int(\"abc\"))\n",
			message: "ValueError: invalid literal for int() with base 10",
		},
		{
			name:    "int of float string",
			source:  "print(int(\"1.5\"))\n",
			message: "ValueError: invalid literal for int() with base 10",
		},
		{
			name:    "int of list",
			source:  "print(int([]))\n",
			message: "TypeError: int() argument must be a string or a real number",
		},
		{
			name:    "float of non-numeric string",
			source:  "print(float(\"abc\"))\n",
			message: "ValueError: could not convert string to float",
		},
		{
			name:    "float of list",
			source:  "print(float([]))\n",
			message: "TypeError: float() argument must be a string or a real number",
		},
		{
			name:    "float parsing limitation",
			source:  "print(float(\"1e400\"))\n",
			message: "ValueError: float() string parsing supports at most 15 significant digits",
		},
		{
			name:    "percent formatting with dynamic string",
			source:  "fmt = \"%s ran %d times\"\nprint(fmt % (\"scute\", 3))\n",
			message: "NotImplementedError: percent string formatting is not supported yet",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status == 0 {
				t.Fatalf("program succeeded, want a non-zero exit status; stdout: %q", run.stdout)
			}
			if !strings.Contains(run.stderr, test.message) {
				t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
			}
		})
	}
}

// TestNativeConversionsRejectArgumentForms checks that argument forms the
// backend cannot honour are refused at compile time instead of being dropped.
func TestNativeConversionsRejectArgumentForms(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{"str arity", "print(str(1, 2))\n", "str() with 2 arguments"},
		{"repr arity", "print(repr())\n", "repr() with 0 arguments"},
		{"bool arity", "print(bool(1, 2))\n", "bool() with 2 arguments"},
		{"int arity", "print(int(1, 2))\n", "int() with 2 arguments"},
		{"float arity", "print(float(1, 2))\n", "float() with 2 arguments"},
		{"int keyword", "print(int(x=1))\n", "non-positional"},
		{"float star", "print(float(*[1]))\n", "non-positional"},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			compileUnsupported(t, test.source, test.message)
		})
	}
}

// TestNativePercentFormatCompileRejection checks that a string literal on the
// left of `%` is rejected before emission with an explicit feature-gap message.
func TestNativePercentFormatCompileRejection(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		source string
	}{
		{"one substitution", "name = \"scute\"\nprint(\"%s\" % name)\n"},
		{"tuple substitutions", "print(\"%s ran %d times\" % (\"scute\", 3))\n"},
		{"no conversions", "print(\"literal\" % 5)\n"},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			compileUnsupported(t, test.source, "percent string formatting is not supported yet")
		})
	}
}

// TestNativeNumericModuloUnaffected proves the percent-formatting rejection
// never reaches numeric modulo, including inside an f-string.
func TestNativeNumericModuloUnaffected(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `print(5 % 2)
print(-7 % 3)
print(7.5 % 2)
print(f"{5 % 2}")
`)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if want := "1\n2\n1.5\n1\n"; run.stdout != want {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
}

// compileUnsupported asserts that compiling source to LLVM IR fails with an
// explicit unsupported diagnostic mentioning message.
func compileUnsupported(t *testing.T, source, message string) {
	t.Helper()
	driver := compiler.New()
	res, err := driver.Compile(context.Background(), compiler.Options{
		Filename: "unsupported.py",
		Source:   []byte(source),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	artifact, buildErr := native.Compile(context.Background(), res.IR, native.Options{})
	if artifact.TempDir != "" {
		t.Cleanup(func() { os.RemoveAll(artifact.TempDir) })
	}
	if buildErr == nil {
		t.Fatalf("native backend accepted %q", source)
	}
	if !compiler.IsUnsupported(buildErr) {
		t.Errorf("error = %v, want an explicit unsupported diagnostic", buildErr)
	}
	if !strings.Contains(buildErr.Error(), message) {
		t.Errorf("error = %v, want it to contain %q", buildErr, message)
	}
}
