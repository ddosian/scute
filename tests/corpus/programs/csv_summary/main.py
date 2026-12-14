"""Aggregate an embedded CSV sales ledger by region.

This is the kind of script that usually reads a file; the data is embedded so
the program stays deterministic and needs no file I/O. Amounts are integer
cents until they are formatted, which keeps the arithmetic exact.
"""

CSV = "\n".join([
    "region,product,units,unit_price_cents",
    "north,widget,3,1250",
    "south,gadget,2,2400",
    "north,gadget,1,2400",
    "east,widget,5,1250",
    "south,widget,4,1250",
    "east,gadget,2,2400",
    "west,widget,1,1250",
    "west,gadget,3,2400",
    "north,widget,2,1250",
])

lines = CSV.split("\n")
header = lines[0].split(",")
print("columns:", header)

revenue = {}
units = {}
rows = 0
for line in lines[1:]:
    fields = line.split(",")
    region = fields[0]
    product = fields[1]
    count = int(fields[2])
    price = int(fields[3])
    rows += 1
    revenue[region] = revenue.get(region, 0) + count * price
    units[region] = units.get(region, 0) + count

print(f"{rows} rows, {len(revenue)} regions")

total = 0
for region in revenue:
    total += revenue[region]

ranked = []
for region in revenue:
    ranked.append((revenue[region], region))
ranked.sort()

print("by revenue:")
for amount, region in ranked[::-1]:
    share = 100.0 * amount / total
    print(f"  {region}: {amount / 100:.2f} ({share:.1f}%)")

print("by units:")
for region in sorted(units):
    print(f"  {region}: {units[region]}")

average = total / rows
print(f"average row: {average / 100:.2f}")
print("largest region:", ranked[-1][1])
print("smallest region:", ranked[0][1])

print("products:")
products = {}
for line in lines[1:]:
    fields = line.split(",")
    product = fields[1]
    products[product] = products.get(product, 0) + int(fields[2]) * int(fields[3])
for product in sorted(products):
    print(f"  {product}: {products[product] / 100:.2f}")
