"""Variadic parameters: *args and **kwargs for direct calls."""


def count_args(*args):
    return len(args)


print(count_args())
print(count_args(1))
print(count_args(1, 2, 3, 4))


def total(*args):
    running = 0
    for value in args:
        running += value
    return running


print(total())
print(total(7))
print(total(1, 2, 3, 4, 5))


def show_args(label, *args):
    print(label, len(args))
    if args:
        print(args[0])
        print(args[len(args) - 1])
    print(args)


show_args("empty")
show_args("one", 10)
show_args("many", 1, 2, 3)


def describe_kwargs(**kwargs):
    print(len(kwargs))
    for key in kwargs:
        print(key, kwargs[key])


describe_kwargs()
describe_kwargs(alpha=1)
describe_kwargs(zeta=26, alpha=1, mike=13)


def pick(**kwargs):
    if "target" in kwargs:
        return kwargs["target"]
    return "missing"


print(pick())
print(pick(target="found", other=0))
print(pick(other=1))


def mixed(a, *rest, **kwargs):
    print(a)
    print(rest)
    print(len(kwargs))
    for key in kwargs:
        print(key, kwargs[key])


mixed(1)
mixed(1, 2, 3)
mixed(1, 2, 3, color="red")
mixed(1, color="blue", size=4)


def labelled(a, *rest, tag="none", **kwargs):
    print(a, rest, tag, len(kwargs))


labelled(1)
labelled(1, 2, 3)
labelled(1, 2, tag="t", extra=9)


def pack(*args, **kwargs):
    return (args, kwargs, len(args) + len(kwargs))


print(pack())
print(pack(1, 2, 3))
print(pack(1, first=10, second=20))


def collect(*args, **kwargs):
    built = {}
    for key in kwargs:
        built[key] = kwargs[key]
    for value in args:
        built[len(built)] = value
    return built


print(collect())
print(collect(10, 20, 30))
print(collect(10, name="ten"))
