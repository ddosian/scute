"""Every Python 3.12 operator spelling appears at least once."""


class Matrix:
    def __matmul__(self, other):
        return self

    def __rmatmul__(self, other):
        return self


def operator_decorator(function):
    return function


@operator_decorator
def operator_zoo(a, b):
    a[...] = a
    a[0:1] = a
    a = +a
    a = -a
    a = ~a
    a = a + b
    a = a - b
    a = a * b
    a = a / b
    a = a // b
    a = a % b
    a = a ** b
    a = a @ b
    a = a << b
    a = a >> b
    a = a & b
    a = a | b
    a = a ^ b
    a = a < b
    a = a > b
    a = a <= b
    a = a >= b
    a = a == b
    a = a != b
    a = a and b
    a = a or b
    a = not a
    a = a in b
    a = a not in b
    a = a is b
    a = a is not b
    a += b
    a -= b
    a *= b
    a /= b
    a //= b
    a %= b
    a **= b
    a @= b
    a <<= b
    a >>= b
    a &= b
    a |= b
    a ^= b
    if (n := 1) and n:
        a = n
    a = (1, 2, 3)
    a = {1, 2, 3}
    a = {"key": 1}
    a = ...
    a = b"bytes"
    a = rb"raw bytes"
    a = f"value={a!r:>4}"

    def arrow(value) -> int:
        return value

    return arrow, a
