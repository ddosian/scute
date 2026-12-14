package native_test

import (
	"strings"
	"testing"
)

// TestNativeTypeObjects covers the P7.11 built-in type objects: identity,
// __name__, user classes, functions and the explicit gap that remains for
// value kinds without a type object.
func TestNativeTypeObjects(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class C:
    pass

c = C()
print(type(1) is int, type(True) is bool, type(1.5) is float)
print(type("x") is str, type([]) is list, type(()) is tuple)
print(type({}) is dict, type(set()) is set, type(range(4)) is range)
print(type(None).__name__, type(1).__name__, type([]).__name__)
print(type(c) is C, type(C) is type, type(int) is type)
print(type(2 ** 70) is int)
print(type(lambda: 1).__name__, type(type(lambda: 1)).__name__)
print(int.__name__, str.__name__, type.__name__)

class Other:
    pass

print(type(C()) is Other)
print(C.__class__ is type, c.__class__ is C)
`)
	want := "True True True\nTrue True True\nTrue True True\nNoneType int list\nTrue True True\nTrue\nfunction type\nint str type\nFalse\nTrue True\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeIsInstance covers isinstance/issubclass for user classes and the
// core built-in types, including tuples of classes, the bool/int relation and
// built-in exception classes.
func TestNativeIsInstance(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class C:
    pass

class D:
    pass

c = C()
print(isinstance(1, int), isinstance(1, str), isinstance("x", str))
print(isinstance(True, bool), isinstance(True, int), isinstance(1, bool))
print(isinstance(2 ** 70, int), isinstance(1.5, (int, float)))
print(isinstance(None, type(None)), isinstance([], (str, list)))
print(isinstance(1, ((str, int),)), isinstance(1, (float, (str,))))
print(isinstance(c, C), isinstance(c, D), isinstance(C, type))
print(issubclass(bool, int), issubclass(int, bool))
print(issubclass(C, C), issubclass(C, D), issubclass(C, type))
print(issubclass(bool, (str, int)), issubclass(int, (str, float)))
error = ValueError("bad")
print(isinstance(error, ValueError), isinstance(error, Exception))
print(issubclass(ValueError, Exception), issubclass(ValueError, ValueError))
print(isinstance(ValueError, type), isinstance(ValueError, ValueError))
try:
    isinstance(1, 5)
except TypeError:
    print("isinstance needs a type")
try:
    isinstance(1, (str, 5))
except TypeError:
    print("tuple element must be a type")
try:
    issubclass(5, int)
except TypeError:
    print("issubclass needs a class")
try:
    issubclass(int, 5)
except TypeError:
    print("issubclass other must be a class")
`)
	want := strings.Join([]string{
		"True False True",
		"True True False",
		"True True",
		"True True",
		"True False",
		"True False True",
		"True False",
		"True False False",
		"True False",
		"True True",
		"True True",
		"True False",
		"isinstance needs a type",
		"tuple element must be a type",
		"issubclass needs a class",
		"issubclass other must be a class",
		"",
	}, "\n")
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeDynamicAttributes covers getattr/setattr/delattr, their defaults
// and failure paths, plus monkey patching classes after creation.
func TestNativeDynamicAttributes(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class C:
    kind = "class"
    def __init__(self, value):
        self.value = value

    def doubled(self):
        return self.value * 2

c = C(3)
print(getattr(c, "value"), getattr(c, "kind"), getattr(C, "kind"))
print(getattr(c, "missing", "fallback"), getattr(C, "missing", "fallback"))
print(getattr(1, "missing", "scalar-default"))
setattr(c, "value", 9)
setattr(C, "kind", "patched")
print(c.value, C.kind, c.kind)

def replaced(self):
    return "replaced:" + str(self.value)

setattr(C, "doubled", replaced)
print(c.doubled())

def extra(self):
    return "extra"

C.extra = extra
print(c.extra())

setattr(C, "label", "new-label")
print(c.label, C.label)

delattr(c, "value")
print(getattr(c, "value", "deleted"))
delattr(C, "extra")
try:
    print(c.extra)
except AttributeError:
    print("extra removed")

try:
    getattr(c, "value")
except AttributeError:
    print("missing attribute")
try:
    setattr(c, 5, 1)
except TypeError:
    print("attribute name must be a string")
try:
    getattr(C, "missing")
except AttributeError:
    print("class attribute missing")

class Slots:
    __slots__ = ("value",)

class Getterless:
    value = property()

print(getattr(Slots(), "value", "slot-default"))
print(getattr(Getterless(), "value", "property-default"))
`)
	want := strings.Join([]string{
		"3 class class",
		"fallback fallback",
		"scalar-default",
		"9 patched patched",
		"replaced:9",
		"extra",
		"new-label new-label",
		"deleted",
		"extra removed",
		"missing attribute",
		"attribute name must be a string",
		"class attribute missing",
		"slot-default",
		"property-default",
		"",
	}, "\n")
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeNamespaces covers vars(), __dict__, dir() and the __dir__ hook for
// instances, classes and slotted classes.
func TestNativeNamespaces(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class C:
    kind = "class"
    def __init__(self):
        self.value = 1
        self.extra = [2]

c = C()
print(vars(c))
print(c.__dict__)
print(vars(C)["kind"], C.__dict__["kind"])
c.__dict__["added"] = 3
print(c.added, vars(c)["added"])
print(vars(c) is c.__dict__)
print(vars(C) is C.__dict__)

print(dir(c))
print([name for name in dir(C) if not name.startswith("_")])
print([name for name in dir(c) if not name.startswith("_")])

class Slots:
    __slots__ = ("value",)
    def __init__(self):
        self.value = 4
try:
    vars(Slots())
except TypeError:
    print("slots have no dict")
print(Slots().value, dir(Slots()))

class CustomDir:
    def __dir__(self):
        return ["z", "a", "m"]
print(dir(CustomDir()))

class SlottedHook:
    __slots__ = ()

    def __getattr__(self, name):
        return {"hooked": 1}

print(vars(SlottedHook()))

replacement = {"delta": 4}
c.__dict__ = replacement
print(c.delta, c.__dict__ is replacement, vars(c) is replacement)

import builtins
print(vars(builtins)["__name__"], builtins.__dict__["__name__"])
print(len(dir(builtins)) == len(vars(builtins)))
`)
	want := strings.Join([]string{
		"{'value': 1, 'extra': [2]}",
		"{'value': 1, 'extra': [2]}",
		"class class",
		"3 3",
		"True",
		"True",
		"['__init__', '__module__', '__name__', '__qualname__', 'added', 'extra', 'kind', 'value']",
		"['kind']",
		"['added', 'extra', 'kind', 'value']",
		"slots have no dict",
		"4 ['__init__', '__module__', '__name__', '__qualname__', '__slots__', 'value']",
		"['a', 'm', 'z']",
		"{'hooked': 1}",
		"4 True True",
		"builtins builtins",
		"True",
		"",
	}, "\n")
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeGetAttributeHook covers __getattribute__ interception, its
// precedence over __getattr__, interception of properties and built-in method
// names, and the recursion guard.
func TestNativeGetAttributeHook(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Intercept:
    def __getattribute__(self, name):
        if name == "shout":
            return "intercepted"
        raise AttributeError(name)

    def __getattr__(self, name):
        return "fallback:" + name

i = Intercept()
print(i.shout)
print(i.other)

class Only:
    def __getattribute__(self, name):
        if name == "ok":
            return 42
        raise AttributeError(name)

o = Only()
print(o.ok)
try:
    print(o.missing)
except AttributeError:
    print("no fallback")

class HookedProperty:
    @property
    def value(self):
        return 5

    def __getattribute__(self, name):
        if name == "value":
            return 100
        raise AttributeError(name)

print(HookedProperty().value)

class HookedMethod:
    def method(self):
        return "real"

    def __getattribute__(self, name):
        if name == "method":
            return lambda: "intercepted call"
        raise AttributeError(name)

print(HookedMethod().method())

class Empty:
    pass

print(isinstance(Empty(), type), type(Empty()).__name__)

class Boom:
    def __getattribute__(self, name):
        raise LookupError("boom")

try:
    print(getattr(Boom(), "anything", "default"))
except LookupError:
    print("default only swallows AttributeError")

class Mapped:
    def __getattribute__(self, name):
        if name == "__dict__":
            return {"manual": 1}
        raise AttributeError(name)

print(vars(Mapped()))
`)
	want := strings.Join([]string{
		"intercepted",
		"fallback:other",
		"42",
		"no fallback",
		"100",
		"intercepted call",
		"False Empty",
		"default only swallows AttributeError",
		"{'manual': 1}",
		"",
	}, "\n")
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeIntrospectionErrors pins the failure paths that stay explicit
// rather than returning a wrong answer.
func TestNativeIntrospectionErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name: "type of a bound method",
			source: `class C:
    def method(self):
        pass
print(type(C().method))
`,
			message: "type() is not supported",
		},
		{
			name: "set an attribute on a built-in type",
			source: `int.extra = 1
`,
			message: "cannot set attributes of a built-in type",
		},
		{
			name: "delete an attribute of a built-in type",
			source: `delattr(str, "__name__")
`,
			message: "cannot delete attributes of a built-in type",
		},
		{
			name: "assigning a non-dictionary to __dict__",
			source: `class C:
    pass
c = C()
c.__dict__ = []
`,
			message: "__dict__ must be set to a dictionary",
		},
		{
			name: "assigning a class __dict__",
			source: `class C:
    pass
C.__dict__ = {}
`,
			message: "attribute '__dict__' of 'type' objects is not writable",
		},
		{
			name: "assigning an instance __class__",
			source: `class C:
    pass
class D:
    pass
C().__class__ = D
`,
			message: "assigning __class__ is not supported yet",
		},
		{
			name: "calling a built-in type value indirectly",
			source: `t = int
print(t(3))
`,
			message: "calling a built-in type object indirectly is not supported yet",
		},
		{
			name: "getattr on a class without the default",
			source: `class C:
    pass
print(getattr(C, "missing"))
`,
			message: "AttributeError",
		},
		{
			name: "getattr with a non-string name",
			source: `class C:
    pass
print(getattr(C(), 1))
`,
			message: "attribute name must be string",
		},
		{
			name: "vars of a slotted instance",
			source: `class C:
    __slots__ = ("value",)
print(vars(C()))
`,
			message: "vars() argument must have __dict__",
		},
		{
			name:    "dir of a scalar",
			source:  "print(dir(1))\n",
			message: "dir() argument must be an instance or type",
		},
		{
			name: "getattribute recursion",
			source: `class Loop:
    def __getattribute__(self, name):
        return self.other
print(Loop().anything)
`,
			message: "RecursionError",
		},
		{
			name: "isinstance with a non-type",
			source: `isinstance(1, "int")
`,
			message: "isinstance() arg 2 must be a type",
		},
		{
			name: "issubclass with a non-class",
			source: `issubclass(1, int)
`,
			message: "issubclass() arg 1 must be a class",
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

// TestNativeIntrospectionCompileRejections covers the forms the backend refuses
// before emission so an unsupported introspection form never degrades silently.
func TestNativeIntrospectionCompileRejections(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "vars without an argument",
			source:  "print(vars())\n",
			message: "vars() without an argument is not supported yet",
		},
		{
			name:    "dir without an argument",
			source:  "print(dir())\n",
			message: "dir() without an argument is not supported yet",
		},
		{
			name:    "keyword argument to isinstance",
			source:  "print(isinstance(1, class_or_tuple=int))\n",
			message: "isinstance with non-positional arguments is not supported yet",
		},
		{
			name:    "getattr with four arguments",
			source:  "print(getattr(1, \"x\", 2, 3))\n",
			message: "getattr() with 4 arguments is not supported yet",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := runNativeMaybe(t, test.source)
			if err == nil {
				t.Fatalf("compiled %q, want an explicit diagnostic", test.name)
			}
			if !strings.Contains(err.Error(), test.message) {
				t.Errorf("error = %v, want it to mention %q", err, test.message)
			}
		})
	}
}
