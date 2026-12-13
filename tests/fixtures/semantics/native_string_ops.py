"""String concatenation, repetition, comparison and len interactions."""

print("Hello, " + "world!")
print("Scute" + " " + "native")
print("" + "")
print("prefix:" + "")
print("" + "suffix")
print("a" + "b" + "c" + "d")

left = "left"
right = "right"
print(left + right)
print(left + "/" + right)
print(left + right + left)
print((left + right) + left)
print(left + (right + left))

empty = ""
print(empty + empty + "")
print(len(empty + left))
print(len(left + right))
print(len(left + empty + right))

print("ab" * 3)
print(3 * "ab")
print("x" * 1)
print("x" * 0)
print("x" * -1)
print("ab" * -7)
print("" * 100)
print(2 * ("" + "z"))

print("ab" * True)
print("ab" * False)
print(True * "ab")
print(False * "ab")

row = "-" * 10
print(row)
print("|" + " " * 3 + "|")
print(("ab" * 2) + ("cd" * 2))
print(("x" + "y") * 3)
print(("x" * 3) + ("y" * 2))

line = ""
for index in range(5):
    line = line + "ab"
print(line)
print(len(line))

stars = ""
for count in range(4):
    stars = stars + "*" * count
print(stars)
print(len(stars))

rows = []
for index in range(3):
    rows = rows + ["row" * (index + 1)]
print(rows)

words = ""
for word in ["alpha", "beta", "gamma"]:
    if words == "":
        words = word
    else:
        words = words + "-" + word
print(words)
print(len(words))

print("abc" == "abc")
print("abc" == "abd")
print("abc" != "abd")
print("" == "")
print("" != "a")
print("ab" + "c" == "abc")
print("ab" * 2 == "abab")
print("a" < "b")
print("b" > "a")
print("abc" < "abd")
print("ab" <= "ab")
print("ab" >= "ab")
print("" < "a")
print("Z" < "a")
print("abc" <= "abd")
print("abd" >= "abc")
