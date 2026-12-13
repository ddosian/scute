"""Fold/CFG fixture for the native-supported subset.

Every construct here is supported by the native bootstrap backend. Constant
arithmetic exercises folding and local propagation; the `if` statements
exercise constant-branch simplification and unreachable-block removal; the loop
and recursive function ensure the optimiser does not disturb ordinary control
flow.
"""


def arithmetic():
    a = 2 + 3 * 4
    b = a - 5
    c = b // 2
    d = b % 2
    e = (a << 1) + (b >> 1)
    f = ~a
    return a + b + c + d + e + f


def recursive(n):
    if n <= 1:
        return 1
    return n * recursive(n - 1)


print(arithmetic())
print(recursive(5))
print(7 // 2)
print(-7 // 2)
print(-7 % 2)
print(2 < 3)
print(True + True)
print(None == None)
print(None is None)
print(not 0)
if "":
    print("unreachable")
if "x":
    print("x")
print("a" < "b")
