"""Regression: a dict updated after creation keeps its dict type identity.

A dict built empty and filled by assignment once lost its type identity: type()
raised and isinstance(d, dict) was False. The program is kept under its original
name as corpus evidence for the fixed behaviour.
"""

counts = {}
counts["a"] = 1
print(type(counts).__name__, isinstance(counts, dict), counts)
