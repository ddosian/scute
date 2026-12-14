package native_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

// TestNativeDescriptorPrecedence covers the P7.07 attribute protocol: data
// descriptors in the class dictionary run before the instance dictionary, the
// instance dictionary shadows non-data descriptors and plain class values, and
// functions stay non-data descriptors that bind only through instances.
func TestNativeDescriptorPrecedence(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `log = []

class Data:
    def __get__(self, obj, owner=None):
        log.append("data-get")
        if obj is None:
            return self
        return "data"
    def __set__(self, obj, value):
        log.append("data-set:" + str(value))
    def __delete__(self, obj):
        log.append("data-del")

class NonData:
    def __get__(self, obj, owner=None):
        log.append("nondata-get")
        return "nondata"

class C:
    field = Data()
    other = NonData()
    plain = "class"
    def method(self):
        return "method"

c = C()
c.field = 1
print(c.field)
c.other = "instance"
print(c.other, c.plain)
c.plain = "shadow"
print(c.plain)
print(c.method())
c.method = "shadow-method"
print(c.method)
print(C.method(c))
del c.field
print(log)
`)
	want := "data\ninstance class\nshadow\nmethod\nshadow-method\nmethod\n['data-set:1', 'data-get', 'data-del']\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeProperty covers property get/set/delete, the @property and
// @x.setter/@x.deleter decorator forms, the direct callable form with
// positional and keyword arguments, and accessor introspection.
func TestNativeProperty(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Temperature:
    def __init__(self, celsius):
        self._celsius = celsius

    @property
    def celsius(self):
        return self._celsius

    @celsius.setter
    def celsius(self, value):
        self._celsius = value

    @celsius.deleter
    def celsius(self):
        self._celsius = -100

    @property
    def doubled(self):
        return self._celsius * 2

    @property
    def scaled(self):
        return self._celsius * 3

    @scaled.getter
    def scaled(self):
        return self._celsius * 4

t = Temperature(10)
print(t.celsius, t.doubled, t.scaled)
t.celsius = 25
print(t.celsius, t.doubled, t.scaled)
del t.celsius
print(t.celsius)
print(Temperature.celsius.fget is not None, Temperature.celsius.fset is not None)
print(Temperature.celsius.fdel is not None)

def get_x(self):
    return self._x

def set_x(self, value):
    self._x = value

def del_x(self):
    self._x = 0

class Direct:
    x = property(get_x, set_x, del_x, "x documentation")
    y = property(fget=get_x, fset=set_x)

    def __init__(self):
        self._x = 1

d = Direct()
print(d.x, d.y)
d.x = 7
del d.x
print(d.x, d.y)
print(Direct.x.__doc__)
print(Direct.x.fget is get_x, Direct.x.fset is set_x, Direct.x.fdel is del_x)
`)
	want := "10 20 40\n25 50 100\n-100\nTrue True\nTrue\n1 1\n0 0\nx documentation\nTrue True True\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeSetName checks that BUILD_CLASS calls __set_name__ exactly once for
// every descriptor instance in the class namespace, with the owner and the
// attribute name, and never for plain values.
func TestNativeSetName(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `seen = []

class Tracked:
    def __set_name__(self, owner, name):
        seen.append(owner.__name__ + "." + name)
    def __get__(self, obj, owner=None):
        return "tracked"

class Plain:
    pass

class Owner:
    first = Tracked()
    second = Tracked()
    plain = Plain()
    value = 7

print(seen)
print(len(seen))

class Inherited:
    first = Owner.first
    second = Tracked()

print(seen)
print(len(seen))
`)
	want := "['Owner.first', 'Owner.second']\n2\n['Owner.first', 'Owner.second', 'Inherited.second']\n3\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeAttributeHooks covers __getattr__, __setattr__ and __delattr__:
// the hooks run only where CPython runs them, and __setattr__ takes precedence
// over data descriptors.
func TestNativeAttributeHooks(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `events = []

class Data:
    def __get__(self, obj, owner=None):
        return "descriptor"
    def __set__(self, obj, value):
        events.append("descriptor-set:" + str(value))

class Hooked:
    def __getattr__(self, name):
        events.append("getattr:" + name)
        return "missing:" + name
    def __setattr__(self, name, value):
        events.append("setattr:" + name + "=" + str(value))
    def __delattr__(self, name):
        events.append("delattr:" + name)

h = Hooked()
print(h.unknown)
h.anything = 3
del h.anything

class Precedence:
    field = Data()
    def __getattr__(self, name):
        events.append("fallback:" + name)
        return "fallback"
    def __setattr__(self, name, value):
        events.append("set:" + name)

p = Precedence()
print(p.field)
p.field = 9
print(p.other)
print(p.pop)
print(events)
`)
	want := "missing:unknown\ndescriptor\nfallback\nfallback\n" +
		"['getattr:unknown', 'setattr:anything=3', 'delattr:anything', 'set:field', 'fallback:other', 'fallback:pop']\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeSlots covers __slots__ storage: slot descriptors read and write
// per-instance words, deleted slots can be reassigned, an empty __slots__
// disables the instance dictionary, and a slotted class may still define
// __getattr__.
func TestNativeSlots(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Slotted:
    __slots__ = ("left", "right")

    def __init__(self, left, right):
        self.left = left
        self.right = right

    def total(self):
        return self.left + self.right

s = Slotted(2, 3)
print(s.left, s.right, s.total())
s.left = 10
print(s.total())
del s.right
s.right = 7
print(s.total())

class EmptySlots:
    __slots__ = ()

e = EmptySlots()
print(type(e) is EmptySlots)

class ListSlots:
    __slots__ = ["value"]

l = ListSlots()
l.value = 4
print(l.value)

class SlotsFallback:
    __slots__ = ("value",)
    def __getattr__(self, name):
        return "fallback:" + name

w = SlotsFallback()
print(w.missing)
`)
	want := "2 3 5\n13\n17\nTrue\n4\nfallback:missing\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeDescriptorRuntimeErrors covers the explicit failure paths the
// descriptor protocol keeps instead of returning a wrong answer.
func TestNativeDescriptorRuntimeErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name: "set a read-only property",
			source: `class C:
    @property
    def value(self):
        return 1
C().value = 2
`,
			message: "AttributeError",
		},
		{
			name: "delete a property without a deleter",
			source: `class C:
    @property
    def value(self):
        return 1
c = C()
del c.value
`,
			message: "property has no deleter",
		},
		{
			name: "read a property without a getter",
			source: `p = property()
class C:
    value = p
print(C().value)
`,
			message: "property has no getter",
		},
		{
			name: "read an unset slot",
			source: `class C:
    __slots__ = ("value",)
print(C().value)
`,
			message: "slot attribute is not set",
		},
		{
			name: "set an unknown attribute on a slotted instance",
			source: `class C:
    __slots__ = ("value",)
c = C()
c.other = 1
`,
			message: "no __dict__",
		},
		{
			name: "__slots__ is not a sequence",
			source: `class C:
    __slots__ = 5
`,
			message: "__slots__ must be a list or tuple",
		},
		{
			name: "__slots__ name conflicts with a class variable",
			source: `class C:
    __slots__ = ("value",)
    value = 3
`,
			message: "conflicts with a class variable",
		},
		{
			name: "__slots__ requests __dict__",
			source: `class C:
    __slots__ = ("__dict__",)
`,
			message: "not supported yet",
		},
		{
			name: "non-callable __get__",
			source: `class Bad:
    __get__ = 5
class C:
    field = Bad()
print(C().field)
`,
			message: "descriptor __get__ is not callable",
		},
		{
			name: "attribute hook recursion",
			source: `class Loop:
    def __getattr__(self, name):
        return self.always_missing
print(Loop().anything)
`,
			message: "RecursionError",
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

// TestNativeDescriptorCompileRejections covers the P7.11 hook that the
// descriptor work deliberately refuses instead of silently ignoring.
func TestNativeDescriptorCompileRejections(t *testing.T) {
	t.Parallel()

	res, err := compiler.New().Compile(context.Background(), compiler.Options{
		Filename: "getattribute_reject.py",
		Source: []byte(`class C:
    def __getattribute__(self, name):
        return 1
`),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	artifact, buildErr := native.Compile(context.Background(), res.IR, native.Options{})
	if artifact.TempDir != "" {
		t.Cleanup(func() { os.RemoveAll(artifact.TempDir) })
	}
	if buildErr == nil {
		t.Fatalf("native backend accepted __getattribute__")
	}
	if !compiler.IsUnsupported(buildErr) {
		t.Errorf("error = %v, want an explicit unsupported diagnostic", buildErr)
	}
	if !strings.Contains(buildErr.Error(), "__getattribute__ is not supported yet") {
		t.Errorf("error = %v, want it to mention __getattribute__", buildErr)
	}
}
