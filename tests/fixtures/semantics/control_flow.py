"""Control flow: loops with else, break/continue, match statements."""

total = 0
for i in range(10):
    if i % 2:
        continue
    if i > 6:
        break
    total += i
print(total)

match [1, 2, 3]:
    case [1, *rest]:
        print("list", rest)
    case _:
        print("other")

value = 42
match value:
    case int() as n if n > 40:
        print("big int", n)
    case _:
        print("other")

i = 0
while i < 3:
    i += 1
else:
    print("while else", i)

for _ in []:
    print("never")
else:
    print("for else on empty iteration")
