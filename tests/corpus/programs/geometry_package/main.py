"""Geometry package demonstration: shapes, distances, areas and reports.

The geometry package is split across modules that use relative imports. The
entry point builds a deterministic shape collection, catches validation errors
and prints a ranked report.
"""

from geometry import Circle, GeometryError, Point, Rectangle, Triangle, summarize
from geometry.models import Segment

points = [Point(0, 0), Point(3, 4), Point(3, 0)]
print("points:", points)
print("distance:", points[0].distance_to(points[1]))
print("point sum:", points[0] + points[1])
print("segment:", Segment(Point(0, 0), Point(6, 8)))

shapes = [
    Rectangle(Point(0, 0), 4, 3),
    Circle(Point(1, 2), 2),
    Triangle(Point(0, 0), Point(3, 0), Point(0, 4)),
    Rectangle(Point(-2, -2), 2.5, 6),
    Circle(Point(0, 0), 0.5),
]

for shape in shapes:
    print(shape.describe())

print("shape count:", len(shapes))
print("total area:", f"{sum(shape.area() for shape in shapes):.4f}")

lines = summarize(shapes)
for line in lines:
    print("  " + line)

try:
    Circle(Point(0, 0), 0)
except GeometryError as error:
    print("invalid circle:", error)

try:
    Rectangle(Point(0, 0), -1, 2)
except GeometryError as error:
    print("invalid rectangle:", error)

try:
    Triangle(Point(0, 0), Point(1, 1), Point(2, 2))
except GeometryError as error:
    print("degenerate triangle:", error)

print("isinstance checks:", isinstance(shapes[0], Rectangle), isinstance(shapes[0], Circle))
print("mro names:", [cls.__name__ for cls in Triangle.__mro__])
print("circle radius property:", shapes[1].radius, "diameter:", shapes[1].diameter)
shapes[1].radius = 3
print("resized circle area:", f"{shapes[1].area():.2f}")
print("segment midpoint:", Segment(Point(0, 0), Point(4, 6)).midpoint)
print("report lines:", len(lines))
