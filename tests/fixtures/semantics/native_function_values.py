"""First-class function values and indirect positional calls."""


def increment(x):
    return x + 1


alias = increment
print(alias(2))


def apply(fn, value):
    return fn(value)


print(apply(increment, 3))


def make():
    return increment


print(make()(4))


def deco(fn):
    return fn


@deco
def doubled(x):
    return x * 2


print(doubled(5))


def local_alias(x):
    chosen = increment
    return chosen(x)


print(local_alias(10))


def no_args():
    return 42


callable_value = no_args
print(callable_value())


def with_defaults(a, b=2, c=3):
    return a + b + c


defaults_alias = with_defaults
print(defaults_alias(1))
print(defaults_alias(1, 10))
print(with_defaults(1))


def keyword_target(a, *, b=2, **rest):
    return (a, b, rest)


keyword_alias = keyword_target
print(keyword_alias(1))
print(keyword_alias(1, b=3, extra=4))
print(keyword_alias(*[1], **{"b": 5}))


def varargs_target(a, *args, **kwargs):
    return (a, args, kwargs)


print(varargs_target(1, 2, 3, x=4))
