package native_test

import (
	"strings"
	"testing"
)

// These tests exercise str built-in methods through the full native pipeline.
// ASCII case mapping, code-point indexing and the no-argument strip form match
// CPython; non-ASCII case mapping is an explicit unsupported error.

func TestNativeStringMethods(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "strip upper lower whitespace split",
			source: `print("  Hello World  ".strip())
print("\t padded \n".strip())
print("".strip())
print("abc".upper())
print("ABC".lower())
print("MiXeD 123".upper())
print(" a  b \t c\n".split())
print("".split())
print("   ".split())
`,
			want: "Hello World\npadded\n\nABC\nabc\nMIXED 123\n['a', 'b', 'c']\n[]\n[]\n",
		},
		{
			name: "separator split and join round trip",
			source: `print("a,b,c".split(","))
print("x--y--z".split("--"))
print("a,".split(","))
print(",a".split(","))
print("".split(","))
print("-".join("abc"))
print("-".join(["a", "b", "c"]))
print("".join([]))
print("".join(["x"]))
print("|".join("a,b,c".split(",")))
`,
			want: "['a', 'b', 'c']\n['x', 'y', 'z']\n['a', '']\n['', 'a']\n['']\na-b-c\na-b-c\n\nx\na|b|c\n",
		},
		{
			name: "startswith endswith replace",
			source: `print("hello".startswith("he"), "hello".startswith("lo"))
print("hello".endswith("lo"), "hello".endswith("he"))
print("hello".startswith(""))
print("banana".replace("na", "X"))
print("banana".replace("zz", "X"))
print("aaa".replace("a", "aa"))
`,
			want: "True False\nTrue False\nTrue\nbaXX\nbanana\naaaaaa\n",
		},
		{
			name: "find and count use code points",
			source: `print("banana".find("na"), "banana".find("zz"), "banana".find(""))
print("banana".count("na"), "banana".count("an"), "banana".count(""))
print("aé👍z".find("👍"))
print("aé👍z".find("z"))
print("ééx".count("é"))
print(len("ééx".split("x")[0]))
`,
			want: "2 -1 0\n2 2 7\n2\n3\n2\n2\n",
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

func TestNativeStringMethodErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "non-ASCII upper",
			source:  "print(\"é\".upper())\n",
			message: "NotImplementedError: case mapping is supported only for ASCII strings",
		},
		{
			name:    "non-ASCII lower",
			source:  "print(\"É\".lower())\n",
			message: "NotImplementedError: case mapping is supported only for ASCII strings",
		},
		{
			name:    "empty separator",
			source:  "print(\"abc\".split(\"\"))\n",
			message: "ValueError: empty separator",
		},
		{
			name:    "empty old replace",
			source:  "print(\"abc\".replace(\"\", \"x\"))\n",
			message: "ValueError: replace() requires a non-empty old string",
		},
		{
			name:    "join non-string element",
			source:  "print(\"-\".join([1, 2]))\n",
			message: "TypeError: join() argument must be an iterable of strings",
		},
		{
			name:    "startswith non-string",
			source:  "print(\"abc\".startswith(1))\n",
			message: "TypeError: startswith()/endswith() argument must be a string",
		},
		{
			name:    "replace non-string",
			source:  "print(\"abc\".replace(1, 2))\n",
			message: "TypeError: replace() arguments must be strings",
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
