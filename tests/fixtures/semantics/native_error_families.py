"""Catchable error families (P7.13b)."""


def report(label, operation):
    try:
        operation()
    except BaseException as exc:
        print(label, type(exc).__name__)


report("division", lambda: 7 // 0)
report("modulo", lambda: 7 % 0)
report("index", lambda: [1, 2][9])
report("key", lambda: {"a": 1}["b"])
report("attribute", lambda: (1).missing)
numbers = [5]
report("call", lambda: numbers[0]())
report("arithmetic", lambda: "a" + 1)
report("compare", lambda: 1 < "a")
report("next", lambda: next(5))


def unpack_exact():
    a, b = [1, 2, 3]


def iterate_int():
    for item in 5:
        print(item)


report("unpack", unpack_exact)
report("iterate", iterate_int)

try:
    raise ValueError("raised")
except ValueError:
    print("caught", ValueError.__name__)
