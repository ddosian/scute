"""Structural pattern matching: literals, sequences, mappings, classes, guards."""

# Literal, singleton, value, wildcard, capture and AS patterns.
values = [None, True, False, 1, 0, "x"]
for value in values:
    match value:
        case None:
            print("none")
        case True:
            print("true")
        case False:
            print("false")
        case 0:
            print("zero")
        case "x":
            print("string")
        case _:
            print("value", value)

match 1:
    case 1.0:
        print("numeric equality")
    case _:
        print("no numeric equality")


class Color:
    RED = 1


match 1:
    case Color.RED:
        print("value pattern")
    case _:
        print("no value pattern")

match 42:
    case captured:
        print("capture", captured)

match 3:
    case _:
        print("wildcard")

match [1, 2]:
    case [1, 2] as pair:
        print("as", pair)

# A failed pattern leaves an existing name untouched; a successful pattern binds
# before the guard, so a failing guard keeps the capture, exactly as CPython.
old = "old"
guard = False
match (1, 3):
    case (old, 3) if guard:
        print("guard body")
print("guard bind", old)
kept = "kept"
match (1, 2):
    case (kept, 3):
        print("bad")
print("pattern kept", kept)

# Sequence patterns over lists, tuples and ranges, with every star position.
sequence_cases = ["abc", (1, 2, 3), range(3), 5, {1: 2}, []]
for value in sequence_cases:
    match value:
        case []:
            print("empty")
        case [a]:
            print("one", a)
        case [a, *rest]:
            print("star", a, rest)
        case _:
            print("other", type(value).__name__)

match [1, 2, 3, 4]:
    case [first, *middle, last]:
        print("middle", first, middle, last)
    case _:
        print("no middle")

match (1, 2):
    case [a, b]:
        print("tuple as list", a, b)

match range(4):
    case [a, *rest]:
        print("range star", a, rest)

match [1, [2, 3]]:
    case [a, [b, c]]:
        print("nested seq", a, b, c)

match "abc":
    case [_, _, _]:
        print("str seq")
    case _:
        print("str no match")

match [1, 2]:
    case [*all]:
        print("all", all)

match (7,):
    case [*_, x]:
        print("last", x)

# Mapping patterns: key patterns, rest captures, nesting and non-mapping
# subjects.
match {"a": 1, "b": 2, "c": 3}:
    case {"a": x, **rest}:
        print("a", x, rest)
    case _:
        print("no")

match {"a": 1}:
    case {"a": 1, **rest}:
        print("empty rest", rest)

match {"x": [1, 2]}:
    case {"x": [a, b]}:
        print("nested map", a, b)

match {"a": 1}:
    case {"b": x}:
        print("no")
    case _:
        print("missing key")

match [1, 2]:
    case {1: x}:
        print("no")
    case _:
        print("list not map")

match {}:
    case {**rest}:
        print("rest only", rest)

match {1: "one", 2: "two"}:
    case {1: first, **rest}:
        print("int key", first, rest)


# Class patterns: positional, keyword, mixed, inherited __match_args__, the
# built-in MATCH_SELF types and a built-in exception class.
class Point:
    __match_args__ = ("x", "y")

    def __init__(self, x, y):
        self.x = x
        self.y = y


match Point(1, 2):
    case Point(1, y=2) as point:
        print("mixed", point.x, point.y)
    case _:
        print("no mixed")

match Point(0, 0):
    case Point(x=0, y=0):
        print("keywords")
    case _:
        print("no keywords")


class Base:
    __match_args__ = ("value",)

    def __init__(self, value):
        self.value = value


class Child(Base):
    pass


match Child(7):
    case Child(value):
        print("inherited", value)
    case _:
        print("no inherited")


class Tagged:
    def __init__(self):
        self.name = "tag"


match Tagged():
    case Tagged(name="tag"):
        print("keyword only")
    case _:
        print("no keyword only")

match Point(1, 2):
    case Point(z=1):
        print("no missing keyword")
    case _:
        print("missing keyword")

match 5:
    case int(x):
        print("int self", x)
    case _:
        print("no int self")

match True:
    case int(x):
        print("bool as int", x)
    case _:
        print("no bool as int")

match [1, 2]:
    case list(x):
        print("list self", x)
    case _:
        print("no list self")

match 2.5:
    case float(x):
        print("float self", x)
    case _:
        print("no float self")

match "hi":
    case str(x):
        print("str self", x)
    case _:
        print("no str self")

match (1, 2):
    case tuple(x):
        print("tuple self", x)
    case _:
        print("no tuple self")

match {"a": 1}:
    case dict(x):
        print("dict self", x)
    case _:
        print("no dict self")

match {1, 2}:
    case set(x):
        print("set self", sorted(x))
    case _:
        print("no set self")

match ValueError("bad"):
    case Exception():
        print("exception class")
    case _:
        print("no exception class")

match 1:
    case object():
        print("object root")
    case _:
        print("no object root")

# OR patterns bind the same names in every alternative.
match [1, 5]:
    case [1, x] | [x, 1]:
        print("or first", x)
    case _:
        print("no first")

match [5, 1]:
    case [1, x] | [x, 1]:
        print("or second", x)
    case _:
        print("no second")

# Captures stored through a closure cell and through a class namespace.
def outer(value):
    match value:
        case [a, b]:
            def inner():
                return a * b

            return inner()
    return None


print("cell", outer([3, 4]))


class Box:
    match [9]:
        case [value]:
            pass


print("class capture", Box.value)

match (1, "a"):
    case (1, str() as text):
        print("nested as", text)
    case _:
        print("no nested as")

match [1, 2, 3]:
    case [1, *_, 3]:
        print("star wildcard")
    case _:
        print("no star wildcard")

# Invalid class patterns raise TypeError with CPython's message; missing
# attributes simply make the pattern fail.
class NoArgs:
    pass


try:
    match NoArgs():
        case NoArgs(1):
            pass
except TypeError as error:
    print("arity", error)


class BadArgs:
    __match_args__ = 5


try:
    match BadArgs():
        case BadArgs(1):
            pass
except TypeError as error:
    print("bad args", error)


class BadElement:
    __match_args__ = (1,)


try:
    match BadElement():
        case BadElement(1):
            pass
except TypeError as error:
    print("bad element", error)


# The class-pattern diagnostic wording changed after CPython 3.12, so the
# fixture records the stable part instead of pinning one version's message.
alias = 5
try:
    match 1:
        case alias():
            pass
except TypeError:
    print("not class")

try:
    match range(3):
        case range(1):
            pass
except TypeError as error:
    print("range positional", error)

try:
    match 1:
        case int(1, 2):
            pass
except TypeError as error:
    print("int arity", error)


class Boom:
    @property
    def value(self):
        raise ValueError("boom")


try:
    match Boom():
        case Boom(value=1):
            pass
except ValueError as error:
    print("property", error)

match 1:
    case range(1):
        print("range no match")
    case _:
        print("range fallthrough")
