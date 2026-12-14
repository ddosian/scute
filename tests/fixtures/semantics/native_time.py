"""The documented native time module."""

import time

start = time.time()
total = 0
for i in range(1000):
    total = total + i
end = time.time()

print(end >= start, start > 0.0, end > 0.0)
print(time.perf_counter() >= 0.0)
print(time.monotonic() >= 0.0)

from time import time as now

print(now() > 0.0)
