"""Big-integer literals, arithmetic and integration (P7.25/P7.26).

Covers exact literals outside the 61-bit tagged payload, sign handling,
add/subtract/multiply, bitwise operations and shifts, power, floor division and
modulo with Python sign rules, promotion and demotion, comparisons, truthiness,
conversions and printing, container membership and dict/set keys. Mixed
big-integer/float arithmetic and negative big-integer powers are P7.27 and are
not part of this fixture.
"""

a = 1152921504606846976  # 2**60
b = 1329227995784915872903807060280344576  # 2**120

print(a)
print(b)
print(-a)
print(-b)
print(a + a)
print(a + 1)
print(a - 1)
print(b + a)
print(b - a)
print(b - 1)
print(a * a)
print(a * 3)
print(-a * -a)
print(a * 0)

print(1 + a)
print(a + 1)
print(1 - a)
print(3 - a)
print(2 * a)
print(a * 2)

m = 1152921504606846975
print(m + 1)
print(m + m)
print(m * 2)
print((m + 1) - 1)
print(m - m)

print(a == b)
print(a != b)
print(a < b)
print(b > a)
print(a <= a)
print(a >= b)
print(-a < 0)
print(-b < -a)
print(a == 1152921504606846976)
print(a > 1152921504606846975)
print(a < 1152921504606846977)

print(bool(a))
print(bool(-a))
if b:
    print("truthy")

x = a + 7
y = a + 11
print(x)
print(y)
print(y - x)
print(x + y)

print([a, b, -a])
print({a: "big", 1: "one"})
d = {a: "ok"}
print(d[a])
print(a in d)
print(a in [b, a])
print(b not in [a])
s = {a, b}
print(a in s)
print(len(s))

x = -1152921504606846976
print(-x)
print(abs(-a))
print(abs(-b))
print(sum([a, b, 1]))
print(min([b, -b, a]))
print(max([b, -b, a]))
print(sorted([b, -b, a, 0]))

# Bitwise operations with Python's infinite two's-complement semantics.
print(a & 255)
print(a | 255)
print(a ^ 255)
print(-a & 255)
print(-a | 255)
print(-a ^ 255)
print(a & -a)
print(a | -a)
print(a ^ -a)
print(~a)
print(~-a)
print(~0)
print(-b ^ b)
print((-b) & b)

# Shifts: left shifts grow, right shifts round toward minus infinity.
print(a << 37)
print(a << 64)
print(-a << 37)
print(a >> 37)
print(-a >> 37)
print(-1 >> 100)
print(a >> 100)
print(3 << 100)
print(-3 >> 100)

# Floor division and modulo keep the divisor's sign.
print(a // 3)
print(a % 3)
print(-a // 3)
print(-a % 3)
print(a // -3)
print(a % -3)
print(-a // -3)
print(-a % -3)
print((a + 1) // 7)
print((a + 1) % 7)
print(7 // a, 7 % a, -7 // a, 7 // -a, 7 % -a, -7 % -a)

# Power produces exact arbitrary-precision results.
print(2 ** 100)
print(2 ** 200)
print(3 ** 40)
print((-2) ** 101)
print(0 ** 0)
print(1 ** 100000)
print((-1) ** 100001)
print(10 ** 50)
print(a ** 2)
print(a ** 1)
print(a ** 0)

# Conversions round-trip exactly and float() rounds to nearest double.
print(int("123456789012345678901234567890"))
print(int("-123456789012345678901234567890"))
print(int(a))
print(str(a))
print(repr(-a))
print(float(a))
print(float(2 ** 100 + 1))
print(float(2 ** 1023))

# Big integers are hashable keys and set elements that compare equal to
# values computed at runtime.
d = {a: "a", -a: "neg", b: "b", 1: "one"}
print(d[a], d[-a], d[b], d[1], len(d))
print(a in d, (a + 0) in d, 2 in d)
s = {a, -a, b, 0, 1}
print(len(s), a in s, -a in s, b in s, a + 1 in s)

# Range bounds stay in the tagged integer range; lengths are exact.
r = range(1152921504606846974, 1152921504606846975)
print(r, len(r), r[0])
print(list(range(-3, 4)))
print(len(range(3, 12, 4)))
