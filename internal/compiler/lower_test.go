package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/parser"
	"github.com/ddosian/scute/internal/semantic"
	"github.com/ddosian/scute/internal/source"
)

func lowerTestSource(t *testing.T, src string) *ir.Program {
	t.Helper()
	file := source.FromBytes("test.py", []byte(src))
	return lowerFile(t, file)
}

func lowerFixture(t *testing.T, path string) *ir.Program {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	file := source.FromBytes(filepath.Base(path), data)
	return lowerFile(t, file)
}

func lowerFile(t *testing.T, file *source.File) *ir.Program {
	t.Helper()
	lexed := lexer.Lex(file)
	if lexed.HasErrors() {
		t.Fatalf("lex errors: %+v", lexed.Diagnostics)
	}
	parsed := parser.Parse(file, lexed.Tokens)
	if parsed.HasErrors() {
		t.Fatalf("parse errors: %+v", parsed.Diagnostics)
	}
	analyzed := semantic.Analyze(file, parsed.Module)
	if analyzed.HasErrors() {
		t.Fatalf("semantic errors: %+v", analyzed.Diagnostics)
	}
	program, err := lowerProgram(file, parsed.Module, analyzed.Info)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if err := ir.Verify(program); err != nil {
		t.Fatalf("verify: %v\n%s", err, ir.Sprint(program))
	}
	return program
}

func TestLowerPrograms(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  string
	}{
		{"module", "x = 1\nprint(x)\n"},
		{"operators", "x = a + b * c ** -d // e % f @ g << h >> i & j ^ k | bit\n"},
		{"boolean", "x = a and b and c or d or not e\n"},
		{"compare", "x = a < b <= c == d != e > f >= g is h is not i in j not in k\n"},
		{"conditional", "x = a if b else c if d else e\n"},
		{"calls", "f(1, *args, key=value, **kwargs)\n"},
		{"displays", "a = [1, *xs, 3]\nb = {1, *xs, 3}\nc = {'a': 1, **d}\nd = (1, 2)\n"},
		{"subscript", "a[1] = b[1:2:3]\ndel a[0]\n"},
		{"targets", "a, *rest = values\nobj.attr = 1\nitems[0] = 2\n"},
		{"augassign", "x += 1\nobj.attr @= m\nitems[0] //= 2\n"},
		{"annotations", "x: int = 1\nobj.attr: str\n"},
		{"if_while_for", "if x:\n    y = 1\nelse:\n    y = 2\nwhile x:\n    break\nelse:\n    pass\nfor i, v in xs:\n    print(i, v)\nelse:\n    print('done')\n"},
		{"functions", "def f(a, b=1, *args, c=2, **kw):\n    return a\n"},
		{"closures", "def outer(x):\n    def inner():\n        return x\n    return inner\n"},
		{"lambda", "f = lambda x, y=1: x + y\n"},
		{"classes", "class C(Base, metaclass=Meta):\n    value = 1\n    def method(self):\n        return super().method()\n"},
		{"decorators", "@deco\n@factory(1)\ndef f():\n    pass\n"},
		{"comprehensions", "a = [x * 2 for x in xs if x]\nb = {x for x in xs}\nc = {k: v for k, v in items}\nd = (x for x in xs)\n"},
		{"walrus_comprehension", "def f(xs):\n    return [(y := x) for x in xs]\n"},
		{"yield", "def g():\n    yield 1\n    x = yield from other\n"},
		{"async", "async def f():\n    await g()\n    async for x in xs:\n        pass\n    async with lock:\n        pass\n"},
		{"try", "try:\n    f()\nexcept ValueError as e:\n    raise RuntimeError from e\nexcept (KeyError, IndexError):\n    pass\nelse:\n    g()\nfinally:\n    h()\n"},
		{"try_star", "try:\n    f()\nexcept* ValueError as e:\n    pass\n"},
		{"delete_targets", "del obj.attr\ndel items[0]\n"},
		{"with", "with open(path) as f, lock:\n    data = f.read()\n"},
		{"match", "match value:\n    case [x, *rest] if x:\n        pass\n    case {'k': v, **rest}:\n        pass\n    case Point(x=0) as p:\n        pass\n    case _:\n        pass\n"},
		{"imports", "import os\nimport os.path as osp\nfrom . import sibling\nfrom ..pkg.mod import name as alias\nfrom mod import *\n"},
		{"assert", "assert x, 'message'\n"},
		{"type_params", "def f[T](x: T) -> T:\n    return x\nclass C[T]:\n    pass\ntype A[T] = list[T]\n"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			lowerTestSource(t, tt.src)
		})
	}
}

// TestLowerProgramRecordsModuleSourceMetadata covers the metadata native
// tracebacks consume: the module's display filename and its line table. Offsets
// in instruction spans map through that table to one-based lines.
func TestLowerProgramRecordsModuleSourceMetadata(t *testing.T) {
	t.Parallel()

	src := "x = 1\n\nraise ValueError('boom')\n"
	program := lowerTestSource(t, src)
	if len(program.Modules) != 1 {
		t.Fatalf("modules = %d, want 1", len(program.Modules))
	}
	info := program.Modules[0]
	if info.Name != "__main__" {
		t.Errorf("module name = %q, want __main__", info.Name)
	}
	if info.File != "test.py" {
		t.Errorf("module file = %q, want test.py", info.File)
	}
	if len(info.LineStarts) != 4 {
		t.Fatalf("line starts = %v, want four lines", info.LineStarts)
	}
	if got := info.LineFor(0); got != 1 {
		t.Errorf("LineFor(0) = %d, want 1", got)
	}
	raise := strings.Index(src, "raise")
	if raise < 0 {
		t.Fatal("fixture has no raise")
	}
	if got := info.LineFor(raise); got != 3 {
		t.Errorf("LineFor(raise offset %d) = %d, want 3", raise, got)
	}
}
