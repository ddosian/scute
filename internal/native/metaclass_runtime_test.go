package native_test

import (
	"strings"
	"testing"
)

// TestNativeMetaclassSelection covers explicit metaclass= keywords, metaclass
// inheritance from bases, type()/__class__ reporting the metaclass and the
// prepare/new/init order with class-header keyword forwarding.
func TestNativeMetaclassSelection(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `events = []

class Meta(type):
    @classmethod
    def __prepare__(mcs, name, bases, **kwargs):
        events.append(("prepare", name, kwargs.get("tag", "none")))
        return {}

    def __new__(mcs, name, bases, ns, **kwargs):
        events.append(("new", name))
        return super().__new__(mcs, name, bases, ns)

    def __init__(cls, name, bases, ns, **kwargs):
        events.append(("init", name))
        super().__init__(name, bases, ns)

class Base(metaclass=Meta, tag="base"):
    value = 1

class Child(Base):
    value = 2

class SubMeta(Meta):
    pass

class Deep(Base, metaclass=SubMeta):
    pass

print(type(Base).__name__, type(Child).__name__, type(Deep).__name__)
print(Base.__class__.__name__, Child.__name__, Deep.__name__)
print(Base.value, Child.value)
print(events)
print(issubclass(type(Deep), type))
`)
	want := "Meta Meta SubMeta\nMeta Child Deep\n1 2\n" +
		"[('prepare', 'Base', 'base'), ('new', 'Base'), ('init', 'Base'), " +
		"('prepare', 'Child', 'none'), ('new', 'Child'), ('init', 'Child'), " +
		"('prepare', 'Deep', 'none'), ('new', 'Deep'), ('init', 'Deep')]\nTrue\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativePrepareNamespace checks that __prepare__ supplies the class-body
// namespace and that names stored by the body land in the returned dictionary.
func TestNativePrepareNamespace(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Tracking(type):
    @classmethod
    def __prepare__(mcs, name, bases):
        print("prepare for", name)
        return {"injected": 41}

    def __init__(cls, name, bases, ns):
        print("namespace keys", sorted([key for key in ns if not key.startswith("__")]))
        super().__init__(name, bases, ns)

class Tracked(metaclass=Tracking):
    added = injected + 1

print(Tracked.injected, Tracked.added)
`)
	want := "prepare for Tracked\nnamespace keys ['added', 'injected']\n41 42\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeInitSubclass covers __init_subclass__ on the immediate parent,
// keyword forwarding and chaining through super().
func TestNativeInitSubclass(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `log = []

class Root:
    def __init_subclass__(cls, label="default", **kwargs):
        log.append((cls.__name__, label, sorted(kwargs)))
        super().__init_subclass__()

class Middle(Root, label="first"):
    pass

class Leaf(Middle, extra="x"):
    def __init_subclass__(cls, **kwargs):
        log.append(("leaf-level", cls.__name__, sorted(kwargs)))
        super().__init_subclass__(**kwargs)

class Bottom(Leaf, label="last"):
    pass

for entry in log:
    print(entry)
print(Middle.__name__, Leaf.__name__, Bottom.__name__)
`)
	want := "('Middle', 'first', [])\n('Leaf', 'default', ['extra'])\n" +
		"('leaf-level', 'Bottom', ['label'])\n('Bottom', 'last', [])\n" +
		"Middle Leaf Bottom\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeDynamicType covers the three-argument type(name, bases, ns) form:
// metaclass selection from the bases, the namespace, __init_subclass__ keyword
// forwarding and the implicit object base.
func TestNativeDynamicType(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `log = []

class Meta(type):
    pass

class Base(metaclass=Meta):
    def __init_subclass__(cls, **kwargs):
        log.append((cls.__name__, sorted(kwargs)))

Dynamic = type("Dynamic", (Base,), {"value": 3}, tag="dyn")
Plain = type("Plain", (), {"value": 4})

print(Dynamic.__name__, Dynamic.__qualname__, Dynamic.value, type(Dynamic).__name__)
print(Plain.__name__, Plain.value, type(Plain).__name__)
print(log)
print([cls.__name__ for cls in Plain.__mro__])
print(type("Replacement", (Base,), {}).__name__)
`)
	want := "Dynamic Dynamic 3 Meta\nPlain 4 type\n[('Dynamic', ['tag'])]\n" +
		"['Plain', 'object']\nReplacement\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeMetaclassReplacement covers a metaclass __new__ that returns a
// proxy instead of the created class, and one that returns an unrelated class.
func TestNativeMetaclassReplacement(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Proxy:
    def __init__(self, target):
        self.target = target

class WrappingMeta(type):
    def __new__(mcs, name, bases, ns, **kwargs):
        created = super().__new__(mcs, name, bases, ns)
        if name == "Wrapped":
            return Proxy(created)
        return created

class Normal(metaclass=WrappingMeta):
    value = 1

class Wrapped(metaclass=WrappingMeta):
    value = 2

print(type(Normal).__name__, Normal.value)
print(type(Wrapped).__name__, Wrapped.target.__name__, Wrapped.target.value)
print(isinstance(Wrapped, WrappingMeta), isinstance(Wrapped.target, WrappingMeta))

class Factory(type):
    def __new__(mcs, name, bases, ns):
        return super().__new__(mcs, "Made" + name, bases, ns)

class Item(metaclass=Factory):
    value = 3

print(type(Item).__name__, Item.__name__, Item.value)
`)
	want := "WrappingMeta 1\nProxy Wrapped 2\nFalse True\n" +
		"Factory MadeItem 3\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeClassGetItem covers the implicit-classmethod calls C[key] performs
// through __class_getitem__, including the classmethod-decorated form.
func TestNativeClassGetItem(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Box:
    def __class_getitem__(cls, item):
        return (cls.__name__, item)

class CmBox:
    @classmethod
    def __class_getitem__(cls, item):
        return ("cm", cls.__name__, item)

print(Box[3])
print(Box["text"])
print(CmBox[4])
`)
	want := "('Box', 3)\n('Box', 'text')\n('cm', 'CmBox', 4)\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeMetaclassRuntimeErrors covers metaclass conflicts, unsupported
// class-header keywords and a non-dictionary __prepare__ result.
func TestNativeMetaclassRuntimeErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name: "conflicting metaclasses",
			source: `class M1(type):
    pass
class M2(type):
    pass
class A(metaclass=M1):
    pass
class B(A, metaclass=M2):
    pass
`,
			message: "metaclass conflict",
		},
		{
			name: "unsupported class keyword without a hook",
			source: `class C(unexpected=1):
    pass
`,
			message: "takes no keyword arguments",
		},
		{
			name: "prepare does not return a dictionary",
			source: `class M(type):
    @classmethod
    def __prepare__(mcs, name, bases):
        return ()
class C(metaclass=M):
    pass
`,
			message: "__prepare__ must return a dictionary",
		},
		{
			name: "metaclass __call__ hook",
			source: `class Meta(type):
    def __call__(cls, *args):
        return super().__call__(*args)
class C(metaclass=Meta):
    pass
C()
`,
			message: "metaclass __call__ hook is not supported yet",
		},
		{
			name: "metaclass is not a type",
			source: `class C(metaclass=1):
    pass
`,
			message: "metaclass must be a type",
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

// TestNativeStarredClassBases covers a starred expression in the class header,
// which expands into the base list before metaclass selection.
func TestNativeStarredClassBases(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class A:
    pass

class B:
    pass

bases = (B,)

class C(*bases):
    pass

class D(A, *bases):
    pass

print([cls.__name__ for cls in C.__mro__])
print([cls.__name__ for cls in D.__mro__])
`)
	want := "['C', 'B', 'object']\n['D', 'A', 'B', 'object']\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeClassMethodDescriptors covers the classmethod and staticmethod
// descriptors added with P7.09, including inheritance and super() chaining.
func TestNativeClassMethodDescriptors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Base:
    @classmethod
    def who(cls):
        return "Base:" + cls.__name__

    @staticmethod
    def tag(value):
        return "tag:" + str(value)

class Child(Base):
    @classmethod
    def who(cls):
        return "Child(" + super().who() + ")"

print(Base.who(), Child.who())
print(Base.tag(1), Child.tag(2))
print(Base().who())
`)
	want := "Base:Base Child(Base:Child)\ntag:1 tag:2\nBase:Base\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}
