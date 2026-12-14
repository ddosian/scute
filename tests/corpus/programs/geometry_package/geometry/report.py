"""Formatting helpers for collections of shapes."""

from .models import Point
from .shapes import Rectangle, Shape


def summarize(shapes):
    lines = []
    total_area = 0.0
    total_perimeter = 0.0
    for shape in shapes:
        if not isinstance(shape, Shape):
            raise TypeError("summarize expects Shape instances")
        total_area += shape.area()
        total_perimeter += shape.perimeter()
    lines.append(f"shapes={len(shapes)} area={total_area:.3f} perimeter={total_perimeter:.3f}")

    ranked = []
    for shape in shapes:
        ranked.append((shape.area(), shape.name))
    ranked.sort()
    for area, name in ranked[::-1]:
        lines.append(f"{name}: {area:.2f}")
    return lines


def bounding_box(shapes):
    xs = []
    ys = []
    for shape in shapes:
        if isinstance(shape, Rectangle):
            for corner in shape.corners:
                xs.append(corner.x)
                ys.append(corner.y)
    if len(xs) == 0:
        return None
    return (min(xs), min(ys), max(xs), max(ys))
