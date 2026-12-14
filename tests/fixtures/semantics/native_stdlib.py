"""The documented native standard-library subset."""

import builtins
import math
import os
import sys

print(math.sqrt(9.0), math.fabs(-2.5))
print(math.floor(2.9), math.ceil(2.1), math.trunc(-2.9))
print(math.isnan(math.nan), math.isinf(math.inf))
print(math.copysign(3.0, -1.0))
print(math.pi, math.e, math.tau)

print(os.name, os.sep, os.curdir, os.pardir)
print(os.linesep == "\n")
print(sys.byteorder, sys.float_repr_style)
print(builtins.__name__)
print(builtins.len([1, 2, 3]))

from math import pi, sqrt

print(sqrt(16.0), pi)

root = math.sqrt
print(root(25.0))
