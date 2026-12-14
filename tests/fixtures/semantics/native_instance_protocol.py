"""Differential fixture for the P7.31 instance subscription/iteration hooks.

The pure-Python collections classes rely on these protocols, so they are
covered by a CPython comparison as well as native unit tests.
"""


class Bag:
    def __init__(self):
        self._values = {}

    def __getitem__(self, key):
        return self._values.get(key, 0)

    def __setitem__(self, key, value):
        self._values[key] = value

    def __delitem__(self, key):
        if key not in self._values:
            raise KeyError(key)
        del self._values[key]

    def __iter__(self):
        for key in self._values:
            yield key

    def __len__(self):
        return len(self._values)

    def __contains__(self, key):
        return key in self._values


bag = Bag()
bag["a"] = 1
bag["a"] += 2
bag["b"] = 4
print(bag["a"], bag["z"])
print(len(bag), "a" in bag, "z" in bag)
for key in bag:
    print(key)
print(list(bag))
print(sorted(bag))
del bag["a"]
print(len(bag), list(bag))


class Sliced:
    def __getitem__(self, index):
        return "slice-ok"


print(Sliced()[1:2])


class Base:
    def __iter__(self):
        for value in [1, 2]:
            yield value


class Child(Base):
    pass


print(list(Child()))


class Raising:
    def __iter__(self):
        raise ValueError("iter failed")


try:
    for value in Raising():
        print(value)
except ValueError as error:
    print("caught", error)
