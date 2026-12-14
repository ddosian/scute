"""Basic geometric models: points and segments."""

import math


class Point:
    def __init__(self, x, y):
        self.x = x
        self.y = y

    def distance_to(self, other):
        dx = self.x - other.x
        dy = self.y - other.y
        return math.sqrt(dx * dx + dy * dy)

    def __add__(self, other):
        return Point(self.x + other.x, self.y + other.y)

    def __eq__(self, other):
        return isinstance(other, Point) and self.x == other.x and self.y == other.y

    def __repr__(self):
        return f"Point({self.x}, {self.y})"


class Segment:
    def __init__(self, start, end):
        self.start = start
        self.end = end

    @property
    def length(self):
        return self.start.distance_to(self.end)

    @property
    def midpoint(self):
        return Point((self.start.x + self.end.x) / 2.0, (self.start.y + self.end.y) / 2.0)

    def __repr__(self):
        return f"Segment({self.start}, {self.end})"
