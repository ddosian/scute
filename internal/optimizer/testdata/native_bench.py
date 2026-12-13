"""Execution benchmark for constant folding in the native subset.

The loop body computes `2 + 3 * 4` on every iteration. Unoptimised IR calls the
runtime arithmetic helpers each time; the optimiser folds the expression to the
constant 14, so the difference is visible without changing the result.
"""

i = 0
total = 0
while i < 500000:
    total = total + (2 + 3 * 4)
    i += 1
print(total)
