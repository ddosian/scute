"""Arbitrary-precision integers, shifts, bitwise operators and division.

CPython integers grow without a fixed width; Scute preserves that for the
numeric operations demonstrated here.
"""

factorial = 1
for n in range(1, 26):
    factorial *= n

print(factorial)
print(factorial // 10 ** 12)
print(factorial % 97)

print((1 << 80) + 1)
print(2 ** 100)
print((2 ** 64) | 0b1010)

# Python floor division and modulo round towards negative infinity.
print(-7 // 3, -7 % 3)
print(7 // -3, 7 % -3)

first = 12345678901234567890
second = 98765432109876543210
print(first * second)
print(int("123456789012345678901234567890"))
print(abs(-2 ** 70))
