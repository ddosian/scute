"""Differential fixture for the P7.32 pure-Python standard-library batch.

Covers the documented surface of json, re, pathlib and dataclasses. The
modules are embedded in the compiler, so no sibling files are required.
"""

import json
import re
from pathlib import PurePosixPath

from dataclasses import (
    MISSING,
    Field,
    asdict,
    astuple,
    dataclass,
    field,
    fields,
    is_dataclass,
    replace,
)

# json ---------------------------------------------------------------

print(json.dumps({"a": [1, 2, True, None], "b": "x\ny", "c": 1.5}, sort_keys=True))
print(json.dumps((1, 2, 3)))
print(json.dumps([1, 2], indent=2))
print(json.dumps({"a": 1, "b": [2, 3]}, indent=2))
print(json.dumps({"a": 1, "b": 2}, separators=(",", ":")))
print(json.dumps(True), json.dumps(False), json.dumps(None))
print(json.dumps(0.0), json.dumps(-0.0), json.dumps(float("inf")), json.dumps(float("nan")))
print(json.dumps("a\tb\"c\\d"))
print(json.loads('{"a": [1, 2], "b": true, "c": null}'))
print(json.loads('{"nested": {"x": [false, null, 3.5]}}'))
print(json.loads('"a\\nb\\t\\"c\\""'))
print(json.loads('"\\u0041\\u00e9"'))
print(json.loads("1.5"), json.loads("-12"), json.loads("0"))
print(json.loads("[]"), json.loads("{}"))

try:
    json.loads("{bad}")
except json.JSONDecodeError as error:
    print("json error", error.pos, error.msg)

# re -----------------------------------------------------------------

match = re.match(r"a(b+)c", "abbbc")
print(match.group(0), match.group(1), match.groups())
print(match.start(), match.end(), match.span(), match.span(1))
print(re.search(r"[0-9]+", "abc123def").group(0))
print(re.fullmatch(r"[a-z]+", "abc") is not None)
print(re.fullmatch(r"[a-z]+", "abc1"))
print(re.findall(r"[a-z]+", "ab 12 cd ef"))
print(re.findall(r"(a)(b)", "ab ab"))
print(re.findall(r"(a)?b", "b ab"))
print(re.sub(r"[0-9]+", "#", "a1b22c"))
print(re.sub(r"(a)(b)", r"\2\1", "ab"))
print(re.sub(r"[0-9]+", lambda found: "<" + found.group(0) + ">", "a12b3"))
print(re.subn(r"[0-9]+", "#", "a1b22c"))
print(re.split(r"[,;]", "a,b;c"))
print(re.split(r"([,;])", "a,b;c"))
print(re.compile(r"(\w+)@(\w+)").match("user@host").groups())
print(re.search(r"^abc$", "abc") is not None)
print(re.search(r"a$", "a\n") is not None)
print(re.fullmatch(r"cat|dog", "dog") is not None)
print(re.fullmatch(r"a{2,3}", "aaa") is not None)
print(re.fullmatch(r"a{2,}", "aaaa") is not None)
print(re.fullmatch(r"a{2}", "aa") is not None)
print(re.findall(r"[^0-9]+", "ab12cd"))
print(re.findall(r"\d+", "a12b3"))
print(re.split(r"\s+", "a  b\tc"))
print(re.fullmatch(r"(?:ab)+", "abab") is not None)
named = re.match(r"(?P<word>[a-z]+)-(?P<number>\d+)", "item-42")
print(named.group("word"), named.group("number"), named.groupdict())
print(named.group(1, 2))
print(re.escape("a.b*c"))
print(re.match(r"a.*b", "axxbxxb").group(0))
print(re.match(r"a+?", "aaa").group(0))
print(re.search(r"\bcat\b", "a cat!").group(0))
print(re.compile(r"b").match("abc", 1).group(0))
print(re.compile(r"b").match("abc", 1, 2).group(0))
for found in re.finditer(r"[a-z]+", "ab 12 cd"):
    print(found.group(0))

# pathlib ------------------------------------------------------------

path = PurePosixPath("a/b/c.txt")
print(path.as_posix(), path.name, path.suffix, path.stem)
print(path.parent.as_posix(), path.parent.parent.as_posix())
print(path.parts)
print((PurePosixPath("a") / "b" / "c").as_posix())
print(PurePosixPath("a").joinpath("b", "c").as_posix())
print(PurePosixPath("/x/y").is_absolute(), PurePosixPath("x").is_absolute())
print(PurePosixPath("/x/y").parent.as_posix())
print(PurePosixPath("a/b").with_suffix(".md").as_posix())
print(PurePosixPath("a/b.txt").with_name("c.md").as_posix())
print(PurePosixPath("a/b.txt").with_stem("z").as_posix())
print(PurePosixPath("a//b/./c/").as_posix())
print(PurePosixPath("a/b") == PurePosixPath("a") / "b")
print(PurePosixPath("a.b.c").suffixes)
print(PurePosixPath(".").as_posix(), PurePosixPath("/").as_posix())
print(str(PurePosixPath("a/b")))
print(PurePosixPath("a/b").parents[0].as_posix(), len(PurePosixPath("a/b").parents))
print(PurePosixPath("a/b").parts, PurePosixPath(".").parts, PurePosixPath("/").parts)
print((PurePosixPath("x") / PurePosixPath("y")).as_posix())
print((PurePosixPath("a") / "/b").as_posix())
print(PurePosixPath("/a/b").anchor, PurePosixPath("a/b").anchor, PurePosixPath("/a/b").drive, PurePosixPath("/a/b").root)
print(PurePosixPath("/a").parent.as_posix(), PurePosixPath("a").parent.as_posix())
print(PurePosixPath("p/q").as_posix())

# dataclasses --------------------------------------------------------


@dataclass
class Point:
    __annotations__ = {"x": int, "y": int}
    x = 0
    y = 0


point = Point(1, 2)
print(point.x, point.y)
print(point)
print(repr(point))
print(point == Point(1, 2), point == Point(1, 3))
print(Point.__name__)
print([item.name for item in fields(point)])
print([item.name for item in fields(Point)])
print(asdict(point))
print(astuple(point))
print(replace(point, y=9))
print(is_dataclass(point), is_dataclass(Point), is_dataclass(3))


@dataclass
class Bag:
    __annotations__ = {"items": list, "label": str}
    items = field(default_factory=list)
    label = "bag"


bag = Bag()
bag.items.append(1)
print(bag.items, bag.label)
print(bag)
print(Bag(label="x").label)


@dataclass
class Config:
    __annotations__ = {"host": str, "port": int}
    host = "localhost"
    port = field(default=80)


print(Config())
print(Config(port=8080))


@dataclass
class Line:
    __annotations__ = {"start": Point, "end": Point}
    start = None
    end = None


print(Line(Point(0, 0), Point(1, 1)))
print([Point(2, 3), Point(4, 5)])
print(asdict(Line(Point(0, 0), Point(1, 1))))


@dataclass
class Box:
    __annotations__ = {"values": list}
    values = field(default_factory=list)


print(Box([Point(2, 3)]))
print(asdict(Box([Point(2, 3)])))


@dataclass()
class Empty:
    __annotations__ = {}


print(Empty())
print(Empty() == Empty())
print(isinstance(Point(1, 2), Point))
print(Point is Point)
print(MISSING is MISSING)
