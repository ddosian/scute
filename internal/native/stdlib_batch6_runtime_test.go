package native_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
)

// TestNativePureStdlibBatch6Itertools pins the extended itertools surface
// against CPython 3.12 results, including eager validation errors and the
// documented groupby-list/tee-buffer behaviour.
func TestNativePureStdlibBatch6Itertools(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import itertools

print(list(itertools.product([1, 2], ["a", "b"])))
print(list(itertools.product([1, 2], repeat=2)))
print(list(itertools.product()))
print(list(itertools.product("ab", repeat=0)))
print(list(itertools.product([], [1])))
try:
    itertools.product("ab", repeat=-1)
except ValueError:
    print("product negative repeat")
try:
    itertools.product("ab", repeat=1.5)
except TypeError:
    print("product repeat type")
print(list(itertools.permutations([1, 2, 3])))
print(list(itertools.permutations([1, 2, 3], 2)))
print(list(itertools.permutations("aba", 2)))
print(list(itertools.permutations("ab", 0)))
try:
    itertools.permutations([1, 2], -1)
except ValueError:
    print("permutations negative r")
try:
    itertools.permutations([1, 2], 1.5)
except TypeError:
    print("permutations r type")
print(list(itertools.combinations([1, 2, 3], 2)))
print(list(itertools.combinations([1, 2, 3], 0)))
print(list(itertools.combinations_with_replacement([1, 2], 2)))
print(list(itertools.combinations_with_replacement([1, 2], 3)))
print(list(itertools.combinations_with_replacement([1, 2], 0)))
print(list(itertools.combinations_with_replacement([], 0)))
print(list(itertools.combinations_with_replacement([], 2)))
try:
    itertools.combinations([1], -1)
except ValueError:
    print("combinations negative r")
try:
    itertools.combinations([1], None)
except TypeError:
    print("combinations r type")
print(list(itertools.accumulate([1, 2, 3])))
print(list(itertools.accumulate([1, 2, 3], initial=10)))
print(list(itertools.accumulate([1, 2, 3], initial=None)))
print(list(itertools.accumulate([1, 2, 3], lambda a, b: a * b)))
print(list(itertools.accumulate([], initial=7)))
print(list(itertools.accumulate([], )))
print(list(itertools.starmap(lambda a, b: a + b, [(1, 2), (3, 4)])))
for key, group in itertools.groupby("AAABBBCCDAAB"):
    print(key, list(group))
for key, group in itertools.groupby([1, 2, 3, 4], lambda x: x % 2):
    print(key, list(group))
a, b = itertools.tee([1, 2, 3])
print(next(a), next(b), list(a), list(b))
ta, tb, tc = itertools.tee([10, 20, 30], 3)
print(next(tc), next(ta), next(tb), list(tc), list(ta), list(tb))
src = itertools.count(5)
x, y = itertools.tee(src)
print(next(x), next(x), next(y), next(x), next(y))
print(list(itertools.islice(itertools.cycle([1, 2]), 5)))
print(list(itertools.cycle([])))
print(list(itertools.compress("ABCDEF", [1, 0, 1, 0, 1, 1])))
print(list(itertools.compress("ABCDEF", [1])))
print(list(itertools.compress("A", [1, 1])))
print(list(itertools.pairwise([1, 2, 3, 4])))
print(list(itertools.pairwise([])))
print(list(itertools.pairwise([1])))
print(list(itertools.batched([1, 2, 3, 4, 5], 2)))
print(list(itertools.batched([], 2)))
print(list(itertools.batched([1, 2], 1)))
try:
    itertools.batched([1, 2], 0)
except ValueError:
    print("batched zero")
print(list(itertools.tee([], 0)))
`)
	want := `[(1, 'a'), (1, 'b'), (2, 'a'), (2, 'b')]
[(1, 1), (1, 2), (2, 1), (2, 2)]
[()]
[()]
[]
product negative repeat
product repeat type
[(1, 2, 3), (1, 3, 2), (2, 1, 3), (2, 3, 1), (3, 1, 2), (3, 2, 1)]
[(1, 2), (1, 3), (2, 1), (2, 3), (3, 1), (3, 2)]
[('a', 'b'), ('a', 'a'), ('b', 'a'), ('b', 'a'), ('a', 'a'), ('a', 'b')]
[()]
permutations negative r
permutations r type
[(1, 2), (1, 3), (2, 3)]
[()]
[(1, 1), (1, 2), (2, 2)]
[(1, 1, 1), (1, 1, 2), (1, 2, 2), (2, 2, 2)]
[()]
[()]
[]
combinations negative r
combinations r type
[1, 3, 6]
[10, 11, 13, 16]
[1, 3, 6]
[1, 2, 6]
[7]
[]
[3, 7]
A ['A', 'A', 'A']
B ['B', 'B', 'B']
C ['C', 'C']
D ['D']
A ['A', 'A']
B ['B']
1 [1]
0 [2]
1 [3]
0 [4]
1 1 [2, 3] [2, 3]
10 10 10 [20, 30] [20, 30] [20, 30]
5 6 5 7 6
[1, 2, 1, 2, 1]
[]
['A', 'C', 'E', 'F']
['A']
['A']
[(1, 2), (2, 3), (3, 4)]
[]
[]
[(1, 2), (3, 4), (5,)]
[]
[(1,), (2,)]
batched zero
[]
`
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativePureStdlibBatch6BatchedStrict covers the keyword-only strict
// argument, including the incomplete-batch ValueError.
func TestNativePureStdlibBatch6BatchedStrict(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import itertools

print(list(itertools.batched([1, 2, 3, 4], 2, strict=True)))
print(list(itertools.batched([], 2, strict=True)))
try:
    list(itertools.batched([1, 2, 3], 2, strict=True))
except ValueError as error:
    print("strict", str(error))
try:
    itertools.batched([1], 0)
except ValueError as error:
    print("zero", str(error))
`)
	want := "[(1, 2), (3, 4)]\n[]\nstrict batched(): incomplete batch\nzero n must be at least one\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativePureStdlibBatch6Functools pins lru_cache, cache, cmp_to_key and
// total_ordering against CPython 3.12 results.
func TestNativePureStdlibBatch6Functools(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import functools

calls = [0]

@functools.lru_cache(maxsize=2)
def double(x):
    calls[0] += 1
    return x * 2

print(double(1), double(2), double(1), double(3), double(1), double(2), calls[0])
print(double(x=4), double(x=4), calls[0])

@functools.lru_cache
def add(a, b=0):
    return a + b

print(add(1), add(1, 2), add(a=1, b=2), add(1, b=2))

@functools.lru_cache(maxsize=None)
def identity(x):
    return x

print(identity(5), identity(5))

typed_calls = [0]

@functools.lru_cache(typed=True)
def typed(x):
    typed_calls[0] += 1
    return type(x).__name__

print(typed(1), typed(1.0), typed(True), typed_calls[0])

@functools.cache
def cached(x):
    return x + 1

print(cached(3), cached(3))
try:
    functools.lru_cache(maxsize="x")
except TypeError:
    print("bad maxsize")


def compare(a, b):
    if a < b:
        return -1
    if a > b:
        return 1
    return 0

key = functools.cmp_to_key(compare)
print(key(1) < key(2), key(2) < key(1), key(1) == key(1), key(1) <= key(1), key(2) >= key(1), key(1) != key(2))

@functools.total_ordering
class Score:
    def __init__(self, value):
        self.value = value
    def __eq__(self, other):
        return isinstance(other, Score) and self.value == other.value
    def __lt__(self, other):
        return self.value < other.value

print(Score(1) < Score(2), Score(1) <= Score(1), Score(2) > Score(1), Score(2) >= Score(2))

@functools.total_ordering
class ByLe:
    def __init__(self, value):
        self.value = value
    def __eq__(self, other):
        return isinstance(other, ByLe) and self.value == other.value
    def __le__(self, other):
        return self.value <= other.value

print(ByLe(1) < ByLe(2), ByLe(2) > ByLe(1), ByLe(1) >= ByLe(1), ByLe(1) <= ByLe(2))

@functools.total_ordering
class ByGt:
    def __init__(self, value):
        self.value = value
    def __eq__(self, other):
        return isinstance(other, ByGt) and self.value == other.value
    def __gt__(self, other):
        return self.value > other.value

print(ByGt(1) < ByGt(2), ByGt(2) > ByGt(1), ByGt(1) >= ByGt(1), ByGt(1) <= ByGt(2))

@functools.total_ordering
class ByGe:
    def __init__(self, value):
        self.value = value
    def __eq__(self, other):
        return isinstance(other, ByGe) and self.value == other.value
    def __ge__(self, other):
        return self.value >= other.value

print(ByGe(1) < ByGe(2), ByGe(2) > ByGe(1), ByGe(1) >= ByGe(1), ByGe(1) <= ByGe(2))

try:
    @functools.total_ordering
    class Empty:
        pass
except ValueError:
    print("total_ordering requires root")
`)
	want := `2 4 2 6 2 4 4
8 8 5
1 3 3 3
5 5
int float bool 3
4 4
bad maxsize
True False True True True True
True True True True
True True True True
True True True True
True True True True
total_ordering requires root
`
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativePureStdlibBatch6Regex pins the re flags, backreferences,
// lookahead, named backreference and replacement behaviour against CPython
// 3.12. Unsupported syntaxes are checked as explicit re.error rejections.
func TestNativePureStdlibBatch6Regex(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import re

print(re.compile("a").flags, re.compile("a", re.I).flags, re.compile("a", re.A).flags)
print((re.compile("abc", re.M | re.S).flags & (re.M | re.S)) == (re.M | re.S))
print(re.I == 2, re.M == 8, re.S == 16, re.X == 64, re.A == 256, re.U == 32, re.NOFLAG == 0, re.TEMPLATE == 1)
print(re.findall("a", "A a A", re.I))
print(re.match("a", "A", re.I).group(0))
print(re.findall(r"[a-z]+", "AbC dEf", re.I))
print(re.search(r"\bcat\b", "a CAT!", re.I).group(0))
print(re.search(r"(a)\1", "aA", re.I).group(0))
print(re.search(r"(\w+)=\1", "xx=xx").group(1))
print(re.fullmatch(r"\d+", "123", re.A).group(0))
print(re.findall(r"^a", "a\nba\na", re.M))
print(re.findall(r"^a", "a\nba\na"))
print(re.findall(r"a$", "a\nba\na", re.M))
print(re.findall(r"\Aa", "a\na", re.M))
print(re.fullmatch(r"a.b", "a\nb", re.S) is not None)
print(re.fullmatch(r"a.b", "a\nb") is not None)
print(re.findall(r"a . b", "ab a b", re.X))
print(re.findall(r"a b", "a b", re.X))
print(re.findall(r"a\ b", "a b", re.X))
print(re.findall(r"\#", "#", re.X))
print(re.findall("# note\nx", "x", re.X))
print(re.search(r"[a z]", " ", re.X).group(0))
print(re.match(r"(?=a)a", "a").group(0))
print(re.match(r"(?!(a))b", "b").groups())
print(re.search(r"(?=(a))a", "a").group(1))
print(re.search(r"(?P<w>\w+) (?P=w)", "hi hi").group("w"))
print(re.sub(r"(a)?b", r"[\1]", "b"))
print(re.sub(r"(a)?b", lambda m: "[" + str(m.group(1)) + "]", "b"))
print(re.sub(r"(a)(b)", r"\2\1", "ab"))
print(re.sub(r"(?P<first>\w+) (?P=first)", r"\g<first>!", "hi hi"))
print(re.sub(r"[0-9]+", "#", "a1b2c3d4", count=2))
print(re.subn(r"[0-9]+", "#", "a1b2", flags=re.I))
p = re.compile(r"(?P<word>[a-z]+)-(\d+)", re.I)
m = p.match("Ab-12")
print(m.group(0), m.group(1, 2), m.groupdict(), p.groups, p.groupindex)
print(p.match("xAb-12", 1).group(0))
print(re.compile(p) is p)
try:
    re.compile(p, re.I)
except ValueError:
    print("compiled pattern flags rejected")
for bad in ["(?<=a)b", "(?<!a)b", "(?i:a)", "a++", r"\q", r"\1"]:
    try:
        re.compile(bad)
        print("accepted", bad)
    except re.error:
        print("rejected", bad)
try:
    re.compile("a", re.A | re.U)
except ValueError:
    print("ASCII and UNICODE conflict")
try:
    re.compile("a", re.L)
except ValueError:
    print("LOCALE rejected")
print(re.findall(r"\s+", "a\x0cb\x0bc"))
`)
	want := `32 34 256
True
True True True True True True True True
['A', 'a', 'A']
A
['AbC', 'dEf']
CAT
aA
xx
123
['a', 'a']
['a']
['a', 'a', 'a']
['a']
True
False
['a b']
[]
['a b']
['#']
['x']
 
a
(None,)
a
hi
[]
[None]
ba
hi!
a#b#c3d4
('a#b#', 2)
Ab-12 ('Ab', '12') {'word': 'Ab'} 2 {'word': 1}
Ab-12
True
compiled pattern flags rejected
rejected (?<=a)b
rejected (?<!a)b
rejected (?i:a)
rejected a++
rejected \q
rejected \1
ASCII and UNICODE conflict
LOCALE rejected
['\x0c', '\x0b']
`
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativePureStdlibBatch6OrderedDict pins OrderedDict ordering, equality,
// move/pop behaviour, repr and update semantics against CPython 3.12.
func TestNativePureStdlibBatch6OrderedDict(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `from collections import OrderedDict, Counter, defaultdict

od = OrderedDict([("a", 1), ("b", 2)])
print(od, len(od), list(od), od["a"], od.get("z"), od.get("z", 9))
od["c"] = 3
print(list(od.items()), list(od.keys()), list(od.values()))
od.move_to_end("a")
print(list(od.items()))
od.move_to_end("c", last=False)
print(list(od.items()))
print(od.popitem(), list(od.items()))
print(od.popitem(last=False), list(od.items()))
od["a"] = 1
od["b"] = 2
print(od == OrderedDict([("a", 1), ("b", 2)]))
print(od == OrderedDict([("b", 2), ("a", 1)]))
print(od == {"b": 2, "a": 1})
print(od == {"a": 1})
print(od.setdefault("a", 9), od.setdefault("z", 5), od.pop("z"), od.pop("missing", 7))
print(list(od.__reversed__()))
copy = od.copy()
copy["q"] = 8
print(list(od.items()), list(copy.items()), repr(OrderedDict()), repr(OrderedDict(a=1, b=2)))
od.update({"x": 10}, y=20)
print(list(od.items()))
print(OrderedDict(Counter("aab")))
print(OrderedDict(defaultdict(None, {"k": 1})))
od.clear()
print(od, len(od))
try:
    od.popitem()
except KeyError:
    print("popitem empty")
try:
    od.move_to_end("missing")
except KeyError:
    print("move missing")
try:
    ob = OrderedDict()
    ob["gone"]
except KeyError:
    print("missing key")
reinserted = OrderedDict([("x", 1), ("y", 2), ("z", 3)])
del reinserted["y"]
reinserted["y"] = 4
print(list(reinserted.items()))
reinserted.move_to_end("x", last=False)
print(list(reinserted.items()))
`)
	want := `OrderedDict({'a': 1, 'b': 2}) 2 ['a', 'b'] 1 None 9
[('a', 1), ('b', 2), ('c', 3)] ['a', 'b', 'c'] [1, 2, 3]
[('b', 2), ('c', 3), ('a', 1)]
[('c', 3), ('b', 2), ('a', 1)]
('a', 1) [('c', 3), ('b', 2)]
('c', 3) [('b', 2)]
False
True
True
False
1 5 5 7
['a', 'b']
[('b', 2), ('a', 1)] [('b', 2), ('a', 1), ('q', 8)] OrderedDict() OrderedDict({'a': 1, 'b': 2})
[('b', 2), ('a', 1), ('x', 10), ('y', 20)]
OrderedDict({'a': 2, 'b': 1})
OrderedDict({'k': 1})
OrderedDict() 0
popitem empty
move missing
missing key
[('x', 1), ('z', 3), ('y', 4)]
[('x', 1), ('z', 3), ('y', 4)]
`
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativePureStdlibBatch6ExplicitErrors covers uncaught failure paths that
// must stay explicit rather than silently bypassing checks.
func TestNativePureStdlibBatch6ExplicitErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name: "lru_cache unhashable argument",
			source: `import functools

@functools.lru_cache(maxsize=None)
def identity(x):
    return x

identity([1])
`,
			message: "unhashable type: 'list'",
		},
		{
			name: "lookbehind rejected",
			source: `import re
re.compile("(?<=a)b")
`,
			message: "lookbehind assertions are not supported",
		},
		{
			name: "ordereddict popitem empty",
			source: `from collections import OrderedDict
OrderedDict().popitem()
`,
			message: "dictionary is empty",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status == 0 {
				t.Fatalf("program succeeded; stdout %q", run.stdout)
			}
			if !strings.Contains(run.stderr, test.message) {
				t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
			}
		})
	}
}

// TestNativePureStdlibBatch6CompileDiagnostics checks the newly added from
// imports compile while still-absent names fail explicitly at compile time.
func TestNativePureStdlibBatch6CompileDiagnostics(t *testing.T) {
	t.Parallel()

	res, err := compiler.New().Compile(context.Background(), compiler.Options{
		Filename: "stdlib_batch6_accept.py",
		Source: []byte(`from collections import OrderedDict
from functools import cache, cmp_to_key, lru_cache, total_ordering
from itertools import accumulate, batched, combinations, combinations_with_replacement, compress, cycle, groupby, pairwise, permutations, product, starmap, tee
from re import ASCII, DOTALL, IGNORECASE, MULTILINE, NOFLAG, TEMPLATE, UNICODE, VERBOSE
`),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("compilation failed: %+v", res.Diagnostics)
	}

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "update_wrapper is unavailable",
			source:  "from functools import update_wrapper\n",
			message: `cannot import name "update_wrapper" from built-in module "functools"`,
		},
		{
			name:    "collections UserDict is unavailable",
			source:  "from collections import UserDict\n",
			message: `cannot import name "UserDict" from built-in module "collections"`,
		},
		{
			name:    "itertools takewhile is unavailable",
			source:  "from itertools import takewhile\n",
			message: `cannot import name "takewhile" from built-in module "itertools"`,
		},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			rejected, err := compiler.New().Compile(context.Background(), compiler.Options{
				Filename: "stdlib_batch6_reject.py",
				Source:   []byte(test.source),
			})
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			if !rejected.HasErrors() {
				t.Fatalf("compilation succeeded, want a diagnostic")
			}
			found := false
			for _, diag := range rejected.Diagnostics {
				if strings.Contains(diag.Message, test.message) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("diagnostics = %+v, want one containing %q", rejected.Diagnostics, test.message)
			}
		})
	}
}
