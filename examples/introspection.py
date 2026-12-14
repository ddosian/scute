"""`type`, `isinstance`, `getattr`/`setattr`, `vars` and `dir`."""


class Point:
    kind = "2d"

    def __init__(self, x, y):
        self.x = x
        self.y = y

    def total(self):
        return self.x + self.y


point = Point(2, 3)

print(type(point) is Point)
print(isinstance(point, Point))
print(issubclass(Point, object))
print(Point.__dict__["kind"])

print(getattr(point, "x"))
setattr(point, "z", 7)
print(point.z)
print(getattr(point, "missing", "default"))

print(vars(point)["x"], vars(point)["y"], vars(point)["z"])
print("kind" in dir(point), "total" in dir(point), "x" in dir(point))

point.dynamic = "monkey patched"
print(point.dynamic)
print(vars(point)["dynamic"])
