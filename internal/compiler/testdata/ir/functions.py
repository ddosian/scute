def outer(seed):
    value = seed

    def inner():
        return value

    return inner


def defaults(a, b=side(), *, c=other()):
    return a


@decorate
@factory(arg())
def decorated():
    pass


lambda_value = lambda x, y=1: x + y


class Base:
    pass


class Child(Base):
    attribute = 1

    def method(self):
        return super().method()


def generic[T](value: T) -> T:
    return value


type Alias[T] = list[T]


def generator():
    yield 1
    return (yield from other)
