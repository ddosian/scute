package native_test

import (
	"strings"
	"testing"
)

// TestNativeEmbeddedCollectionsPackageRuntime covers embedded package import
// mechanics: package metadata, __path__, submodule attachment, absolute and
// relative sibling imports, and from-package submodule imports.
func TestNativeEmbeddedCollectionsPackageRuntime(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import collections
import collections.abc
from collections.abc import Mapping, Sequence
from collections import abc as abc_alias

print(collections.__name__, collections.__path__)
print(collections.abc.__name__, abc_alias.__name__)
print(collections._Hashable.__name__)
print(Mapping.__name__, Sequence.__name__)
print(Mapping is collections.abc.Mapping)
print(collections.Counter("aab")["a"])

class LocalMapping(Mapping):
    def __init__(self, data):
        self._data = data
    def __getitem__(self, key):
        return self._data[key]
    def __iter__(self):
        for key in self._data:
            yield key
    def __len__(self):
        return len(self._data)

m = LocalMapping({"a": 1, "b": 2})
print(m.get("a"), m.get("missing", 9), "a" in m, "z" in m)
print(list(m.keys()), list(m.values()), list(m.items()))
print(("a", 1) in m.items(), ("a", 2) in m.items())

class LocalSequence(Sequence):
    def __init__(self, data):
        self._data = data
    def __getitem__(self, index):
        return self._data[index]
    def __len__(self):
        return len(self._data)

s = LocalSequence([10, 20, 30, 20])
print(20 in s, s.index(20), s.index(20, 2), s.count(20), list(s.__reversed__()))
print(isinstance(s, Sequence), issubclass(LocalSequence, Sequence))
`)
	want := strings.Join([]string{
		"collections ['<stdlib>/collections']",
		"collections.abc collections.abc",
		"Hashable",
		"Mapping Sequence",
		"True",
		"2",
		"1 9 True False",
		"['a', 'b'] [1, 2] [('a', 1), ('b', 2)]",
		"True False",
		"True 1 3 2 [20, 30, 20, 10]",
		"True True",
	}, "\n") + "\n"
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
}

// TestNativeEmbeddedCollectionsPackageShadowing checks that a local module or
// package shadows the embedded package at runtime just like at compile time.
func TestNativeEmbeddedCollectionsPackageShadowing(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNativeModules(t, `import collections
print(collections.MARKER)
`, map[string]string{
		"collections.py": "MARKER = 'local collections'\n",
	})
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	if want := "local collections\n"; run.stdout != want {
		t.Fatalf("stdout = %q, want %q", run.stdout, want)
	}
}

// TestNativePureStdlibBatch4ABC covers abc.ABC, the abstract decorators,
// abstract method tracking and update_abstractmethods. Scute's divergences
// (tuple __abstractmethods__, ABC.__init__ enforcement and unsupported
// virtual registration) are asserted explicitly.
func TestNativePureStdlibBatch4ABC(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `from abc import (
    ABC, ABCMeta, abstractmethod, abstractproperty,
    abstractclassmethod, abstractstaticmethod, get_cache_token,
    update_abstractmethods,
)

class Shape(ABC):
    @abstractmethod
    def area(self):
        return 0

    @property
    @abstractmethod
    def label(self):
        return "shape"

    @abstractclassmethod
    def kind(cls):
        return "shape"

    @abstractstaticmethod
    def mode():
        return "2d"

class Square(Shape):
    def __init__(self, side):
        self.side = side
    def area(self):
        return self.side * self.side
    @property
    def label(self):
        return "square"
    @classmethod
    def kind(cls):
        return "square-kind"
    @staticmethod
    def mode():
        return "2d-mode"

s = Square(3)
print(s.area(), s.label, s.kind(), s.mode())
print(isinstance(s, Shape), issubclass(Square, Shape))
print(sorted(Shape.__abstractmethods__), sorted(Square.__abstractmethods__))
print(get_cache_token())

try:
    Shape()
except TypeError as error:
    print("abstract", str(error))
try:
    Shape.register(Square)
except NotImplementedError as error:
    print("register", str(error))

class Incomplete(Shape):
    pass
print(sorted(Incomplete.__abstractmethods__))

def concrete_area(self):
    return 1

setattr(Incomplete, "area", concrete_area)
print(sorted(update_abstractmethods(Incomplete).__abstractmethods__))
print(isinstance(Shape, ABCMeta), type(Square).__name__)

class AbstractPropertyHolder(ABC):
    @abstractproperty
    def value(self):
        return 1

class ConcretePropertyHolder(AbstractPropertyHolder):
    @property
    def value(self):
        return 7

print(ConcretePropertyHolder().value)
`)
	want := strings.Join([]string{
		"9 square square-kind 2d-mode",
		"True True",
		"['area', 'kind', 'label', 'mode'] []",
		"0",
		"abstract Can't instantiate abstract class Shape with abstract methods area, kind, label, mode",
		"register ABCMeta.register (virtual subclasses) is not supported by Scute; isinstance/issubclass only follow the real MRO",
		"['area', 'kind', 'label', 'mode']",
		"['kind', 'label', 'mode']",
		"True ABCMeta",
		"7",
	}, "\n") + "\n"
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
}

// TestNativePureStdlibBatch4CollectionsABCMixins covers the collections.abc
// mutable mapping, sequence and set mixin implementations.
func TestNativePureStdlibBatch4CollectionsABCMixins(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `from collections.abc import (
    Mapping, MutableMapping, Sequence, MutableSequence, Set, MutableSet,
    Iterable, Iterator, KeysView, ItemsView, ValuesView, Collection, Sized,
    Container, Reversible, Hashable, Callable, ByteString, Generator,
    Awaitable, Coroutine, AsyncIterable, AsyncIterator, AsyncGenerator,
)

class DictLike(MutableMapping):
    def __init__(self, data=None):
        self._data = {}
        if data is not None:
            for key in data:
                self._data[key] = data[key]
    def __getitem__(self, key):
        return self._data[key]
    def __setitem__(self, key, value):
        self._data[key] = value
    def __delitem__(self, key):
        del self._data[key]
    def __iter__(self):
        for key in self._data:
            yield key
    def __len__(self):
        return len(self._data)

d = DictLike({"a": 1, "b": 2})
d.update({"c": 3}, d=4)
print(list(d.keys()), list(d.values()), list(d.items()))
print(d.setdefault("a", 99), d.setdefault("e", 5), d["e"])
print(d.pop("a"), d.pop("missing", None))
print("b" in d, len(d), d == DictLike({"b": 2, "c": 3, "d": 4, "e": 5}))
d.clear()
print(len(d))

class ListLike(MutableSequence):
    def __init__(self, values=()):
        self._items = []
        for value in values:
            self._items.append(value)
    def __getitem__(self, index):
        return self._items[index]
    def __setitem__(self, index, value):
        self._items[index] = value
    def __delitem__(self, index):
        del self._items[index]
    def insert(self, index, value):
        self._items.insert(index, value)
    def __len__(self):
        return len(self._items)

items = ListLike([1, 2, 3])
items.append(4)
items.extend([5, 6])
items.insert(0, 0)
items.remove(3)
items.reverse()
print(list(items), items.pop(), list(items))
items += [9, 10]
print(list(items), items.count(2), items.index(9))
items.clear()
print(len(items))

class TinySet(Set):
    def __init__(self, values=()):
        self._items = []
        for value in values:
            if value not in self._items:
                self._items.append(value)
    def __contains__(self, value):
        return value in self._items
    def __iter__(self):
        for value in self._items:
            yield value
    def __len__(self):
        return len(self._items)

a = TinySet([1, 2, 3])
b = TinySet([2, 3, 4])
print(list(a & b), list(a | b), list(a - b), list(a ^ b))
print(a.isdisjoint(TinySet([9])), a <= b, TinySet([1, 2]) < a, a == TinySet([3, 2, 1]), a > TinySet([2]))

class GrowSet(MutableSet):
    def __init__(self, values=()):
        self._items = []
        for value in values:
            if value not in self._items:
                self._items.append(value)
    def __contains__(self, value):
        return value in self._items
    def __iter__(self):
        for value in self._items:
            yield value
    def __len__(self):
        return len(self._items)
    def add(self, value):
        if value not in self._items:
            self._items.append(value)
    def discard(self, value):
        if value in self._items:
            self._items.remove(value)

g = GrowSet([1, 2])
g.add(3)
g.remove(1)
g |= TinySet([4])
print(list(g), g.pop(), list(g))
g &= TinySet([4, 5])
print(list(g))
g -= TinySet([4])
print(list(g))

class It(Iterator):
    def __init__(self):
        self.n = 0
    def __next__(self):
        if self.n >= 3:
            raise StopIteration
        self.n += 1
        return self.n

it = It()
print(it.__iter__() is it, it.__next__(), it.__next__(), it.__next__())
print(len(KeysView({"a": 1})) == 1, issubclass(KeysView, Sized))
print(issubclass(Iterable, Collection), issubclass(Iterator, Iterable))
print(issubclass(Reversible, Iterable), issubclass(Container, Sized))
`)
	want := strings.Join([]string{
		"['a', 'b', 'c', 'd'] [1, 2, 3, 4] [('a', 1), ('b', 2), ('c', 3), ('d', 4)]",
		"1 5 5",
		"1 None",
		"True 4 True",
		"0",
		"[6, 5, 4, 2, 1, 0] 0 [6, 5, 4, 2, 1]",
		"[6, 5, 4, 2, 1, 9, 10] 1 5",
		"0",
		"[2, 3] [1, 2, 3, 4] [1] [1, 4]",
		"True False True True True",
		"[2, 3, 4] 2 [3, 4]",
		"[4]",
		"[]",
		"True 1 2 3",
		"True True",
		"False True",
		"True False",
	}, "\n") + "\n"
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
}

// TestNativePureStdlibBatch4Enum covers Enum, IntEnum, StrEnum, Flag, IntFlag,
// auto, unique, member and EnumMeta behavior, including the documented
// standalone IntEnum/StrEnum and value-lookup divergences.
func TestNativePureStdlibBatch4Enum(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `from enum import (
    Enum, IntEnum, StrEnum, Flag, IntFlag, auto, unique, member,
    EnumMeta,
)

class Color(Enum):
    RED = 1
    GREEN = 2
    BLUE = 3
    ALIAS = 1

print(Color.RED, repr(Color.RED), Color.RED.name, Color.RED.value)
print(Color["RED"] is Color.RED, Color.ALIAS is Color.RED, Color.ALIAS.name)
print(len(Color.__members__), list(Color.__members__), Color.__members__["BLUE"].value)
print(Color.RED == Color.RED, Color.RED == Color.GREEN, Color.RED == 1)
try:
    Color[1]
except KeyError as error:
    print("key", str(error))
try:
    Color(1)
except TypeError:
    print("call unsupported")

class Auto(Enum):
    A = auto()
    B = auto()
    C = auto()

print([(m.name, m.value) for m in [Auto.A, Auto.B, Auto.C]])

class I(IntEnum):
    A = 1
    B = 2
    C = 4

print(repr(I.A), str(I.A), int(I.A), I.A == 1, I.A + I.B, 10 - I.B, I.C & 5)
print(I.A < I.B, I.A < 5, isinstance(I.A, int))

class S(StrEnum):
    RED = "red"
    BLUE = "blue"

print(repr(S.RED), str(S.RED), S.RED == "red", S.RED + "!", "x" + S.RED)
print(S.RED.upper(), len(S.RED), S.RED[0], "e" in S.RED)
chars = []
for ch in S.RED:
    chars.append(ch)
print(chars)

class F(Flag):
    A = auto()
    B = auto()
    C = A | B
    D = auto()

print(repr(F.A), repr(F.B), repr(F.C), repr(F.D))
print(F.A | F.B is F.C, F.C & F.A is F.A, F.A | F.B | F.A)
print((F.A | F.D).name, (F.A | F.D).value)
print(F.C.value, bool(F.A))

class IF(IntFlag):
    A = 1
    B = 2
    C = A | B

print(repr(IF.C), str(IF.C), IF.C == 3, IF.C & IF.A, int(IF.B))
print(repr(IF.A | IF.B), (IF.A | IF.B) is IF.C, repr(IF.A | 4), IF.A | 4 == 5)
print(repr(IF.A & 4), str(IF.A & 4), IF.A ^ IF.B)

@unique
class U(Enum):
    A = 1
    B = 2

print(U.A.value)
try:
    @unique
    class Bad(Enum):
        A = 1
        B = 1
except ValueError as error:
    print("unique", str(error))

class M(Enum):
    A = member(10)

print(M.A.value, isinstance(M.A, Enum), issubclass(Color, Enum))
print(type(Color) is EnumMeta, isinstance(Color, EnumMeta))
`)
	want := strings.Join([]string{
		"Color.RED <Color.RED: 1> RED 1",
		"True True RED",
		"4 ['RED', 'GREEN', 'BLUE', 'ALIAS'] 3",
		"True False False",
		"key 1",
		"call unsupported",
		"[('A', 1), ('B', 2), ('C', 3)]",
		"<I.A: 1> 1 1 True 3 8 4",
		"True True False",
		"<S.RED: 'red'> red True red! xred",
		"RED 3 r True",
		"['r', 'e', 'd']",
		"<F.A: 1> <F.B: 2> <F.C: 3> <F.D: 4>",
		"True True F.C",
		"A|D 5",
		"3 True",
		"<IF.C: 3> 3 True 1 2",
		"<IF.C: 3> True <IF.A|4: 5> True",
		"<IF: 0> 0 3",
		"1",
		"unique duplicate values found in <enum 'Bad'>: B -> A",
		"10 True True",
		"True True",
	}, "\n") + "\n"
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
}

// TestNativePureStdlibBatch4TypesTyping covers types.SimpleNamespace and
// ModuleType plus the typing alias/TypeVar/Generic/Protocol surface.
func TestNativePureStdlibBatch4TypesTyping(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import types
import typing
from types import SimpleNamespace, ModuleType, NoneType, FunctionType
from typing import (
    Any, Union, Optional, List, Dict, Tuple, Set, Callable, Iterable,
    Iterator, Sequence, Mapping, MutableMapping, Type, TypeVar, Generic,
    Protocol, runtime_checkable, Final, ClassVar, Literal, NoReturn, AnyStr,
    cast, get_origin, get_args, overload, TYPE_CHECKING,
)

ns = SimpleNamespace(b=2, a=1)
print(repr(ns), ns.a, vars(ns)["b"])
ns.c = 3
print(repr(ns), ns == SimpleNamespace(b=2, a=1, c=3), ns == SimpleNamespace(a=1))

m = ModuleType("demo", "doc")
m.value = 5
print(repr(m), m.__name__, m.__doc__, m.value)

def f():
    return 1

print(NoneType.__name__, FunctionType.__name__, isinstance(f, FunctionType), type(None) is NoneType)

print(repr(List[int]))
print(repr(Dict[str, int]))
print(repr(Optional[int]))
print(repr(Union[int, str]))
print(repr(Callable[[int], str]))
print(repr(Type[int]))
print(repr(Tuple[int, str]))
print(repr(Set[str]))
print(repr(Sequence[int]), repr(Mapping[str, int]))
print(get_origin(List[int]) is list, get_args(Dict[str, int]))
o = Optional[int]
print(get_origin(o) is Union, get_args(o), o == Union[int, type(None)])
print(get_origin(typing.FrozenSet[int]).__name__, get_origin(42), get_args(42))
print(repr(typing.Any), repr(NoReturn), repr(AnyStr))
print(repr(Final[int]), repr(ClassVar[str]), get_origin(Literal["a", "b"]) is Literal)
print(get_args(Literal["a", "b"]))

T = TypeVar("T", bound=int)
print(T.__name__, T.__bound__, repr(T), T.__constraints__)
print(cast(int, "x"), TYPE_CHECKING)

class Box(Generic[T]):
    def __init__(self, value):
        self.value = value

print(Box(3).value)

@runtime_checkable
class P(Protocol):
    def method(self):
        return 1

class Impl(P):
    def method(self):
        return 2

print(Impl().method(), isinstance(Impl(), P), issubclass(Impl, P))

@overload
def add(x):
    return x

def add(x):
    return x + 1

print(add(4))
UserId = typing.NewType("UserId", int)
print(UserId(7))
`)
	want := strings.Join([]string{
		"namespace(b=2, a=1) 1 2",
		"namespace(b=2, a=1, c=3) True False",
		"<module 'demo'> demo doc 5",
		"NoneType function True True",
		"typing.List[int]",
		"typing.Dict[str, int]",
		"typing.Optional[int]",
		"typing.Union[int, str]",
		"typing.Callable[[int], str]",
		"typing.Type[int]",
		"typing.Tuple[int, str]",
		"typing.Set[str]",
		"typing.Sequence[int] typing.Mapping[str, int]",
		"True (<class 'str'>, <class 'int'>)",
		"True (<class 'int'>, <class 'NoneType'>) True",
		"_FrozenSetOrigin None ()",
		"typing.Any typing.NoReturn ~AnyStr",
		"typing.Final[int] typing.ClassVar[str] True",
		"('a', 'b')",
		"T <class 'int'> ~T ()",
		"x False",
		"3",
		"2 True True",
		"5",
		"7",
	}, "\n") + "\n"
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
}

// TestNativePureStdlibBatch4Datetime covers the datetime module surface
// against CPython 3.12 results, with Scute's documented UTC-only local time
// behavior.
func TestNativePureStdlibBatch4Datetime(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `from datetime import (
    date, time, datetime as dt, timedelta, timezone, tzinfo,
    MINYEAR, MAXYEAR,
)

td = timedelta(days=1, seconds=2, microseconds=3)
print(str(td), repr(td), td.days, td.seconds, td.microseconds, td.total_seconds())
print(str(timedelta(0)), repr(timedelta(0)))
print(str(timedelta(days=-1, microseconds=1)), repr(timedelta(seconds=5)))
print(repr(timedelta(seconds=1) * 2.5), repr(timedelta(seconds=1) / 2))
print(repr(timedelta(seconds=1) / timedelta(seconds=0.4)))
print(repr(timedelta(seconds=1) // timedelta(seconds=0.4)), repr(timedelta(seconds=1) // 2))
print(timedelta(seconds=0.1).microseconds, timedelta(seconds=-0.5).days,
      timedelta(seconds=-0.5).seconds, timedelta(seconds=-0.5).microseconds,
      timedelta(seconds=2.5e-6).microseconds)
print(timedelta(seconds=1) < timedelta(seconds=2), timedelta(seconds=1) == timedelta(seconds=1))
print(bool(timedelta(0)), bool(timedelta(days=1)))

d = date(2024, 1, 2)
print(str(d), repr(d), d.year, d.month, d.day, d.isoformat())
print(d.weekday(), d.isoweekday(), d.toordinal(), date(1, 1, 1).toordinal())
print(date.fromordinal(1), date.fromordinal(738886), date.fromisoformat("2024-02-29"), date.fromisoformat("20240229"))
print(date(2024, 1, 1) < date(2024, 1, 2), date(2024, 1, 1) == date(2024, 1, 1))
print(date(2024, 1, 1) == dt(2024, 1, 1), dt(2024, 1, 1) == date(2024, 1, 1))
print(d.replace(day=5), d.replace(year=2025))
print(date(2024, 1, 1) + timedelta(days=1), date(2024, 1, 2) - date(2024, 1, 1))
print(timedelta(days=1) + date(2024, 1, 1), date(2024, 1, 1) + timedelta(seconds=3600))
print(repr(date.min), repr(date.max), date.resolution)

t = time(3, 4, 5, 6)
print(str(t), repr(t), t.hour, t.minute, t.second, t.microsecond, t.tzinfo)
print(str(time(1)), repr(time(1)), repr(time(1, 2, 3)), repr(time(1, 2, 3, 4)))
utc = timezone.utc
t_tz = time(1, 2, 3, 4, utc)
print(str(t_tz), repr(t_tz), t_tz.utcoffset(), t_tz.tzname())
print(time.fromisoformat("03:04:05.5"), time.fromisoformat("030405.5"), time.fromisoformat("03:04"))
print(repr(time(3, 4, 5, 6).isoformat()), time(3, 4, 5, 6, utc).isoformat())
print(time(3, 4, 5, 6).isoformat(timespec="milliseconds"))
print(t.replace(hour=5), t == time(3, 4, 5, 6), t < time(4, 0))

x = dt(2024, 1, 2, 3, 4, 5, 6)
print(str(x), repr(x), x.date(), x.time(), x.timetz())
print(repr(dt(2024, 1, 2)), repr(dt(2024, 1, 2, 3)), repr(dt(2024, 1, 2, 3, 4, 5, 6)))
print(x.weekday(), x.isoweekday(), x.toordinal(), x.replace(year=2025, hour=10))
print(x.isoformat(), x.isoformat(" "), x.isoformat(timespec="milliseconds"))
y = x + timedelta(days=1, hours=2)
print(repr(y), y - x, x - dt(2024, 1, 1, 0, 0))
print(dt.combine(date(2024, 1, 2), time(3, 4)))
print(repr(dt.combine(date(2024, 1, 2), time(3, 4), utc)))
print(dt.fromisoformat("2024-01-02"))
print(dt.fromisoformat("2024-01-02T03:04:05.123456+01:00"))
print(dt.fromisoformat("2024-02-29 23:00:00Z"))
print(repr(timezone(timedelta(0))), repr(timezone(timedelta(hours=1))), str(timezone(timedelta(hours=1))))
print(repr(timezone(timedelta(hours=-5, minutes=-30), "Custom")))
print(str(timezone(timedelta(hours=-5, minutes=-30), "Custom")))
tz1 = timezone(timedelta(hours=1))
print(tz1.tzname(None), tz1.utcoffset(None), tz1.dst(None), timezone(timedelta(0)) == utc)
aware = dt(2024, 1, 2, 3, 4, 5, 6, tz1)
print(str(aware), repr(aware), aware.utcoffset(), aware.isoformat())
print(aware == dt(2024, 1, 2, 2, 4, 5, 6, utc), aware - dt(2024, 1, 2, 2, 4, 5, 6, utc))
plus = aware + timedelta(hours=1)
print(str(plus), plus.tzinfo is tz1)
print(dt.fromtimestamp(0, utc), dt.utcfromtimestamp(0))
print(dt.now(utc).tzinfo is utc, dt.now(utc).utcoffset() == timedelta(0))
print(dt.now().tzinfo is None, d.today() > date(2000, 1, 1))
print(MINYEAR, MAXYEAR, isinstance(utc, tzinfo))
`)
	want := strings.Join([]string{
		"1 day, 0:00:02.000003 datetime.timedelta(days=1, seconds=2, microseconds=3) 1 2 3 86402.000003",
		"0:00:00 datetime.timedelta(0)",
		"-1 day, 0:00:00.000001 datetime.timedelta(seconds=5)",
		"datetime.timedelta(seconds=2, microseconds=500000) datetime.timedelta(microseconds=500000)",
		"2.5",
		"2 datetime.timedelta(microseconds=500000)",
		"100000 -1 86399 500000 2",
		"True True",
		"False True",
		"2024-01-02 datetime.date(2024, 1, 2) 2024 1 2 2024-01-02",
		"1 2 738887 1",
		"0001-01-01 2024-01-01 2024-02-29 2024-02-29",
		"True True",
		"False False",
		"2024-01-05 2025-01-02",
		"2024-01-02 1 day, 0:00:00",
		"2024-01-02 2024-01-01",
		"datetime.date(1, 1, 1) datetime.date(9999, 12, 31) 1 day, 0:00:00",
		"03:04:05.000006 datetime.time(3, 4, 5, 6) 3 4 5 6 None",
		"01:00:00 datetime.time(1, 0) datetime.time(1, 2, 3) datetime.time(1, 2, 3, 4)",
		"01:02:03.000004+00:00 datetime.time(1, 2, 3, 4, tzinfo=datetime.timezone.utc) 0:00:00 UTC",
		"03:04:05.500000 03:04:05.500000 03:04:00",
		"'03:04:05.000006' 03:04:05.000006+00:00",
		"03:04:05.000",
		"05:04:05.000006 True True",
		"2024-01-02 03:04:05.000006 datetime.datetime(2024, 1, 2, 3, 4, 5, 6) 2024-01-02 03:04:05.000006 03:04:05.000006",
		"datetime.datetime(2024, 1, 2, 0, 0) datetime.datetime(2024, 1, 2, 3, 0) datetime.datetime(2024, 1, 2, 3, 4, 5, 6)",
		"1 2 738887 2025-01-02 10:04:05.000006",
		"2024-01-02T03:04:05.000006 2024-01-02 03:04:05.000006 2024-01-02T03:04:05.000",
		"datetime.datetime(2024, 1, 3, 5, 4, 5, 6) 1 day, 2:00:00 1 day, 3:04:05.000006",
		"2024-01-02 03:04:00",
		"datetime.datetime(2024, 1, 2, 3, 4, tzinfo=datetime.timezone.utc)",
		"2024-01-02 00:00:00",
		"2024-01-02 03:04:05.123456+01:00",
		"2024-02-29 23:00:00+00:00",
		"datetime.timezone.utc datetime.timezone(datetime.timedelta(seconds=3600)) UTC+01:00",
		"datetime.timezone(datetime.timedelta(days=-1, seconds=66600), 'Custom')",
		"Custom",
		"UTC+01:00 1:00:00 None True",
		"2024-01-02 03:04:05.000006+01:00 datetime.datetime(2024, 1, 2, 3, 4, 5, 6, tzinfo=datetime.timezone(datetime.timedelta(seconds=3600))) 1:00:00 2024-01-02T03:04:05.000006+01:00",
		"True 0:00:00",
		"2024-01-02 04:04:05.000006+01:00 True",
		"1970-01-01 00:00:00+00:00 1970-01-01 00:00:00",
		"True True",
		"True True",
		"1 9999 True",
	}, "\n") + "\n"
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
}

// TestNativePureStdlibBatch4ExplicitErrors checks that unsupported or invalid
// operations fail explicitly instead of producing wrong values.
func TestNativePureStdlibBatch4ExplicitErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "abstract class instantiation",
			source:  "from abc import ABC, abstractmethod\nclass A(ABC):\n    @abstractmethod\n    def f(self):\n        pass\nA()\n",
			message: "Can't instantiate abstract class A with abstract method f",
		},
		{
			name:    "virtual abc registration",
			source:  "from abc import ABC\nclass A(ABC):\n    pass\nA.register(int)\n",
			message: "ABCMeta.register (virtual subclasses) is not supported",
		},
		{
			name:    "enum value lookup",
			source:  "from enum import Enum\nclass E(Enum):\n    A = 1\nE(1)\n",
			message: "Enum value lookup via Cls(value) is not supported",
		},
		{
			name:    "invalid date",
			source:  "from datetime import date\ndate(2023, 2, 29)\n",
			message: "day is out of range for month",
		},
		{
			name:    "invalid time",
			source:  "from datetime import time\ntime(24, 0)\n",
			message: "hour must be in 0..23",
		},
		{
			name:    "invalid ordinal",
			source:  "from datetime import date\ndate.fromordinal(0)\n",
			message: "ordinal must be >= 1",
		},
		{
			name:    "timezone offset range",
			source:  "from datetime import timezone, timedelta\ntimezone(timedelta(hours=24))\n",
			message: "offset must be a timedelta strictly between",
		},
		{
			name:    "invalid isoformat",
			source:  "from datetime import date\ndate.fromisoformat('not-a-date')\n",
			message: "Invalid isoformat string",
		},
		{
			name:    "invalid timespec",
			source:  "from datetime import time\ntime(1, 2).isoformat(timespec='bogus')\n",
			message: "Unknown timespec value",
		},
		{
			name:    "naive aware comparison",
			source:  "from datetime import datetime, timezone\ndatetime(2024, 1, 1) < datetime(2024, 1, 1, tzinfo=timezone.utc)\n",
			message: "can't compare offset-naive and offset-aware datetimes",
		},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status == 0 {
				t.Fatalf("program succeeded; stdout = %q", run.stdout)
			}
			if !strings.Contains(run.stderr, test.message) {
				t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
			}
		})
	}
}
