"""Inheritance, runtime C3 MRO and super for native classes."""


class Base:
    kind = "base"

    def __init__(self, value):
        self.value = value

    def describe(self):
        return self.kind + ":" + str(self.value)

    def label(self):
        return "Base"


class Child(Base):
    kind = "child"

    def __init__(self, value):
        super().__init__(value * 2)

    def describe(self):
        return "child(" + super().describe() + ")"

    def label(self):
        return "Child>" + super().label()


print(Base(1).describe())
print(Child(3).describe())
print(Child(3).value)
print(Child(3).label())

print([cls.__name__ for cls in Base.__mro__])
print([cls.__name__ for cls in Child.__mro__])

# Multiple inheritance and left-to-right MRO lookup.


class Left:
    def label(self):
        return "Left"

    def only_left(self):
        return "only-left"


class Right:
    def label(self):
        return "Right"

    def only_right(self):
        return "only-right"


class Both(Left, Right):
    def label(self):
        return "Both>" + super().label()


print(Both().label(), Both().only_left(), Both().only_right())
print([cls.__name__ for cls in Both.__mro__])


# Diamond: every class on the path reaches the shared root exactly once.


class Root:
    def chain(self):
        return ["Root"]

    def who(self):
        return "Root"


class LeftPath(Root):
    def chain(self):
        return ["LeftPath"] + super().chain()

    def who(self):
        return "LeftPath>" + super().who()


class RightPath(Root):
    def chain(self):
        return ["RightPath"] + super().chain()

    def who(self):
        return "RightPath>" + super().who()


class Diamond(LeftPath, RightPath):
    def chain(self):
        return ["Diamond"] + super().chain()

    def who(self):
        return "Diamond>" + super().who()


diamond = Diamond()
print(diamond.chain())
print(diamond.who())
print([cls.__name__ for cls in Diamond.__mro__])


# Explicit super(C, obj) walks the same linearisation.


class Explicit(LeftPath):
    def who(self):
        return "Explicit>" + super(Explicit, self).who()


print(Explicit().who())


# Inherited __init__, overriding methods and instance attributes.


class Plain:
    def __init__(self, number):
        self.number = number

    def doubled(self):
        return self.number * 2


class PlainChild(Plain):
    def doubled(self):
        return super().doubled() + 1


plain = PlainChild(5)
print(plain.number, plain.doubled())


# Inherited class attributes are visible through the MRO; an instance value
# shadows them without changing the class.


class WithClassAttribute:
    shared = "shared"


class UsesShared(WithClassAttribute):
    pass


uses = UsesShared()
print(uses.shared, UsesShared.shared)
uses.shared = "instance"
print(uses.shared, UsesShared.shared)


# Slots: inherited slot words get distinct indices, a subclass without
# __slots__ still has an instance dictionary.


class SlottedBase:
    __slots__ = ("left",)

    def __init__(self):
        self.left = 1


class SlottedMid(SlottedBase):
    __slots__ = ("right",)

    def __init__(self):
        super().__init__()
        self.right = 2


class SlottedLeaf(SlottedMid):
    __slots__ = ()

    def total(self):
        return self.left + self.right


leaf = SlottedLeaf()
print(leaf.left, leaf.right, leaf.total())
leaf.left = 10
print(leaf.total())


class FreeSlots(SlottedMid):
    pass


free = FreeSlots()
free.extra = 9
print(free.left, free.right, free.extra)


# Inherited data descriptors, properties and hooks follow the MRO.


class Tracked:
    def __get__(self, obj, owner=None):
        if obj is None:
            return self
        return "tracked:" + obj.name

    def __set__(self, obj, value):
        obj.stored = value


class HasTracked:
    field = Tracked()

    def __getattr__(self, name):
        return "missing:" + name


class UsesTracked(HasTracked):
    pass


uses_tracked = UsesTracked()
uses_tracked.name = "n"
print(uses_tracked.field, uses_tracked.unknown)


class Temperature:
    def __init__(self, celsius):
        self._celsius = celsius

    @property
    def celsius(self):
        return self._celsius

    def report(self):
        return "celsius=" + str(self.celsius)


class Doubled(Temperature):
    @property
    def celsius(self):
        return super().celsius * 2


print(Doubled(4).celsius, Doubled(4).report())


# Explicit object base behaves like an implicit one.


class WithObject(object):
    def value(self):
        return 7


print(WithObject().value())
print([cls.__name__ for cls in WithObject.__mro__])


# object.__init__ is inherited, so a base-less class can chain to it and still
# rejects constructor arguments.


class Bare:
    def __init__(self):
        super().__init__()
        self.ready = True


print(Bare().ready)
