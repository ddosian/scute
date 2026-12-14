"""Runtime equivalence probe for loop rotation.

Exercises a while loop with a side-effecting condition, a for loop whose
iteration value is carried across the rotated header, and continue/else.
"""

calls = 0


def more():
    global calls
    calls += 1
    return calls < 4


total = 0
while more():
    total += calls
print(total, calls)

acc = 0
for value in range(5):
    if value == 2:
        continue
    acc += value
else:
    acc += 100
print(acc)
