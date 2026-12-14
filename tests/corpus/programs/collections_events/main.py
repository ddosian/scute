"""Analyse an embedded event stream with collections and itertools.

Counters aggregate event kinds, defaultdict groups durations per user, deque
keeps the newest window, and itertools combines, slices and pads lazy sources.
"""

import itertools
from collections import Counter, defaultdict, deque

EVENTS = [
    ("click", "ada", 120),
    ("view", "grace", 80),
    ("click", "alan", 45),
    ("submit", "ada", 300),
    ("view", "ada", 60),
    ("click", "grace", 110),
    ("error", "alan", 25),
    ("submit", "grace", 410),
    ("click", "ada", 90),
    ("view", "alan", 70),
    ("error", "grace", 15),
    ("click", "grace", 130),
]

kinds = Counter(event[0] for event in EVENTS)
print("kinds:", sorted(kinds.items()))
print("total events:", kinds.total())
print("most common:", kinds.most_common(3))
print("clicks:", kinds["click"], "missing:", kinds["hover"])
print("elements:", sorted(kinds.elements()))

extra = Counter({"click": 2, "hover": 1})
merged = kinds + extra
print("merged click/hover:", merged["click"], merged["hover"])
reduced = kinds - Counter({"click": 4})
print("reduced clicks:", reduced["click"])
intersection = kinds & Counter({"click": 1, "view": 5, "error": 1})
print("intersection:", sorted(intersection.items()))
union = kinds | Counter({"hover": 2})
print("union keys:", sorted(union))

durations = defaultdict(lambda: [])
totals = defaultdict(lambda: 0)
for kind, user, duration in EVENTS:
    durations[user].append(duration)
    totals[user] += duration
print("users:", sorted(totals))
for user in sorted(totals):
    values = durations[user]
    print(f"  {user}: count={len(values)} total={totals[user]} avg={totals[user] / len(values):.1f}")
print("missing user default:", durations["nobody"])

recent = deque(maxlen=3)
for event in EVENTS:
    recent.append(event[0] + ":" + event[1])
print("recent:", list(recent))
recent.appendleft("start:system")
print("recent with left:", list(recent))
recent.rotate(1)
print("rotated:", list(recent))
recent.reverse()
print("reversed:", list(recent))

combined = itertools.chain(EVENTS[:4], EVENTS[4:])
print("chained count:", len(list(combined)))
first_five = list(itertools.islice(itertools.chain(EVENTS, EVENTS), 5))
print("islice first five:", first_five)
padded = list(itertools.zip_longest(sorted(totals), [10, 20], fillvalue=0))
print("zip_longest:", padded)
repeated = list(itertools.repeat("tick", 4))
print("repeated:", repeated)
counter = itertools.count(3, 3)
print("count slice:", list(itertools.islice(counter, 5)))

errors = [event for event in EVENTS if event[0] == "error"]
print("error users:", sorted(event[1] for event in errors))
print("slow events:", [(kind, user) for kind, user, duration in EVENTS if duration >= 300])
print("sum durations:", sum(event[2] for event in EVENTS))
