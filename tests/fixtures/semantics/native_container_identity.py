"""Type identity of a dict or set that grew after creation.

Growing a dict or set leaves a superseded record at the old address, so every
identity path (type(), isinstance(), class patterns, __name__) must resolve to
the live object exactly as CPython's stable object identity does.
"""

empty = {}
empty["a"] = 1
print(type(empty).__name__, isinstance(empty, dict), type(empty) is dict)

literal = {"x": 1}
literal["y"] = 2
print(type(literal).__name__, isinstance(literal, dict), literal)

grown = {}
i = 0
while i < 8:
    grown[i] = i * i
    i += 1
print(type(grown).__name__, isinstance(grown, dict), len(grown), grown[7])

items = set()
items.add("a")
print(type(items).__name__, isinstance(items, set), items)

grown_set = set()
j = 0
while j < 8:
    grown_set.add(j)
    j += 1
print(type(grown_set).__name__, isinstance(grown_set, set), sorted(grown_set))

print(isinstance(empty, (list, set)), isinstance(empty, (list, dict)))
print(type(empty).__qualname__)

nested = {"mapping": empty, "entries": [items], "pair": (items, empty)}
print(type(nested["mapping"]).__name__, type(nested["entries"][0]).__name__)
print(type(nested["pair"][0]).__name__, type(nested["pair"][1]).__name__)


def add_key(mapping):
    mapping["b"] = 2
    return mapping


alias = empty
returned = add_key(empty)
print(alias is empty, alias is returned, len(alias), type(alias).__name__)
print(sorted(alias.keys()), alias.get("b"), "a" in alias)

match empty:
    case dict():
        print("mapping pattern", type(empty).__name__)
    case _:
        print("no match")
