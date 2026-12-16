# collections.abc -- pinned pure-Python subset for Scute (P11.03).
#
# Supported names: Awaitable, Coroutine, AsyncIterable, AsyncIterator,
# AsyncGenerator, Hashable, Iterable, Iterator, Generator, Reversible, Sized,
# Container, Callable, Collection, Set, MutableSet, Mapping, MutableMapping,
# MappingView, KeysView, ItemsView, ValuesView, Sequence, MutableSequence,
# ByteString and Reversible.
#
# The classes form the CPython inheritance hierarchy and implement the pure
# Python mixin methods that can be expressed in Scute's subset: Mapping get,
# keys/values/items and containment; Sequence containment, indexing helpers,
# count and reversed; Set comparisons and union/intersection/difference/
# symmetric-difference operators; MutableSet add/discard/clear/pop/remove and
# in-place set operators; MutableMapping update/setdefault/pop/popitem/clear;
# and Iterator.__iter__. Concrete subclasses provide the abstract protocol
# methods (__iter__, __next__, __getitem__, __len__, __setitem__, __delitem__,
# __contains__, __add__, etc.).
#
# Divergences from CPython 3.12, all forced by the current language subset:
#
# * isinstance/issubclass only follow the real MRO. CPython's structural
#   __subclasshook__ checks (for example isinstance([], Iterable)) and virtual
#   registrations are not invoked by Scute's runtime.
# * KeysView/ItemsView/ValuesView and Mapping.keys/values/items return view
#   objects that implement __len__, __iter__ and __contains__. Scute's built-in
#   container repr prints them by class rather than CPython's dict_keys(...)
#   spelling, and set mixin operations return the concrete subclass when it can
#   be constructed from an iterable.
# * Set and MutableSet are standalone ABCs, not backed by the built-in set;
#   their mixin methods use iteration and membership rather than hashing.
# * ByteString is a marker class; Scute's bytes/bytearray support is provided
#   by the runtime's built-in types, not as Sequence subclasses here.
# * Scute's list()/for/next() consume only the runtime's internal iterator and
#   generator values, not user classes that only define __next__. Iterator's
#   __iter__ mixin returns self as in CPython, but call __next__ directly or
#   override __iter__ with a generator to use a subclass with list()/for.
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError. There is no host-stdlib fallback.

from abc import ABCMeta, abstractmethod

__all__ = [
    "Awaitable", "Coroutine", "AsyncIterable", "AsyncIterator",
    "AsyncGenerator", "Hashable", "Iterable", "Iterator", "Generator",
    "Reversible", "Sized", "Container", "Callable", "Collection", "Set",
    "MutableSet", "Mapping", "MutableMapping", "MappingView", "KeysView",
    "ItemsView", "ValuesView", "Sequence", "MutableSequence", "ByteString",
]


class Awaitable(metaclass=ABCMeta):
    @abstractmethod
    def __await__(self):
        raise NotImplementedError


class Coroutine(Awaitable):
    @abstractmethod
    def send(self, value):
        raise NotImplementedError

    @abstractmethod
    def throw(self, typ, val=None, tb=None):
        raise NotImplementedError

    @abstractmethod
    def close(self):
        raise NotImplementedError


class AsyncIterable(metaclass=ABCMeta):
    @abstractmethod
    def __aiter__(self):
        raise NotImplementedError


class AsyncIterator(AsyncIterable):
    @abstractmethod
    async def __anext__(self):
        raise NotImplementedError

    def __aiter__(self):
        return self


class AsyncGenerator(AsyncIterator):
    @abstractmethod
    async def asend(self, value):
        raise NotImplementedError

    @abstractmethod
    async def athrow(self, typ, val=None, tb=None):
        raise NotImplementedError

    @abstractmethod
    async def aclose(self):
        raise NotImplementedError


class Hashable(metaclass=ABCMeta):
    @abstractmethod
    def __hash__(self):
        raise NotImplementedError


class Iterable(metaclass=ABCMeta):
    @abstractmethod
    def __iter__(self):
        raise NotImplementedError


class Iterator(Iterable):
    @abstractmethod
    def __next__(self):
        raise NotImplementedError

    def __iter__(self):
        return self


class Generator(Iterator):
    @abstractmethod
    def send(self, value):
        raise NotImplementedError

    @abstractmethod
    def throw(self, typ, val=None, tb=None):
        raise NotImplementedError

    @abstractmethod
    def close(self):
        raise NotImplementedError


class Reversible(Iterable):
    @abstractmethod
    def __reversed__(self):
        raise NotImplementedError


class Sized(metaclass=ABCMeta):
    @abstractmethod
    def __len__(self):
        raise NotImplementedError


class Container(metaclass=ABCMeta):
    @abstractmethod
    def __contains__(self, x):
        raise NotImplementedError


class Callable(metaclass=ABCMeta):
    @abstractmethod
    def __call__(self, *args, **kwargs):
        raise NotImplementedError


class Collection(Sized, Iterable, Container):
    pass


class Set(Collection):
    def isdisjoint(self, other):
        for value in self:
            if value in other:
                return False
        return True

    def _from_iterable(self, it):
        return type(self)(it)

    def __le__(self, other):
        if not isinstance(other, Set):
            return NotImplemented
        if len(self) > len(other):
            return False
        for value in self:
            if value not in other:
                return False
        return True

    def __lt__(self, other):
        if not isinstance(other, Set):
            return NotImplemented
        if len(self) >= len(other):
            return False
        for value in self:
            if value not in other:
                return False
        return True

    def __gt__(self, other):
        if not isinstance(other, Set):
            return NotImplemented
        return other.__lt__(self)

    def __ge__(self, other):
        if not isinstance(other, Set):
            return NotImplemented
        return other.__le__(self)

    def __eq__(self, other):
        if not isinstance(other, Set):
            return NotImplemented
        if len(self) != len(other):
            return False
        for value in self:
            if value not in other:
                return False
        return True

    def __and__(self, other):
        if not isinstance(other, Iterable):
            return NotImplemented
        result = []
        for value in self:
            if value in other:
                result.append(value)
        return self._from_iterable(result)

    def __rand__(self, other):
        if not isinstance(other, Iterable):
            return NotImplemented
        result = []
        for value in other:
            if value in self:
                result.append(value)
        return self._from_iterable(result)

    def __or__(self, other):
        if not isinstance(other, Iterable):
            return NotImplemented
        result = []
        for value in self:
            result.append(value)
        for value in other:
            if value not in result:
                result.append(value)
        return self._from_iterable(result)

    def __ror__(self, other):
        if not isinstance(other, Iterable):
            return NotImplemented
        result = []
        for value in other:
            result.append(value)
        for value in self:
            if value not in result:
                result.append(value)
        return self._from_iterable(result)

    def __sub__(self, other):
        if not isinstance(other, Iterable):
            return NotImplemented
        result = []
        for value in self:
            if value not in other:
                result.append(value)
        return self._from_iterable(result)

    def __rsub__(self, other):
        if not isinstance(other, Iterable):
            return NotImplemented
        result = []
        for value in other:
            if value not in self:
                result.append(value)
        return self._from_iterable(result)

    def __xor__(self, other):
        if not isinstance(other, Iterable):
            return NotImplemented
        result = []
        for value in self:
            if value not in other:
                result.append(value)
        for value in other:
            if value not in self:
                result.append(value)
        return self._from_iterable(result)

    def __rxor__(self, other):
        if not isinstance(other, Iterable):
            return NotImplemented
        return self.__xor__(other)


class MutableSet(Set):
    @abstractmethod
    def add(self, value):
        raise NotImplementedError

    @abstractmethod
    def discard(self, value):
        raise NotImplementedError

    def remove(self, value):
        if value not in self:
            raise KeyError(value)
        self.discard(value)

    def pop(self):
        for value in self:
            self.discard(value)
            return value
        raise KeyError("pop from an empty set")

    def clear(self):
        for value in list(self):
            self.discard(value)

    def __ior__(self, other):
        if not isinstance(other, Iterable):
            return NotImplemented
        for value in other:
            self.add(value)
        return self

    def __iand__(self, other):
        if not isinstance(other, Iterable):
            return NotImplemented
        for value in list(self):
            if value not in other:
                self.discard(value)
        return self

    def __isub__(self, other):
        if not isinstance(other, Iterable):
            return NotImplemented
        for value in other:
            self.discard(value)
        return self

    def __ixor__(self, other):
        if not isinstance(other, Iterable):
            return NotImplemented
        pending = []
        for value in other:
            if value in self:
                self.discard(value)
            else:
                pending.append(value)
        for value in pending:
            self.add(value)
        return self


class Mapping(Collection):
    @abstractmethod
    def __getitem__(self, key):
        raise NotImplementedError

    def get(self, key, default=None):
        try:
            return self[key]
        except KeyError:
            return default

    def __contains__(self, key):
        try:
            self[key]
        except KeyError:
            return False
        return True

    def keys(self):
        return KeysView(self)

    def items(self):
        return ItemsView(self)

    def values(self):
        return ValuesView(self)

    def __eq__(self, other):
        if not isinstance(other, Mapping):
            return NotImplemented
        if len(self) != len(other):
            return False
        for key in self:
            if key not in other:
                return False
            if self[key] != other[key]:
                return False
        return True

    def __ne__(self, other):
        result = self.__eq__(other)
        if result is NotImplemented:
            return result
        return not result


class _Missing:
    pass


_MISSING = _Missing()


class MutableMapping(Mapping):
    @abstractmethod
    def __setitem__(self, key, value):
        raise NotImplementedError

    @abstractmethod
    def __delitem__(self, key):
        raise NotImplementedError

    def pop(self, key, default=_MISSING):
        try:
            value = self[key]
        except KeyError:
            if default is _MISSING:
                raise KeyError(key)
            return default
        del self[key]
        return value

    def popitem(self):
        for key in self:
            value = self[key]
            del self[key]
            return (key, value)
        raise KeyError("popitem(): dictionary is empty")

    def clear(self):
        for key in list(self):
            del self[key]

    def update(self, *args, **kwargs):
        if len(args) > 1:
            raise TypeError("update expected at most 1 argument, got " + str(len(args)))
        if len(args) == 1:
            other = args[0]
            if isinstance(other, Mapping) or isinstance(other, dict):
                for key in other:
                    self[key] = other[key]
            else:
                for pair in other:
                    key, value = pair
                    self[key] = value
        for key in kwargs:
            self[key] = kwargs[key]

    def setdefault(self, key, default=None):
        if key in self:
            return self[key]
        self[key] = default
        return default


class MappingView(Sized):
    def __init__(self, mapping):
        if not isinstance(mapping, Mapping) and not isinstance(mapping, dict):
            raise TypeError("argument must be a mapping")
        self._mapping = mapping

    def __len__(self):
        return len(self._mapping)


class KeysView(MappingView, Set):
    def __contains__(self, key):
        return key in self._mapping

    def __iter__(self):
        for key in self._mapping:
            yield key


class ItemsView(MappingView, Set):
    def __contains__(self, item):
        if not isinstance(item, tuple):
            return False
        if len(item) != 2:
            return False
        key, value = item
        try:
            actual = self._mapping[key]
        except KeyError:
            return False
        return actual == value

    def __iter__(self):
        for key in self._mapping:
            yield (key, self._mapping[key])


class ValuesView(MappingView, Collection):
    def __contains__(self, value):
        for item in self:
            if item == value:
                return True
        return False

    def __iter__(self):
        for key in self._mapping:
            yield self._mapping[key]


class Sequence(Reversible, Collection):
    @abstractmethod
    def __getitem__(self, index):
        raise NotImplementedError

    def __iter__(self):
        index = 0
        while index < len(self):
            yield self[index]
            index += 1

    def __reversed__(self):
        index = len(self) - 1
        while index >= 0:
            yield self[index]
            index -= 1

    def __contains__(self, value):
        for item in self:
            if item == value:
                return True
        return False

    def index(self, value, start=0, stop=None):
        length = len(self)
        if start < 0:
            start += length
            if start < 0:
                start = 0
        if stop is None:
            stop = length
        elif stop < 0:
            stop += length
            if stop > length:
                stop = length
        if stop is None:
            stop = length
        index = start
        while index < stop:
            if self[index] == value:
                return index
            index += 1
        raise ValueError("value is not in sequence")

    def count(self, value):
        result = 0
        for item in self:
            if item == value:
                result += 1
        return result


class MutableSequence(Sequence):
    @abstractmethod
    def __setitem__(self, index, value):
        raise NotImplementedError

    @abstractmethod
    def __delitem__(self, index):
        raise NotImplementedError

    @abstractmethod
    def insert(self, index, value):
        raise NotImplementedError

    def append(self, value):
        self.insert(len(self), value)

    def reverse(self):
        items = list(self)
        index = 0
        while index < len(self):
            self[index] = items[len(self) - index - 1]
            index += 1

    def extend(self, values):
        for value in values:
            self.append(value)

    def pop(self, index=-1):
        value = self[index]
        del self[index]
        return value

    def remove(self, value):
        index = self.index(value)
        del self[index]

    def clear(self):
        while len(self) > 0:
            del self[0]

    def __iadd__(self, values):
        self.extend(values)
        return self


class ByteString(Sequence):
    pass
