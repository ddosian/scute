"""Keyword arguments, defaults and keyword-only parameters for direct calls."""


def describe(a, b, c):
    return a + b + c


print(describe(1, 2, 3))
print(describe(a=1, b=2, c=3))
print(describe(c=30, a=10, b=20))
print(describe(1, 2, c=3))
print(describe(1, b=2, c=30))
print(describe(a=1, b=20, c=300))


def scale(value, factor=2, offset=0):
    return value * factor + offset


print(scale(5))
print(scale(5, 3))
print(scale(5, 3, 1))
print(scale(5, factor=4))
print(scale(5, offset=10))
print(scale(value=5, offset=1))
print(scale(5, offset=2, factor=3))


def grow(base, *, step):
    return base + step


print(grow(10, step=5))
print(grow(base=10, step=5))


def trim(text, *, left=1, right=1):
    return text[left:len(text) - right]


print(trim("abcdef"))
print(trim("abcdef", left=2))
print(trim("abcdef", right=3))
print(trim("abcdef", left=1, right=2))


def combine(a, b=2, *rest, flagged=False, label="x", **extras):
    total = a + b
    for value in rest:
        total += value
    if flagged:
        total += 1
    return (total, label, len(rest), len(extras))


print(combine(1))
print(combine(1, 5))
print(combine(1, 5, 6, 7))
print(combine(1, 5, flagged=True))
print(combine(1, b=3, label="y"))
print(combine(a=4, b=1, extra_one=9, extra_two=8))


def accumulate(start, step=1, *, limit=3):
    total = start
    count = 0
    while count < limit:
        total += step
        count += 1
    return total


index = 0
while index < 3:
    print(accumulate(index))
    print(accumulate(start=index, step=2))
    print(accumulate(index, step=index + 1, limit=2))
    index += 1

for offset in range(1, 4):
    print(accumulate(offset, limit=offset))
    print(accumulate(start=offset, step=offset, limit=1))
