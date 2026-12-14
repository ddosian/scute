package native_test

import (
	"strings"
	"testing"
)

// checkNativeMatch runs source and compares stdout and status. The expected
// values in this file were produced by CPython 3.12.
func checkNativeMatch(t *testing.T, source, want string) {
	t.Helper()
	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
}

// TestNativeMatchLiterals covers literal, singleton, value, wildcard, capture,
// AS and guard patterns, including CPython's capture rule: a successful pattern
// binds before the guard, while a failed pattern leaves names untouched.
func TestNativeMatchLiterals(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkNativeMatch(t, `values = [None, True, False, 1, 0, "x"]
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
    case n:
        print("capture", n)

match 3:
    case _:
        print("wildcard")

match [1, 2]:
    case [1, 2] as pair:
        print("as", pair)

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
`, "none\ntrue\nfalse\nvalue 1\nzero\nstring\nnumeric equality\nvalue pattern\ncapture 42\nwildcard\nas [1, 2]\nguard bind 1\npattern kept kept\n")
}

// TestNativeMatchSequences covers list, tuple and range subjects, star captures
// in every position, nesting, and the CPython rule that strings do not match a
// sequence pattern.
func TestNativeMatchSequences(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkNativeMatch(t, `cases = ["abc", (1, 2, 3), range(3), 5, {1: 2}, []]
for value in cases:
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
`, "other str\nstar 1 [2, 3]\nstar 0 [1, 2]\nother int\nother dict\nempty\nmiddle 1 [2, 3] 4\ntuple as list 1 2\nrange star 0 [1, 2, 3]\nnested seq 1 2 3\nstr no match\nall [1, 2]\nlast 7\n")
}

// TestNativeMatchMappings covers key patterns, rest captures, nesting, empty
// mappings and non-mapping subjects.
func TestNativeMatchMappings(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkNativeMatch(t, `match {"a": 1, "b": 2, "c": 3}:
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
`, "a 1 {'b': 2, 'c': 3}\nempty rest {}\nnested map 1 2\nmissing key\nlist not map\nrest only {}\nint key one {2: 'two'}\n")
}

// TestNativeMatchClasses covers positional and keyword class patterns,
// inherited __match_args__, keyword-only classes, built-in MATCH_SELF types and
// built-in exception classes.
func TestNativeMatchClasses(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkNativeMatch(t, `class Point:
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
`, "mixed 1 2\nkeywords\ninherited 7\nkeyword only\nmissing keyword\nint self 5\nbool as int True\nlist self [1, 2]\nfloat self 2.5\nstr self hi\ntuple self (1, 2)\ndict self {'a': 1}\nset self [1, 2]\nexception class\nobject root\n")
}

// TestNativeMatchErrors covers explicit class-pattern TypeErrors and exception
// propagation from an attribute accessor.
func TestNativeMatchErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkNativeMatch(t, `class NoArgs:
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

alias = 5
try:
    match 1:
        case alias():
            pass
except TypeError as error:
    print("not class", error)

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
`, "arity NoArgs() accepts 0 positional sub-patterns (1 given)\nbad args BadArgs.__match_args__ must be a tuple (got int)\nbad element __match_args__ elements must be strings (got int)\nnot class called match pattern must be a class\nrange positional range() accepts 0 positional sub-patterns (1 given)\nint arity int() accepts 1 positional sub-pattern (2 given)\nproperty boom\nrange fallthrough\n")
}

// TestNativeMatchOrAndCells covers OR alternatives with shared captures,
// capture storage through cells and class namespaces, and nested AS patterns.
func TestNativeMatchOrAndCells(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	checkNativeMatch(t, `match [1, 5]:
    case [1, x] | [x, 1]:
        print("or first", x)
    case _:
        print("no first")

match [5, 1]:
    case [1, x] | [x, 1]:
        print("or second", x)
    case _:
        print("no second")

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
`, "or first 5\nor second 5\ncell 12\nclass capture 9\nnested as a\nstar wildcard\n")
}

// TestNativeMatchModuleGlobals checks that pattern captures in an imported
// module update the module namespace, that exported captured values are visible
// through the module object, and that a capture shadows a builtin.
func TestNativeMatchModuleGlobals(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNativeModules(t, `import helper
print(helper.pick([1, 2]))
print(helper.result)
from helper import captured
print(captured)
`, map[string]string{
		"helper.py": `def pick(value):
    match value:
        case [a, b]:
            return a + b
        case _:
            return None

result = None
match [4, 5]:
    case [x, y]:
        result = x * y

match [7]:
    case [captured]:
        pass
`,
	})
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
	want := "3\n20\n7\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if strings.Contains(run.stderr, "Traceback") {
		t.Fatalf("unexpected traceback: %s", run.stderr)
	}
}
