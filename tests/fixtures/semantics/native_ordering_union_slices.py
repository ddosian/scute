"""Sequence ordering, dictionary union, slice assignment and range slicing."""

print([1, 2] < [1, 3])
print([1, 2] < [1, 2, 0])
print((1, 2) < (2,))
print((1, (2, 3)) < (1, (2, 4)))
print(sorted([[2], [1, 5], [1]]))

a = {"x": 1, "y": 2}
b = {"y": 20, "z": 30}
print(a | b)
print(b | a)
print(a)
a |= {"x": 100, "w": 4}
print(a)
print(list((a | b).keys()))

items = [0, 1, 2, 3, 4, 5]
items[1:3] = [10, 11, 12]
print(items)
items[2:2] = [99]
print(items)
items[-2:] = []
print(items)
spread = [0, 1, 2, 3, 4]
spread[::2] = [10, 20, 30]
print(spread)
reverse = [1, 2, 3, 4, 5]
reverse[::-1] = [10, 20, 30, 40, 50]
print(reverse)
alias = [1, 2, 3]
other = alias
alias[0:1] = [9, 8]
print(other)

self_rev = [1, 2, 3]
self_rev[::-1] = self_rev
print(self_rev)
self_copy = [4, 5, 6]
self_copy[:] = self_copy
print(self_copy)
mapped = [0, 0, 0]
mapped[:] = {1: "x", 2: "y"}
print(mapped)
recursive = [1]
recursive.append(recursive)
print(recursive == recursive)
print(recursive in [recursive])
print([recursive] == [recursive])

print(range(10)[2:5])
print(range(10)[::-1])
print(range(0, 10, 2)[1:3])
print(list(range(20)[3:17:4]))
