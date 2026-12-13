"""range with one, two and three arguments."""

print(len(range(4)))
print(len(range(2, 6)))
print(len(range(1, 10, 3)))
print(len(range(10, 0, -2)))
print(len(range(0)))
print(len(range(7, 7)))

print(3 in range(4))
print(4 in range(4))
print(4 not in range(4))
print(5 in range(1, 10, 3))
print(6 in range(1, 10, 3))
print(0 in range(10, 0, -2))
print(9 in range(10, 0, -2))

for number in range(4):
    print(number)

for number in range(2, 7, 2):
    print(number)

for number in range(5, -1, -2):
    print(number)

for number in range(3, 3):
    print(number)
else:
    print("empty range loop else")

total = 0
for number in range(10):
    if number == 6:
        break
    total = total + number
print(total)
