"""Built-in dict methods called directly on dict objects.

Scute materialises dict.keys()/values()/items() as lists instead of CPython
views, so this fixture never prints those objects whole: it consumes them with
len(), iteration, list() and indexing of the resulting list.
"""

scores = {"ada": 90, "grace": 95, "alan": 85}
print(scores.get("ada"))
print(scores.get("grace"))
print(scores.get("nobody", 0))
print(scores.get("nobody", "missing"))
print(len(scores))
print(scores.get("ada", -1))

print(len(scores.keys()))
print(list(scores.keys()))
print(len(scores.values()))
print(list(scores.values()))
print(len(scores.items()))
print(list(scores.items()))
print(list(scores.keys())[0])
print(list(scores.keys())[-1])
print(list(scores.values())[1])
print(list(scores.items())[2])

for key in scores.keys():
    print(key)
for value in scores.values():
    print(value)
for item in scores.items():
    print(item)
for key in scores:
    print(key, scores[key])

popped = {"a": 1, "b": 2, "c": 3}
print(popped.pop("a"))
print(popped)
print(len(popped))
print(popped.pop("missing", 0))
print(popped.pop("missing", "fallback"))
print(popped)
print(popped.pop("c"))
print(popped)

updated = {"a": 1, "b": 2}
updated.update({"b": 20, "c": 30})
print(updated)
print(list(updated.items()))
updated.update({"a": 10})
print(updated)
updated.update({})
print(updated)
extra = {"d": 4, "e": 5}
updated.update(extra)
print(updated)
print(len(updated))

cleared = {"x": 1, "y": 2}
cleared.clear()
print(cleared)
print(len(cleared))
print(cleared.get("x", "gone"))

original = {"a": 1, "b": 2}
clone = original.copy()
clone["c"] = 3
print(original)
print(clone)
print(len(original))
print(len(clone))
original["d"] = 4
print(original)
print(clone)
clone["a"] = 100
print(original)
print(clone)
print(original.get("a"))
print(clone.get("a"))
