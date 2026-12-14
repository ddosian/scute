"""Basic generators: lazy start, suspension, resumption and single pass."""

print("before definition")


def counter(n):
    i = 0
    while i < n:
        yield i
        i += 1


print("before creation")
gen = counter(4)
print("created")
for value in gen:
    print(value)


def trace():
    print("body start")
    yield "a"
    print("between")
    yield "b"
    print("body end")


lazy = trace()
print("lazy created")
print(next(lazy))
print(next(lazy))
print(next(lazy, "stopped"))
print(next(lazy, "stopped"))


def local_state():
    total = 0
    label = "start"
    yield label
    total += 10
    label = "middle"
    yield (label, total)
    total += 5
    yield (label, total)


for item in local_state():
    print(item)


def mixed(n):
    for i in range(n):
        if i % 2 == 0:
            yield ("even", i)
        else:
            yield ("odd", i)


print(list(mixed(5)))


def parameters(a, b=2, *, scale=1):
    yield a * scale
    yield b * scale
    yield (a + b) * scale


print(list(parameters(3)))
print(list(parameters(3, 4, scale=10)))


def outer(base):
    def inner(step):
        value = base
        for _ in range(3):
            yield value
            value += step

    return inner


make = outer(100)
first = make(1)
second = make(10)
print(next(first), next(second))
print(next(first), next(second))
print(next(first), next(second))

used = counter(3)
print(list(used))
print(list(used))
print([value * value for value in counter(4)])


def stopped():
    yield 1
    yield 2
    return 99


print(list(stopped()))
