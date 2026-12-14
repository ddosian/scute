package native_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/ddosian/scute/internal/compiler"
)

// TestNativeInlineCacheAttributeInvalidation exercises cache hits and every
// invalidation path for attribute and method lookup: class dictionary monkey
// patching, deletion, instance dictionaries, slots, properties, __getattr__ /
// __getattribute__ hooks, inheritance and classes created after a cache was
// populated.
func TestNativeInlineCacheAttributeInvalidation(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class C:
    value = 10
    def method(self):
        return "v1"

c = C()
acc = 0
i = 0
while i < 5:
    acc = acc + c.value
    i = i + 1
print(acc)

def call_method(obj):
    return obj.method()

print(call_method(c))
def replacement(self):
    return "v2"
C.method = replacement
print(call_method(c))
C.method = lambda self: "v3"
print(call_method(c))

C.value = 20
print(c.value)
del C.value
try:
    print(c.value)
except AttributeError:
    print("value-deleted")

class Base:
    kind = "base"

class Sub(Base):
    pass

s = Sub()
def read_kind(obj):
    return obj.kind

print(read_kind(s))
Base.kind = "base2"
print(read_kind(s))
class Sub2(Base):
    kind = "sub2"
print(read_kind(s))
print(read_kind(Sub2()))

class P:
    def __init__(self):
        self.x = 1
    def get(self):
        return self.x

p = P()
def read_x(obj):
    return obj.x

print(read_x(p))
p.x = 2
print(read_x(p))
p.__dict__["x"] = 3
print(read_x(p))
def get_x(obj):
    return obj.get()

print(get_x(p))
p.get = lambda: 99
print(get_x(p))
del p.get
print(get_x(p))

class Direct:
    first = 1
    second = 2

direct = Direct()
def read_first(obj):
    return obj.first

print(read_first(direct))
Direct.__dict__["first"] = 3
print(read_first(direct))

class Slotted:
    __slots__ = ("value",)
    def __init__(self):
        self.value = 7

sv = Slotted()
def read_slot(obj):
    return obj.value

print(read_slot(sv))
sv.value = 8
print(read_slot(sv))

class Prop:
    def __init__(self):
        self._v = 0
    @property
    def v(self):
        self._v = self._v + 1
        return self._v

pr = Prop()
def read_v(obj):
    return obj.v

print(read_v(pr), read_v(pr), read_v(pr))

class Hook:
    def __getattr__(self, name):
        return "hook:" + name

h = Hook()
def read_missing(obj):
    return obj.missing

print(read_missing(h), read_missing(h))

class GA:
    def __getattribute__(self, name):
        return "ga:" + name

g = GA()
def read_ga(obj):
    return obj.value

print(read_ga(g), read_ga(g))
`)
	want := "50\nv1\nv2\nv3\n20\nvalue-deleted\nbase\nbase2\nbase2\nsub2\n1\n2\n3\n3\n99\n3\n1\n3\n7\n8\n1 2 3\nhook:missing hook:missing\nga:value ga:value\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeInlineCacheSubscriptInvalidation exercises dictionary subscript
// cache hits and invalidation on replacement, insertion, growth, deletion,
// clear, key changes, primitive keys and missing-key errors.
func TestNativeInlineCacheSubscriptInvalidation(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `d = {"a": 1, "b": 2}

def get_a(mapping):
    return mapping["a"]

acc = 0
i = 0
while i < 5:
    acc = acc + get_a(d)
    i = i + 1
print(acc)
d["a"] = 10
print(get_a(d))
d["a"] = 20
print(get_a(d))
d["c"] = 30
print(get_a(d))
del d["a"]
try:
    print(get_a(d))
except KeyError:
    print("key-deleted")
d["a"] = 40
print(get_a(d))

d2 = {"k": 5}
def get_k(mapping):
    return mapping["k"]

print(get_k(d2))
d2["k"] = 6
print(get_k(d2))
d2.clear()
try:
    print(get_k(d2))
except KeyError:
    print("cleared")

nums = {1: "one", 2: "two"}
def lookup(mapping, key):
    return mapping[key]

print(lookup(nums, 1))
print(lookup(nums, 2))
nums[1] = "ONE"
print(lookup(nums, 1))

alias = {"x": 1}
def get_x(mapping):
    return mapping["x"]

print(get_x(alias))
total = 0
i = 0
while i < 3:
    alias["n" + str(i)] = i
    total = total + get_x(alias)
    i = i + 1
print(total)

fresh = {"k": 77}
print(get_k(fresh))
alias["k"] = 88
print(get_k(alias))
`)
	want := "5\n10\n20\n20\nkey-deleted\n40\n5\n6\ncleared\none\ntwo\nONE\n1\n3\n77\n88\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeInlineCacheGlobalInvalidation checks that global reads observe
// rebinding and deletion and that a runtime-shadowed builtin reads the global
// slot. Globals compile to direct slots, so this is a regression guard for the
// lookup path alongside the caches.
func TestNativeInlineCacheGlobalInvalidation(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `G = 1
def read_g():
    return G

print(read_g())
G = 2
print(read_g())
def bump():
    global G
    G = G + 1

bump()
print(read_g())

def read_len():
    return len([1, 2, 3])

len = lambda x: 99
print(read_len())
`)
	want := "1\n2\n3\n99\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeInlineCacheModuleInvalidation covers cached reads of a local
// module attribute and invalidation through the module dictionary.
func TestNativeInlineCacheModuleInvalidation(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNativeModules(t, `import helper

def read_value():
    return helper.VALUE

acc = 0
i = 0
while i < 5:
    acc = acc + read_value()
    i = i + 1
print(acc)
helper.__dict__["VALUE"] = 7
print(read_value())
del helper.__dict__["VALUE"]
try:
    print(read_value())
except AttributeError:
    print("module-value-deleted")
`, map[string]string{
		"helper.py": "VALUE = 42\n",
	})
	want := "210\n7\nmodule-value-deleted\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeInlineCacheOptimizationEquivalence compiles the same cache-heavy
// program with the IR optimiser enabled and disabled and compares observable
// behaviour. The caches live in the native emitter, so both modes must agree.
func TestNativeInlineCacheOptimizationEquivalence(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `class Box:
    shared = 5
    def __init__(self, value):
        self.value = value
    def get(self):
        return self.value + Box.shared

def read_value(box):
    return box.value

def call_get(box):
    return box.get()

def lookup(mapping, key):
    return mapping[key]

box = Box(3)
table = {"a": 1, "b": 2}
total = 0
i = 0
while i < 20:
    total = total + read_value(box) + call_get(box) + lookup(table, "a")
    i = i + 1
print(total)
Box.shared = 7
table["a"] = 10
print(read_value(box), call_get(box), lookup(table, "a"))
box.value = 4
box.get = lambda: 100
print(read_value(box), call_get(box))
del box.get
print(call_get(box))
`
	const want = "240\n3 10 10\n4 100\n11\n"
	for _, disabled := range []bool{false, true} {
		run, err := runNativeWithOptions(t, source, disabled)
		if err != nil {
			t.Fatalf("Run(disableOptimization=%v): %v", disabled, err)
		}
		if run.stdout != want {
			t.Errorf("disableOptimization=%v stdout = %q, want %q (stderr: %s)", disabled, run.stdout, want, run.stderr)
		}
		if run.status != 0 {
			t.Errorf("disableOptimization=%v status = %d, want 0 (stderr: %s)", disabled, run.status, run.stderr)
		}
	}
}

func runNativeWithOptions(t *testing.T, source string, disableOptimization bool) (nativeRun, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var stdout, stderr bytes.Buffer
	driver := compiler.New()
	res, err := driver.Run(ctx, compiler.Options{
		Filename:            "inline_cache.py",
		Source:              []byte(source),
		DisableOptimization: disableOptimization,
	}, nil, &stdout, &stderr)
	return nativeRun{stdout: stdout.String(), stderr: stderr.String(), status: res.ExitStatus}, err
}
