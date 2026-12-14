"""Shape hierarchy built on the geometry models."""

import math

from .errors import GeometryError
from .models import Point


class Shape:
    def __init__(self, name):
        self.name = name

    def area(self):
        raise NotImplementedError("subclass must implement area")

    def perimeter(self):
        raise NotImplementedError("subclass must implement perimeter")

    def describe(self):
        return f"{self.name}: area={self.area():.3f} perimeter={self.perimeter():.3f}"


class Rectangle(Shape):
    def __init__(self, origin, width, height):
        super().__init__("rectangle")
        if width <= 0 or height <= 0:
            raise GeometryError("rectangle sides must be positive")
        self.origin = origin
        self.width = width
        self.height = height

    def area(self):
        return self.width * self.height

    def perimeter(self):
        return 2 * (self.width + self.height)

    @property
    def corners(self):
        x = self.origin.x
        y = self.origin.y
        return [Point(x, y), Point(x + self.width, y), Point(x + self.width, y + self.height), Point(x, y + self.height)]


class Circle(Shape):
    def __init__(self, center, radius):
        super().__init__("circle")
        if radius <= 0:
            raise GeometryError("circle radius must be positive")
        self.center = center
        self._radius = radius

    @property
    def radius(self):
        return self._radius

    @radius.setter
    def radius(self, value):
        if value <= 0:
            raise GeometryError("circle radius must be positive")
        self._radius = value

    @property
    def diameter(self):
        return self._radius * 2

    def area(self):
        return math.pi * self._radius * self._radius

    def perimeter(self):
        return 2 * math.pi * self._radius


class Triangle(Shape):
    def __init__(self, a, b, c):
        super().__init__("triangle")
        double_area = abs((b.x - a.x) * (c.y - a.y) - (c.x - a.x) * (b.y - a.y))
        if double_area == 0:
            raise GeometryError("triangle vertices must not be collinear")
        self.a = a
        self.b = b
        self.c = c

    def perimeter(self):
        return self.a.distance_to(self.b) + self.b.distance_to(self.c) + self.c.distance_to(self.a)

    def area(self):
        semi = self.perimeter() / 2.0
        ab = self.a.distance_to(self.b)
        bc = self.b.distance_to(self.c)
        ca = self.c.distance_to(self.a)
        return math.sqrt(semi * (semi - ab) * (semi - bc) * (semi - ca))
