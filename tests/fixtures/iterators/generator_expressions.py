"""Generator expressions: lazy creation, filters, nesting and closures."""

print(list(x * x for x in [1, 2, 3]))
print(sum(x * x for x in [1, 2, 3]))
print(next(x + 10 for x in [1, 2, 3]))

# Single pass: consuming twice yields nothing the second time.
gen = (x for x in [1, 2, 3])
print(list(gen))
print(list(gen))

# Nested clauses, filters and tuple unpacking.
rows = [(1, (2, 3)), (4, (5, 6))]
print(list(a + b + c for a, (b, c) in rows if a > 0))
print(list((i, j) for i in range(3) for j in range(3) if i < j))

# The loop variable stays scoped to the expression.
outer = "kept"
print(list(outer for outer in range(2)))
print(outer)


def scaled(limit):
    factor = 2
    gen = (factor * value for value in range(limit))
    factor = 10
    return list(gen)


print(scaled(4))


def from_generator():
    for value in (item * 2 for item in range(3)):
        yield value


print(list(from_generator()))


def nested():
    return list(sum(value for value in range(limit)) for limit in range(4))


print(nested())

# A partially consumed generator expression keeps its position.
stream = (value for value in range(6) if value % 2 == 0)
print(next(stream))
for value in stream:
    if value == 4:
        break
print(list(stream))
