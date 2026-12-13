"""Bootstrap subset for the native ARM64 backend."""

x = 2
y = 3
print(x + y)
print(x * y - 1)
print(x < y)
print(True)
print(False)
print(None)
print("native")

i = 0
total = 0
while i < 4:
    total += i
    i += 1
print(total)


def add(a, b):
    return a + b


print(add(4, 5))
