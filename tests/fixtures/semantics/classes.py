"""Classes, inheritance, MRO, super and properties."""


class Base:
    kind = "base"

    def __init__(self, value):
        self.value = value

    def describe(self):
        return self.kind + ":" + str(self.value)


class Child(Base):
    kind = "child"

    def __init__(self, value):
        super().__init__(value * 2)

    @property
    def doubled(self):
        return self.value * 2


class Left:
    def label(self):
        return "left"


class Right:
    def label(self):
        return "right"


class Both(Left, Right):
    pass


print(Base(1).describe())
print(Child(3).describe())
print(Child(3).doubled)
print(isinstance(Child(1), Base), issubclass(Child, Base))
print(Both().label())
print([cls.__name__ for cls in Both.__mro__])
