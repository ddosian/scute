package conformance_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/parser"
	"github.com/ddosian/scute/internal/source"
)

// TestParserMatchesCPythonAcceptance is a parse-only differential corpus. It
// does not claim that Scute supports the snippets at runtime; it claims that
// Scute's parser accepts exactly the same syntax as CPython for these
// Python 3.12 constructs.
func TestParserMatchesCPythonAcceptance(t *testing.T) {
	python := requirePython(t)

	valid := []string{
		"x = 1\n",
		"a = b = 1, 2\nx, *rest = values\n",
		"x: int = 1\nobj.attr: str\nitems[0]: float = 1.5\n",
		"x += 1\ny @= m\nz //= 2\n",
		"del a, b\ndel obj.attr\ndel items[0]\n",
		"if x:\n    pass\nelif y:\n    pass\nelse:\n    pass\n",
		"while x:\n    break\nelse:\n    continue\n",
		"for i, v in enumerate(xs):\n    print(i, v)\nelse:\n    print('done')\n",
		"try:\n    f()\nexcept (ValueError, TypeError) as exc:\n    raise RuntimeError from exc\nelse:\n    g()\nfinally:\n    h()\n",
		"try:\n    f()\nexcept* ValueError as exc:\n    pass\n",
		"with (open(a) as f, open(b) as g,):\n    pass\n",
		"with (a, b) as pair:\n    pass\n",
		"from . import sibling\nfrom .. import parent\nfrom ... import grandparent\nfrom ....pkg import name\nfrom ..pkg.mod import name as alias, other\nfrom mod import *\n",
		"global a, b\nnonlocal c\n",
		"x = a + b * c ** -d // e % f @ g << h >> i & j ^ k | bit\n",
		"x = a < b <= c == d != e > f >= g is h is not i in j not in k\n",
		"x = a and b and c or d or not e\nx = a if b else c if d else e\n",
		"if (n := len(xs)) > 0:\n    pass\nx = a[(m := 1):2]\n",
		"x = f(1, *args, key=value, **kwargs)\ny = g(x for x in xs)\n",
		"x = [1, *xs]\ny = {*xs}\nz = {'a': 1, **mapping}\n",
		"x = [v for k, v in items if k]\ny = {k: v for k, v in items}\nz = [v async for v in xs]\n",
		"x = a[1:2:3]\ny = a[1, 2]\nz = a[*xs]\n",
		"@decorator\n@factory(arg)\ndef f(a, b=1, /, c=2, *args, d, e=3, **kwargs) -> int:\n    return a\n",
		"def f(*args: *Ts):\n    return *args,\n",
		"async def f():\n    await g()\n    async with lock:\n        pass\n    async for x in xs:\n        pass\n",
		"def f[T, *Ts, **P](value: T) -> T:\n    return value\n",
		"class C[T: int](Base, metaclass=Meta, **options):\n    pass\ntype Alias[T] = list[T] | None\n",
		"x = f'a{b!r:>{w}}c'\ny = f'{value=}'\nz = f''\n",
		"match value:\n    case 1 | 2:\n        pass\n    case [a, *rest]:\n        pass\n    case {'k': v, **rest}:\n        pass\n    case Point(x=0, y=0):\n        pass\n    case str() as s if s:\n        pass\n    case _:\n        pass\n",
		"match *subject,:\n    case _:\n        pass\n",
		"if x: y = 1; z = 2\nwhile x: break\nfor i in xs: print(i)\n",
		"match = 1\ncase = 2\ntype = 3\ntype[match] = case\n",
	}

	invalid := []string{
		"x =\n",
		"1 = x\n",
		"a, b += 1\n",
		"x = *a\n",
		"for *a in xs:\n    pass\n",
		"with ctx as *a:\n    pass\n",
		"def f(a=1, b):\n    pass\n",
		"def f(*):\n    pass\n",
		"def f(a, /, b, /):\n    pass\n",
		"def f[]():\n    pass\n",
		"f(**a, *b)\n",
		"f(a=1, b)\n",
		"x = a[n := 1:2]\n",
		"x = {n := 1: 2}\n",
		"x = 01\n",
		"x: *Ts\n",
		"x: int = y := 1\n",
		"del 1\n",
		"global 1\n",
		"from mod import ()\n",
		"match x:\n    case [*a, *b]:\n        pass\n",
		"match x:\n    case {**a, **b}:\n        pass\n",
		"match x:\n    case {**_}:\n        pass\n",
		"match x:\n    case *a:\n        pass\n",
		"try:\n    pass\nexcept:\n    pass\nexcept* E:\n    pass\n",
		"try:\n    pass\nelse:\n    pass\n",
		"@deco\nx = 1\n",
		"x = 1 if 2\n",
	}

	for _, src := range valid {
		src := src
		t.Run("valid/"+shortName(src), func(t *testing.T) {
			t.Parallel()
			if !cpythonAccepts(t, python, src) {
				t.Fatalf("CPython rejects a snippet this corpus expects to be valid:\n%s", src)
			}
			if !scuteAccepts(src) {
				t.Fatalf("Scute parser rejects a valid snippet:\n%s", src)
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
			if scuteAccepts(src) {
				t.Fatalf("Scute parser accepts an invalid snippet:\n%s", src)
			}
		})
	}
}

// scuteAccepts reports whether the lexer and parser accept src.
func scuteAccepts(src string) bool {
	file := source.FromBytes("<corpus>", []byte(src))
	lexed := lexer.Lex(file)
	if lexed.HasErrors() {
		return false
	}
	return !parser.Parse(file, lexed.Tokens).HasErrors()
}

// cpythonAccepts reports whether ast.parse accepts src. ast.parse deliberately
// stops at the syntax layer, so semantic errors such as `return` outside a
// function do not make a snippet invalid for the valid corpus.
func cpythonAccepts(t *testing.T, python, src string) bool {
	t.Helper()
	cmd := exec.Command(python, "-c", "import ast, sys; ast.parse(sys.stdin.read(), '<corpus>')")
	cmd.Stdin = strings.NewReader(src)
	return cmd.Run() == nil
}

// cpythonCompiles reports whether CPython's compiler accepts src. Compilation
// catches the target and pattern legality checks that ast.parse leaves to a
// later pass, so the invalid corpus uses it as the oracle.
func cpythonCompiles(t *testing.T, python, src string) bool {
	t.Helper()
	cmd := exec.Command(python, "-c", "import sys; compile(sys.stdin.read(), '<corpus>', 'exec')")
	cmd.Stdin = strings.NewReader(src)
	return cmd.Run() == nil
}

// shortName makes a stable subtest name from a snippet's first line.
func shortName(src string) string {
	line := strings.SplitN(src, "\n", 2)[0]
	line = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		default:
			return '_'
		}
	}, line)
	if len(line) > 48 {
		line = line[:48]
	}
	return line
}
