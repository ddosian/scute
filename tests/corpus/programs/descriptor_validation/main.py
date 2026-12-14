"""Inventory records validated through descriptors, slots and properties.

Descriptors store values in slot-backed attributes declared with __set_name__.
A property derives the line total, __slots__ prevents accidental attributes,
and __getattr__ supplies a diagnostic fallback for missing reads.
"""

events = []


class Validated:
    def __init__(self, expected_type, minimum=None):
        self.expected_type = expected_type
        self.minimum = minimum
        self.name = None

    def __set_name__(self, owner, name):
        self.name = name
        events.append("bind:" + owner.__name__ + "." + name)

    def __get__(self, obj, owner=None):
        if obj is None:
            return self
        storage = "_" + self.name
        if storage not in obj.__slots__:
            return None
        return getattr(obj, storage, None)

    def __set__(self, obj, value):
        if not isinstance(value, self.expected_type):
            raise TypeError(self.name + " must be " + self.expected_type.__name__)
        if self.minimum is not None and value < self.minimum:
            raise ValueError(self.name + " must be >= " + str(self.minimum))
        setattr(obj, "_" + self.name, value)
        events.append("set:" + self.name + "=" + str(value))


class SkuCode(Validated):
    def __set__(self, obj, value):
        if not isinstance(value, str) or not value.startswith("SKU-"):
            raise ValueError("invalid SKU code: " + str(value))
        super().__set__(obj, value)


class StockItem:
    __slots__ = ("_sku", "_quantity", "_unit_cents", "warehouse")

    sku = SkuCode(str)
    quantity = Validated(int, 0)
    unit_cents = Validated(int, 1)

    def __init__(self, sku, quantity, unit_cents, warehouse="main"):
        self.sku = sku
        self.quantity = quantity
        self.unit_cents = unit_cents
        self.warehouse = warehouse

    @property
    def total_cents(self):
        return self.quantity * self.unit_cents

    @property
    def label(self):
        return f"{self.sku}@{self.warehouse}"

    def restock(self, amount):
        self.quantity = self.quantity + amount
        return self.quantity

    def __getattr__(self, name):
        return "no-attribute:" + name

    def __repr__(self):
        return f"StockItem({self.sku}, {self.quantity}, {self.unit_cents})"


items = [
    StockItem("SKU-100", 12, 250),
    StockItem("SKU-200", 3, 1800, "north"),
    StockItem("SKU-300", 0, 99),
]

print("bindings:", events[:6])
for item in items:
    print(item, "total:", item.total_cents, "label:", item.label)
print("descriptor class access:", StockItem.quantity.name, StockItem.sku.expected_type.__name__)
print("warehouse:", items[1].warehouse)
print("fallback:", items[0].missing, items[2].also_missing)

items[0].restock(5)
print("restocked:", items[0].quantity, "total:", items[0].total_cents)

try:
    items[0].sku = "BAD-1"
except ValueError as error:
    print("bad sku:", error)

try:
    items[1].quantity = -2
except ValueError as error:
    print("bad quantity:", error)

try:
    items[1].unit_cents = "many"
except TypeError as error:
    print("bad type:", error)

del items[0].warehouse
print("deleted slot reads:", items[0].warehouse)

items[2].quantity = 7
print("updated total:", items[2].total_cents)
print("set events:", len([event for event in events if event.startswith("set:")]))
print("descriptor repr type:", type(StockItem.quantity).__name__)
