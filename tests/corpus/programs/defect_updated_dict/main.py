"""Known defect: a dict updated after creation loses its type identity."""

counts = {}
counts["a"] = 1
print(type(counts).__name__, isinstance(counts, dict), counts)
