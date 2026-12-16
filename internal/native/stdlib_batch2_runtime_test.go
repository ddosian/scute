package native_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
)

// TestNativePureStdlibBatch2Modules checks that the P7.32 modules are found as
// built-in modules without a local file and that their documented surface
// runs. The differential fixture covers the full surface; this test is the
// fast integration smoke test.
func TestNativePureStdlibBatch2Modules(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import json
import re
from pathlib import Path
from dataclasses import dataclass, field, fields, asdict

print(json.dumps({"a": [1, True, None]}, sort_keys=True))
print(json.loads('{"a": [1, 2]}'))
print(re.findall(r"\d+", "a12b3"))
print(re.sub(r"\s+", "-", "a  b"))
print(Path("a/b.txt").name, Path("a/b.txt").suffix)
print((Path("a") / "b").as_posix())

@dataclass
class Point:
    __annotations__ = {"x": int, "y": int}
    x = 0
    y = 0

point = Point(1, 2)
print(point)
print(asdict(point))
print([item.name for item in fields(point)])
`)
	want := `{"a": [1, true, null]}
{'a': [1, 2]}
['12', '3']
a-b
b.txt .txt
a/b
Point(x=1, y=2)
{'x': 1, 'y': 2}
['x', 'y']
`
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativePureStdlibBatch2MutatedMappings covers json.dumps and
// dataclasses.asdict on mappings built by key assignment. Both modules dispatch
// on isinstance(value, dict), so a dict that grew after creation must keep its
// type identity for the real-world round trips to work.
func TestNativePureStdlibBatch2MutatedMappings(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import json
from dataclasses import asdict, dataclass, field

@dataclass
class Point:
    __annotations__ = {"x": int, "y": int}
    x = 0
    y = 0

@dataclass
class Bag:
    __annotations__ = {"data": dict}
    data = field(default_factory=dict)

counts = {}
counts["a"] = 1
counts["b"] = 2
print(json.dumps(counts, sort_keys=True))
print(json.dumps(asdict(Point(2, 3)), sort_keys=True))

payload = {}
payload["counts"] = counts
payload["point"] = asdict(Point(1, 2))
payload["rows"] = [asdict(Point(4, 5)), asdict(Point(6, 7))]
print(json.dumps(payload, sort_keys=True))

bag = Bag()
bag.data["a"] = 1
bag.data["nested"] = {"k": [1, 2]}
print(asdict(bag))

loaded = json.loads(json.dumps(asdict(Point(2, 3))))
print(loaded, type(loaded).__name__, isinstance(loaded, dict))
print(type(json.loads('{"nested": {"k": 1}}')["nested"]).__name__)
`)
	want := `{"a": 1, "b": 2}
{"x": 2, "y": 3}
{"counts": {"a": 1, "b": 2}, "point": {"x": 1, "y": 2}, "rows": [{"x": 4, "y": 5}, {"x": 6, "y": 7}]}
{'data': {'a': 1, 'nested': {'k': [1, 2]}}}
{'x': 2, 'y': 3} dict True
dict
`
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativePureStdlibBatch2CompileDiagnostics checks that unsupported names
// and modules fail at compile time instead of falling back to the host
// interpreter.
func TestNativePureStdlibBatch2CompileDiagnostics(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "json encoder is unavailable",
			source:  "from json import JSONEncoder\n",
			message: `cannot import name "JSONEncoder" from built-in module "json"`,
		},
		{
			name:    "re purge is unavailable",
			source:  "from re import purge\n",
			message: `cannot import name "purge" from built-in module "re"`,
		},
		{
			name:    "pathlib windows path is unavailable",
			source:  "from pathlib import WindowsPath\n",
			message: `cannot import name "WindowsPath" from built-in module "pathlib"`,
		},
		{
			name:    "dataclasses frozen error is unavailable",
			source:  "from dataclasses import FrozenInstanceError\n",
			message: `cannot import name "FrozenInstanceError" from built-in module "dataclasses"`,
		},
		{
			name:    "unknown module is unavailable",
			source:  "import xml\n",
			message: "not in the documented standard-library subset",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			res, err := compiler.New().Compile(context.Background(), compiler.Options{
				Filename: "stdlib_batch2_reject.py",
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

// TestNativePureStdlibBatch2ExplicitErrors covers the documented rejection
// paths of the new modules.
func TestNativePureStdlibBatch2ExplicitErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import json
import re
from pathlib import Path
from dataclasses import dataclass

try:
    re.compile("(?<=a)")
except re.error:
    print("regex rejected")

class Plain:
    pass

try:
    json.dumps(Plain())
except TypeError:
    print("json type rejected")

try:
    json.loads('"\\u4e2d"')
except json.JSONDecodeError:
    print("unicode rejected")

try:
    @dataclass(frozen=True)
    class Frozen:
        __annotations__ = {"x": int}
        x = 0
except TypeError:
    print("frozen rejected")

print(Path.cwd().is_absolute())

try:
    Path("x").stat(follow_symlinks=False)
except NotImplementedError:
    print("symlink stat rejected")
`)
	want := "regex rejected\njson type rejected\nunicode rejected\nfrozen rejected\nTrue\nsymlink stat rejected\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeInstanceReprHooks covers the formatter's __repr__/__str__ dispatch
// that pathlib and dataclasses rely on, including containers of instances and
// the fallback from __str__ to __repr__.
func TestNativeInstanceReprHooks(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Both:
    def __repr__(self):
        return "Both!"
    def __str__(self):
        return "both!"

class ReprOnly:
    def __repr__(self):
        return "ReprOnly!"

class StrOnly:
    def __str__(self):
        return "stronly!"

print(Both(), str(Both()), repr(Both()))
print(repr(ReprOnly()), str(ReprOnly()))
print(str(StrOnly()), StrOnly())
print([Both(), ReprOnly()])
print({"key": Both()})
`)
	want := "both! both! Both!\nReprOnly! ReprOnly!\nstronly! stronly!\n[Both!, ReprOnly!]\n{'key': Both!}\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeInstanceReprHookErrors covers the explicit failure paths for
// missing and invalid repr hooks.
func TestNativeInstanceReprHookErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "missing repr",
			source:  "class Plain:\n    pass\nprint(Plain())\n",
			message: "repr of an instance without __repr__/__str__",
		},
		{
			name:    "non-string repr",
			source:  "class Bad:\n    def __repr__(self):\n        return 3\nprint(repr(Bad()))\n",
			message: "__repr__/__str__ must return a string",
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
