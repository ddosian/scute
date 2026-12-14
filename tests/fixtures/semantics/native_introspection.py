"""Introspection and dynamic attributes: type objects, isinstance/issubclass,
getattr/setattr/delattr, vars/dir/__dict__, monkey patching and
__getattribute__.

Only the documented Scute subset is exercised: dir() and vars() are filtered to
the class/instance namespaces because the inherited object protocol is not part
of the subset, and type objects are never printed because their repr is a later
package.
"""


class C:
    kind = "class"

    def __init__(self, value):
        self.value = value

    def doubled(self):
        return self.value * 2


c = C(3)

# --- type objects -----------------------------------------------------------
print(type(1) is int, type(True) is bool, type(1.5) is float)
print(type("x") is str, type([]) is list, type(()) is tuple)
print(type({}) is dict, type(set()) is set, type(range(2)) is range)
print(type(None).__name__, type(1).__name__, type([]).__name__)
print(type(c) is C, type(C) is type, type(int) is type)
print(type(2 ** 70) is int)
print(type(lambda: 1).__name__)
print(int.__name__, str.__name__, type.__name__)
print(C.__class__ is type, c.__class__ is C)


# --- isinstance and issubclass ----------------------------------------------
print(isinstance(1, int), isinstance(1, str), isinstance("x", str))
print(isinstance(True, bool), isinstance(True, int), isinstance(1, bool))
print(isinstance(2 ** 70, int), isinstance(1.5, (int, float)))
print(isinstance(None, type(None)), isinstance([], (str, list)))
print(isinstance(1, ((str, int),)), isinstance(1, (float, (str,))))
print(isinstance(c, C), isinstance(c, str), isinstance(C, type))
print(isinstance(C(1), type))
print(issubclass(bool, int), issubclass(int, bool))
print(issubclass(C, C), issubclass(C, type))
print(issubclass(bool, (str, int)), issubclass(int, (str, float)))
error = ValueError("bad")
print(isinstance(error, ValueError), isinstance(error, Exception))
print(isinstance(error, TypeError))
print(issubclass(ValueError, Exception), issubclass(ValueError, ValueError))
print(isinstance(ValueError, type), isinstance(ValueError, ValueError))


# --- getattr, setattr and delattr -------------------------------------------
print(getattr(c, "value"), getattr(c, "kind"), getattr(C, "kind"))
print(getattr(c, "missing", "fallback"), getattr(C, "missing", "fallback"))
print(getattr(1, "missing", "scalar-fallback"))
setattr(c, "value", 9)
setattr(C, "kind", "patched")
print(c.value, C.kind, c.kind)


def replaced(self):
    return "replaced:" + str(self.value)


setattr(C, "doubled", replaced)
print(c.doubled())


def extra(self):
    return "extra:" + self.kind


C.extra = extra
print(c.extra())
setattr(C, "label", "new-label")
print(c.label, C.label)
delattr(c, "value")
print(getattr(c, "value", "deleted"))
delattr(C, "extra")
try:
    c.extra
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


# --- vars, __dict__ and dir -------------------------------------------------
class Namespace:
    marker = "class"

    def __init__(self):
        self.alpha = 1
        self.beta = [2]


n = Namespace()
print(vars(n))
print(n.__dict__)
print(vars(n) is n.__dict__)
replacement = {"delta": 4}
n.__dict__ = replacement
print(n.delta, n.__dict__ is replacement, vars(n) is replacement)
n.__dict__["epsilon"] = 5
print(n.epsilon)
print(sorted([name for name in vars(Namespace) if not name.startswith("__")]))
print([name for name in dir(n) if not name.startswith("_")])
print([name for name in dir(Namespace) if not name.startswith("_")])
n.__dict__["gamma"] = 3
print(n.gamma, vars(n)["gamma"])


class Slotted:
    __slots__ = ("value",)

    def __init__(self):
        self.value = 4


try:
    vars(Slotted())
except TypeError:
    print("slots have no dict")
print(Slotted().value, [name for name in dir(Slotted()) if not name.startswith("_")])


class UnsetSlots:
    __slots__ = ("missing_value",)


print(getattr(UnsetSlots(), "missing_value", "slot-default"))


class Getterless:
    value = property()


print(getattr(Getterless(), "value", "property-default"))


class SlottedHook:
    __slots__ = ()

    def __getattr__(self, name):
        return {"hooked": 1}


print(vars(SlottedHook()))


class CustomDir:
    def __dir__(self):
        return ["z", "a", "m"]


print(dir(CustomDir()))


# --- __getattribute__ -------------------------------------------------------
class Intercept:
    def __getattribute__(self, name):
        if name == "shout":
            return "intercepted"
        raise AttributeError(name)

    def __getattr__(self, name):
        return "fallback:" + name


i = Intercept()
print(i.shout)
print(i.other)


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


class Boom:
    def __getattribute__(self, name):
        raise LookupError("boom")


try:
    getattr(Boom(), "anything", "default")
except LookupError:
    print("default only swallows AttributeError")


# --- explicit TypeErrors ----------------------------------------------------
try:
    isinstance(1, 5)
except TypeError:
    print("isinstance needs a type")
try:
    isinstance(1, (str, 5))
except TypeError:
    print("tuple element must be a type")
try:
    issubclass(1, int)
except TypeError:
    print("issubclass needs a class")
try:
    issubclass(int, 5)
except TypeError:
    print("issubclass other must be a class")
