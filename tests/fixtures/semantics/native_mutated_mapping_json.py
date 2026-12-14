"""json and dataclasses round trips over mappings built by key assignment.

json.dumps and dataclasses.asdict dispatch on isinstance(value, dict); a dict
that grew after creation must keep that identity for the round trip to work.
"""

import json
from dataclasses import asdict, dataclass


@dataclass
class Point:
    __annotations__ = {"x": int, "y": int}
    x = 0
    y = 0


counts = {}
counts["a"] = 1
counts["b"] = 2
print(json.dumps(counts, sort_keys=True))
print(json.dumps(asdict(Point(2, 3)), sort_keys=True))

payload = {}
payload["counts"] = counts
payload["point"] = asdict(Point(1, 2))
payload["rows"] = [asdict(Point(4, 5)), asdict(Point(6, 7))]
print(json.dumps(payload, sort_keys=True))

loaded = json.loads(json.dumps(asdict(Point(2, 3))))
print(loaded, type(loaded).__name__, isinstance(loaded, dict))
print(type(json.loads('{"nested": {"k": 1}}')["nested"]).__name__)
