"""User-defined classes and instances supported by the native bootstrap."""

global_value = "global"


class Point:
    dimensions = 2

    def __init__(self, x, y=0):
        self.x = x
        self.y = y

    def total(self):
        return self.x + self.y


class Empty:
    pass


class FromGlobal:
    value = global_value
    size = len("abcd")


p = Point(3)
q = Point(1, 4)
print(p.x, p.y, q.x, q.y)
print(Point.dimensions, p.dimensions)
print(type(p) is Point, type(q) is Point, type(p) is Empty)
print(Point.__name__, Point.__qualname__)
print(FromGlobal.value, FromGlobal.size)
print(Point.total(p), Point.total(q))

p.x = 10
print(p.x, q.x, Point.dimensions)
Point.dimensions = 3
print(p.dimensions, q.dimensions)
p.tag = "point"
print(p.tag)
del p.tag
del Point.dimensions


class Defaults:
    def __init__(self, a, b=2, *, c=3):
        self.total = a + b + c


print(Defaults(1).total, Defaults(1, 10, c=100).total)


def make(prefix):
    class Local:
        label = prefix

        def __init__(self, value):
            self.text = prefix + str(value)

    return Local


Local = make("p")
local = Local(7)
print(Local.label, local.text)

events = []


def mark(name):
    def decorate(cls):
        events.append(name)
        cls.kind = name
        return cls
    return decorate


@mark("outer")
@mark("inner")
class Decorated:
    pass


print(events, Decorated.kind)

print(Empty() is Empty())
print(type(Empty()) is Empty)
