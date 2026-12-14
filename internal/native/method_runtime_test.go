package native_test

import (
	"strings"
	"testing"
)

// TestNativeBoundMethods covers user-defined methods as first-class bound
// method values: direct calls, aliases, passing and returning them, class-level
// unbound calls and the full binder (defaults, keyword-only, *args, **kwargs).
func TestNativeBoundMethods(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "direct alias and class level call",
			source: `class Counter:
    def __init__(self, start):
        self.value = start

    def bump(self, amount):
        self.value = self.value + amount
        return self.value

c = Counter(10)
print(c.bump(5))
print(c.bump(2))
print(Counter.bump(c, 3))
alias = c.bump
print(alias(4))
table = {"bump": c.bump}
print(table["bump"](6))
`,
			want: "15\n17\n20\n24\n30\n",
		},
		{
			name: "alias keeps its receiver after rebinding",
			source: `class Greeter:
    def __init__(self, name):
        self.name = name

    def greet(self, punctuation="!"):
        return "hi " + self.name + punctuation

first = Greeter("a")
method = first.greet
first = Greeter("b")
print(method())
print(first.greet())
print(method("?"))
`,
			want: "hi a!\nhi b!\nhi a?\n",
		},
		{
			name: "pass and return bound methods",
			source: `def apply(fn, value):
    return fn(value)

def make_adder(base):
    class Adder:
        def __init__(self, base):
            self.base = base

        def plus(self, value):
            return self.base + value

    return Adder(base).plus

class Doubler:
    def __init__(self, factor):
        self.factor = factor

    def scale(self, value):
        return value * self.factor

print(apply(Doubler(3).scale, 4))
adder = make_adder(10)
print(adder(5))
print(adder(7))
`,
			want: "12\n15\n17\n",
		},
		{
			name: "binder with defaults keyword only and varargs",
			source: `class Params:
    def __init__(self, prefix):
        self.prefix = prefix

    def combine(self, a, b=2, *, c=3, **rest):
        return (self.prefix, a + b + c, len(rest))

    def spread(self, a, *args, **kwargs):
        return (a, args, kwargs)

p = Params("p")
print(p.combine(1))
print(p.combine(1, 10, c=100, extra=1, more=2))
print(p.spread(1, 2, 3, x=4))
print(p.combine(*[1], **{"b": 4, "c": 5}))
`,
			want: "('p', 6, 0)\n('p', 111, 2)\n(1, (2, 3), {'x': 4})\n('p', 10, 0)\n",
		},
		{
			name: "method calls another method through self",
			source: `class Chain:
    def __init__(self):
        self.total = 0

    def first(self, value):
        self.total = value
        return self.second(value + 1)

    def second(self, value):
        self.total = self.total + value
        return self.total

c = Chain()
print(c.first(5))
print(c.second(1))
`,
			want: "11\n12\n",
		},
		{
			name: "instance dictionary function is not bound",
			source: `def plain(value):
    return value * 2

class Holder:
    pass

h = Holder()
h.fn = plain
print(h.fn(4))
print(Holder.__name__)
`,
			want: "8\nHolder\n",
		},
		{
			name: "class method names that collide with built-in methods",
			source: `class Bag:
    def __init__(self):
        self.entries = []

    def add(self, value):
        self.entries.append(value)
        return len(self.entries)

    def count(self):
        return len(self.entries)

b = Bag()
print(b.add("x"))
print(b.add("y"))
print(b.count())
print("banana".count("a"))
print([1, 2, 2].count(2))
method = b.add
print(method("z"), b.count())

class Joiner:
    def add(self, value, *, scale=1):
        return value * scale

j = Joiner()
print(j.add(3))
print(j.add(3, scale=4))
`,
			want: "1\n2\n2\n3\n2\n3 3\n3\n12\n",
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

// TestNativeBoundMethodErrors covers the explicit failure paths P7.06 keeps:
// missing attributes still raise AttributeError and bound method repr stays an
// explicit unsupported error until P7.11.
func TestNativeBoundMethodErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "missing method",
			source:  "class C:\n    pass\nC().missing()\n",
			message: "AttributeError",
		},
		{
			name:    "missing attribute after a method call",
			source:  "class C:\n    def m(self):\n        return 1\nC().m()\nC().other()\n",
			message: "AttributeError",
		},
		{
			name:    "print a bound method",
			source:  "class C:\n    def m(self):\n        return 1\nprint(C().m)\n",
			message: "repr of a bound method is not supported yet",
		},
		{
			name:    "str of a bound method",
			source:  "class C:\n    def m(self):\n        return 1\nprint(str(C().m))\n",
			message: "repr of a bound method is not supported yet",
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
