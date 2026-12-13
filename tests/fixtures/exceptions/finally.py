"""Exception chaining, finally and return interaction."""


def f():
    try:
        return "try"
    finally:
        print("finally runs even on return")


print(f())


def g():
    try:
        raise ValueError("inner")
    except ValueError as exc:
        raise RuntimeError("outer") from exc


try:
    g()
except RuntimeError as exc:
    print(type(exc).__name__, exc)
    print(type(exc.__cause__).__name__, exc.__cause__)

try:
    try:
        raise KeyError("k")
    finally:
        print("cleanup runs before unwinding")
except KeyError as exc:
    print("caught", exc)


def swallow():
    try:
        raise ValueError("boom")
    except ValueError:
        return "handled"
    finally:
        print("after return")


print(swallow())
