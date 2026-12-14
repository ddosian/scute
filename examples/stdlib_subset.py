"""The pinned `sys`, `math` and `os` subset, with first-class functions."""

import math
import os
import sys

print(sys.version_info[0], sys.version_info[1])
print(sys.platform)
print(sys.maxsize)
print(sys.byteorder)
print(sys.float_repr_style)

print(os.name)
print(os.sep == "/" or os.sep == "\\")
print(os.curdir, os.pardir)

print(math.pi > 3.14 and math.pi < 3.15)
print(math.e > 2.71 and math.e < 2.72)

root = math.sqrt
print(root(144))
print(math.fabs(-2.5))
print(math.floor(2.9), math.ceil(2.1), math.trunc(-2.9))
print(math.copysign(3, -1))
print(math.isinf(math.inf), math.isnan(math.nan))
