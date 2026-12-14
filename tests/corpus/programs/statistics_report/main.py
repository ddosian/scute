"""Descriptive statistics over an embedded score series.

Computes central tendency, spread, quartiles, z-scores and a moving average
with pure arithmetic and math.sqrt, then renders a compact deterministic report.
"""

import math

SCORES = [12, 15, 15, 18, 22, 24, 29, 31]
WEIGHTS = [1, 2, 2, 1, 3, 2, 1, 2]


def mean(values):
    total = 0
    for value in values:
        total += value
    return total / len(values)


def median(values):
    ordered = sorted(values)
    count = len(ordered)
    middle = count // 2
    if count % 2 == 1:
        return ordered[middle]
    return (ordered[middle - 1] + ordered[middle]) / 2.0


def variance(values, sample=False):
    average = mean(values)
    total = 0.0
    for value in values:
        difference = value - average
        total += difference * difference
    divisor = len(values) - 1 if sample else len(values)
    return total / divisor


def quantile(values, fraction):
    ordered = sorted(values)
    position = fraction * (len(ordered) - 1)
    lower = int(position)
    upper = lower + 1
    if upper >= len(ordered):
        return float(ordered[-1])
    weight = position - lower
    return ordered[lower] * (1.0 - weight) + ordered[upper] * weight


average = mean(SCORES)
weighted = sum(value * weight for value, weight in zip(SCORES, WEIGHTS)) / sum(WEIGHTS)
population = variance(SCORES, False)
sample = variance(SCORES, True)
spread = math.sqrt(population)

print("scores:", SCORES)
print("count:", len(SCORES))
print(f"mean: {average:.2f}")
print(f"weighted mean: {weighted:.2f}")
print(f"median: {median(SCORES):.2f}")
print(f"variance: {population:.4f}")
print(f"sample variance: {sample:.4f}")
print(f"stddev: {spread:.4f}")
print(f"min/max/range: {min(SCORES)}/{max(SCORES)}/{max(SCORES) - min(SCORES)}")
print(f"q1/median/q3: {quantile(SCORES, 0.25):.2f}/{quantile(SCORES, 0.5):.2f}/{quantile(SCORES, 0.75):.2f}")

z_scores = []
for score in SCORES:
    z_scores.append((score - average) / spread)
print("z-scores:")
for index in range(len(SCORES)):
    print(f"  score {SCORES[index]}: {z_scores[index]:.3f}")

threshold = average + spread
above = [score for score in SCORES if score >= threshold]
print("above one stddev:", above, "count:", len(above))

window = 4
moving = []
for end in range(window, len(SCORES) + 1):
    segment = SCORES[end - window:end]
    moving.append(sum(segment) / len(segment))
print("moving averages:", [f"{value:.2f}" for value in moving])
delta = SCORES[-1] - SCORES[0]
delta_text = "+" + str(delta) if delta >= 0 else str(delta)
print(f"first vs last: {SCORES[0]} -> {SCORES[-1]} ({delta_text})")

histogram = {}
for score in SCORES:
    bucket = (score // 10) * 10
    histogram[bucket] = histogram.get(bucket, 0) + 1
for bucket in sorted(histogram):
    print(f"bucket {bucket}-{bucket + 9}: {'#' * histogram[bucket]} ({histogram[bucket]})")
