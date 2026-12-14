"""Big-integer literals and core arithmetic (P7.25).

Covers exact literals outside the 61-bit tagged payload, sign handling,
add/subtract/multiply, promotion and demotion, comparisons, truthiness,
printing and container membership. Bitwise operations, shifts, power, floor
division, modulo, conversions and formatting are P7.26/P7.27 and are not part
of this fixture.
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
