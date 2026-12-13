package conformance_test

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/parser"
	"github.com/ddosian/scute/internal/semantic"
	"github.com/ddosian/scute/internal/source"
)

// TestSemanticMatchesCPython compares Scute's semantic accept/reject decision
// with CPython's compiler for scoping, closure and validation rules.
func TestSemanticMatchesCPython(t *testing.T) {
	python := requirePython(t)

	valid := []string{
		"x = 1\nprint(x)\n",
		"def outer(x):\n    def inner():\n        return x\n    return inner\n",
		"def outer():\n    x = 1\n    def inner():\n        nonlocal x\n        x = 2\n    inner()\n",
		"def f():\n    global x\n    x = 1\n",
		"def f():\n    x = 1\n    class C:\n        y = x\n        def m(self):\n            return x\n",
		"def f(xs):\n    return [[y for y in x] for x in xs]\n",
		"def f(xs):\n    return [(y := x) for x in xs if (z := x)]\n",
		"async def f(xs):\n    return [x async for x in xs]\n",
		"async def f(xs):\n    return [await g(x) for x in xs]\n",
		"f = lambda: (yield 1)\n",
		"match value:\n    case [x, *rest] if x:\n        pass\n    case {'k': v, **rest}:\n        pass\n    case Point(x=0) as p:\n        pass\n    case _:\n        pass\n",
		"def f[T, *Ts, **P](value: T) -> T:\n    return value\nclass C[T: int]:\n    pass\ntype Alias[T] = list[T] | None\n",
		"class C:\n    def m(self):\n        return __class__\n    def n(self):\n        return super().n()\n",
		"class A: pass\nclass B(A): pass\nclass C(A): pass\nclass D(B, C): pass\n",
		"class C:\n    __slots__ = ('a', 'b')\n    def __init__(self):\n        self.a = 1\n",
		"f(**a, **b)\n",
		"from mod import *\n",
		"def f():\n    x = 1\n    class C:\n        nonlocal x\n        x = 2\n",
		"class C:\n    global x\n    x = 1\n",
		"def f():\n    return [(lambda: (y := 1)) for x in xs]\n",
		"async def f():\n    return [[x async for x in y] for y in z]\n",
		"def f():\n    return [x for x in (yield y)]\n",
		"def f():\n    x = 1\n    class C:\n        def g(self):\n            nonlocal x\n            x = 2\n",
		"def f():\n    x = 1\n    def g():\n        global x\n    def h():\n        nonlocal x\n        x = 2\n",
		"def f():\n    import x\n    global x\n",
		"def f():\n    x = 1\n    def g():\n        from m import x\n        nonlocal x\n",
	}

	invalid := []string{
		"def f(a, a):\n    pass\n",
		"return 1\n",
		"break\n",
		"continue\n",
		"await f()\n",
		"yield 1\n",
		"def f():\n    return [(yield x) for x in xs]\n",
		"async def f():\n    yield from g()\n",
		"async def f():\n    yield 1\n    return 2\n",
		"nonlocal x\n",
		"def f():\n    nonlocal x\n",
		"def f():\n    global x\n    nonlocal x\n",
		"def f(x):\n    global x\n",
		"def f(x):\n    nonlocal x\n",
		"x: int\nglobal x\n",
		"print(x)\nglobal x\n",
		"x = 1\nglobal x\n",
		"def f():\n    x = 1\n    def g():\n        print(x)\n        nonlocal x\n",
		"def f():\n    x = 1\n    def g():\n        x = 2\n        nonlocal x\n",
		"def f():\n    from mod import *\n",
		"def f[T, T]():\n    pass\n",
		"f(a=1, a=2)\n",
		"def f():\n    return [x for x in (y := xs)]\n",
		"class C:\n    [x for x in xs if (y := x)]\n",
		"def f():\n    return [x async for x in xs]\n",
		"def f():\n    async for x in xs:\n        pass\n",
		"def f():\n    async with x:\n        pass\n",
		"match v:\n    case [x, x]:\n        pass\n",
		"match v:\n    case [x] | [y]:\n        pass\n",
		"def f(xs):\n    return [(x := 1) for x in xs]\n",
		"while x:\n    pass\nelse:\n    break\n",
		"class C:\n    return 1\n",
		"class C:\n    yield 1\n",
		"class C:\n    await f()\n",
		"for x in y:\n    class C:\n        break\n",
		"class C:\n    nonlocal x\n",
		"del x\nglobal x\n",
		"def f[T]() -> (yield 1):\n    pass\n",
		"def f[T]() -> (x := 1):\n    pass\n",
		"def f[T]() -> (await g()):\n    pass\n",
		"type A = (yield 1)\n",
		"def f[T]():\n    def g():\n        nonlocal T\n        T = 1\n",
		"__debug__ = 1\n",
		"del __debug__\n",
		"def f(__debug__):\n    pass\n",
	}

	for _, src := range valid {
		src := src
		t.Run("valid/"+shortName(src), func(t *testing.T) {
			t.Parallel()
			if !cpythonCompiles(t, python, src) {
				t.Fatalf("CPython rejects a snippet this corpus expects to be valid:\n%s", src)
			}
			if !scuteAnalyzes(src) {
				t.Fatalf("semantic analysis rejects a valid snippet:\n%s", src)
			}
		})
	}
	for _, src := range invalid {
		src := src
		t.Run("invalid/"+shortName(src), func(t *testing.T) {
			t.Parallel()
			if cpythonCompiles(t, python, src) {
				t.Fatalf("CPython accepts a snippet this corpus expects to be invalid:\n%s", src)
			}
			if scuteAnalyzes(src) {
				t.Fatalf("semantic analysis accepts an invalid snippet:\n%s", src)
			}
		})
	}
}

// scuteAnalyzes reports whether parsing and semantic analysis accept src.
func scuteAnalyzes(src string) bool {
	file := source.FromBytes("<semantic-corpus>", []byte(src))
	lexed := lexer.Lex(file)
	if lexed.HasErrors() {
		return false
	}
	parsed := parser.Parse(file, lexed.Tokens)
	if parsed.HasErrors() {
		return false
	}
	return !semantic.Analyze(file, parsed.Module).HasErrors()
}

// TestMROMatchesCPython compares the statically computed C3 linearisation with
// CPython's runtime __mro__ for classes declared in the same source.
func TestMROMatchesCPython(t *testing.T) {
	python := requirePython(t)

	tests := []struct {
		name  string
		src   string
		class string
	}{
		{
			"single",
			"class A: pass\nclass D(A): pass\n",
			"D",
		},
		{
			"diamond",
			"class A: pass\nclass B(A): pass\nclass C(A): pass\nclass D(B, C): pass\n",
			"D",
		},
		{
			"deep",
			"class A: pass\nclass B(A): pass\nclass C(A): pass\nclass D(B, C): pass\nclass E(C): pass\nclass F(D, E): pass\n",
			"F",
		},
		{
			"explicit_object",
			"class A(object): pass\nclass D(A, object): pass\n",
			"D",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			want, ok := cpythonMRO(t, python, tt.src, tt.class)
			if !ok {
				t.Fatalf("CPython could not compute the MRO for %s", tt.class)
			}
			got, ok := scuteMRO(tt.src, tt.class)
			if !ok {
				t.Fatalf("Scute did not compute an MRO for %s", tt.class)
			}
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Fatalf("MRO = %v, want %v", got, want)
			}
		})
	}
}

// TestMROConflictIsReported checks that a hierarchy CPython rejects at class
// creation is diagnosed statically.
func TestMROConflictIsReported(t *testing.T) {
	python := requirePython(t)
	src := "class X: pass\nclass Y: pass\nclass A(X, Y): pass\nclass B(Y, X): pass\nclass D(A, B): pass\n"
	if cpythonMROError(t, python, src, "D") == nil {
		t.Fatal("CPython accepted the conflicting hierarchy")
	}
	if scuteAnalyzes(src) {
		t.Fatal("semantic analysis accepted the conflicting hierarchy")
	}
}

func scuteMRO(src, className string) ([]string, bool) {
	file := source.FromBytes("<mro>", []byte(src))
	lexed := lexer.Lex(file)
	if lexed.HasErrors() {
		return nil, false
	}
	parsed := parser.Parse(file, lexed.Tokens)
	if parsed.HasErrors() {
		return nil, false
	}
	res := semantic.Analyze(file, parsed.Module)
	if res.HasErrors() {
		return nil, false
	}
	for _, info := range res.Info.Classes {
		if info.Name == className {
			return info.MRO, !info.MRODeferred && info.MRO != nil
		}
	}
	return nil, false
}

func cpythonMRO(t *testing.T, python, src, className string) ([]string, bool) {
	t.Helper()
	cmd := exec.Command(python, "-c",
		"import sys; ns={}; exec(sys.stdin.read(), ns); print(','.join(c.__name__ for c in ns[sys.argv[1]].__mro__))", className)
	cmd.Stdin = strings.NewReader(src)
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	text := strings.TrimSpace(string(out))
	if text == "" {
		return nil, false
	}
	return strings.Split(text, ","), true
}

func cpythonMROError(t *testing.T, python, src, className string) error {
	t.Helper()
	cmd := exec.Command(python, "-c",
		"import sys; ns={}; exec(sys.stdin.read(), ns); ns[sys.argv[1]].__mro__", className)
	cmd.Stdin = strings.NewReader(src)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	return fmt.Errorf("%v: %s", err, out)
}
