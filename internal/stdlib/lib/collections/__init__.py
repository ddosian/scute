# collections -- pinned pure-Python subset for Scute (P7.31).
#
# Supported: Counter, defaultdict, deque, OrderedDict.
#
# The classes are written in pure Python and compiled into every artifact that
# imports this module. They are not CPython's C types and the following
# divergences are deliberate and documented rather than hidden:
#
# * namedtuple is not available: Scute has no dynamic three-argument type()
#   and built-in tuple cannot be subclassed, so a real named tuple class
#   cannot be created. Importing it is an explicit diagnostic.
# * Counter is a standalone class, not a dict subclass. `c[key]`,
#   `c[key] = value`, `del c[key]`, `for key in c`, `len(c)`, `key in c`,
#   Counter arithmetic and the mapping methods below work; `isinstance(c,
#   dict)` is False and `dict(c)` is not supported. keys/values/items return
#   the runtime's dict views, which print as lists.
# * defaultdict is a standalone class, not a dict subclass, with the same
#   subscription/iteration caveat. The first constructor argument is the
#   default factory; it can be None or any callable (for example
#   `defaultdict(lambda: 0)`, since builtins are not first-class values).
# * deque stores its items in a list. Integer indexing, reading a slice (which
#   returns a list, not a deque), integer index assignment and deletion,
#   iteration and the methods below work. Slice deletion is an explicit
#   runtime error. maxlen is a plain writable attribute here; CPython makes it
#   read-only.
# * OrderedDict is a standalone class (not a dict subclass) storing values in
#   an insertion-ordered key list and a dict. keys/values/items return lists
#   rather than view objects, repr is CPython 3.12-shaped (OrderedDict() or
#   OrderedDict({...})), equality with another OrderedDict is order-sensitive
#   and equality with dict-like values is order-insensitive. __reversed__ is
#   available as a method; the runtime's reversed() builtin only accepts
#   sequences, so list(od.__reversed__()) is the supported form. Constructors
#   accept another OrderedDict, dict, Counter, defaultdict, an iterable of
#   key/value pairs or keyword arguments.
# * Counter/defaultdict/deque do not define __repr__ (and user-class repr is
#   historically limited), so printing those objects still uses the runtime's
#   instance repr rules; print their items instead. OrderedDict defines
#   __repr__ explicitly.
#
# Everything else in CPython's collections module is absent and fails
# explicitly.
#
# The package layout mirrors CPython: this __init__.py holds the container
# classes and abc.py holds the collections.abc abstract base classes. The
# relative import below also exercises embedded-package sibling resolution.

from .abc import Hashable as _Hashable


class Counter:
    __hash__ = None

    def __init__(self, *args, **kwds):
        if len(args) > 1:
            raise TypeError("Counter expected at most 1 argument")
        self._counts = {}
        if len(args) == 1:
            self.update(args[0])
        if len(kwds) > 0:
            self.update(kwds)

    def _update_from(self, other):
        if isinstance(other, Counter):
            for key, count in other._counts.items():
                self._counts[key] = self._counts.get(key, 0) + count
        elif isinstance(other, defaultdict):
            for key in other:
                self._counts[key] = self._counts.get(key, 0) + other[key]
        elif isinstance(other, dict):
            for key in other:
                self._counts[key] = self._counts.get(key, 0) + other[key]
        else:
            for item in other:
                self._counts[item] = self._counts.get(item, 0) + 1

    def update(self, *args, **kwds):
        if len(args) > 1:
            raise TypeError("update expected at most 1 argument")
        if len(args) == 1 and args[0] is not None:
            self._update_from(args[0])
        if len(kwds) > 0:
            self._update_from(kwds)

    def _subtract_from(self, other):
        if isinstance(other, Counter):
            for key, count in other._counts.items():
                self._counts[key] = self._counts.get(key, 0) - count
        elif isinstance(other, defaultdict):
            for key in other:
                self._counts[key] = self._counts.get(key, 0) - other[key]
        elif isinstance(other, dict):
            for key in other:
                self._counts[key] = self._counts.get(key, 0) - other[key]
        else:
            for item in other:
                self._counts[item] = self._counts.get(item, 0) - 1

    def subtract(self, *args, **kwds):
        if len(args) > 1:
            raise TypeError("subtract expected at most 1 argument")
        if len(args) == 1 and args[0] is not None:
            self._subtract_from(args[0])
        if len(kwds) > 0:
            self._subtract_from(kwds)

    def elements(self):
        for key, count in self._counts.items():
            index = 0
            while index < count:
                yield key
                index += 1

    def most_common(self, n=None):
        items = []
        for key, count in self._counts.items():
            position = 0
            placed = False
            while position < len(items):
                if count > items[position][1]:
                    items.insert(position, (key, count))
                    placed = True
                    break
                position += 1
            if not placed:
                items.append((key, count))
        if n is None:
            return items
        if not isinstance(n, int):
            raise TypeError("most_common() argument must be an integer or None")
        if n < 0:
            n = 0
        return items[:n]

    def total(self):
        result = 0
        for count in self._counts.values():
            result += count
        return result

    def copy(self):
        result = Counter()
        result._counts = self._counts.copy()
        return result

    def clear(self):
        self._counts.clear()

    def get(self, key, default=None):
        return self._counts.get(key, default)

    def keys(self):
        return self._counts.keys()

    def values(self):
        return self._counts.values()

    def items(self):
        return self._counts.items()

    def __getitem__(self, key):
        return self._counts.get(key, 0)

    def __setitem__(self, key, value):
        self._counts[key] = value

    def __delitem__(self, key):
        if key not in self._counts:
            raise KeyError(key)
        del self._counts[key]

    def __iter__(self):
        for key in self._counts:
            yield key

    def __len__(self):
        return len(self._counts)

    def __contains__(self, key):
        return key in self._counts

    def __eq__(self, other):
        if isinstance(other, Counter):
            return self._counts == other._counts
        if isinstance(other, defaultdict):
            return self._counts == other._data
        if isinstance(other, dict):
            return self._counts == other
        return False

    def __add__(self, other):
        if not isinstance(other, Counter):
            return NotImplemented
        combined = self._counts.copy()
        for key, count in other._counts.items():
            combined[key] = combined.get(key, 0) + count
        result = Counter()
        for key, count in combined.items():
            if count > 0:
                result._counts[key] = count
        return result

    def __sub__(self, other):
        if not isinstance(other, Counter):
            return NotImplemented
        combined = self._counts.copy()
        for key, count in other._counts.items():
            combined[key] = combined.get(key, 0) - count
        result = Counter()
        for key, count in combined.items():
            if count > 0:
                result._counts[key] = count
        return result

    def __and__(self, other):
        if not isinstance(other, Counter):
            return NotImplemented
        result = Counter()
        for key, count in self._counts.items():
            if key in other._counts:
                common = count
                if other._counts[key] < common:
                    common = other._counts[key]
                if common > 0:
                    result._counts[key] = common
        return result

    def __or__(self, other):
        if not isinstance(other, Counter):
            return NotImplemented
        combined = self._counts.copy()
        for key, count in other._counts.items():
            current = combined.get(key, 0)
            if count > current:
                combined[key] = count
        result = Counter()
        for key, count in combined.items():
            if count > 0:
                result._counts[key] = count
        return result

    def _keep_positive(self):
        for key in list(self._counts):
            if self._counts[key] <= 0:
                del self._counts[key]
        return self

    def __iadd__(self, other):
        if not isinstance(other, Counter):
            return NotImplemented
        for key, count in other._counts.items():
            self._counts[key] = self._counts.get(key, 0) + count
        return self._keep_positive()

    def __isub__(self, other):
        if not isinstance(other, Counter):
            return NotImplemented
        for key, count in other._counts.items():
            self._counts[key] = self._counts.get(key, 0) - count
        return self._keep_positive()

    def __iand__(self, other):
        if not isinstance(other, Counter):
            return NotImplemented
        for key in list(self._counts):
            if key not in other._counts:
                del self._counts[key]
            else:
                current = self._counts[key]
                if other._counts[key] < current:
                    current = other._counts[key]
                self._counts[key] = current
        return self._keep_positive()

    def __ior__(self, other):
        if not isinstance(other, Counter):
            return NotImplemented
        for key, count in other._counts.items():
            current = self._counts.get(key, 0)
            if count > current:
                self._counts[key] = count
        return self._keep_positive()


class defaultdict:
    __hash__ = None

    def __init__(self, *args, **kwds):
        if len(args) > 2:
            raise TypeError("defaultdict expected at most 2 arguments")
        factory = None
        initial = None
        have_initial = False
        if len(args) >= 1:
            factory = args[0]
        if len(args) == 2:
            initial = args[1]
            have_initial = True
        self.default_factory = factory
        self._data = {}
        if have_initial:
            self.update(initial)
        if len(kwds) > 0:
            self.update(kwds)

    def _update_from(self, other):
        if isinstance(other, Counter):
            for key, value in other._counts.items():
                self._data[key] = value
        elif isinstance(other, defaultdict):
            for key in other:
                self._data[key] = other[key]
        elif isinstance(other, dict):
            for key in other:
                self._data[key] = other[key]
        else:
            for item in other:
                key, value = item
                self._data[key] = value

    def update(self, *args, **kwds):
        if len(args) > 1:
            raise TypeError("update expected at most 1 argument")
        if len(args) == 1:
            self._update_from(args[0])
        if len(kwds) > 0:
            self._update_from(kwds)

    def __missing__(self, key):
        if self.default_factory is None:
            raise KeyError(key)
        value = self.default_factory()
        self._data[key] = value
        return value

    def __getitem__(self, key):
        if key in self._data:
            return self._data[key]
        return self.__missing__(key)

    def __setitem__(self, key, value):
        self._data[key] = value

    def __delitem__(self, key):
        if key not in self._data:
            raise KeyError(key)
        del self._data[key]

    def __iter__(self):
        for key in self._data:
            yield key

    def __len__(self):
        return len(self._data)

    def __contains__(self, key):
        return key in self._data

    def __eq__(self, other):
        if isinstance(other, defaultdict):
            return self._data == other._data
        if isinstance(other, Counter):
            return self._data == other._counts
        if isinstance(other, dict):
            return self._data == other
        return False

    def get(self, key, default=None):
        return self._data.get(key, default)

    def setdefault(self, key, default=None):
        if key in self._data:
            return self._data[key]
        self._data[key] = default
        return default

    def pop(self, key, *default):
        if len(default) > 1:
            raise TypeError("pop expected at most 2 arguments")
        if key in self._data:
            value = self._data[key]
            del self._data[key]
            return value
        if len(default) == 1:
            return default[0]
        raise KeyError(key)

    def keys(self):
        return self._data.keys()

    def values(self):
        return self._data.values()

    def items(self):
        return self._data.items()

    def copy(self):
        return defaultdict(self.default_factory, self._data.copy())

    def clear(self):
        self._data.clear()


class deque:
    __hash__ = None

    def __init__(self, *args, **kwds):
        if len(args) > 2:
            raise TypeError("deque expected at most 2 arguments")
        have_iterable = False
        iterable = None
        maxlen = None
        if len(args) >= 1:
            iterable = args[0]
            have_iterable = True
        if len(args) == 2:
            maxlen = args[1]
        if "iterable" in kwds:
            if have_iterable:
                raise TypeError("deque got multiple values for argument 'iterable'")
            iterable = kwds["iterable"]
            have_iterable = True
            del kwds["iterable"]
        if "maxlen" in kwds:
            if len(args) == 2:
                raise TypeError("deque got multiple values for argument 'maxlen'")
            maxlen = kwds["maxlen"]
            del kwds["maxlen"]
        if len(kwds) > 0:
            raise TypeError("deque got an unexpected keyword argument")
        if maxlen is not None:
            if not isinstance(maxlen, int):
                raise TypeError("an integer is required")
            if maxlen < 0:
                raise ValueError("maxlen must be non-negative")
        self.maxlen = maxlen
        self._items = []
        if have_iterable:
            self.extend(iterable)

    def _trim_from_left(self):
        if self.maxlen is not None:
            while len(self._items) > self.maxlen:
                self._items.pop(0)

    def _trim_from_right(self):
        if self.maxlen is not None:
            while len(self._items) > self.maxlen:
                self._items.pop()

    def append(self, value):
        self._items.append(value)
        self._trim_from_left()

    def appendleft(self, value):
        self._items.insert(0, value)
        self._trim_from_right()

    def pop(self):
        if len(self._items) == 0:
            raise IndexError("pop from an empty deque")
        return self._items.pop()

    def popleft(self):
        if len(self._items) == 0:
            raise IndexError("pop from an empty deque")
        return self._items.pop(0)

    def extend(self, iterable):
        values = list(iterable)
        for item in values:
            self.append(item)

    def extendleft(self, iterable):
        values = list(iterable)
        for item in values:
            self.appendleft(item)

    def rotate(self, n=1):
        if len(self._items) == 0:
            return
        turns = n % len(self._items)
        index = 0
        while index < turns:
            self._items.insert(0, self._items.pop())
            index += 1

    def remove(self, value):
        index = 0
        while index < len(self._items):
            if self._items[index] == value:
                del self._items[index]
                return
            index += 1
        raise ValueError("deque.remove(x): x not in deque")

    def count(self, value):
        result = 0
        for item in self._items:
            if item == value:
                result += 1
        return result

    def index(self, value, start=0, stop=None):
        length = len(self._items)
        lower = start
        if lower < 0:
            lower += length
            if lower < 0:
                lower = 0
        upper = length
        if stop is not None:
            upper = stop
            if upper < 0:
                upper += length
            if upper > length:
                upper = length
        index = lower
        while index < upper:
            if self._items[index] == value:
                return index
            index += 1
        raise ValueError("deque.index(x): x not in deque")

    def reverse(self):
        self._items.reverse()

    def clear(self):
        self._items.clear()

    def copy(self):
        result = deque(self._items, self.maxlen)
        return result

    def __getitem__(self, index):
        return self._items[index]

    def __setitem__(self, index, value):
        self._items[index] = value

    def __delitem__(self, index):
        del self._items[index]

    def __iter__(self):
        for item in self._items:
            yield item

    def __len__(self):
        return len(self._items)

    def __contains__(self, value):
        return value in self._items

    def __eq__(self, other):
        if isinstance(other, deque):
            return self._items == other._items
        return False


class OrderedDict:
    __hash__ = None

    def __init__(self, *args, **kwds):
        if len(args) > 1:
            raise TypeError("expected at most 1 arguments, got " + str(len(args)))
        self._keys = []
        self._data = {}
        if len(args) == 1:
            self.update(args[0])
        if len(kwds) > 0:
            self.update(kwds)

    def _update_from(self, other):
        if isinstance(other, OrderedDict):
            for key in other._keys:
                self[key] = other._data[key]
        elif isinstance(other, Counter):
            for key, value in other._counts.items():
                self[key] = value
        elif isinstance(other, defaultdict):
            for key, value in other._data.items():
                self[key] = value
        elif isinstance(other, dict):
            for key in other:
                self[key] = other[key]
        else:
            for item in other:
                key, value = item
                self[key] = value

    def update(self, *args, **kwds):
        if len(args) > 1:
            raise TypeError("update expected at most 1 argument, got " + str(len(args)))
        if len(args) == 1:
            self._update_from(args[0])
        if len(kwds) > 0:
            self._update_from(kwds)

    def __getitem__(self, key):
        return self._data[key]

    def __setitem__(self, key, value):
        if key not in self._data:
            self._keys.append(key)
        self._data[key] = value

    def __delitem__(self, key):
        if key not in self._data:
            raise KeyError(key)
        del self._data[key]
        self._keys.remove(key)

    def __contains__(self, key):
        return key in self._data

    def __len__(self):
        return len(self._keys)

    def __iter__(self):
        for key in self._keys:
            yield key

    def __reversed__(self):
        index = len(self._keys) - 1
        while index >= 0:
            yield self._keys[index]
            index -= 1

    def __eq__(self, other):
        if isinstance(other, OrderedDict):
            if len(self._keys) != len(other._keys):
                return False
            index = 0
            while index < len(self._keys):
                key = self._keys[index]
                if key != other._keys[index]:
                    return False
                if self._data[key] != other._data[key]:
                    return False
                index += 1
            return True
        if isinstance(other, Counter):
            if len(self._data) != len(other._counts):
                return False
            for key in self._keys:
                if key not in other._counts or self._data[key] != other._counts[key]:
                    return False
            return True
        if isinstance(other, defaultdict):
            if len(self._data) != len(other._data):
                return False
            for key in self._keys:
                if key not in other._data or self._data[key] != other._data[key]:
                    return False
            return True
        if isinstance(other, dict):
            if len(self._data) != len(other):
                return False
            for key in self._keys:
                if key not in other or self._data[key] != other[key]:
                    return False
            return True
        return False

    def get(self, key, default=None):
        return self._data.get(key, default)

    def setdefault(self, key, default=None):
        if key in self._data:
            return self._data[key]
        self[key] = default
        return default

    def pop(self, key, *default):
        if len(default) > 1:
            raise TypeError("pop expected at most 2 arguments, got " + str(1 + len(default)))
        if key in self._data:
            value = self._data[key]
            del self[key]
            return value
        if len(default) == 1:
            return default[0]
        raise KeyError(key)

    def popitem(self, last=True):
        if len(self._keys) == 0:
            raise KeyError("dictionary is empty")
        if last:
            key = self._keys.pop()
        else:
            key = self._keys.pop(0)
        value = self._data[key]
        del self._data[key]
        return (key, value)

    def move_to_end(self, key, last=True):
        if key not in self._data:
            raise KeyError(key)
        self._keys.remove(key)
        if last:
            self._keys.append(key)
        else:
            self._keys.insert(0, key)

    def keys(self):
        return list(self._keys)

    def values(self):
        result = []
        for key in self._keys:
            result.append(self._data[key])
        return result

    def items(self):
        result = []
        for key in self._keys:
            result.append((key, self._data[key]))
        return result

    def clear(self):
        self._keys.clear()
        self._data.clear()

    def copy(self):
        return OrderedDict(self)

    def __repr__(self):
        if len(self._keys) == 0:
            return "OrderedDict()"
        pieces = []
        for key in self._keys:
            pieces.append(repr(key) + ": " + repr(self._data[key]))
        return "OrderedDict({" + ", ".join(pieces) + "})"
