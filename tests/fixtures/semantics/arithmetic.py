"""Integer arithmetic must follow Python's floor-division and modulo rules.

CPython reference behaviour is pinned by the .out file next to this fixture.
"""

print(7 // 2, 7 % 2)
print(-7 // 2, -7 % 2)
print(7 // -2, 7 % -2)
print(2**100)
print(0.1 + 0.2)
print(1 / 3)
print(True + True)
print(10**20 // 7)
