"""Lazy generators with `yield` and the iterator protocol."""


def countdown(start):
    number = start
    while number > 0:
        yield number
        number -= 1


def evens(limit):
    for number in range(limit):
        if number % 2 == 0:
            yield number


print(next(countdown(3)))

for value in countdown(3):
    print(value)

stream = evens(10)
print(next(stream))
print(next(stream))
print(next(stream))
for value in stream:
    print(value)

# Generators are single-pass: a second loop over an exhausted generator is empty.
exhausted = countdown(2)
for value in exhausted:
    print("first pass", value)
for value in exhausted:
    print("second pass", value)
print("done")
