import os


counter = 0


def outer(seed):
    value = seed

    def middle():
        def inner():
            return value + seed

        return inner

    return middle


def uses_globals():
    global counter
    counter += 1
    return counter


def shadow(value):
    def nested():
        nonlocal value
        value += 1
        return value

    return nested


class Base:
    pass


class Child(Base):
    label = "child"

    def method(self):
        return __class__, super().method()


class Generic[T: Base]:
    item: T

    def get(self) -> T:
        return self.item


def comprehensions(xs):
    squares = [x * x for x in xs if x]
    pairs = {k: v for k, v in xs if (flag := k)}
    nested = [[y for y in x] for x in xs]
    first = [x for x in xs]
    return squares, pairs, nested, first


def captures():
    return [total := item for item in range(3)]


def matched(value):
    match value:
        case [first, *rest] if first:
            return first, rest
        case {"key": item, **remaining}:
            return item, remaining
        case _:
            return None


type Alias[T] = list[T] | None
