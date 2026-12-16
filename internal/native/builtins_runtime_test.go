package native_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

// TestNativeIterableBuiltins covers list(), tuple(), sorted(), sum(), min(),
// max(), enumerate(), zip(), reversed(), abs(), all() and any(). Expected
// output was cross-checked against CPython 3.12 except where the backend
// deliberately returns an eager list from enumerate/zip/reversed; those cases
// wrap the result in list() when the output is compared, and the eager repr is
// asserted separately.
func TestNativeIterableBuiltins(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "list and tuple of each iterable",
			source: `print(list())
print(list(range(3)))
print(list("ab"))
print(list((1, 2)))
print(list([1, 2]))
print(list({"a": 1, "b": 2}))
print(tuple())
print(tuple(range(3)))
print(tuple("ab"))
print(tuple([1, 2]))
print(len(list(set([5, 5]))))
print(5 in list(set([5])))
`,
			want: "[]\n[0, 1, 2]\n['a', 'b']\n[1, 2]\n[1, 2]\n['a', 'b']\n()\n(0, 1, 2)\n('a', 'b')\n(1, 2)\n1\nTrue\n",
		},
		{
			name: "sorted ascending and stable",
			source: `print(sorted([]))
print(sorted([3, 1, 2]))
print(sorted([2, 1, 2, 1, 2]))
print(sorted((5, 2, 9)))
print(sorted("bca"))
print(sorted(range(4, 0, -1)))
print(sorted({"b": 1, "a": 2}))
print(sorted([-1, 3, -5, 0]))
`,
			want: "[]\n[1, 2, 3]\n[1, 1, 2, 2, 2]\n[2, 5, 9]\n['a', 'b', 'c']\n[1, 2, 3, 4]\n['a', 'b']\n[-5, -1, 0, 3]\n",
		},
		{
			name: "sum with and without start",
			source: `print(sum([]))
print(sum([1, 2, 3]))
print(sum([1, 2, 3], 10))
print(sum(range(5)))
print(sum((1.5, 2.5)))
print(sum([True, True, False]))
print(sum([1, 2], 0))
`,
			want: "0\n6\n16\n10\n4.0\n2\n3\n",
		},
		{
			name: "min and max forms",
			source: `print(min([3, 1, 2]))
print(max([3, 1, 2]))
print(min("bca"))
print(max("bca"))
print(min(range(5)))
print(max(range(5)))
print(min(4, 2, 8, 2))
print(max(4, 2, 8, 2))
print(min(1.5, -2.0, 3.5))
print(min("b", "a", "c"))
`,
			want: "1\n3\na\nc\n0\n4\n2\n8\n-2.0\na\n",
		},
		{
			name: "enumerate with and without start",
			source: `print(list(enumerate([])))
print(list(enumerate(["a", "b"])))
print(list(enumerate(["a", "b"], 5)))
print(list(enumerate("xy")))
print(len(enumerate([1, 2, 3])))
print(list(enumerate([10, 20])))
`,
			want: "[]\n[(0, 'a'), (1, 'b')]\n[(5, 'a'), (6, 'b')]\n[(0, 'x'), (1, 'y')]\n3\n[(0, 10), (1, 20)]\n",
		},
		{
			name: "zip stops at the shortest input",
			source: `print(list(zip([1, 2, 3], ["a", "b", "c"])))
print(list(zip([1, 2], [3, 4, 5])))
print(list(zip([1, 2, 3], [4, 5])))
print(list(zip([1, 2])))
print(list(zip([], [1])))
print(list(zip([1, 2], [3, 4], [5, 6])))
print([pair[0] for pair in zip([7, 8], [9, 10])])
`,
			want: "[(1, 'a'), (2, 'b'), (3, 'c')]\n[(1, 3), (2, 4)]\n[(1, 4), (2, 5)]\n[(1,), (2,)]\n[]\n[(1, 3, 5), (2, 4, 6)]\n[7, 8]\n",
		},
		{
			name: "reversed of list tuple str range",
			source: `print(list(reversed([1, 2, 3])))
print(list(reversed(())))
print(list(reversed((1, 2, 3))))
print(list(reversed("abc")))
print(list(reversed(range(5))))
print(list(reversed([])))
print(list(reversed([1])))
`,
			want: "[3, 2, 1]\n[]\n[3, 2, 1]\n['c', 'b', 'a']\n[4, 3, 2, 1, 0]\n[]\n[1]\n",
		},
		{
			name: "abs on ints floats and bools",
			source: `print(abs(-5))
print(abs(5))
print(abs(0))
print(abs(-2.5))
print(abs(2.5))
print(abs(True))
print(abs(False))
print(abs(-0.0))
`,
			want: "5\n5\n0\n2.5\n2.5\n1\n0\n0.0\n",
		},
		{
			name: "all and any truthiness",
			source: `print(all([]))
print(any([]))
print(all([1, 2, 3]))
print(any([0, 0, 0]))
print(any([0, 2, 0]))
print(all([1, 0, 2]))
print(all([True, 1, "x"]))
print(any([False, "", None]))
print(all([[1], (0,), {"a": 1}]))
print(any([[], {}, ()]))
print(all(range(1, 4)))
print(any(range(3)))
`,
			want: "True\nFalse\nTrue\nFalse\nTrue\nFalse\nTrue\nFalse\nTrue\nFalse\nTrue\nTrue\n",
		},
		{
			name: "nested calls",
			source: `print(sorted(list(reversed([3, 1, 2]))))
print(sum(sorted([3, 1, 2])))
print(max(list(zip([1, 2], [3, 4]))[0]))
print(list(enumerate(sorted([3, 1, 2]))))
print(len(list(zip("ab", range(5)))))
`,
			want: "[1, 2, 3]\n6\n3\n[(0, 1), (1, 2), (2, 3)]\n2\n",
		},
		{
			name: "eager list repr for enumerate zip reversed",
			source: `print(enumerate([]))
print(zip([1], [2]))
print(reversed([1, 2]))
`,
			// Deliberate divergence: CPython prints opaque view objects here.
			want: "[]\n[(1, 2)]\n[2, 1]\n",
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

// TestNativeIterableBuiltinErrors covers the explicit runtime failures.
func TestNativeIterableBuiltinErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{"sorted non-iterable", "print(sorted(5))\n", "TypeError: object is not iterable"},
		{"sum non-iterable", "print(sum(5))\n", "TypeError: object is not iterable"},
		{"list non-iterable", "print(list(5))\n", "TypeError: object is not iterable"},
		{"tuple non-iterable", "print(tuple(5))\n", "TypeError: object is not iterable"},
		{"min empty", "print(min([]))\n", "ValueError: min() arg is an empty sequence"},
		{"max empty", "print(max([]))\n", "ValueError: max() arg is an empty sequence"},
		{"abs unsupported type", "print(abs(\"x\"))\n", "TypeError: bad operand type for abs()"},
		{"reversed non-sequence", "print(reversed(5))\n", "TypeError: argument to reversed() must be a sequence"},
		{"sorted unorderable", "print(sorted([1, \"a\"]))\n", "TypeError"},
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

// TestNativeBuiltinNameErrors checks that using call-only open as a value is
// rejected explicitly, while ordinary undefined names, shadowed builtins and
// catchable open runtime errors keep their behaviour.
func TestNativeBuiltinNameErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	// open is call-only in the native backend; using it as a value is an
	// explicit backend diagnostic rather than a leaked placeholder.
	t.Run("open name reference compile rejection", func(t *testing.T) {
		t.Parallel()
		res, err := compiler.New().Compile(context.Background(), compiler.Options{
			Filename: "open_value.py",
			Source:   []byte("print(open)\n"),
		})
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		artifact, buildErr := native.Compile(context.Background(), res.IR, native.Options{})
		if artifact.TempDir != "" {
			t.Cleanup(func() { os.RemoveAll(artifact.TempDir) })
		}
		if buildErr == nil || !compiler.IsUnsupported(buildErr) ||
			!strings.Contains(buildErr.Error(), "open as a value is not supported") {
			t.Fatalf("build error = %v, want explicit open-value rejection", buildErr)
		}
	})

	cases := []struct {
		name    string
		source  string
		want    string
		message string
	}{
		{
			name: "open missing file is catchable",
			source: `try:
    open("definitely_missing_scute_file.txt")
except FileNotFoundError:
    print("caught")
`,
			want: "caught\n",
		},
		{
			name: "open non-str path is catchable",
			source: `try:
    open(123)
except TypeError:
    print("caught")
`,
			want: "caught\n",
		},
		{
			name:    "ordinary undefined name",
			source:  "print(missing_name)\n",
			message: "NameError: name 'missing_name' is not defined",
		},
		{
			name:   "shadowed open",
			source: "open = 42\nprint(open)\n",
			want:   "42\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if test.message != "" {
				if run.status == 0 {
					t.Fatalf("program succeeded, want an explicit failure; stdout: %q", run.stdout)
				}
				if !strings.Contains(run.stderr, test.message) {
					t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
				}
				return
			}
			if run.status != 0 {
				t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q", run.stdout, test.want)
			}
		})
	}
}

// TestNativeIterableBuiltinRejectArgumentForms checks that unsupported arities
// and argument forms are compile-time diagnostics instead of being dropped.
func TestNativeIterableBuiltinRejectArgumentForms(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{"zip no arguments", "print(zip())\n", "zip() with 0 arguments"},
		{"min no arguments", "print(min())\n", "min() with 0 arguments"},
		{"list arity", "print(list(1, 2))\n", "list() with 2 arguments"},
		{"tuple arity", "print(tuple(1, 2))\n", "tuple() with 2 arguments"},
		{"sorted arity", "print(sorted([1], [2]))\n", "sorted() with 2 arguments"},
		{"sum arity", "print(sum([1], 0, 1))\n", "sum() with 3 arguments"},
		{"enumerate arity", "print(enumerate([1], 0, 1))\n", "enumerate() with 3 arguments"},
		{"reversed arity", "print(reversed([1], [2]))\n", "reversed() with 2 arguments"},
		{"abs arity", "print(abs(1, 2))\n", "abs() with 2 arguments"},
		{"all arity", "print(all([1], [2]))\n", "all() with 2 arguments"},
		{"any arity", "print(any([1], [2]))\n", "any() with 2 arguments"},
		{"sorted keyword", "print(sorted([1], key=1))\n", "non-positional"},
		{"sum keyword", "print(sum([1], start=0))\n", "non-positional"},
		{"list keyword", "print(list(iterable=[1]))\n", "non-positional"},
		{"enumerate keyword", "print(enumerate([1], start=1))\n", "non-positional"},
		{"zip star", "print(zip(*[[1], [2]]))\n", "non-positional"},
		{"abs keyword", "print(abs(x=-1))\n", "non-positional"},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			compileUnsupported(t, test.source, test.message)
		})
	}
}
