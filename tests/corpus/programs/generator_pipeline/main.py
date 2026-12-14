"""A lazy record-processing pipeline built from generators.

Rows are parsed, filtered and enriched by separate generator stages, then
combined with `yield from`, `itertools.chain` and `itertools.islice`. Nothing
is materialised until a consumer asks for it.
"""

import itertools

RAW = "\n".join([
    "widget,3,1250,active",
    "gadget,2,2400,active",
    "doohickey,0,999,active",
    "gizmo,5,400,inactive",
    "widget,1,1250,active",
    "gadget,4,2400,active",
    "spare,7,50,inactive",
])


def rows(text):
    for line in text.split("\n"):
        line = line.strip()
        if line:
            yield line.split(",")


def parse(source):
    for fields in source:
        yield {
            "name": fields[0],
            "quantity": int(fields[1]),
            "price_cents": int(fields[2]),
            "status": fields[3],
        }


def active(items):
    for item in items:
        if item["status"] == "active":
            yield item


def value(items):
    for item in items:
        item["value_cents"] = item["quantity"] * item["price_cents"]
        yield item


def grouped(items):
    groups = {}
    for item in items:
        name = item["name"]
        if name not in groups:
            groups[name] = []
        groups[name].append(item)
    yield from sorted(groups.items())


all_items = value(active(parse(rows(RAW))))
print("first active:", next(all_items))
print("second active:", next(all_items))

# A fresh pipeline because generators are single-pass.
totals = {}
for item in value(active(parse(rows(RAW)))):
    totals[item["name"]] = totals.get(item["name"], 0) + item["value_cents"]

print("totals:")
for name in sorted(totals):
    print(f"  {name}: {totals[name] / 100:.2f}")

print("names in order:", [name for name in totals])

limited = itertools.islice(value(active(parse(rows(RAW)))), 3)
print("first three values:", [item["value_cents"] for item in limited])

combined = itertools.chain(value(active(parse(rows(RAW)))), parse(rows("extra,1,500,active")))
print("combined count:", len(list(combined)))

for name, items in grouped(value(active(parse(rows(RAW))))):
    count = 0
    for item in items:
        count += item["quantity"]
    print(f"  {name}: {count} units in {len(items)} rows")

print("generator expression sum:", sum(item["value_cents"] for item in value(active(parse(rows(RAW))))))

pipeline = value(active(parse(rows(RAW))))
first = next(pipeline)
rest = []
for item in pipeline:
    rest.append(item["name"])
print("pipeline first:", first["name"])
print("pipeline rest:", rest)
print("pipeline exhausted:", list(pipeline))
