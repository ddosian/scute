"""Selective inlining fixture for the native-supported subset.

Small non-raising helpers exercise constant returns, identity parameters,
local slots, `is None` branches with multiple returns, global and local
function definitions, and side-effecting argument evaluation order.
"""


def answer():
    return 42


def identity(value):
    return value


def pick(value):
    if value is None:
        return 10
    return value


def local_identity(value):
    copy = value
    return copy


def outer():
    def inner(value):
        return value

    return inner(5)


def show(value):
    print(value)
    return value


print(answer())
print(identity("inline"))
print(pick(None))
print(pick(7))
print(local_identity("local"))
print(outer())
print(identity(show("first")), identity(show("second")))

# A raising helper must keep its call (and traceback frame); this call is in
# the measured path but the helper itself is never inlined.
def add(a, b):
    return a + b


print(add(2, 3))
