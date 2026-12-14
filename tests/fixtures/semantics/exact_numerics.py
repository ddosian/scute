"""Exact mixed integer/float semantics, true division and power edges."""

a = 2**100
b = 10**20 + 1

# Mixed integer/float comparisons must be exact, including ties above 2**53.
print(2**53 + 1 == float(2**53), 2**53 + 1 > float(2**53))
print(2**53 + 3 == float(2**53 + 4), 2**53 + 3 < float(2**53 + 4))
print(a == float(a), a == float(a) + 1.0, a != float(a) + 1.0)
print(a < float("inf"), a > float("-inf"), -a < float("-inf"))
print(a == float("nan"), a != float("nan"), a < float("nan"))
print(True < 1.5, False == 0.0, True == 1.0)
print(2**1023 > 1e308, -(2**1023) < -1e308)

# Exact true division: int/int is correctly rounded, not int->float->divide.
print(1 / 3, 7 / -2, -7 / 2, 0 / -5)
print((2**53 + 1) / 3, (2**53 + 3) / 3, (2**53 + 5) / 3)
print(a / 3, a / b, (2**1023) / 2)
print(1 / (2**1074), 1 / (2**1075), 1 / (2**1076))
print(2**1023 / 2**-1)
print(2**65535 / 2**65535, 2**65535 / 2**65534)

# Mixed big integer/float arithmetic promotes the integer to a double.
print(a + 1.0, a - 1.0, a * 2.0)
print(a // 3.0, a % 3.5, -a % 3.5)

# Float floor division and modulo keep the divisor's sign.
print(7.5 // 2, 7.5 % 2, -7.5 // 2, -7.5 % 2)
print(7.5 // -2, 7.5 % -2, -7.5 // -2, -7.5 % -2)
print(2**100 // -3.0, 2**100 % -3.5)

# Power edge cases: zero and unit bases, negative exponents, float boundaries.
print(0**0, 0.0**0, 0**5, 0.0**5)
print(1**100000, (-1)**100001, (-1)**100000)
print(1 ** -(10**30), (-1) ** -(10**30))
print((-2) ** -(10**30), (-1) ** -(10**30 + 1), 2 ** -(10**30))
print((2**100)**-1, (2**100)**-2, (-(2**100))**-1, (-(2**100))**-2)
print((10**20 + 1)**-1, 3**-100, (-3)**-101)
print((2**1023)**-2, 2.0**-1074, 2.0**-1075)
print(0.5**-1023, 2.0**1023)
print(1.5**3, 1.5**-3, (-2.5)**3, (-2.5)**-3)
print(0.1**100, 0.1**-100, 10.0**100, 10.0**-100)

# Large float -> int conversions materialise every bit exactly.
print(int(1e30), int(-1e30), int(2.0**100))
print(float(2**100 + 1), float(2**53 + 1), float(2**53 + 3))
print(1270012287507051.25, 2221446904688397.25)
