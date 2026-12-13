"""List comprehensions: simple, filtered and nested."""

print([x for x in range(5)])
print([x * x for x in range(6)])
print([x + 1 for x in [10, 20, 30]])

evens = [x for x in range(10) if x % 2 == 0]
print(evens)

odds = [x for x in range(10) if x % 2 == 1]
print(odds)

words = ["a", "bb", "ccc", "dddd"]
print([len(word) for word in words])
print([word for word in words if len(word) > 2])

print([(x, y) for x in range(3) for y in range(2)])
print([x * 10 + y for x in range(1, 3) for y in range(1, 4)])
print([[y for y in range(2)] for x in range(3)])

print([x for x in range(10) if x > 4 if x < 8])
print([x for x in range(0)])
print([x for x in []])
