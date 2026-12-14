"""Order valuation with dataclasses and functools.

Nested dataclasses are constructed, compared, replaced and inspected through
fields/asdict/astuple. functools.partial builds a tax step and reduce folds the
line totals into an invoice grand total.
"""

import json
from dataclasses import asdict, astuple, dataclass, field, fields, is_dataclass, replace
from functools import partial, reduce


@dataclass
class Customer:
    __annotations__ = {"name": str, "region": str, "vip": bool}
    name = ""
    region = "unknown"
    vip = False


@dataclass
class LineItem:
    __annotations__ = {"sku": str, "quantity": int, "unit_cents": int}
    sku = ""
    quantity = 0
    unit_cents = 0


@dataclass
class Order:
    __annotations__ = {"order_id": str, "customer": Customer, "items": list}
    order_id = ""
    customer = None
    items = field(default_factory=list)

    def add(self, item):
        self.items.append(item)
        return self

    def subtotal_cents(self):
        total = 0
        for item in self.items:
            total += item.quantity * item.unit_cents
        return total


def with_tax(cents, basis_points):
    return (cents * (10000 + basis_points)) // 10000


def line_total(item):
    return item.quantity * item.unit_cents


buyer = Customer("Ada Lovelace", "north", True)
order = Order("ORD-1001", buyer)
order.add(LineItem("SKU-1", 2, 1250))
order.add(LineItem("SKU-2", 1, 4500))
order.add(LineItem("SKU-3", 5, 325))

print("order:", order.order_id, order.customer.name, order.customer.region)
print("is dataclass:", is_dataclass(order), is_dataclass(Order), is_dataclass(42))
print("field names:", [item.name for item in fields(order)])
print("item tuple:", astuple(order.items[0]))
print("subtotal:", order.subtotal_cents())

line_totals = [line_total(item) for item in order.items]
print("line totals:", line_totals)

apply_tax = partial(with_tax, basis_points=800)
taxed_totals = [apply_tax(value) for value in line_totals]
print("taxed lines:", taxed_totals)
grand_total = reduce(lambda left, right: left + right, taxed_totals, 0)
print("grand total:", grand_total)
print(f"grand total dollars: {grand_total / 100:.2f}")

print("raw line total:", reduce(lambda left, right: left + right, line_totals))

vip_buyer = replace(buyer, vip=True, region="central")
print("replaced customer:", vip_buyer)
print("original customer unchanged:", buyer)
print("equality:", replace(order, order_id="ORD-1001") == order)
print("different id equal:", replace(order, order_id="ORD-2002") == order)

shipping = Order("ORD-1002", Customer("Grace Hopper", "south"), [LineItem("SKU-9", 1, 999)])
print("shipping:", shipping)
print("shipping taxable:", partial(with_tax, basis_points=500)(shipping.subtotal_cents()))
print("empty order total:", Order("ORD-1003", buyer).subtotal_cents())

payload = asdict(order)
print("asdict keys:", sorted(payload))
print("asdict customer:", payload["customer"])
print("asdict json:", json.dumps(payload, sort_keys=True)[:100])
restored_total = sum(item["quantity"] * item["unit_cents"] for item in payload["items"])
print("restored subtotal:", restored_total, restored_total == order.subtotal_cents())
print("customer eq:", Customer("Ada Lovelace", "north", True) == buyer)
