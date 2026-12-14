package native_test

import (
	"strings"
	"testing"
)

// TestNativeClassDecoratorDescriptorBinding covers a class decorator that
// replaces a method with a user data descriptor and adds a property. The
// decorator-installed descriptors must bind through the instance protocol, keep
// super() working in the replaced method, and leave inherited lookup intact.
func TestNativeClassDecoratorDescriptorBinding(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkDecoratorOutput(t, `events = []

class Watched:
    def __init__(self, getter, label, name):
        self.getter = getter
        self.label = label
        self.name = name
    def __get__(self, obj, owner=None):
        if obj is None:
            return self
        events.append("get:" + self.name)
        return self.label + "=" + str(self.getter(obj))
    def __set__(self, obj, value):
        events.append("set:" + self.name + ":" + str(value))
        obj.stored = value
    def __delete__(self, obj):
        events.append("del:" + self.name)
        obj.stored = 0

class Base:
    def __init__(self, value):
        self.stored = value
    def value(self):
        return self.stored

def watched(label):
    def decorate(cls):
        original = vars(cls)["value"]
        cls.value = Watched(original, label, "value")
        cls.doubled = property(
            lambda self: original(self) * 2,
            lambda self, value: setattr(self, "stored", value),
        )
        return cls
    return decorate

@watched("child")
class Child(Base):
    def value(self):
        return super().value() - 1

c = Child(4)
print(c.value)
print(c.doubled)
c.doubled = 7
print(c.stored)
c.stored = 5
print(c.value, c.doubled)
c.value = 13
print(c.stored, c.value)
del c.value
print(c.stored, c.value)
print(events)
print(Child.value.name)
print(Child.__name__, [cls.__name__ for cls in Child.__mro__])
print(type(Child.doubled) is property)
print(isinstance(Child.value, Watched))
print(type(Child.value).__name__)
`, "child=3\n6\n7\nchild=4 8\n13 child=12\n0 child=-1\n"+
		"['get:value', 'get:value', 'set:value:13', 'get:value', 'del:value', 'get:value']\n"+
		"value\nChild ['Child', 'Base', 'object']\nTrue\nTrue\nWatched\n")
}

// TestNativeClassDecoratorStatefulWrapping covers parameterised decorators that
// wrap inherited members, keep state across classes, and decorate a slotted
// class. Slot descriptors keep addressing slot storage after decoration, and a
// decorator-added property reads the same slots.
func TestNativeClassDecoratorStatefulWrapping(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkDecoratorOutput(t, `class Base:
    def __init__(self, value):
        self.stored = value
    def describe(self):
        return "base:" + str(self.stored)

def wrap_inherited(prefix):
    def decorate(cls):
        inherited = getattr(cls, "describe")
        def describe(self):
            return prefix + "(" + inherited(self) + ")"
        cls.describe = describe
        return cls
    return decorate

@wrap_inherited("wrapped")
class Inherited(Base):
    pass

print(Inherited(3).describe())

def counted(name):
    state = {"calls": 0}
    def decorate(cls):
        original = vars(cls)["compute"]
        def compute(self, value):
            state["calls"] = state["calls"] + 1
            return name + "(" + original(self, value) + ")"
        cls.compute = compute
        cls.calls = property(lambda self: state["calls"])
        return cls
    return decorate

@counted("A")
class One:
    def compute(self, value):
        return "one:" + str(value)

@counted("B")
class Two(One):
    def compute(self, value):
        return "two:" + str(value) + "|" + super().compute(value)

a = One()
b = Two()
print(a.compute(1))
print(a.compute(2))
print(a.calls, b.calls)
print(b.compute(3))
print(a.calls, b.calls)

def scaled(factor):
    def decorate(cls):
        original = cls.total
        def total(self):
            return original(self) * factor
        cls.total = total
        cls.summary = property(lambda self: str(self.left) + "+" + str(self.right))
        return cls
    return decorate

@scaled(10)
class Slotted:
    __slots__ = ("left", "right")
    def __init__(self, left, right):
        self.left = left
        self.right = right
    def total(self):
        return self.left + self.right

s = Slotted(2, 3)
print(s.total(), s.summary)
s.left = 5
print(s.total(), s.summary)
print(type(Slotted.__dict__["left"]).__name__)
print([cls.__name__ for cls in Slotted.__mro__])
`, "wrapped(base:3)\nA(one:1)\nA(one:2)\n2 0\nB(two:3|A(one:3))\n3 1\n"+
		"50 2+3\n80 5+3\nmember_descriptor\n['Slotted', 'object']\n")
}

// TestNativeClassDecoratorReplacementAndProxy covers decorators that return a
// different class and decorators that return a proxy. The subclass decoration
// preserves __name__/__qualname__ the way CPython does and keeps the original
// class in __mro__, so super() in the replacement still resolves. The proxy
// forwards attribute, property and method reads to the wrapped instance.
func TestNativeClassDecoratorReplacementAndProxy(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkDecoratorOutput(t, `class Base:
    def __init__(self, value):
        self.stored = value
    def describe(self):
        return "base:" + str(self.stored)

def subclassed(prefix):
    def decorate(cls):
        class Wrapped(cls):
            def describe(self):
                return prefix + "[" + super().describe() + "]"
        Wrapped.__name__ = cls.__name__
        Wrapped.__qualname__ = cls.__qualname__
        return Wrapped
    return decorate

@subclassed("sub")
class Replaced(Base):
    pass

r = Replaced(8)
print(r.describe())
print(Replaced.__name__, Replaced.__qualname__)
print([cls.__name__ for cls in Replaced.__mro__])
print(isinstance(r, Base))

def proxied(cls):
    class Proxy:
        def __init__(self, *args, **kwargs):
            self._inner = cls(*args, **kwargs)
        def __getattr__(self, name):
            return getattr(self._inner, name)
        def unwrap(self):
            return self._inner
    Proxy.__name__ = cls.__name__
    return Proxy

@proxied
class Service:
    def __init__(self, name, scale):
        self.name = name
        self.scale = scale
    def run(self):
        return self.name + ":" + str(self.scale * 3)
    @property
    def label(self):
        return self.name.upper()

service = Service("job", 4)
print(service.run())
print(service.label)
print(service.name)
print(type(service).__name__)
print(service.unwrap().run())
`, "sub[base:8]\nReplaced Replaced\n"+
		"['Replaced', 'Replaced', 'Base', 'object']\nTrue\n"+
		"job:12\nJOB\njob\nService\njob:12\n")
}

// TestNativeClassDecoratorDescriptorFallback pins the descriptor rules a class
// decorator relies on: a write-only data descriptor is returned by reads (CPython
// has no __get__ to call), and a property whose getter raises AttributeError
// falls through to the inherited __getattr__ hook. The final case records the
// remaining proxy gap: the synthetic object type does not expose
// object.__getattribute__/__setattr__, so a decorator that forwards through them
// fails explicitly instead of producing wrong output.
func TestNativeClassDecoratorDescriptorFallback(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkDecoratorOutput(t, `class WriteOnly:
    def __init__(self):
        self.values = []
    def __set__(self, obj, value):
        self.values.append(value)

def writable(cls):
    cls.sink = WriteOnly()
    return cls

@writable
class Sink:
    pass

sink = Sink()
sink.sink = 1
sink.sink = 2
print(Sink.sink is sink.sink)
print(Sink.sink.values)

class FallbackBase:
    def __getattr__(self, name):
        return "fallback:" + name

def missing_property(self):
    raise AttributeError("missing")

def fallback(cls):
    cls.value = property(missing_property)
    return cls

@fallback
class Fallback(FallbackBase):
    pass

f = Fallback()
print(f.value)
print(f.other)
print(type(Fallback.value) is property)
`, "True\n[1, 2]\nfallback:value\nfallback:other\nTrue\n")

	run := runNative(t, `def forwarded(cls):
    class Proxy:
        def __init__(self, *args, **kwargs):
            object.__setattr__(self, "_inner", cls(*args, **kwargs))
        def __getattribute__(self, name):
            if name == "_inner":
                return object.__getattribute__(self, "_inner")
            return getattr(object.__getattribute__(self, "_inner"), name)
    return Proxy

@forwarded
class Thing:
    def run(self):
        return "ran"

print(Thing().run())
`)
	if run.status == 0 {
		t.Fatalf("object.__getattribute__ proxy succeeded; stdout %q", run.stdout)
	}
	if !strings.Contains(run.stderr, "AttributeError") {
		t.Errorf("stderr = %q, want an explicit AttributeError for the unsupported object hook", run.stderr)
	}
}
