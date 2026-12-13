"""Dictionary literals, access, mutation and repr for the native backend."""

empty = {}
print(empty)
print(len(empty))
print({})

if empty:
    print("empty dict is truthy")
else:
    print("empty dict is falsy")

counts = {"apples": 3, "pears": 5}
print(counts)
print(counts["apples"])
print(counts["pears"])
print(len(counts))

counts["plums"] = 7
print(counts)
counts["apples"] = 4
print(counts)
print(counts["apples"])

print("plums" in counts)
print("kiwis" in counts)
print("kiwis" not in counts)
print("apples" not in counts)

if counts:
    print("non-empty dict is truthy")
else:
    print("non-empty dict is falsy")

del counts["pears"]
print(counts)
print(len(counts))

for key in counts:
    print(key)
for key in counts:
    print(key, counts[key])

ordered = {}
ordered["z"] = 1
ordered["a"] = 2
ordered["m"] = 3
print(ordered)

left = {"a": 1, "b": 2}
right = {"b": 2, "a": 1}
print(left == right)
print(left == {"a": 1})
print(left != {"a": 1})

mixed = {1: "int", "one": "str", None: "none"}
print(mixed)
print(mixed[1])
print(mixed["one"])
print(mixed[None])

flags = {True: "yes", False: "no"}
print(flags)
print(flags[True])
print(True in flags)

single = {42: "answer"}
print(single)
print(len(single))

nested = {"outer": {"inner": [1, 2]}, "items": [{"x": 1}, {}]}
print(nested)
print(nested["outer"]["inner"])
print(len(nested["items"]))
nested["outer"]["inner"] = [3]
print(nested)
