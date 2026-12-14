"""A shape hierarchy: inheritance, properties, dunders and polymorphism.

A base class defines the protocol, subclasses override `area` and
`perimeter`, a property validates mutation, and `__repr__`/`__add__` show
user-defined object behaviour.
"""

import math


class Shape:
    def __init__(self, name):
        self.name = name

    def area(self):
        return 0.0

    def perimeter(self):
        return 0.0

    def describe(self):
        return f"{self.name}: area {self.area():.2f}, perimeter {self.perimeter():.2f}"

    def __repr__(self):
        return f"<{self.name}>"


class Rectangle(Shape):
    def __init__(self, width, height):
        super().__init__("rectangle")
        self.width = width
        self.height = height

    def area(self):
        return self.width * self.height

    def perimeter(self):
        return 2 * (self.width + self.height)


class Square(Rectangle):
    def __init__(self, side):
        super().__init__(side, side)
        self.name = "square"

    @property
    def side(self):
        return self.width

    @side.setter
    def side(self, value):
        if value <= 0:
            raise ValueError("side must be positive")
        self.width = value
        self.height = value


class Circle(Shape):
    def __init__(self, radius):
        super().__init__("circle")
        self.radius = radius

    def area(self):
        return math.pi * self.radius * self.radius

    def perimeter(self):
        return 2 * math.pi * self.radius


class Triangle(Shape):
    def __init__(self, a, b, c):
        super().__init__("triangle")
        self.a = a
        self.b = b
        self.c = c

    def perimeter(self):
        return self.a + self.b + self.c

    def area(self):
        s = self.perimeter() / 2
        return math.sqrt(s * (s - self.a) * (s - self.b) * (s - self.c))


class Vector:
    def __init__(self, x, y):
        self.x = x
        self.y = y

    def __add__(self, other):
        return Vector(self.x + other.x, self.y + other.y)

    def __eq__(self, other):
        return isinstance(other, Vector) and self.x == other.x and self.y == other.y

    def __repr__(self):
        return f"Vector({self.x}, {self.y})"


shapes = [Rectangle(3, 4), Square(5), Circle(2), Triangle(3, 4, 5)]
for shape in shapes:
    print(shape.describe())

print("shapes:", len(shapes))
print("types:", [type(shape).__name__ for shape in shapes])
print("all shapes:", isinstance(shapes[0], Shape), isinstance(3, Shape))

total_area = 0.0
for shape in shapes:
    total_area += shape.area()
print(f"total area: {total_area:.2f}")

square = shapes[1]
print("square side:", square.side)
square.side = 6
print("square area after resize:", square.area())
try:
    square.side = -1
except ValueError as error:
    print("rejected:", error)

print("repr:", repr(shapes[0]), repr(square))
print("mro:", [kind.__name__ for kind in Square.__mro__])

v1 = Vector(1, 2)
v2 = Vector(3, 4)
print("vector sum:", v1 + v2)
print("vector equality:", v1 + v2 == Vector(4, 6), v1 == v2)

circle = Circle(1)
print(f"unit circle: {circle.area():.4f}")
