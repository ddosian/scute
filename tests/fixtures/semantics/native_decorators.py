"""Function decorators: application order, factories, state and call shapes."""


def tag(name):
    def decorate(fn):
        def wrapper(value):
            return name + "(" + fn(value) + ")"

        return wrapper

    return decorate


@tag("outer")
@tag("inner")
def core(value):
    return value


print(core("v"))
print(core("w"))


def add_one(fn):
    def wrapper(value):
        return fn(value) + 1

    return wrapper


@add_one
def double(value):
    return value * 2


print(double(3))
alias = double
print(alias(4))


def scale(factor, offset=0):
    def decorate(fn):
        def wrapper(value):
            return fn(value) * factor + offset

        return wrapper

    return decorate


@scale(3)
def base(value):
    return value + 1


@scale(2, offset=5)
def shifted(value):
    return value - 1


print(base(4))
print(shifted(4))
print(scale(10)(lambda value: value)(2))


def counted(label):
    calls = 0

    def decorate(fn):
        def wrapper(*args, **kwargs):
            nonlocal calls
            calls += 1
            return (label, calls, fn(*args, **kwargs))

        return wrapper

    return decorate


counter = counted("shared")


@counter
def first(value):
    return value + 1


@counter
def second(value):
    return value * 2


print(first(1))
print(second(2))
print(first(3))

fresh = counted("fresh")


@fresh
def third(value):
    return value


print(third(4))
print(third(5))


def inspect(fn):
    def wrapper(*args, **kwargs):
        return (args, kwargs, fn(*args, **kwargs))

    return wrapper


@inspect
def signature(a, b=2, *rest, flag=False, **extra):
    return (a, b, rest, flag, extra)


print(signature(1))
print(signature(1, 3, 4, 5, flag=True, note="x"))
indirect = signature
print(indirect(1, b=9, flag=True))
print(indirect(*[1, 3], **{"flag": True, "note": "y"}))


handlers = [double, alias]
table = {"double": double}
print(handlers[0](5))
print(table["double"](6))


def call(fn, value):
    return fn(value)


def choose():
    return double


print(call(double, 7))
print(choose()(8))


def outer(step):
    @scale(step)
    def inner(value):
        return value + 100

    return inner


print(outer(2)(3))
wrapped_lambda = add_one(lambda value: value * 5)
print(wrapped_lambda(2))


def replacement(value):
    return value - 100


original = double
double = replacement
print(double(9))
print(original(9))
double = original
print(double(10))
