"""Set literals, membership and operators for the native backend.

Sets iterate in hash order under CPython, so this fixture never prints a set
with more than one element and never depends on iteration order.
"""

empty = set()
print(empty)
print(len(empty))

if empty:
    print("empty set is truthy")
else:
    print("empty set is falsy")

one = {7}
print(one)
print(len(one))
print(7 in one)
print(8 in one)
print(8 not in one)
print(7 not in one)

if one:
    print("non-empty set is truthy")
else:
    print("non-empty set is falsy")

word = {"solo"}
print(word)
print("solo" in word)
print("duo" not in word)

print({7} == {7})
print({7} == {8})
print({7} != {8})
print(set() == set())
print(set() == {7})

union = {1} | {2}
print(len(union))
print(1 in union)
print(2 in union)
print(3 in union)

overlap = {1, 2, 3} & {2, 3, 4}
print(len(overlap))
print(2 in overlap)
print(4 in overlap)

remaining = {1, 2, 3} - {2}
print(len(remaining))
print(1 in remaining)
print(2 in remaining)
print(3 in remaining)

print(len({1, 2} - {1, 2}))
print(len({1} & {2}))

built = set([1, 2, 3])
print(len(built))
print(1 in built)
print(2 in built)
print(3 in built)
print(4 in built)

letters = set("abc")
print(len(letters))
print("a" in letters)
print("c" in letters)
print("d" not in letters)

names = {"ada", "grace", "alan"}
print(len(names))
print("ada" in names)
print("alan" in names)
print("bob" in names)
print("bob" not in names)
