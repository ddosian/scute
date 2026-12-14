"""Extended constant-folding equivalence fixture.

Exercises folded big integers, decoded string literals, float division,
modulo, floor division and power, exact mixed int/float arithmetic and exact
mixed comparisons in the native-supported subset.
"""

a = 1152921504606846976

print(a + 1, 1 + a)
print(a * a)
print(2 ** 100)
print((-2) ** 101)
print(2 ** -1, (-2) ** -1, 4 ** -2)
print(a // 3, a % 3, -a // 3, -a % 3)
print(a << 37, a >> 37, -a >> 37)
print(a & 255, ~a)
print(1 << 60, 2 ** 60)
print(2 ** 100 == 2.0 ** 100, 2 ** 100 + 1 == 2.0 ** 100, 2 ** 100 + 1 > 2.0 ** 100)

print("a\nb")
print('a' 'b' """c""")
print(r"\n", u"café")
print("line1\
line2")
print("x\x41\t" + "y")
print("a" < "b", "a\t" < "a ")

print(7 / 2, 7.0 / 2, 7 / 2.0)
print(7.5 // 2.0, -7.5 // 2.0, 7.5 // -2.0, -7.5 // -2.0)
print(7.5 % 2.0, -7.5 % 2.0, 7.5 % -2.0, -7.5 % -2.0)
print(7.5 // 2, 7.5 % 2)
print(1.0 % -1.0, 0.0 % -1.0)
print(2.0 ** 10, 2.0 ** -2, (-2.0) ** 3, 2.0 ** 10.0)
print(1.5 ** 3, 1.5 ** -3, 0.1 ** 100)
print(2.0 ** -1024)
print(0.0 ** 0, (-0.0) ** 3)
print(1 + 1.5, 1.5 - 5, 2 * 1.5, True + 0.5)
print(7 + 0.5, 7.5 - 2, 7 * 2.5, 7 / 2.0)
print(2.5 // 1, 2.5 % 1)
print(1 == 1.0, 1 < 1.5, 1.5 < 2, True == 1.0)
