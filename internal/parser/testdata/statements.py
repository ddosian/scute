import os
import os.path as osp
from . import sibling
from ..pkg.mod import name as alias, other
from mod import *

global counter
nonlocal other

x = 1
a = b = 2
first, *rest = values
obj.attr = value
items[0] = value
x: int = 1
obj.attr: str
items[0]: float = 1.5
x += 1
y @= matrix
z //= 2
del a, b
del obj.attr
del items[0]

pass
while running:
    break
else:
    continue

if x:
    y = 1
elif z:
    y = 2
else:
    y = 3

for i, value in enumerate(values):
    print(i, value)
else:
    print("done")

try:
    risky()
except ValueError as exc:
    raise RuntimeError("failed") from exc
except (KeyError, IndexError):
    pass
else:
    recover()
finally:
    cleanup()

try:
    risky()
except* ValueError as exc:
    handle(exc)

with open(path) as handle, lock:
    data = handle.read()

with (open(a) as first, open(b) as second,):
    pass

with (a, b) as pair:
    pass

raise
raise ValueError(1)
raise Problem from None
assert ready, "not ready"
assert ready

yield
yield 1, 2
result = yield from delegate

if x: y = 1; z = 2
while running: break
for item in values: consume(item)
a = 1; b = 2; pass
