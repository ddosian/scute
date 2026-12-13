"""f-strings: interpolation, expressions, PEP 701 quotes, conversions, loops."""

name = "Scute"
count = 3
ratio = 1.5
flag = True
empty = ""

print(f"{name}")
print(f"{name}!")
print(f"Hello, {name}!")
print(f"{count}")
print(f"{ratio}")
print(f"{flag}")
print(f"{empty}.")
print(f"{name} {count} {ratio} {flag}")

first = "alpha"
second = "beta"
print(f"{first} and {second}")
print(f"{first}{second}")
print(f"{first}-{second}-{first}")

print(f"{{{first}}}")
print(f"{{}}")
print(f"{{ {first} }}")
print(f"before {{}} after")
print(f"{{{{{first}}}}}")

print(f"{2 + 3}")
print(f"{count * 2}")
print(f"{count + 1} items")
print(f"{count * count}")
print(f"{10 - count}")
print(f"{ratio + 0.5}")
print(f"{not flag}")
print(f"{1 < 2}")

items = [10, 20, 30]
text = "abcdef"
mapping = {"key": "value", "n": 7}
pair = ("left", "right")

print(f"{items[0]}")
print(f"{items[1]} and {items[2]}")
print(f"{text[0]}{text[-1]}")
print(f"{mapping['key']}")
print(f"{pair[0]}-{pair[1]}")
print(f"{items[count - 2]}")

print(f"{mapping["key"]}")
print(f"{"nested"}")
print(f"{text[1:4]}")
print(f"{f"{first}!"}")

number = 42
word = "line\nbreak"
nothing = None

print(f"{number!s}")
print(f"{number!r}")
print(f"{word!s}")
print(f"{word!r}")
print(f"{word!s}|{word!r}")
print(f"plain={number!s} quoted={number!r}")
print(f"{nothing}")
print(f"{nothing!s}")
print(f"{nothing!r}")
print(f"{flag!s} {flag!r}")

print(f"{items}")
print(f"{pair}")
print(f"{mapping}")
print(f"{[]} {()} {{}}")
print(f"{[1, [2, 3], (4, 5)]}")

for index in range(4):
    print(f"index {index}")

for index in range(3):
    print(f"{index}: {items[index]}")

for character in "abc":
    print(f"<{character}>")

total = 0
for index in range(5):
    total = total + index
    print(f"after {index}: total={total}")
print(f"final total={total}")

labels = []
for index in range(3):
    labels = labels + [f"label-{index}"]
print(labels)

print(f"{first}" + f"{second}")
print(f"{count}" * 3)

message = f"{name} has {count} values"
print(message)
print(f"{message} / {message}")
