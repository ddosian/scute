package native_test

import (
	"testing"
)

// TestNativeMutatedContainerTypeIdentity covers type identity for a dict or set
// that grew after creation. Growth leaves a kind-13 superseded record at the old
// address, so type(), isinstance(), class patterns and their __name__ must all
// resolve the record to the live object instead of reporting an unknown kind.
func TestNativeMutatedContainerTypeIdentity(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `empty = {}
empty["a"] = 1

literal = {"x": 1}
literal["y"] = 2

loop = {}
i = 0
while i < 6:
    loop[i] = i * i
    i += 1

items = set()
items.add("a")

grown_set = set()
j = 0
while j < 6:
    grown_set.add(j)
    j += 1

print(type(empty).__name__, isinstance(empty, dict), type(empty) is dict)
print(type(literal).__name__, isinstance(literal, dict), literal)
print(type(loop).__name__, isinstance(loop, dict), len(loop), loop[5])
print(type(items).__name__, isinstance(items, set), items)
print(type(grown_set).__name__, isinstance(grown_set, set), len(grown_set), sorted(grown_set))
print(isinstance(empty, (list, set)), isinstance(empty, (list, dict)))
print(type(empty).__qualname__, repr(type(items)))

nested = {"mapping": empty, "entries": [items], "pair": (items, empty)}
print(type(nested["mapping"]).__name__, type(nested["entries"][0]).__name__)
print(type(nested["pair"][0]).__name__, type(nested["pair"][1]).__name__)

alias = empty
empty["b"] = 2
print(alias is empty, alias is nested["mapping"], len(alias), type(alias).__name__)

def add_key(mapping):
    mapping["c"] = 3
    return mapping

returned = add_key(empty)
print(alias is returned, type(returned).__name__, isinstance(returned, dict), sorted(returned))
print(len(alias), sorted(alias.keys()), "a" in alias, alias.get("b"))

match empty:
    case dict():
        print("mapping pattern", type(empty).__name__)
    case _:
        print("no match")
`)
	want := `dict True True
dict True {'x': 1, 'y': 2}
dict True 6 25
set True {'a'}
set True 6 [0, 1, 2, 3, 4, 5]
False True
dict <class 'set'>
dict set
set dict
True True 2 dict
True dict True ['a', 'b', 'c']
3 ['a', 'b', 'c'] True 2
mapping pattern dict
`
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeSupersededAliasReachability checks that every stale alias of a grown
// dict or set still reaches the live object through the superseded record, not
// just the alias type identity resolves for.
func TestNativeSupersededAliasReachability(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def fill(target, count):
    i = 0
    while i < count:
        target[i] = i
        i += 1

original = {}
alias = original
fill(original, 8)
print(alias is original, len(alias), alias[7], type(alias).__name__)

holder = {"inner": original}
alias2 = holder["inner"]
original[99] = "late"
print(alias2[99], alias2 is alias, len(alias2), type(alias2).__name__)

s = set()
s_alias = s
k = 0
while k < 8:
    s.add(k)
    k += 1
print(s_alias is s, len(s_alias), sorted(s_alias), type(s_alias).__name__)
print(s == s_alias, original == alias2)
`)
	want := `True 8 7 dict
late True 9 dict
True 8 [0, 1, 2, 3, 4, 5, 6, 7] set
True True
`
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}
