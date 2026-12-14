"""User-defined methods and first-class bound methods (P7.06)."""


class Counter:
    kind = "counter"

    def __init__(self, start):
        self.value = start

    def bump(self, amount=1):
        self.value = self.value + amount
        return self.value

    def twice(self):
        return self.bump(2)

    def labelled(self, label, *, prefix="v", **extra):
        return (label, prefix, self.value, len(extra))

    def collect(self, first, *rest, **options):
        return (first, rest, options)


c = Counter(10)
print(c.bump())
print(c.bump(5))
print(Counter.bump(c, 3))
print(c.twice())
print(c.labelled("x", extra=1, more=2))
print(c.collect(1, 2, 3, flag=True))

alias = c.bump
c = Counter(100)
print(alias(4))
print(c.bump(0))

method_table = {"bump": c.bump}
print(method_table["bump"](7))


def apply(fn, amount):
    return fn(amount)


print(apply(c.bump, 8))


def make_counter(start):
    class Local:
        def __init__(self, start):
            self.value = start

        def bump(self, amount):
            self.value = self.value + amount
            return self.value

    return Local(start).bump


factory_bump = make_counter(1)
print(factory_bump(9))


def plain(value):
    return value * 2


c.fn = plain
print(c.fn(21))
print(Counter.kind, c.kind)


class Bag:
    def __init__(self):
        self.entries = []

    def add(self, value):
        self.entries.append(value)
        return len(self.entries)

    def count(self):
        return len(self.entries)


bag = Bag()
print(bag.add("one"), bag.add("two"), bag.count())
print("banana".count("a"), [1, 2, 2].count(2))
bag_add = bag.add
print(bag_add("three"), bag.count())
