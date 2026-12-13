"""Container repr, nesting and multiple-argument print."""

print([])
print(())
print([[]])
print([(), (), ()])
print(([], []))

print([[1, 2], [3, 4]])
print(([1, 2], [3, 4]))
print([(1, 2), (3, 4)])
print(((1, 2), (3, 4)))
print([1, (2, 3), [4, 5]])

print([True, False, None])
print((True, False, None))
print(["a", "b", ""])
print(("x", "y", "z"))

print([1, "two", 3.5, True, None])
print((0, "zero", 0.5, False, None))

print(1, 2)
print([1, 2], (3, 4))
print("value:", [5, 6], "count:", len([5, 6]))
print((), [], None, True, False)
print([[]], [()], ((),))
