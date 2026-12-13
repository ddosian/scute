"""Tuple creation, indexing, membership and iteration."""

point = (3, 7)
print(point)
print((1, 2, 3))
print((42,))
print(())

print(point[0])
print(point[1])
print(point[-1])
print(point[-2])

print(len(point))
print(len((1, 2, 3, 4)))
print(len(()))

print(3 in point)
print(99 in point)
print(99 not in point)

pairs = ((1, "one"), (2, "two"), (3, "three"))
print(pairs)
print(pairs[1])
print(pairs[-1])
print(len(pairs))

total = 0
for value in (5, 10, 15):
    total = total + value
print(total)

product = 1
for pair in pairs:
    product = product * pair[0]
print(product)

for item in ():
    print(item)
else:
    print("empty tuple loop finished")

nested = ((1, 2), (3, (4, 5)))
print(nested)
print(nested[1])
print(nested[1][1])
print(nested[1][1][0])
