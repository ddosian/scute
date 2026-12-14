"""Geometry package exporting models, shapes and reporting."""

from .models import Point, Segment
from .shapes import Circle, Rectangle, Shape, Triangle
from .errors import GeometryError
from .report import summarize

__all__ = [
    "Point",
    "Segment",
    "Shape",
    "Rectangle",
    "Circle",
    "Triangle",
    "GeometryError",
    "summarize",
]
