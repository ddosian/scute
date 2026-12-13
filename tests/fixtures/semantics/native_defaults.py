"""Default parameter values for the native backend."""


def with_int(value, extra=7):
    return value + extra


def with_str(value, suffix="!"):
    return value + suffix


def with_float(value, factor=1.5):
    return value * factor


def with_bool(value, flip=False):
    if flip:
        return not value
    return value


def with_none(value, tag=None):
    if tag is None:
        return "untagged"
    return tag


print(with_int(3))
print(with_int(3, 4))
print(with_str("hey"))
print(with_str("hey", "?"))
print(with_float(2.0))
print(with_float(2.0, 2.5))
print(with_bool(True))
print(with_bool(True, True))
print(with_none(1))
print(with_none(1, "tagged"))


def with_list(seq=[1, 2, 3]):
    return (len(seq), seq[0], seq[len(seq) - 1])


print(with_list())
print(with_list([9]))


def with_tuple(pair=(4, 5)):
    return pair[0] + pair[1]


print(with_tuple())
print(with_tuple((1, 2)))


def with_dict(table={"a": 1, "b": 2}):
    return len(table) + table["a"]


print(with_dict())
print(with_dict({"a": 9, "z": 3}))


def bump(seq=[10, 20]):
    seq[0] = seq[0] + 1
    return (seq[0], len(seq))


print(bump())
print(bump())
print(bump())


def remember(key, store={}):
    store[key] = len(store)
    return (len(store), store[key])


print(remember("alpha"))
print(remember("beta"))
print(remember("gamma"))


def countdown(n, step=1, label="done"):
    if n <= 0:
        return label
    print(n)
    return countdown(n - step, step, label)


print(countdown(3))
print(countdown(4, 2))


def factorial(n, acc=1):
    if n <= 1:
        return acc
    return factorial(n - 1, acc * n)


print(factorial(1))
print(factorial(5))
print(factorial(6, 10))


double = lambda value, factor=2: value * factor
print(double(4))
print(double(4, 3))

greet = lambda name, greeting="hello": greeting + " " + name
print(greet("world"))
print(greet("world", "hi"))


limit = 3


def threshold(value, bound=limit * 2):
    return value < bound


print(threshold(50))
limit = 100
print(threshold(50))
print(threshold(50, limit * 2))


base = 10


def captured(value, amount=base):
    return value + amount


print(captured(1))
base = 100
print(captured(1))
print(captured(1, base))


template = [1, 2, 3]


def snapshot(value=template):
    return (len(value), value[1])


print(snapshot())
template = [7, 8, 9, 10]
print(snapshot())
print(snapshot(template))
