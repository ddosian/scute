package parser_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/parser"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

var updateParserGoldens = flag.Bool("update", false, "regenerate parser golden files")

func parse(t *testing.T, src string) (parser.Result, *source.File) {
	t.Helper()
	file := source.FromBytes("test.py", []byte(src))
	lexed := lexer.Lex(file)
	if lexed.HasErrors() {
		t.Fatalf("fixture has lexical errors: %+v", lexed.Diagnostics)
	}
	return parser.Parse(file, lexed.Tokens), file
}

func TestParseValidPrograms(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  string
	}{
		{"expression", "print('hello')\n"},
		{"assignment", "a = b = 1, 2\nx, *rest = values\n"},
		{"augmented", "x += 1\ny @= m\ns //= 2\n"},
		{"annotated", "x: int = 1\nobj.attr: str\nitems[0]: float = 1.5\n"},
		{"del", "del a, b\ndel obj.attr\ndel items[0]\n"},
		{"pass_break_continue", "pass\nwhile True:\n    break\n    continue\n"},
		{"if_elif_else", "if x:\n    y = 1\nelif z:\n    y = 2\nelse:\n    y = 3\n"},
		{"while_else", "while x:\n    x -= 1\nelse:\n    done()\n"},
		{"for_else", "for i, v in enumerate(xs):\n    print(i, v)\nelse:\n    print('done')\n"},
		{"try", "try:\n    f()\nexcept ValueError as exc:\n    raise RuntimeError('x') from exc\nexcept (KeyError, IndexError):\n    pass\nelse:\n    g()\nfinally:\n    h()\n"},
		{"except_star", "try:\n    f()\nexcept* ValueError as exc:\n    pass\nfinally:\n    pass\n"},
		{"with", "with open(path) as f, lock:\n    data = f.read()\n"},
		{"with_paren", "with (open(a) as f, open(b) as g,):\n    pass\n"},
		{"with_tuple", "with (a, b) as pair:\n    pass\n"},
		{"imports", "import os\nimport os.path as osp, sys\nfrom . import x\nfrom .. import y\nfrom ... import z\nfrom ....pkg import a\nfrom ..pkg.mod import a as b, c\nfrom mod import *\nfrom mod import (a, b,)\n"},
		{"global_nonlocal", "global a, b\nnonlocal c\n"},
		{"raise_assert", "raise\nraise ValueError(1)\nraise X from None\nassert x, 'message'\n"},
		{"yield", "def g():\n    yield\n    yield 1, 2\n    x = yield from other\n"},
		{"lambda", "f = lambda x, y=1, *args, z, **kw: x + y\n"},
		{"operators", "x = a + b * c ** -d // e % f @ g << h >> i & j ^ k | bit\ny = not flag\n"},
		{"comparisons", "x = a < b <= c == d != e > f >= g is h is not i in j not in k\n"},
		{"boolean", "x = a and b and c or d or not e\n"},
		{"conditional", "x = a if b else c if d else e\n"},
		{"walrus", "if (n := len(xs)) > 0:\n    pass\nwhile (line := f.readline()):\n    pass\n"},
		{"calls", "f(1, x, *args, key=value, **kwargs)\ng(x for x in xs)\ngen = (y for y in ys if y)\n"},
		{"displays", "a = [1, *xs, 3]\nb = {1, *xs, 3}\nc = {'a': 1, **d}\nd = {}\ne = []\nf = ()\ng = (1,)\n"},
		{"subscript", "a[1]\na[1:2]\na[:2:3]\na[::]\na[1, 2]\na[*xs]\na[1,]\n"},
		{"comprehensions", "a = [x for x in xs if x]\nb = {x for x in xs}\nc = {k: v for k, v in items if k}\nd = [x async for x in xs]\n"},
		{"decorators", "@decorator\n@factory(arg)\ndef f():\n    pass\n\n@a\n@b\nclass C:\n    pass\n"},
		{"parameters", "def f(a, b=1, /, c=2, *args, d, e=3, **kwargs) -> int:\n    return a\n"},
		{"annotations", "def f(x: int, *args: str, y: float = 1.0, **kw: object) -> list[int]:\n    pass\n"},
		{"class", "class C(Base, metaclass=Meta, **opts):\n    x: int = 1\n\n    def method(self):\n        return super().method()\n"},
		{"async", "async def f():\n    await g()\n    async with lock:\n        pass\n    async for x in xs:\n        pass\n"},
		{"type_params", "def f[T, *Ts, **P](x: T) -> T:\n    return x\n\ndef g[T,]():\n    pass\n\nclass C[T: int]:\n    pass\n"},
		{"type_alias", "type Alias[T] = list[T] | None\ntype Plain = int\n"},
		{"fstring", "x = f\"a{b!r:>{w}}c\"\ny = f\"{value=}\"\nz = f\"{f'{nested}'}\"\nempty = f\"\"\ntuple_field = f\"{a, b}\"\n"},
		{"strings", "a = 'a' 'b'\nb = b'a' b'b'\nc = f'a' 'b'\n"},
		{"numeric_literals", "a = 0\nb = 00\nc = 0_0\nd = 0x01\ne = 0b001\nf = 01j\ng = 01.5\nh = 1_000\n"},
		{"starred_syntax", "a, *b = xs\n(c, *d), e = pairs\n*rest, = values\ndef f(*args: *Ts):\n    return *args,\n"},
		{"dict_unpack", "a = {**base, 'k': v}\nb = {**base}\nc = {(n := 1): 2}\n"},
		{"slice_walrus", "x = a[(n := 1):2]\n"},
		{"match", "match value:\n    case 1 | 2:\n        pass\n    case [a, *rest]:\n        pass\n    case {'k': v, **rest}:\n        pass\n    case Point(x=0, y=0):\n        pass\n    case str() as s if s:\n        pass\n    case _:\n        pass\n"},
		{"soft_keywords", "match = 1\ncase = 2\ntype = 3\nmatch(match)\ntype[match] = case\n"},
		{"one_line_suites", "if x: y = 1; z = 2\nwhile x: break\nfor i in xs: print(i)\n"},
		{"semicolons", "a = 1; b = 2; pass\n"},
		{"comments", "# leading\nx = 1  # trailing\n\n# between\n"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res, _ := parse(t, tt.src)
			if res.HasErrors() {
				t.Fatalf("unexpected diagnostics:\n%s", renderDiagnostics(res, tt.src))
			}
			if res.Module == nil || len(res.Module.Body) == 0 {
				t.Fatalf("module body is empty")
			}
		})
	}
}

func TestParseRejectsInvalidPrograms(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  string
	}{
		{"missing_rhs", "x =\n"},
		{"bad_target", "1 = x\n"},
		{"bad_aug_target", "a, b += 1\n"},
		{"bad_del", "del 1\n"},
		{"bad_annotation", "a, b: int\n"},
		{"missing_colon", "if x\n    pass\n"},
		{"missing_block", "if x:\npass\n"},
		{"bad_parameter", "def f(a=1, b):\n    pass\n"},
		{"duplicate_slash", "def f(a, /, b, /):\n    pass\n"},
		{"bare_star", "def f(*):\n    pass\n"},
		{"positional_after_keyword", "f(a=1, b)\n"},
		{"multiple_stars", "*a, *b = xs\n"},
		{"walrus_statement", "x := 1\n"},
		{"walrus_attribute", "(a.b := 1)\n"},
		{"bad_pattern", "match x:\n    case *a:\n        pass\n"},
		{"bad_mapping_key", "match x:\n    case {name: value}:\n        pass\n"},
		{"mixed_except", "try:\n    pass\nexcept:\n    pass\nexcept* E:\n    pass\n"},
		{"else_without_except", "try:\n    pass\nelse:\n    pass\n"},
		{"empty_match", "match x:\n    pass\n"},
		{"bad_fstring_conversion", "x = f\"{a!z}\"\n"},
		{"decorator_without_def", "@deco\nx = 1\n"},
		{"bare_starred_value", "x = *a\n"},
		{"bare_starred_target", "*a = x\n"},
		{"bare_starred_for", "for *a in xs:\n    pass\n"},
		{"bare_starred_with", "with ctx as *a:\n    pass\n"},
		{"star_after_double_star", "f(**a, *b)\n"},
		{"namedexpr_slice_bound", "x = a[n := 1:2]\n"},
		{"multiple_match_stars", "match x:\n    case [*a, *b]:\n        pass\n"},
		{"multiple_mapping_rest", "match x:\n    case {**a, **b}:\n        pass\n"},
		{"wildcard_mapping_rest", "match x:\n    case {**_}:\n        pass\n"},
		{"empty_type_params", "def f[]():\n    pass\n"},
		{"empty_import_list", "from mod import ()\n"},
		{"leading_zeros", "x = 01\n"},
		{"leading_zeros_underscore", "x = 0_1\n"},
		{"namedexpr_dict_key", "x = {n := 1: 2}\n"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res, _ := parse(t, tt.src)
			if !res.HasErrors() {
				t.Fatalf("parse accepted invalid source:\n%s\nAST:\n%s", tt.src, ast.Sprintf(res.Module, ast.PrintOptions{}))
			}
			for _, d := range res.Diagnostics {
				if d.Severity != diagnostics.SeverityError {
					continue
				}
				if !strings.HasPrefix(string(d.Code), "PAR") {
					t.Errorf("diagnostic code = %q, want a PAR code", d.Code)
				}
				if d.Span.Start.Line < 1 {
					t.Errorf("diagnostic has no source position: %+v", d)
				}
			}
		})
	}
}

func TestParseRecoversAcrossStatements(t *testing.T) {
	t.Parallel()

	src := "x =\nif cond:\n    1 = 2\n    pass\ny = 3\nprint(y)\n"
	res, _ := parse(t, src)
	if res.Module == nil {
		t.Fatal("Module is nil")
	}
	if got := len(res.Diagnostics); got < 2 {
		t.Fatalf("got %d diagnostics, want at least two independent errors:\n%s", got, renderDiagnostics(res, src))
	}
	if len(res.Module.Body) < 2 {
		t.Errorf("module body has %d statements, want recovery to keep later statements:\n%s",
			len(res.Module.Body), ast.Sprintf(res.Module, ast.PrintOptions{}))
	}
	last := res.Module.Body[len(res.Module.Body)-1]
	call, ok := last.(*ast.ExprStmt)
	if !ok {
		t.Fatalf("last statement is %T, want the recovered print call", last)
	}
	if _, ok := call.Value.(*ast.Call); !ok {
		t.Errorf("last statement value is %T, want a call", call.Value)
	}
}

func TestParseNestingLimit(t *testing.T) {
	t.Parallel()

	cases := []string{
		"x = " + strings.Repeat("-", 400) + "1\n",
		"x = " + strings.Repeat("not ", 400) + "flag\n",
		"x = " + strings.Repeat("1**", 400) + "1\n",
	}
	for _, src := range cases {
		res, _ := parse(t, src)
		if !res.HasErrors() {
			t.Errorf("deeply nested input was accepted; want a nesting diagnostic")
			continue
		}
		if code := res.Diagnostics[0].Code; code != parser.CodeNesting {
			t.Errorf("diagnostic code = %q, want %q", code, parser.CodeNesting)
		}
	}
}

func TestParseSpans(t *testing.T) {
	t.Parallel()

	src := "x = 1\nif x:\n    y = f(2)\n"
	res, file := parse(t, src)
	if res.HasErrors() {
		t.Fatalf("diagnostics: %s", renderDiagnostics(res, src))
	}

	var count int
	ast.Walk(res.Module, func(n ast.Node) bool {
		count++
		r := n.Span()
		if r.Start < 0 || r.End < r.Start || r.End > file.Len() {
			t.Errorf("%T span %v is outside the %d-byte file", n, r, file.Len())
		}
		return true
	})
	if count == 0 {
		t.Error("Walk visited no nodes")
	}
}

// TestParseStringConstantsKeepSourceSpelling pins the merge shape the native
// literal decoder relies on: a triple-quoted literal and a run of implicitly
// concatenated literals each become one Constant whose Text is the verbatim
// source span, including the whitespace and comments between chunks.
func TestParseStringConstantsKeepSourceSpelling(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		src  string
		want string
	}{
		{"triple", "x = \"\"\"a\nb\"\"\"\n", "\"\"\"a\nb\"\"\""},
		{"adjacent", "x = (\"a\"\n     \"b\")\n", "\"a\"\n     \"b\""},
		{"adjacent_comment", "x = (\"a\"  # note\n     \"b\")\n", "\"a\"  # note\n     \"b\""},
		{"adjacent_continuation", "x = \"a\" \\\n    \"b\"\n", "\"a\" \\\n    \"b\""},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			res, file := parse(t, test.src)
			if res.HasErrors() {
				t.Fatalf("diagnostics: %s", renderDiagnostics(res, test.src))
			}
			if len(res.Module.Body) != 1 {
				t.Fatalf("module has %d statements, want 1", len(res.Module.Body))
			}
			assign, ok := res.Module.Body[0].(*ast.Assign)
			if !ok {
				t.Fatalf("statement is %T, want *ast.Assign", res.Module.Body[0])
			}
			constant, ok := assign.Value.(*ast.Constant)
			if !ok {
				t.Fatalf("value is %T, want *ast.Constant", assign.Value)
			}
			if constant.Kind != ast.Str {
				t.Errorf("constant kind = %v, want Str", constant.Kind)
			}
			if constant.Text != test.want {
				t.Errorf("constant text = %q, want %q", constant.Text, test.want)
			}
			span := constant.Span()
			if got := string(file.Text()[span.Start:span.End]); got != test.want {
				t.Errorf("span text = %q, want %q", got, test.want)
			}
		})
	}
}

func TestParseAllRepositoryFixtures(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join("..", "..", "tests", "fixtures", "*", "*.py"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no repository fixtures found")
	}
	for _, path := range files {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			file := source.FromBytes(filepath.Base(path), data)
			lexed := lexer.Lex(file)
			if lexed.HasErrors() {
				t.Fatalf("lexical errors: %+v", lexed.Diagnostics)
			}
			res := parser.Parse(file, lexed.Tokens)
			if res.HasErrors() {
				var buf bytes.Buffer
				_ = diagnostics.Render(&buf, file.Text(), res.Diagnostics, diagnostics.RenderOptions{Filename: file.Name()})
				t.Fatalf("parse errors:\n%s", buf.String())
			}
		})
	}
}

func TestGoldenAST(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join("testdata", "*.py"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no parser fixtures: %v", err)
	}
	for _, path := range files {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			name := filepath.Base(path)
			file := source.FromBytes(name, data)
			lexed := lexer.Lex(file)
			if lexed.HasErrors() {
				t.Fatalf("fixture has lexical errors: %+v", lexed.Diagnostics)
			}
			res := parser.Parse(file, lexed.Tokens)
			if res.HasErrors() {
				var buf bytes.Buffer
				_ = diagnostics.Render(&buf, file.Text(), res.Diagnostics, diagnostics.RenderOptions{Filename: file.Name()})
				t.Fatalf("fixture does not parse:\n%s", buf.String())
			}
			got := ast.Sprintf(res.Module, ast.PrintOptions{Positions: true})
			golden := strings.TrimSuffix(path, ".py") + ".ast"
			if *updateParserGoldens {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("missing golden %s; run go test ./internal/parser -run TestGoldenAST -update", golden)
			}
			if got != string(want) {
				t.Errorf("AST dump differs from %s\n--- got ---\n%s\n--- want ---\n%s", golden, got, want)
			}
		})
	}
}

func renderDiagnostics(res parser.Result, src string) string {
	file := source.FromBytes("test.py", []byte(src))
	var buf bytes.Buffer
	_ = diagnostics.Render(&buf, file.Text(), res.Diagnostics, diagnostics.RenderOptions{Filename: file.Name()})
	return buf.String()
}

func FuzzParse(f *testing.F) {
	seeds := []string{
		"x = 1\n",
		"def f(a, *b, **c):\n    return a\n",
		"match x:\n    case [a, *b]:\n        pass\n",
		"f'{x!r:>{w}}'\n",
		"class C[T](Base):\n    pass\n",
	}
	for _, seed := range seeds {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		file := source.FromBytes("fuzz.py", data)
		if len(file.Validate()) != 0 {
			return
		}
		lexed := lexer.Lex(file)
		if lexed.HasErrors() {
			return
		}
		res := parser.Parse(file, lexed.Tokens)
		_ = ast.Sprintf(res.Module, ast.PrintOptions{})
	})
}
