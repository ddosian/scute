"""Float literals, arithmetic, promotion, comparisons, repr and truthiness.

This is the native backend's float slice. CPython 3.12 is the oracle; the
adjacent .out file is generated from it.
"""

print(0.0)
print(-0.0)
print(1.5)
print(0.5 + 0.25)
print(1.0 + 2)
print(2 * 1.5)
print(7 / 2)
print(1 / 3)
print(0.1 + 0.2)
print(1e16)
print(1e15)
print(1e-4)
print(1e-5)
print(5e-324)
print(1.7976931348623157e308)
print(3.141592653589793)

print(7.5 // 2.0)
print(-7.5 // 2.0)
print(7.5 % 2.0)
print(-7.5 % 2.0)
print(7.5 % -2.0)
print(2.0 ** 10)
print(2.0 ** -2)
print((-2.0) ** 3)

print(1e308 * 10)
print(-1e308 * 10)
print(1e400)
print(-1e400)
nan = 1e308 * 10 - 1e308 * 10
print(nan)
print(nan == nan)
print(nan != nan)
print(nan < 1.0)
print(nan <= 1.0)
print(nan > 1.0)
print(nan >= 1.0)

print(1 < 1.5)
print(2.0 > 1)
print(1 == 1.0)
print(1.0 != 1)
print(2.5 <= 2.5)
print(3.0 >= 2)

print(not 0.0)
print(not -0.0)
print(not 0.5)
print(not -0.5)
print(not nan)
print(not (1e308 * 10))
