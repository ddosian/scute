"""sorted over lists, ranges, dict keys and sets, plus indexing and slicing."""

values = [5, 3, 9, 1, 3]
print(sorted(values))
print(values)

print(sorted([1, 2, 3]))
print(sorted([3, 2, 1]))
print(sorted([2, 2, 1, 1, 3]))
print(sorted([1, 1, 1, 1]))
print(sorted([-1, -5, 0, 7, -3]))
print(sorted([]))

print(sorted([2.5, -1.5, 0.0, 3.25]))
print(sorted([1.0]))
print(sorted([1.0, 1.0, 1.0]))

print(sorted([0.0, -0.0]))
print(sorted([-0.0, 0.0]))

print(sorted(["banana", "apple", "cherry"]))
print(sorted(["b", "a", "c", "a"]))
print(sorted(["already", "sorted"]))
print(sorted(["z", "y", "x"]))

print(sorted(range(6)))
print(sorted(range(5, -1, -2)))
print(sorted(range(3, 3)))
print(sorted(range(10, 0, -3)))

counts = {"pear": 2, "apple": 1, "fig": 3}
print(sorted(counts))
print(sorted({"b": 2, "a": 1, "c": 3}))
print(sorted({}))

print(sorted({4, 2, 9, 1}))
print(sorted({"x", "y", "z"}))
print(sorted(set()))

ordered = sorted([4, 1, 3, 2])
print(ordered)
print(len(ordered))
print(ordered[0])
print(ordered[-1])
print(ordered[:2])
print(ordered[2:])
print(ordered[:])
print(ordered[1:3])
