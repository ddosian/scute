"""Inventory valuation with dataclasses, JSON and Counter.

Products are dataclasses; stock movements are accumulated with a Counter; a
fresh list of plain dictionaries is serialised to canonical JSON and read back
to verify the round-trip.
"""

import json
from collections import Counter
from dataclasses import asdict, dataclass


@dataclass
class Product:
    __annotations__ = {"sku": str, "name": str, "price_cents": int, "on_hand": int}
    sku = ""
    name = ""
    price_cents = 0
    on_hand = 0


products = [
    Product("SKU-1", "Steel bolt", 125, 40),
    Product("SKU-2", "Brass nut", 210, 8),
    Product("SKU-3", "Copper wire", 950, 3),
    Product("SKU-4", "Iron plate", 1800, 12),
]

movements = Counter()
movements["SKU-1"] += 15
movements["SKU-2"] -= 2
movements["SKU-3"] += 1
movements["SKU-4"] -= 4

for product in products:
    product.on_hand += movements[product.sku]

print("inventory:")
total_cents = 0
low_stock = []
for product in products:
    value = product.price_cents * product.on_hand
    total_cents += value
    if product.on_hand < 10:
        low_stock.append((product.on_hand, product.sku, product.name))
    print(f"  {product.sku} {product.name}: {product.on_hand} @ {product.price_cents / 100:.2f} = {value / 100:.2f}")

print(f"total value: {total_cents / 100:.2f}")
low_stock.sort()
print("low stock:")
for quantity, sku, name in low_stock:
    print(f"  {sku} {name}: {quantity}")

print("first record:", asdict(products[0]))

records = [
    {
        "sku": product.sku,
        "name": product.name,
        "price_cents": product.price_cents,
        "on_hand": product.on_hand,
    }
    for product in products
]
print(json.dumps(records, sort_keys=True))

loaded = json.loads(json.dumps(records, sort_keys=True))
print("loaded rows:", len(loaded))
restored = 0
for record in loaded:
    restored += record["price_cents"] * record["on_hand"]
print("restored value:", restored)
print("round trip exact:", restored == total_cents)

by_name = {}
for product in products:
    by_name[product.name] = product.on_hand
for name in sorted(by_name):
    print(f"{name}: {by_name[name]}")
