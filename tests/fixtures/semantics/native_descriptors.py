"""Descriptor protocol, properties, __set_name__ and __slots__."""

events = []


class DataDescriptor:
    def __init__(self, scale):
        self.scale = scale
        self.name = None

    def __get__(self, obj, owner=None):
        events.append("get:" + str(self.name))
        if obj is None:
            return self
        return obj.stored * self.scale

    def __set__(self, obj, value):
        events.append("set:" + str(self.name))
        obj.stored = value

    def __delete__(self, obj):
        events.append("del:" + str(self.name))
        obj.stored = 0

    def __set_name__(self, owner, name):
        self.name = name
        events.append("name:" + owner.__name__ + "." + name)


class NonDataDescriptor:
    def __get__(self, obj, owner=None):
        events.append("nondata")
        return "from-descriptor"


class Example:
    amount = DataDescriptor(3)
    label = NonDataDescriptor()
    plain = "plain"

    def __init__(self, value):
        self.stored = value
        self.tag = "instance"

    def method(self):
        return "method:" + self.tag


e = Example(2)
print(e.amount)
e.stored = 4
print(e.amount)
e.amount = 5
print(e.stored, e.amount)
del e.amount
print(e.stored, e.amount)
print(e.label)
e.label = "shadow"
print(e.label)
print(e.plain, Example.plain)
e.plain = "instance-plain"
print(e.plain)
e.method = "shadow-method"
print(e.method)
print(Example.amount.name, Example.amount.scale)
print(events)


class Temperature:
    def __init__(self, celsius):
        self._celsius = celsius

    @property
    def celsius(self):
        return self._celsius

    @celsius.setter
    def celsius(self, value):
        self._celsius = value

    @celsius.deleter
    def celsius(self):
        self._celsius = -100

    @property
    def doubled(self):
        return self._celsius * 2

    @property
    def quadrupled(self):
        return self.doubled * 2


t = Temperature(10)
print(t.celsius, t.doubled, t.quadrupled)
t.celsius = 25
print(t.celsius, t.doubled, t.quadrupled)
del t.celsius
print(t.celsius)
print(Temperature.celsius.fget is not None)
print(Temperature.celsius.fset is not None)


def get_x(self):
    return self._x


def set_x(self, value):
    self._x = value


def del_x(self):
    self._x = 0


class Direct:
    x = property(get_x, set_x, del_x, "x documentation")
    y = property(fget=get_x, fset=set_x)

    def __init__(self):
        self._x = 1


d = Direct()
print(d.x, d.y)
d.x = 7
print(d.x, d.y)
del d.x
print(d.x)
print(Direct.x.__doc__)
print(Direct.x.fget is get_x, Direct.x.fset is set_x)


hooks = []


class Hooked:
    def __setattr__(self, name, value):
        hooks.append("set:" + name + "=" + str(value))


class Removing:
    def __delattr__(self, name):
        hooks.append("del:" + name)


class FallsBack:
    known = "known"

    def __getattr__(self, name):
        hooks.append("get:" + name)
        return "fallback:" + name


h = Hooked()
h.alpha = 1
h.beta = "two"
r = Removing()
del r.gone
f = FallsBack()
print(f.known)
print(f.missing)
print(hooks)


class Slotted:
    __slots__ = ("left", "right")

    def __init__(self, left, right):
        self.left = left
        self.right = right

    def total(self):
        return self.left + self.right


s = Slotted(2, 3)
print(s.left, s.right, s.total())
s.left = 10
print(s.total())
del s.right
s.right = 7
print(s.total())


class EmptySlots:
    __slots__ = ()


print(type(EmptySlots()) is EmptySlots)


class SlotsFallback:
    __slots__ = ("value",)

    def __getattr__(self, name):
        return "fallback:" + name


w = SlotsFallback()
print(w.missing)
