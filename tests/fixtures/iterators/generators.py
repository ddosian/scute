"""Generators, yield from and StopIteration values."""


def counter(n):
    i = 0
    while i < n:
        yield i
        i += 1


print(list(counter(5)))
print(sum(x * x for x in counter(4)))


def delegating():
    yield "start"
    yield from counter(2)
    return "done"


gen = delegating()
print(next(gen), next(gen), next(gen))
try:
    next(gen)
except StopIteration as exc:
    print("stopped", exc.value)
