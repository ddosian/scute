package native_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
)

// TestNativePureStdlibModules checks that the P7.31 modules are found as
// built-in modules without any local file and that their documented surface
// runs.
func TestNativePureStdlibModules(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import functools
import itertools
import collections
from collections import Counter, defaultdict, deque
from functools import partial, reduce
from itertools import chain, count, islice, repeat

print(functools.reduce(lambda a, b: a + b, [1, 2, 3]))
print(partial(lambda a, b: a * b, 6)(7))
print(list(islice(count(1), 4)))
print(list(chain([1], [2, 3])))
print(list(repeat("x", 2)))
print(sorted(Counter("aab").items()))
values = defaultdict(lambda: 0)
values["k"] += 5
print(values["k"], values["missing"])
queue = deque([1, 2])
queue.appendleft(0)
print(list(queue), queue.popleft())
`)
	want := "6\n42\n[1, 2, 3, 4]\n[1, 2, 3]\n['x', 'x']\n[('a', 2), ('b', 1)]\n5 0\n[0, 1, 2] 0\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativePureStdlibShadowing checks that a local file with the same name
// wins over the embedded module, exactly like CPython's search path.
func TestNativePureStdlibShadowing(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNativeModules(t, `import functools
from helper import total
print(functools.MARKER)
print(total())
`, map[string]string{
		"functools.py": "MARKER = 'local'\n",
		"helper.py":    "from collections import Counter\n\ndef total():\n    return Counter('aab')['a']\n",
	})
	if run.status != 0 {
		t.Fatalf("status = %d (stderr: %s)", run.status, run.stderr)
	}
	if want := "local\n2\n"; run.stdout != want {
		t.Fatalf("stdout = %q, want %q", run.stdout, want)
	}
}

// TestNativePureStdlibCompileDiagnostics checks that unsupported modules and
// names fail explicitly instead of falling back to a host interpreter.
func TestNativePureStdlibCompileDiagnostics(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "namedtuple is unavailable",
			source:  "from collections import namedtuple\n",
			message: `cannot import name "namedtuple" from built-in module "collections"`,
		},
		{
			name:    "collections ChainMap is unavailable",
			source:  "from collections import ChainMap\n",
			message: `cannot import name "ChainMap" from built-in module "collections"`,
		},
		{
			name:    "functools name is unavailable",
			source:  "from functools import singledispatch\n",
			message: `cannot import name "singledispatch" from built-in module "functools"`,
		},
		{
			name:    "itertools name is unavailable",
			source:  "from itertools import dropwhile\n",
			message: `cannot import name "dropwhile" from built-in module "itertools"`,
		},
		{
			name:    "star import is rejected",
			source:  "from itertools import *\n",
			message: "star import from built-in module",
		},
		{
			name:    "missing embedded package submodule",
			source:  "import collections.absent\n",
			message: `cannot find module "collections.absent"`,
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			res, err := compiler.New().Compile(context.Background(), compiler.Options{
				Filename: "pure_stdlib_reject.py",
				Source:   []byte(test.source),
			})
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			if !res.HasErrors() {
				t.Fatalf("compilation succeeded, want a diagnostic")
			}
			found := false
			for _, diag := range res.Diagnostics {
				if strings.Contains(diag.Message, test.message) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("diagnostics = %+v, want one containing %q", res.Diagnostics, test.message)
			}
		})
	}
}

// TestNativePureStdlibFromImportsAreCompiled checks that from-imports are
// validated against the compiled module globals rather than a hand-written
// name table, so the module and its names agree.
func TestNativePureStdlibFromImportsAreCompiled(t *testing.T) {
	t.Parallel()

	res, err := compiler.New().Compile(context.Background(), compiler.Options{
		Filename: "pure_stdlib_accept.py",
		Source: []byte(`from collections import Counter, OrderedDict, defaultdict, deque
from functools import cache, cmp_to_key, lru_cache, partial, reduce, total_ordering, wraps
from itertools import accumulate, batched, chain, combinations, combinations_with_replacement, compress, count, cycle, groupby, islice, pairwise, permutations, product, repeat, starmap, tee, zip_longest
`),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("compilation failed: %+v", res.Diagnostics)
	}
	names := make(map[string]bool)
	for _, module := range res.IR.Modules {
		names[module.Name] = true
	}
	for _, name := range []string{"collections", "itertools", "functools"} {
		if !names[name] {
			t.Errorf("IR modules do not include compiled %q; modules = %v", name, names)
		}
	}
}

// TestNativeInstanceSubscriptionHooks covers the class protocols the pure
// Python containers rely on.
func TestNativeInstanceSubscriptionHooks(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Bag:
    def __init__(self):
        self._values = {}
    def __getitem__(self, key):
        return self._values.get(key, 0)
    def __setitem__(self, key, value):
        self._values[key] = value
    def __delitem__(self, key):
        if key not in self._values:
            raise KeyError(key)
        del self._values[key]
    def __iter__(self):
        for key in self._values:
            yield key
    def __len__(self):
        return len(self._values)
    def __contains__(self, key):
        return key in self._values

bag = Bag()
bag["a"] = 1
bag["a"] += 2
print(bag["a"], bag["z"])
print(len(bag), "a" in bag, "z" in bag)
for key in bag:
    print(key)
print(list(bag))
del bag["a"]
print(len(bag))

class Sliced:
    def __getitem__(self, index):
        return "slice-ok"

print(Sliced()[1:2])

class Base:
    def __iter__(self):
        for value in [1, 2]:
            yield value

class Child(Base):
    pass

print(list(Child()))

class Raising:
    def __iter__(self):
        raise ValueError("iter failed")

try:
    for value in Raising():
        print(value)
except ValueError as error:
    print("caught", error)
`)
	want := "3 0\n1 True False\na\n['a']\n0\nslice-ok\n[1, 2]\ncaught iter failed\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeInstanceProtocolErrors covers the explicit failure paths for the
// new hooks.
func TestNativeInstanceProtocolErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "missing __iter__",
			source:  "class Plain:\n    pass\nfor value in Plain():\n    print(value)\n",
			message: "object is not iterable",
		},
		{
			name:    "__iter__ returns a list",
			source:  "class Bad:\n    def __iter__(self):\n        return [1, 2]\nfor value in Bad():\n    print(value)\n",
			message: "__iter__ returned a non-iterator",
		},
		{
			name:    "missing __getitem__",
			source:  "class Plain:\n    pass\nprint(Plain()[0])\n",
			message: "object is not subscriptable",
		},
		{
			name:    "missing __setitem__",
			source:  "class Plain:\n    pass\nPlain()[0] = 1\n",
			message: "object does not support item assignment",
		},
		{
			name:    "missing __delitem__",
			source:  "class Plain:\n    pass\ndel Plain()[0]\n",
			message: "object doesn't support item deletion",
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
