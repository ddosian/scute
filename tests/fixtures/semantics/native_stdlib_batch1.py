"""Differential fixture for the P7.31 pure-Python standard-library batch.

Covers the documented surface of functools, itertools and collections. The
modules are embedded in the compiler, so no sibling files are required.
"""

from functools import partial, reduce, wraps

import itertools
from itertools import chain, count, islice, repeat, zip_longest

from collections import Counter, defaultdict, deque


def add(a, b, c=0):
    return a + b + c


print(reduce(lambda a, b: a + b, [1, 2, 3, 4]))
print(reduce(lambda a, b: a * b, [2, 3, 4], 10))

bound = partial(add, 1, c=5)
print(bound(2))
print(bound(b=3))


def doubled(function):
    @wraps(function)
    def wrapper(*args, **keywords):
        return function(*args, **keywords) * 2

    return wrapper


@doubled
def triple(value):
    return value * 3


print(triple(4))
print(triple(-2))

counting = count(5, 2)
print(next(counting), next(counting), next(counting))
print(list(islice(count(), 5)))
print(list(islice(range(10), 2, 8, 2)))
print(list(islice(range(10), 1, None, 3)))
print(list(repeat("x", 3)))
print(list(repeat("y", 0)))
print(list(repeat("z", -2)))
print(list(chain([1, 2], (3, 4), "ab")))
print(list(zip_longest([1, 2, 3], ["a"], fillvalue="-")))
print(list(zip_longest([], [1], [2, 3])))
print(list(itertools.islice(itertools.chain(range(3), range(3)), 4)))

counts = Counter("abracadabra")
print(sorted(counts.items()))
print(counts["a"], counts["z"])
print(counts.most_common(3))
print(counts.most_common())
print(counts.total())
print(len(counts), "a" in counts, "z" in counts)
print(list(counts))
print(list(counts.elements()))
counts["z"] += 1
print(counts["z"])
print(sorted((counts + Counter("zz")).items()))
print(sorted((counts - Counter("aa")).items()))
print(sorted((counts & Counter("aabb")).items()))
print(sorted((counts | Counter("zzz")).items()))
print(counts == Counter("abracadabraz"))

alias = Counter("aba")
same = alias
alias += Counter("bc")
print(sorted(alias.items()), sorted(same.items()))
alias -= Counter("a")
print(sorted(alias.items()), sorted(same.items()))
alias &= Counter("bc")
print(sorted(alias.items()))
alias |= Counter("bcd")
print(sorted(alias.items()))

keywords = Counter()
keywords.update(None)
keywords.update(a=2, b=1)
keywords.update({"a": 1})
print(sorted(keywords.items()))
keywords.subtract(b=2)
print(sorted(keywords.items()))

defaults = defaultdict(lambda: [])
defaults["x"].append(1)
defaults["x"].append(2)
print(defaults["x"], defaults["y"], len(defaults), "x" in defaults, "y" in defaults)
defaults["n"] = 5
print(defaults["n"], defaults.get("missing"), defaults.get("missing", 9))
print(sorted(defaults))
defaults.update({"q": 7})
print(defaults["q"])
print(defaults.setdefault("n", 0), defaults.setdefault("w", 3), defaults["w"])
print(defaults.pop("n"), defaults.pop("nope", 11))
print(sorted(defaults.items()))
print(sorted(defaults.copy().items()))
print(Counter("a") == defaultdict(None, {"a": 1}))
print(defaultdict(None, {"a": 1}) == Counter("a"))
sparse = defaultdict(lambda: 0)
sparse.update()
sparse.update(a=1)
print(sorted(sparse.items()))

items = deque([1, 2, 3])
items.append(4)
items.appendleft(0)
print(list(items), len(items), items[0], items[-1])
print(items.pop(), items.popleft(), list(items))
items.extend([5, 6])
items.extendleft([8, 9])
print(list(items))
items.rotate(2)
print(list(items))
items.rotate(-1)
print(list(items))
print(items.count(2), items.index(5))
items.remove(5)
print(list(items))
items.reverse()
print(list(items))
print(items == deque([3, 2, 1, 8, 9, 6]))

small = deque([1, 2, 3, 4], 2)
print(list(small), small.maxlen)
small.append(5)
print(list(small))
small.appendleft(0)
print(list(small))
print(deque([1, 2], maxlen=1).maxlen)
print(list(deque(range(5))))

looped = deque([1, 2])
looped.extend(looped)
print(list(looped))
looped.extendleft(looped)
print(list(looped))
