"""enumerate, zip and reversed consumed by loops and unpacking.

Scute materialises these as lists while CPython returns iterator or view
objects, so this fixture never prints the objects themselves: their contents
are observed through iteration, unpacking, or list() followed by len and
indexing.
"""

for index, value in enumerate(["a", "b", "c"]):
    print(index, value)

for index, value in enumerate(("x", "y")):
    print(index, value)

for index, value in enumerate(range(3), 10):
    print(index, value)

for index, value in enumerate([], 5):
    print(index, value)
print("empty enumerate done")

for index, value in enumerate("ab", -2):
    print(index, value)

first, second = enumerate(["left", "right"])
print(first)
print(second)

for left, right in zip([1, 2, 3], ["a", "b"]):
    print(left, right)

for a, b, c in zip([1, 2], "xy", (True, False)):
    print(a, b, c)

for first, second in zip([], [1]):
    print(first)
print("empty zip done")

pair = zip([1, 2], [3, 4])
row1, row2 = pair
print(row1)
print(row2)

row1, row2 = zip("ab", [1, 2], (True, False))
print(row1)
print(row2)

for value in reversed([1, 2, 3]):
    print(value)

for value in reversed((4, 5, 6)):
    print(value)

for character in reversed("abc"):
    print(character)

for value in reversed(range(3)):
    print(value)

backwards = list(reversed([10, 20, 30]))
print(len(backwards))
print(backwards[0])
print(backwards[-1])
print(backwards[1:])

xs = [10, 20, 30]
ys = ["ten", "twenty", "thirty"]
for i, (a, b) in enumerate(zip(xs, ys)):
    print(i, a, b)

for i, (letter, number) in enumerate(zip(reversed("abc"), range(3)), 1):
    print(i, letter, number)

for index, value in enumerate(zip([9, 8], [7, 6, 5])):
    print(index, value)
