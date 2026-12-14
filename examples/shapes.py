"""Classes, inheritance, `super()`, properties and operator overloading."""


class Shape:
    def __init__(self, name):
        self.name = name

    def area(self):
        return 0

    def describe(self):
        return f"{self.name} with area {self.area():.2f}"


class Rectangle(Shape):
    def __init__(self, width, height):
        super().__init__("rectangle")
        self.width = width
        self.height = height

    def area(self):
        return self.width * self.height


class Square(Rectangle):
    def __init__(self, side):
        super().__init__(side, side)
        self.name = "square"

    @property
    def side(self):
        return self.width

    @side.setter
    def side(self, value):
        self.width = value
        self.height = value

    @property
    def perimeter(self):
        return 4 * self.width


shape = Shape("abstract")
rectangle = Rectangle(3, 4)
square = Square(5)

print(shape.describe())
print(rectangle.describe())
print(square.describe())
print(square.perimeter)

square.side = 6
print(square.area())
print(square.side)

print(isinstance(square, Rectangle), isinstance(square, Shape))
print(issubclass(Square, Shape))


class Vector:
    def __init__(self, x, y):
        self.x = x
        self.y = y

    def __add__(self, other):
        return Vector(self.x + other.x, self.y + other.y)

    def __eq__(self, other):
        return isinstance(other, Vector) and self.x == other.x and self.y == other.y

    def __len__(self):
        return 2


a = Vector(1, 2)
b = Vector(3, 4)
c = a + b
print(c.x, c.y)
print(c == Vector(4, 6), c == a)
print(len(c))
