package native_test

import (
	"strings"
	"testing"
)

// TestNativeRichComparisons covers the six rich-comparison hooks on
// user-defined instances.
func TestNativeRichComparisons(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Vec:
    def __init__(self, x):
        self.x = x

    def __eq__(self, other):
        return self.x == other.x

    def __ne__(self, other):
        return self.x != other.x

    def __lt__(self, other):
        return self.x < other.x

    def __le__(self, other):
        return self.x <= other.x

    def __gt__(self, other):
        return self.x > other.x

    def __ge__(self, other):
        return self.x >= other.x

a = Vec(1)
b = Vec(2)
print(a == a, a == b, a != b)
print(a < b, a <= a, b > a, b >= b)
print(a != a, b <= a, b >= a)
`)
	want := "True False True\nTrue True True True\nFalse False True\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeReflectedComparisons checks that a comparison retries on the right
// operand, including the __ne__/__eq__ protocol and NotImplemented results.
func TestNativeReflectedComparisons(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "ordering falls back to the reflected hook",
			source: `log = []

class Left:
    def __lt__(self, other):
        log.append("left.lt")
        return NotImplemented

    def __ge__(self, other):
        log.append("left.ge")
        return True

class Right:
    def __gt__(self, other):
        log.append("right.gt")
        return True

print(Left() < Right(), log)
log.clear()
print(Left() >= Right(), log)
`,
			want: "True ['left.lt', 'right.gt']\nTrue ['left.ge']\n",
		},
		{
			name: "explicit __ne__ that declines skips the local __eq__",
			source: `log = []

class A:
    def __ne__(self, other):
        log.append("a.ne")
        return NotImplemented

    def __eq__(self, other):
        log.append("a.eq")
        return True

class B:
    def __eq__(self, other):
        log.append("b.eq")
        return False

print(A() != B(), log)
`,
			want: "True ['a.ne', 'b.eq']\n",
		},
		{
			name: "equality declines to the other operand",
			source: `log = []

class A:
    def __eq__(self, other):
        log.append("a.eq")
        return NotImplemented

class B:
    def __eq__(self, other):
        log.append("b.eq")
        return True

print(A() == B(), log)
print(A() != B())
`,
			want: "True ['a.eq', 'b.eq']\nFalse\n",
		},
		{
			name: "all comparisons decline",
			source: `class Never:
    def __eq__(self, other):
        return NotImplemented

a = Never()
b = Never()
print(a == a, a == b, a != a, a != b)
`,
			want: "True False False True\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.stdout != test.want {
				t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, test.want, run.stderr)
			}
			if run.status != 0 {
				t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
		})
	}
}

// TestNativeBinaryOperators covers the forward arithmetic, shift, bitwise and
// matrix hooks on instances, with an instance on either side.
func TestNativeBinaryOperators(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Num:
    def __init__(self, value):
        self.value = value

    def __add__(self, other):
        return Num(self.value + other.value)

    def __sub__(self, other):
        return Num(self.value - other.value)

    def __mul__(self, other):
        return Num(self.value * other.value)

    def __matmul__(self, other):
        return Num(self.value * 10 + other.value)

n = Num(7)
print((n + Num(2)).value, (n - Num(2)).value, (n * Num(2)).value)
print((n @ Num(3)).value)

class Mixed:
    def __init__(self, value):
        self.value = value

    def __add__(self, other):
        return Mixed(self.value + other)

    def __radd__(self, other):
        return Mixed(other + self.value)

    def __rsub__(self, other):
        return Mixed(other - self.value)

    def __truediv__(self, other):
        return Mixed(self.value / other)

    def __floordiv__(self, other):
        return Mixed(self.value // other)

    def __mod__(self, other):
        return Mixed(self.value % other)

    def __pow__(self, other):
        return Mixed(self.value ** other)

    def __lshift__(self, other):
        return Mixed(self.value << other)

    def __rshift__(self, other):
        return Mixed(self.value >> other)

    def __and__(self, other):
        return Mixed(self.value & other)

    def __or__(self, other):
        return Mixed(self.value | other)

    def __xor__(self, other):
        return Mixed(self.value ^ other)

m = Mixed(10)
print((m + 3).value, (3 + m).value, (3 - m).value)
print((m / 4).value, (m // 4).value, (m % 4).value, (m ** 2).value)
print((m << 1).value, (m >> 1).value, (m & 6).value, (m | 5).value, (m ^ 3).value)
`)
	want := "9 5 14\n73\n13 13 -7\n2.5 2 2 100\n20 5 2 15 9\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeNotImplementedPropagation checks that a hook returning
// NotImplemented reaches the reflected hook, and that an operator with no hook
// anywhere is an explicit failure rather than a primitive fallback.
func TestNativeNotImplementedPropagation(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `calls = []

class First:
    def __add__(self, other):
        calls.append("first.add")
        return NotImplemented

class Second:
    def __radd__(self, other):
        calls.append("second.radd")
        return "handled"

print(First() + Second())
print(calls)
print(NotImplemented is NotImplemented)
`)
	want := "handled\n['first.add', 'second.radd']\nTrue\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}

	failed := runNative(t, `class Only:
    def __add__(self, other):
        return NotImplemented

print(Only() + 1)
`)
	if failed.status == 0 {
		t.Fatalf("program succeeded; stdout %q", failed.stdout)
	}
	if !strings.Contains(failed.stderr, "TypeError") {
		t.Errorf("stderr = %q, want an explicit TypeError", failed.stderr)
	}
}

// TestNativeInPlaceOperators covers __iadd__ and the fallback to __add__ when
// no in-place hook exists, for name, attribute and subscript targets.
func TestNativeInPlaceOperators(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `log = []

class Acc:
    def __init__(self, value):
        self.value = value

    def __iadd__(self, other):
        log.append("iadd")
        self.value = self.value + other
        return self

    def __add__(self, other):
        log.append("add")
        return Acc(self.value + other)

a = Acc(1)
alias = a
a += 5
print(a.value, alias.value, a is alias, log)
log.clear()

class Plain:
    def __init__(self, value):
        self.value = value

    def __add__(self, other):
        log.append("plain.add")
        return Plain(self.value + other)

p = Plain(1)
before = p
p += 2
print(p.value, p is before, log)
log.clear()

class Holder:
    def __init__(self):
        self.acc = Acc(0)

h = Holder()
h.acc += 4
print(h.acc.value)
values = [Acc(10)]
values[0] += 1
print(values[0].value)

class Chain:
    def __init__(self, value):
        self.value = value

    def __iadd__(self, other):
        return Chain(self.value + other)

    def __isub__(self, other):
        return Chain(self.value - other)

    def __imul__(self, other):
        return Chain(self.value * other)

    def __ifloordiv__(self, other):
        return Chain(self.value // other)

    def __imod__(self, other):
        return Chain(self.value % other)

    def __ipow__(self, other):
        return Chain(self.value ** other)

    def __ilshift__(self, other):
        return Chain(self.value << other)

    def __irshift__(self, other):
        return Chain(self.value >> other)

    def __iand__(self, other):
        return Chain(self.value & other)

    def __ior__(self, other):
        return Chain(self.value | other)

    def __ixor__(self, other):
        return Chain(self.value ^ other)

c = Chain(10)
c += 1
c -= 2
c *= 3
c //= 4
c %= 5
c **= 2
c <<= 1
c >>= 1
c &= 6
c |= 9
c ^= 3
print(c.value)
`)
	want := "6 6 True ['iadd']\n3 False ['plain.add']\n4\n11\n10\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeConversionHooks covers __int__, __float__, __index__, __bool__,
// __len__, __hash__ and __contains__ as used by the builtins, truthiness,
// len(), membership, dict keys and set elements.
func TestNativeConversionHooks(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Celsius:
    def __init__(self, value):
        self.value = value

    def __int__(self):
        return self.value

    def __float__(self):
        return self.value / 1

    def __bool__(self):
        return self.value != 0

    def __len__(self):
        return self.value

    def __eq__(self, other):
        return self.value == other.value

    def __hash__(self):
        return self.value

c = Celsius(3)
print(int(c), float(c), bool(c), bool(Celsius(0)))
print(len(c), not Celsius(0), 1 if c else 2)
table = {c: "value"}
print(table[Celsius(3)])
items = {Celsius(1), Celsius(2)}
print(Celsius(2) in items, Celsius(9) in items)
print(Celsius(3) in [Celsius(1), Celsius(3)])

class Indexed:
    def __init__(self, value):
        self.value = value

    def __index__(self):
        return self.value

print(int(Indexed(7)), float(Indexed(8)))

class Lengthed:
    def __init__(self, size):
        self.size = size

    def __len__(self):
        return self.size

print(len(Lengthed(4)), bool(Lengthed(0)), bool(Lengthed(2)))

class Bag:
    def __init__(self, data):
        self.data = data

    def __contains__(self, needle):
        for item in self.data:
            if item == needle:
                return True
        return False

bag = Bag([1, 2, 3])
print(2 in bag, 9 in bag, 9 not in bag)
`)
	want := "3 3.0 True False\n3 True 1\nvalue\nTrue False\nTrue\n7 8.0\n4 False True\nTrue False True\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeOperatorErrors covers the explicit failure paths: a hook that
// returns the wrong type, an unhashable instance, and operations with no hook.
func TestNativeOperatorErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name: "unhashable instance",
			source: `class U:
    def __eq__(self, other):
        return True
    __hash__ = None
print({U(): 1})
`,
			message: "unhashable type",
		},
		{
			name: "hash returns a non-integer",
			source: `class U:
    def __hash__(self):
        return "x"
print({U(): 1})
`,
			message: "__hash__",
		},
		{
			name: "len returns a non-integer",
			source: `class C:
    def __len__(self):
        return "x"
print(len(C()))
`,
			message: "__len__",
		},
		{
			name: "len returns a negative value",
			source: `class C:
    def __len__(self):
        return -1
print(len(C()))
`,
			message: "__len__",
		},
		{
			name: "missing len",
			source: `class C:
    pass
print(len(C()))
`,
			message: "has no len()",
		},
		{
			name: "bool returns a non-bool",
			source: `class C:
    def __bool__(self):
        return 5
print(bool(C()))
`,
			message: "__bool__",
		},
		{
			name: "int hook returns a non-integer",
			source: `class C:
    def __int__(self):
        return "x"
print(int(C()))
`,
			message: "__int__",
		},
		{
			name: "float hook returns a non-float",
			source: `class C:
    def __float__(self):
        return 1
print(float(C()))
`,
			message: "__float__",
		},
		{
			name: "unorderable instances",
			source: `class C:
    pass
print(C() < C())
`,
			message: "unorderable",
		},
		{
			name: "unordered operator without a hook",
			source: `class C:
    pass
print(C() + 1)
`,
			message: "TypeError",
		},
		{
			name: "membership without contains",
			source: `class C:
    pass
print(1 in C())
`,
			message: "TypeError",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status == 0 {
				t.Fatalf("program succeeded; stdout %q", run.stdout)
			}
			if !strings.Contains(run.stderr, test.message) {
				t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
			}
		})
	}
}
