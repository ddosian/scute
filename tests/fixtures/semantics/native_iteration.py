"""for loops over lists, tuples and range, including else/break/continue."""

total = 0
for value in [4, 8, 15, 16]:
    total = total + value
print(total)

letters = 0
for word in ("alpha", "beta", "gamma"):
    letters = letters + len(word)
print(letters)

squares = 0
for number in range(6):
    squares = squares + number * number
print(squares)

for number in [1, 2, 3]:
    print(number)
else:
    print("list loop else")

for number in range(3):
    if number == 1:
        break
    print(number)
else:
    print("skipped by break")

for number in range(5):
    if number == 2:
        continue
    print(number)

for row in range(3):
    for column in range(2):
        print(row, column)

count = 0
for outer in [1, 2]:
    for inner in [10, 20, 30]:
        if inner == 20:
            continue
        if outer == 2 and inner == 30:
            break
        count = count + outer * inner
print(count)

for number in []:
    print(number)
else:
    print("empty list loop else")
