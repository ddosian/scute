import os
import os.path as osp
from . import sibling
from ..pkg.mod import name as alias
from mod import *

if condition:
    first()
elif other:
    second()
else:
    third()

while running:
    if stop():
        break
    continue
else:
    finished()

for index, value in items:
    consume(index, value)
else:
    exhausted()

try:
    risky()
except ValueError as error:
    recover(error)
except (KeyError, IndexError):
    pass
else:
    success()
finally:
    cleanup()

with open(path) as handle, lock:
    data = handle.read()

match subject:
    case [head, *tail] if head:
        sequence(head, tail)
    case {"key": value, **rest}:
        mapping(value, rest)
    case Point(x=0) as point:
        origin(point)
    case _:
        fallback()

assert ready, message()
raise Problem from cause()
