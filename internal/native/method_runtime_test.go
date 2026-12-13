package native_test

import (
	"strings"
	"testing"
)

// These tests exercise list built-in methods and the list-growth alias
// mechanism through the full native pipeline. Expected stdout follows CPython
// 3.12 semantics for every supported argument form.

func TestNativeListMethods(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "growth through alias and nested dict",
			source: `xs = []
ys = xs
ys.append(1)
ys.append(2)
print(xs)
print(ys)
print(len(xs), bool(xs))
outer = {"xs": xs}
xs.append(3)
print(outer["xs"])
outer["xs"].append(4)
print(xs)
print(len(xs))
nested = [xs]
xs.append(5)
print(nested)
`,
			want: "[1, 2]\n[1, 2]\n2 True\n[1, 2, 3]\n[1, 2, 3, 4]\n4\n[[1, 2, 3, 4, 5]]\n",
		},
		{
			name: "append extend insert",
			source: `xs = [1]
xs.append(2)
xs.extend([3, 4])
xs.extend(range(5, 7))
xs.insert(0, 0)
xs.insert(-1, 99)
xs.insert(100, 100)
print(xs)
ys = xs.copy()
ys.extend(xs)
print(len(ys))
xs.extend(xs)
print(xs)
`,
			want: "[0, 1, 2, 3, 4, 5, 99, 6, 100]\n18\n[0, 1, 2, 3, 4, 5, 99, 6, 100, 0, 1, 2, 3, 4, 5, 99, 6, 100]\n",
		},
		{
			name: "pop remove index count",
			source: `xs = [10, 20, 30, 20]
print(xs.pop())
print(xs.pop(0))
print(xs.pop(-1))
print(xs)
print(xs.index(20))
print(xs.count(20))
xs.remove(20)
print(xs)
print(xs.reverse())
`,
			want: "20\n10\n30\n[20]\n0\n1\n[]\nNone\n",
		},
		{
			name: "reverse clear copy independence",
			source: `xs = [1, 2, 3]
ys = xs.copy()
ys.append(4)
print(xs)
print(ys)
xs.reverse()
print(xs)
xs.clear()
print(xs, ys)
`,
			want: "[1, 2, 3]\n[1, 2, 3, 4]\n[3, 2, 1]\n[] [1, 2, 3, 4]\n",
		},
		{
			name: "aliases observe iteration slicing equality and unpack",
			source: `xs = [1]
ys = xs
ys.append(2)
ys.append(3)
print([value for value in xs])
print(xs[1:3])
print(xs == ys, xs + [9], xs * 2)
print(3 in xs)
first, *rest = xs
print(first, rest)
`,
			want: "[1, 2, 3]\n[2, 3]\nTrue [1, 2, 3, 9] [1, 2, 3, 1, 2, 3]\nTrue\n1 [2, 3]\n",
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

func TestNativeListMethodErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{name: "pop from empty list", source: "print([].pop())\n", message: "IndexError: pop from empty list"},
		{name: "pop index too large", source: "print([1, 2].pop(5))\n", message: "IndexError: pop index out of range"},
		{name: "pop negative out of range", source: "print([1, 2].pop(-3))\n", message: "IndexError: pop index out of range"},
		{name: "remove missing", source: "print([1].remove(2))\n", message: "ValueError: list.remove(x): x not in list"},
		{name: "index missing", source: "print([1].index(2))\n", message: "ValueError: list.index(x): x not in list"},
		{name: "insert non-integer index", source: "xs = [1]\nxs.insert(\"a\", 2)\n", message: "TypeError: sequence index must be an integer"},
		{name: "pop too many arguments", source: "print([1].pop(0, 1))\n", message: "TypeError: pop() takes at most 1 argument"},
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
