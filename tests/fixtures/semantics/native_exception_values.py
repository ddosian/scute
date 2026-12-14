"""Exception values, args and matching (P7.12)."""


def show(operation):
    try:
        operation()
    except BaseException as exc:
        print(type(exc).__name__)


show(lambda: 1 / 0)
show(lambda: [][0])
show(lambda: {}["missing"])
show(lambda: (1, 2)[5])
show(lambda: (1).missing)


def unpack_exact():
    a, b = [1, 2, 3]


show(unpack_exact)

try:
    raise ValueError("first", "second")
except ValueError as exc:
    print(exc.args, str(exc))

try:
    raise KeyError("key")
except LookupError as exc:
    print(type(exc).__name__, exc.args, str(exc))

try:
    raise RuntimeError("outer") from ValueError("inner")
except RuntimeError as exc:
    print(type(exc).__name__, type(exc.__cause__).__name__, str(exc))

print(issubclass(ValueError, Exception), issubclass(ValueError, LookupError))
