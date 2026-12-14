"""Known defect: json.dumps rejects values returned by dataclasses.asdict.

asdict builds its mapping by assigning keys in a loop, so the resulting dict
loses the type identity that json.dumps' isinstance dispatch depends on.
"""

import json
from dataclasses import asdict, dataclass


@dataclass
class Point:
    __annotations__ = {"x": int, "y": int}
    x = 0
    y = 0


print(json.dumps(asdict(Point(2, 3)), sort_keys=True))
