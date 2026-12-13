"""Integer and float sign, precision and special-value matrix."""

print(7 // 2, -7 // 2, 7 // -2, -7 // -2)
print(7 % 2, -7 % 2, 7 % -2, -7 % -2)
print(2**100, 10**20 // 7, (-2) ** 3)
print(2**-1, (-2) ** -1)
print(1 / 3, 0.1 + 0.2, 1.5 + 2)
print(1e308 * 10, -1e308 * 10)
print(float('inf'), float('-inf'), float('nan') != float('nan'))
print(0.0, -0.0, 1.0, 1e16, 1e-5)
print(True + True, True * 3, False - 1)
print(-5 >> 1, -5 << 1, 5 & 3, 5 | 2, 5 ^ 1, ~5)
print(abs(-7), abs(-0.5), abs(-2.5))
print(10**20 % 7, -(10**20) % 7)
