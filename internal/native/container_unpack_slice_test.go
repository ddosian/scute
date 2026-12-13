package native_test

import (
	"strings"
	"testing"
)

// These tests exercise sequence unpacking, string indexing and slicing through
// the full native pipeline. Expected stdout follows CPython 3.12 semantics.

func TestNativeUnpacking(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "exact unpack",
			source: `pair = (3, 7)
a, b = pair
print(a, b)
x, y = [1, 2]
print(x, y)
c, d = range(5, 7)
print(c, d)
e, f = "aé"
print(e, f)
`,
			want: "3 7\n1 2\n5 6\na é\n",
		},
		{
			name: "starred unpack",
			source: `a, *b = [1, 2, 3]
print(a, b)
*init, last = (10, 20, 30)
print(init, last)
head, *mid, tail = range(6)
print(head, mid, tail)
solo, *none = [9]
print(solo, none)
first, *rest = "aé👍z"
print(first, rest)
`,
			want: "1 [2, 3]\n[10, 20] 30\n0 [1, 2, 3, 4] 5\n9 []\na ['é', '👍', 'z']\n",
		},
		{
			name: "swap",
			source: `a, b = 1, 2
a, b = b, a
print(a, b)
x = [1, 2]
x[0], x[1] = x[1], x[0]
print(x)
`,
			want: "2 1\n[2, 1]\n",
		},
		{
			name: "for loop unpack",
			source: `pairs = [(1, "one"), (2, "two"), (3, "three")]
for number, name in pairs:
    print(number, name)
for a, *rest in [(1, 2, 3), (4,)]:
    print(a, rest)
`,
			want: "1 one\n2 two\n3 three\n1 [2, 3]\n4 []\n",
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

func TestNativeStringIndexing(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `s = "aé👍z"
print(s[0])
print(s[1])
print(s[2])
print(s[3])
print(s[-1])
print(s[-2])
print(s[-4])
print(len(s))
for ch in s:
    print(ch)
`
	want := "a\né\n👍\nz\nz\n👍\na\n4\na\né\n👍\nz\n"
	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

func TestNativeSlicing(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `s = "aé👍z"
print(s[1:3])
print(s[:2])
print(s[2:])
print(s[:])
print(s[-2:])
print(s[1:-1])
print(s[::-1])
print(s[::2])
print(s[::-2])
print(s[10:20])
numbers = [0, 1, 2, 3, 4, 5]
print(numbers[1:4])
print(numbers[:3])
print(numbers[3:])
print(numbers[::2])
print(numbers[::-1])
print(numbers[4:1:-1])
print(numbers[-3:])
print(numbers[-100:100])
print(numbers[100:])
print(numbers[1:1])
print((0, 1, 2, 3, 4)[1:4])
print((0, 1, 2, 3, 4)[::-2])
print((0, 1, 2, 3, 4)[-2:])
print((0, 1, 2, 3, 4)[10:])
`
	want := "é👍\naé\n👍z\naé👍z\n👍z\né👍\nz👍éa\na👍\nzé\n\n" +
		"[1, 2, 3]\n[0, 1, 2]\n[3, 4, 5]\n[0, 2, 4]\n[5, 4, 3, 2, 1, 0]\n" +
		"[4, 3, 2]\n[3, 4, 5]\n[0, 1, 2, 3, 4, 5]\n[]\n[]\n" +
		"(1, 2, 3)\n(4, 2, 0)\n(3, 4)\n()\n"
	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

func TestNativeUnpackingAndSlicingErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "too few exact",
			source:  "a, b = [1]\n",
			message: "ValueError: not enough values to unpack (expected 2, got 1)",
		},
		{
			name:    "too many exact",
			source:  "a, b = [1, 2, 3]\n",
			message: "ValueError: too many values to unpack (expected 2)",
		},
		{
			name:    "starred too few",
			source:  "a, *b, c = [1]\n",
			message: "ValueError: not enough values to unpack (expected at least 2, got 1)",
		},
		{
			name:    "starred empty",
			source:  "a, *b, c = []\n",
			message: "ValueError: not enough values to unpack (expected at least 2, got 0)",
		},
		{
			name:    "non-iterable integer",
			source:  "a, b = 5\n",
			message: "TypeError: cannot unpack non-iterable int object",
		},
		{
			name:    "non-iterable float",
			source:  "a, b = 1.5\n",
			message: "TypeError: cannot unpack non-iterable float object",
		},
		{
			name:    "string index out of range",
			source:  "s = \"abc\"\nprint(s[3])\n",
			message: "IndexError: string index out of range",
		},
		{
			name:    "negative string index out of range",
			source:  "s = \"abc\"\nprint(s[-4])\n",
			message: "IndexError: string index out of range",
		},
		{
			name:    "slice step zero list",
			source:  "print([1, 2, 3][::0])\n",
			message: "ValueError: slice step cannot be zero",
		},
		{
			name:    "slice step zero tuple",
			source:  "print((1, 2)[1:2:0])\n",
			message: "ValueError: slice step cannot be zero",
		},
		{
			name:    "slice step zero string",
			source:  "print(\"abc\"[1:3:0])\n",
			message: "ValueError: slice step cannot be zero",
		},
		{
			name:    "range slicing is explicit",
			source:  "print(range(10)[2:5])\n",
			message: "TypeError: range slicing is not supported yet",
		},
		{
			name:    "slice assignment is explicit",
			source:  "numbers = [1, 2, 3]\nnumbers[1:2] = [9]\n",
			message: "TypeError: slice assignment is not supported yet",
		},
		{
			name:    "slice bound type",
			source:  "print([1, 2, 3][1.5:])\n",
			message: "TypeError: slice indices must be integers or None or have an __index__ method",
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
