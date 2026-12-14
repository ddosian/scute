"""Cells, closures and nonlocal bindings."""


def outer():
    value = 2

    def inner(x):
        return x + value

    return inner


print(outer()(3))


def counter():
    count = 0

    def bump():
        nonlocal count
        count += 1
        return count

    return bump


bump = counter()
print(bump(), bump(), bump())

# Closures bind names late, not at definition time.
funcs = [lambda: i for i in range(3)]
print([f() for f in funcs])


def level1():
    a = 1

    def level2():
        b = 2

        def level3():
            return a + b

        return level3

    return level2()


print(level1()())


def changed():
    name = "outer"

    def inner():
        return name

    name = "changed"
    return inner


print(changed()())


def accumulator():
    values = []

    def push(value):
        values.append(value)
        return len(values)

    return push


push = accumulator()
print(push(10), push(20), push(30))
