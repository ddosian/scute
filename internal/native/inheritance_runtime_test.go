package native_test

import (
	"strings"
	"testing"
)

// TestNativeInheritance covers P7.08 single inheritance: inherited methods and
// class attributes, overrides, __init__ chaining through zero-argument super(),
// the implicit __class__ cell and the exposed __mro__.
func TestNativeInheritance(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Base:
    kind = "base"

    def __init__(self, value):
        self.value = value

    def describe(self):
        return self.kind + ":" + str(self.value)

    def owner(self):
        return __class__.__name__

class Child(Base):
    kind = "child"

    def __init__(self, value):
        super().__init__(value * 2)

    def describe(self):
        return "child(" + super().describe() + ")"

print(Base(1).describe())
print(Child(3).describe())
print(Child(3).value)
print(Base(1).owner(), Child(1).owner())
print(Child.__name__, Child.__qualname__)
print([cls.__name__ for cls in Child.__mro__])
print(type(Child(1)) is Child)
`)
	want := "base:1\nchild(child:6)\n6\nBase Base\nChild Child\n['Child', 'Base', 'object']\nTrue\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeMultipleInheritance covers multiple inheritance, the diamond C3
// order, explicit super(C, self) and method lookup order.
func TestNativeMultipleInheritance(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class A:
    def who(self):
        return "A"
    def chain(self):
        return ["A"]

class B(A):
    def who(self):
        return "B" + super().who()
    def chain(self):
        return ["B"] + super().chain()

class C(A):
    def who(self):
        return "C" + super().who()
    def chain(self):
        return ["C"] + super().chain()

class D(B, C):
    def who(self):
        return "D" + super().who()
    def chain(self):
        return ["D"] + super().chain()

class Left:
    def label(self):
        return "left"

class Right:
    def label(self):
        return "right"

class Both(Left, Right):
    pass

class Explicit(B):
    def who(self):
        return "E" + super(Explicit, self).who()

d = D()
print(d.who())
print(d.chain())
print([cls.__name__ for cls in D.__mro__])
print([cls.__name__ for cls in A.__mro__])
print(Both().label(), Both.label(Both()))
print([cls.__name__ for cls in Both.__mro__])
print(Explicit().who())
`)
	want := "DBCA\n['D', 'B', 'C', 'A']\n['D', 'B', 'C', 'A', 'object']\n['A', 'object']\n" +
		"left left\n['Both', 'Left', 'Right', 'object']\nEBA\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeInheritedDescriptors covers descriptor, property, hook and slot
// lookup through the MRO, and slot layout inheritance.
func TestNativeInheritedDescriptors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `events = []

class Data:
    def __get__(self, obj, owner=None):
        events.append("get")
        if obj is None:
            return self
        return "data:" + obj.name
    def __set__(self, obj, value):
        events.append("set:" + str(value))

class NonData:
    def __get__(self, obj, owner=None):
        events.append("nondata")
        return "nondata"

class Base:
    field = Data()
    other = NonData()
    plain = "base"
    def __getattr__(self, name):
        return "missing:" + name
    def method(self):
        return "base-method"

class Child(Base):
    def method(self):
        return "child+" + super().method()

c = Child()
c.name = "n"
print(c.field)
c.field = 5
print(c.other)
c.other = "instance"
print(c.other)
print(c.plain, c.method(), c.unknown)
print(Child.plain)
print(events)

class SlottedBase:
    __slots__ = ("left",)
    def __init__(self):
        self.left = 1

class SlottedMid(SlottedBase):
    __slots__ = ("right",)
    def __init__(self):
        super().__init__()
        self.right = 2

class SlottedLeaf(SlottedMid):
    __slots__ = ()
    def total(self):
        return self.left + self.right

leaf = SlottedLeaf()
print(leaf.left, leaf.right, leaf.total())
leaf.left = 10
print(leaf.total())

class Free(SlottedMid):
    pass

free = Free()
free.extra = 9
print(free.left, free.right, free.extra)

class ReadOnly:
    def __init__(self):
        self._value = 3
    @property
    def value(self):
        return self._value
    def show(self):
        return "ro:" + str(self.value)

class Sub(ReadOnly):
    @property
    def value(self):
        return super().value * 2

s = Sub()
print(s.value, s.show())
`)
	want := "data:n\nnondata\ninstance\nbase child+base-method missing:unknown\nbase\n" +
		"['get', 'set:5', 'nondata']\n1 2 3\n12\n1 2 9\n6 ro:6\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeInheritanceRuntimeErrors covers the explicit failures preserved by
// the runtime MRO and slot-layout checks.
func TestNativeInheritanceRuntimeErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "non-type base",
			source:  "class C(5):\n    pass\n",
			message: "base is not a type",
		},

		{
			name: "dynamic duplicate base",
			source: `class A:
    pass
Alias = A
class B(Alias, Alias):
    pass
`,
			message: "duplicate base class",
		},
		{
			name: "dynamic inconsistent mro",
			source: `class X:
    pass
class Y:
    pass
AX = X
AY = Y
class A(AX, AY):
    pass
class B(AY, AX):
    pass
class C(A, B):
    pass
`,
			message: "cannot create a consistent method resolution order",
		},
		{
			name: "slot layout conflict",
			source: `class A:
    __slots__ = ("x",)
class B:
    __slots__ = ("y",)
class C(A, B):
    pass
`,
			message: "multiple bases have instance lay-out conflict",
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
