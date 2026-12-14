# Operator overloading for user-defined classes: rich comparisons, binary and
# reflected dunders, NotImplemented fallback, in-place hooks, and the
# conversion/truth/len/hash hooks.

# --- rich comparisons -------------------------------------------------------
class Vec:
    def __init__(self, x):
        self.x = x

    def __eq__(self, other):
        return self.x == other.x

    def __ne__(self, other):
        return self.x != other.x

    def __lt__(self, other):
        return self.x < other.x

    def __le__(self, other):
        return self.x <= other.x

    def __gt__(self, other):
        return self.x > other.x

    def __ge__(self, other):
        return self.x >= other.x


a = Vec(1)
b = Vec(2)
print(a == a, a == b, a != b)
print(a < b, a <= a, b > a, b >= b)
print(a != a, b <= a, b >= a)

# --- reflected comparisons and NotImplemented -------------------------------
log = []


class Left:
    def __lt__(self, other):
        log.append("left.lt")
        return NotImplemented

    def __ge__(self, other):
        log.append("left.ge")
        return True


class Right:
    def __gt__(self, other):
        log.append("right.gt")
        return True


print(Left() < Right(), log)
log.clear()
print(Left() >= Right(), log)

# --- binary and reflected dunders -------------------------------------------
class Num:
    def __init__(self, value):
        self.value = value

    def __add__(self, other):
        return Num(self.value + other.value)

    def __sub__(self, other):
        return Num(self.value - other.value)

    def __mul__(self, other):
        return Num(self.value * other.value)


class Mixed:
    def __init__(self, value):
        self.value = value

    def __add__(self, other):
        return Mixed(self.value + other)

    def __radd__(self, other):
        return Mixed(other + self.value)

    def __rsub__(self, other):
        return Mixed(other - self.value)

    def __truediv__(self, other):
        return Mixed(self.value / other)

    def __floordiv__(self, other):
        return Mixed(self.value // other)

    def __mod__(self, other):
        return Mixed(self.value % other)

    def __pow__(self, other):
        return Mixed(self.value ** other)

    def __lshift__(self, other):
        return Mixed(self.value << other)

    def __rshift__(self, other):
        return Mixed(self.value >> other)

    def __and__(self, other):
        return Mixed(self.value & other)

    def __or__(self, other):
        return Mixed(self.value | other)

    def __xor__(self, other):
        return Mixed(self.value ^ other)


n = Num(7)
print((n + Num(2)).value, (n - Num(2)).value, (n * Num(2)).value)
m = Mixed(10)
print((m + 3).value, (3 + m).value, (3 - m).value)
print((m / 4).value, (m // 4).value, (m % 4).value, (m ** 2).value)
print((m << 1).value, (m >> 1).value, (m & 6).value, (m | 5).value, (m ^ 3).value)

# --- NotImplemented across a pair of operands -------------------------------
calls = []


class First:
    def __add__(self, other):
        calls.append("first.add")
        return NotImplemented


class Second:
    def __radd__(self, other):
        calls.append("second.radd")
        return "handled"


print(First() + Second())
print(calls)


class Never:
    def __eq__(self, other):
        return NotImplemented


print(Never() == Never(), Never() != Never())

# --- in-place dunders -------------------------------------------------------
class Acc:
    def __init__(self, value):
        self.value = value

    def __iadd__(self, other):
        calls.append("acc.iadd")
        self.value = self.value + other
        return self

    def __add__(self, other):
        calls.append("acc.add")
        return Acc(self.value + other)


acc = Acc(1)
alias = acc
acc += 5
print(acc.value, alias.value, acc is alias, calls)
calls.clear()


class Plain:
    def __init__(self, value):
        self.value = value

    def __add__(self, other):
        calls.append("plain.add")
        return Plain(self.value + other)


plain = Plain(1)
before = plain
plain += 2
print(plain.value, plain is before, calls)
calls.clear()


class Holder:
    def __init__(self):
        self.acc = Acc(0)


holder = Holder()
holder.acc += 4
print(holder.acc.value)
values = [Acc(10)]
values[0] += 1
print(values[0].value)
calls.clear()

# --- conversions, truth, len, hash and membership ---------------------------
class Celsius:
    def __init__(self, value):
        self.value = value

    def __int__(self):
        return self.value

    def __float__(self):
        return self.value / 1

    def __bool__(self):
        return self.value != 0

    def __len__(self):
        return self.value

    def __eq__(self, other):
        return self.value == other.value

    def __hash__(self):
        return self.value


c = Celsius(3)
print(int(c), float(c), bool(c), bool(Celsius(0)))
print(len(c), not Celsius(0))
table = {c: "value"}
print(table[Celsius(3)])
items = {Celsius(1), Celsius(2)}
print(Celsius(2) in items, Celsius(9) in items)
print(Celsius(3) in [Celsius(1), Celsius(3)])


class Indexed:
    def __init__(self, value):
        self.value = value

    def __index__(self):
        return self.value


print(int(Indexed(7)), float(Indexed(8)))


class Lengthed:
    def __init__(self, size):
        self.size = size

    def __len__(self):
        return self.size


print(len(Lengthed(4)), bool(Lengthed(0)), bool(Lengthed(2)))


class Bag:
    def __init__(self, data):
        self.data = data

    def __contains__(self, needle):
        for item in self.data:
            if item == needle:
                return True
        return False


bag = Bag([1, 2, 3])
print(2 in bag, 9 in bag, 9 not in bag)
