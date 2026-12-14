"""An exact Rational number class exercising operator overloading.

Implements normalisation, arithmetic with integers and other rationals,
reflected operators, rich comparisons, in-place updates, conversions and a
string form. No floating point is used until the final conversion.
"""


def gcd(a, b):
    a = abs(a)
    b = abs(b)
    while b != 0:
        a, b = b, a % b
    return a


class Rational:
    def __init__(self, numerator, denominator=1):
        if denominator == 0:
            raise ZeroDivisionError("denominator cannot be zero")
        if denominator < 0:
            numerator = -numerator
            denominator = -denominator
        common = gcd(numerator, denominator)
        self.numerator = numerator // common
        self.denominator = denominator // common

    def __repr__(self):
        return f"Rational({self.numerator}, {self.denominator})"

    def __str__(self):
        if self.denominator == 1:
            return str(self.numerator)
        return f"{self.numerator}/{self.denominator}"

    def _coerce(self, other):
        if isinstance(other, Rational):
            return other
        if isinstance(other, int):
            return Rational(other, 1)
        return None

    def __add__(self, other):
        other = self._coerce(other)
        if other is None:
            return NotImplemented
        return Rational(
            self.numerator * other.denominator + other.numerator * self.denominator,
            self.denominator * other.denominator,
        )

    def __radd__(self, other):
        return self + other

    def __sub__(self, other):
        other = self._coerce(other)
        if other is None:
            return NotImplemented
        return Rational(
            self.numerator * other.denominator - other.numerator * self.denominator,
            self.denominator * other.denominator,
        )

    def __rsub__(self, other):
        other = self._coerce(other)
        if other is None:
            return NotImplemented
        return other - self

    def __mul__(self, other):
        other = self._coerce(other)
        if other is None:
            return NotImplemented
        return Rational(
            self.numerator * other.numerator,
            self.denominator * other.denominator,
        )

    def __rmul__(self, other):
        return self * other

    def __truediv__(self, other):
        other = self._coerce(other)
        if other is None:
            return NotImplemented
        return Rational(
            self.numerator * other.denominator,
            self.denominator * other.numerator,
        )

    def __rtruediv__(self, other):
        other = self._coerce(other)
        if other is None:
            return NotImplemented
        return other / self

    def __eq__(self, other):
        other = self._coerce(other)
        if other is None:
            return NotImplemented
        return self.numerator == other.numerator and self.denominator == other.denominator

    def __lt__(self, other):
        other = self._coerce(other)
        if other is None:
            return NotImplemented
        return self.numerator * other.denominator < other.numerator * self.denominator

    def __le__(self, other):
        return self < other or self == other

    def __gt__(self, other):
        other = self._coerce(other)
        if other is None:
            return NotImplemented
        return self.numerator * other.denominator > other.numerator * self.denominator

    def __ge__(self, other):
        return self > other or self == other

    def __bool__(self):
        return self.numerator != 0

    def __int__(self):
        return int(self.numerator / self.denominator)

    def __float__(self):
        return self.numerator / self.denominator


a = Rational(1, 2)
b = Rational(3, 4)
print("a:", a, "b:", b, "repr:", repr(b))
print("add:", a + b, "sub:", b - a, "mul:", a * b, "div:", b / a)
print("int ops:", a + 1, 2 - a, a * 6, 3 / a)
print("normalised:", Rational(6, 8), Rational(-3, 6), Rational(0, 5))
print("comparisons:", a < b, a <= a, b > a, b >= Rational(6, 8), a == Rational(2, 4))
print("bool:", bool(a), bool(Rational(0, 7)))

accumulator = Rational(1, 3)
alias = accumulator
accumulator += Rational(1, 6)
print("accumulator:", accumulator, "alias unchanged:", alias, alias is accumulator)
print("accumulator * 3:", accumulator * 3, "== 3/2:", accumulator * 3 == Rational(3, 2))

total = Rational(0, 1)
for index in range(1, 6):
    total = total + Rational(1, index)
print("harmonic(5):", total, "float:", f"{float(total):.4f}")
print("int conversion:", int(Rational(17, 5)), int(Rational(-17, 5)))

try:
    Rational(1, 0)
except ZeroDivisionError as error:
    print("zero denominator:", error)

try:
    a + "text"
except TypeError:
    print("unsupported operand rejected")
