"""String semantics: Unicode length, slicing, formatting and repr."""

name = "Scute"
print(name.upper(), name[1:3], len(name))
print(f"{name} has {2 + 3} letters")
print(len("☃"), "☃" * 3)
print("é" == "e\u0301")
print("a,b,,c".split(","))
print("-".join(["a", "b", "c"]))
print(repr("line\nbreak"))
