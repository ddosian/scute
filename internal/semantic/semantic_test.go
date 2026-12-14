package semantic_test

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/parser"
	"github.com/ddosian/scute/internal/semantic"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

func analyze(t *testing.T, src string) semantic.Result {
	t.Helper()
	file := source.FromBytes("test.py", []byte(src))
	lexed := lexer.Lex(file)
	if lexed.HasErrors() {
		t.Fatalf("lexical errors:\n%s", render(lexed.Diagnostics))
	}
	parsed := parser.Parse(file, lexed.Tokens)
	if parsed.HasErrors() {
		t.Fatalf("parse errors:\n%s", render(parsed.Diagnostics))
	}
	return semantic.Analyze(file, parsed.Module)
}

func render(ds []diagnostics.Diagnostic) string {
	var b strings.Builder
	for _, d := range ds {
		b.WriteString(d.Error())
		b.WriteByte('\n')
	}
	return b.String()
}

func TestAnalyzeValidPrograms(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  string
	}{
		{"module", "x = 1\nprint(x)\n"},
		{"closure", "def outer(x):\n    def inner():\n        return x\n    return inner\n"},
		{"nonlocal", "def outer():\n    x = 1\n    def inner():\n        nonlocal x\n        x = 2\n    inner()\n"},
		{"global", "x = 0\ndef f():\n    global x\n    x = 1\n"},
		{"class_scope", "def f():\n    x = 1\n    class C:\n        y = x\n        def m(self):\n            return x\n    return C\n"},
		{"comprehension", "def f(xs):\n    return [x * 2 for x in xs if x]\n"},
		{"nested_comprehension", "def f(xs):\n    return [[y for y in x] for x in xs]\n"},
		{"walrus_comprehension", "def f(xs):\n    return [(y := x) for x in xs if (z := x)]\n"},
		{"async_comprehension", "async def f(xs):\n    return [x async for x in xs]\n"},
		{"await_in_comprehension", "async def f(xs):\n    return [await g(x) for x in xs]\n"},
		{"lambda_yield", "f = lambda: (yield 1)\n"},
		{"patterns", "match value:\n    case [x, *rest] if x:\n        pass\n    case {'k': v, **rest}:\n        pass\n    case Point(x=0) as p:\n        pass\n    case _:\n        pass\n"},
		{"or_pattern", "match value:\n    case [x] | (x,):\n        pass\n"},
		{"type_params", "def f[T, *Ts, **P](value: T) -> T:\n    return value\nclass C[T: int]:\n    pass\ntype Alias[T] = list[T] | None\n"},
		{"class_cell", "class C:\n    def m(self):\n        return __class__\n    def n(self):\n        return super().n()\n"},
		{"mro", "class A: pass\nclass B(A): pass\nclass C(A): pass\nclass D(B, C): pass\n"},
		{"slots", "class C:\n    __slots__ = ('a', 'b')\n    def __init__(self):\n        self.a = 1\n"},
		{"metaclass", "class C(Base, metaclass=Meta, **options):\n    pass\n"},
		{"duplicate_star_kwargs", "f(**a, **b)\n"},
		{"import_before_global", "def f():\n    import x\n    global x\n"},
		{"import_before_nonlocal", "def f():\n    x = 1\n    def g():\n        from m import x\n        nonlocal x\n"},
		{"annotation_lambda_yield", "def f[T]() -> (lambda: (yield 1)):\n    pass\n"},
		{"annotation_lambda_walrus", "def f[T]() -> (lambda: (x := 1)):\n    pass\n"},
		{"outer_function_annotation_yield", "def f():\n    def g() -> (yield 1):\n        pass\n"},
		{"module_star_import", "from mod import *\n"},
		{"kind_flow", "def g():\n    yield 1\nasync def c():\n    await f()\nasync def ag():\n    yield 1\n"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res := analyze(t, tt.src)
			if res.HasErrors() {
				t.Fatalf("unexpected diagnostics:\n%s", render(res.Diagnostics))
			}
		})
	}
}

func TestAnalyzeInvalidPrograms(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  string
		code diagnostics.Code
	}{
		{"duplicate_parameter", "def f(a, a):\n    pass\n", semantic.CodeDuplicateParameter},
		{"return_outside", "return 1\n", semantic.CodeReturnOutsideFunction},
		{"break_outside", "break\n", semantic.CodeBreakOutsideLoop},
		{"continue_outside", "continue\n", semantic.CodeContinueOutsideLoop},
		{"await_outside", "await f()\n", semantic.CodeAwaitOutsideAsync},
		{"yield_outside", "yield 1\n", semantic.CodeYieldOutsideFunction},
		{"yield_in_comprehension", "def f():\n    return [(yield x) for x in xs]\n", semantic.CodeYieldInComprehension},
		{"yield_from_async", "async def f():\n    yield from g()\n", semantic.CodeYieldFromInAsync},
		{"return_async_generator", "async def f():\n    yield 1\n    return 2\n", semantic.CodeReturnValueAsyncGenerator},
		{"nonlocal_module", "nonlocal x\n", semantic.CodeNonlocalAtModule},
		{"nonlocal_missing", "def f():\n    nonlocal x\n", semantic.CodeNonlocalNoBinding},
		{"global_nonlocal", "def f():\n    global x\n    nonlocal x\n", semantic.CodeGlobalNonlocalConflict},
		{"parameter_global", "def f(x):\n    global x\n", semantic.CodeParameterGlobal},
		{"parameter_nonlocal", "def f(x):\n    nonlocal x\n", semantic.CodeParameterNonlocal},
		{"annotated_global", "x: int\nglobal x\n", semantic.CodeAnnotatedGlobal},
		{"used_before_global", "print(x)\nglobal x\n", semantic.CodeUsedBeforeGlobal},
		{"assigned_before_global", "x = 1\nglobal x\n", semantic.CodeAssignedBeforeGlobal},
		{"used_before_nonlocal", "def f():\n    x = 1\n    def g():\n        print(x)\n        nonlocal x\n", semantic.CodeUsedBeforeNonlocal},
		{"assigned_before_nonlocal", "def f():\n    x = 1\n    def g():\n        x = 2\n        nonlocal x\n", semantic.CodeAssignedBeforeNonlocal},
		{"del_before_global", "del x\nglobal x\n", semantic.CodeAssignedBeforeGlobal},
		{"star_import_function", "def f():\n    from mod import *\n", semantic.CodeImportStarNotModule},
		{"duplicate_type_param", "def f[T, T]():\n    pass\n", semantic.CodeDuplicateTypeParam},
		{"duplicate_keyword", "f(a=1, a=2)\n", semantic.CodeDuplicateKeyword},
		{"walrus_iterable", "def f():\n    return [x for x in (y := xs)]\n", semantic.CodeWalrusInIterable},
		{"walrus_class_comprehension", "class C:\n    [x for x in xs if (y := x)]\n", semantic.CodeWalrusInClassComp},
		{"async_comprehension_outside", "def f():\n    return [x async for x in xs]\n", semantic.CodeAsyncCompOutsideAsync},
		{"async_for_outside", "def f():\n    async for x in xs:\n        pass\n", semantic.CodeAsyncForOutsideAsync},
		{"async_with_outside", "def f():\n    async with x:\n        pass\n", semantic.CodeAsyncWithOutsideAsync},
		{"duplicate_pattern_capture", "match v:\n    case [x, x]:\n        pass\n", semantic.CodeDuplicatePatternCapture},
		{"or_pattern_names", "match v:\n    case [x] | [y]:\n        pass\n", semantic.CodeOrPatternNames},
		{"mro_conflict", "class X: pass\nclass Y: pass\nclass A(X, Y): pass\nclass B(Y, X): pass\nclass C(A, B): pass\n", semantic.CodeMROConflict},
		{"inheritance_cycle", "class A(B): pass\nclass B(A): pass\n", semantic.CodeInheritanceCycle},
		{"duplicate_base", "class A: pass\nclass B(A, A): pass\n", semantic.CodeDuplicateBase},
		{"walrus_rebind_comprehension", "def f(xs):\n    return [(x := 1) for x in xs]\n", semantic.CodeWalrusRebindComprehension},
		{"generic_yield", "def f[T]() -> (yield 1):\n    pass\n", semantic.CodeAnnotationYield},
		{"generic_namedexpr", "def f[T]() -> (x := 1):\n    pass\n", semantic.CodeAnnotationNamedExpr},
		{"bound_namedexpr", "def f[T: (x := 1)]():\n    pass\n", semantic.CodeAnnotationNamedExpr},
		{"generic_await", "def f[T]() -> (await g()):\n    pass\n", semantic.CodeAnnotationAwait},
		{"alias_yield", "type A = (yield 1)\n", semantic.CodeAnnotationYield},
		{"nonlocal_type_param", "def f[T]():\n    def g():\n        nonlocal T\n        T = 1\n", semantic.CodeNonlocalTypeParam},
		{"assign_debug", "__debug__ = 1\n", semantic.CodeCannotAssignDebug},
		{"delete_debug", "del __debug__\n", semantic.CodeCannotAssignDebug},
		{"parameter_debug", "def f(__debug__):\n    pass\n", semantic.CodeCannotAssignDebug},
		{"pattern_debug", "match x:\n    case __debug__:\n        pass\n", semantic.CodeCannotAssignDebug},
		{"return_in_except_star", "def f():\n    try:\n        raise ExceptionGroup('g', [ValueError()])\n    except* ValueError:\n        return 1\n", semantic.CodeControlFlowInExceptStar},
		{"break_in_except_star", "while True:\n    try:\n        raise ExceptionGroup('g', [ValueError()])\n    except* ValueError:\n        break\n", semantic.CodeControlFlowInExceptStar},
		{"continue_in_except_star", "while True:\n    try:\n        raise ExceptionGroup('g', [ValueError()])\n    except* ValueError:\n        continue\n", semantic.CodeControlFlowInExceptStar},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res := analyze(t, tt.src)
			if !res.HasErrors() {
				t.Fatalf("expected a %s diagnostic, got none", tt.code)
			}
			for _, d := range res.Diagnostics {
				if d.Code == tt.code {
					return
				}
			}
			t.Fatalf("missing %s; diagnostics:\n%s", tt.code, render(res.Diagnostics))
		})
	}
}

func TestDuplicateParameterNote(t *testing.T) {
	t.Parallel()
	res := analyze(t, "def f(alpha, alpha):\n    pass\n")
	if !res.HasErrors() {
		t.Fatal("duplicate parameter did not produce an error")
	}
	var primary, note *diagnostics.Diagnostic
	for i := range res.Diagnostics {
		d := &res.Diagnostics[i]
		if d.Code != semantic.CodeDuplicateParameter {
			continue
		}
		switch d.Severity {
		case diagnostics.SeverityError:
			primary = d
		case diagnostics.SeverityNote:
			note = d
		}
	}
	if primary == nil || primary.Message != `duplicate argument "alpha" in function definition` {
		t.Fatalf("primary diagnostic = %+v", primary)
	}
	if note == nil {
		t.Fatalf("missing secondary note diagnostic: %+v", res.Diagnostics)
	}
	if !strings.Contains(note.Message, `first "alpha" parameter defined here`) {
		t.Errorf("note message = %q", note.Message)
	}
	if note.Span.Start.Line != 1 || !note.Span.Start.Before(primary.Span.Start) {
		t.Errorf("note span %v should point at the earlier parameter, before %v", note.Span, primary.Span)
	}
}

func TestNonlocalSuggestion(t *testing.T) {
	t.Parallel()
	check := func(t *testing.T, name, wantHint string) {
		t.Helper()
		src := "def outer():\n    option = 1\n    def inner():\n        nonlocal " + name + "\n"
		res := analyze(t, src)
		if !res.HasErrors() {
			t.Fatal("missing nonlocal produced no error")
		}
		var found *diagnostics.Diagnostic
		for i := range res.Diagnostics {
			if res.Diagnostics[i].Severity == diagnostics.SeverityError &&
				res.Diagnostics[i].Code == semantic.CodeNonlocalNoBinding {
				found = &res.Diagnostics[i]
				break
			}
		}
		if found == nil {
			t.Fatalf("missing SEM011 diagnostic: %+v", res.Diagnostics)
		}
		if got, want := found.Message, fmt.Sprintf("no binding for nonlocal %q found", name); got != want {
			t.Errorf("message = %q, want %q", got, want)
		}
		if wantHint == "" {
			if len(found.Notes) != 0 {
				t.Errorf("unexpected suggestion for %q: %+v", name, found.Notes)
			}
			return
		}
		if len(found.Notes) != 1 || found.Notes[0].Message != wantHint {
			t.Errorf("notes = %+v, want %q", found.Notes, wantHint)
		}
		again := analyze(t, src)
		for _, d := range again.Diagnostics {
			if d.Code == semantic.CodeNonlocalNoBinding {
				if len(d.Notes) != 1 || d.Notes[0].Message != wantHint {
					t.Errorf("suggestion not deterministic: %+v", d.Notes)
				}
				break
			}
		}
	}
	t.Run("close name", func(t *testing.T) {
		t.Parallel()
		check(t, "opton", `did you mean "option"?`)
	})
	t.Run("no close match", func(t *testing.T) {
		t.Parallel()
		check(t, "totally_unrelated", "")
	})
}

func TestDuplicateKeywordNote(t *testing.T) {
	t.Parallel()
	res := analyze(t, "f(alpha=1, alpha=2)\n")
	var noteFound bool
	for _, d := range res.Diagnostics {
		if d.Severity == diagnostics.SeverityNote && d.Code == semantic.CodeDuplicateKeyword {
			noteFound = true
			if !strings.Contains(d.Message, `first "alpha" keyword argument appears here`) {
				t.Errorf("note message = %q", d.Message)
			}
		}
	}
	if !noteFound {
		t.Fatalf("missing duplicate-keyword note: %+v", res.Diagnostics)
	}
}

func TestClosureCellsAndFreeVars(t *testing.T) {
	t.Parallel()

	src := "def outer(x):\n    y = 1\n    def middle():\n        def inner():\n            return x + y\n        return inner\n    return middle\n"
	res := analyze(t, src)
	if res.HasErrors() {
		t.Fatalf("diagnostics:\n%s", render(res.Diagnostics))
	}

	var outer, middle, inner *semantic.FunctionInfo
	for node, fi := range res.Info.Functions {
		_ = node
		switch fi.Name {
		case "outer":
			outer = fi
		case "middle":
			middle = fi
		case "inner":
			inner = fi
		}
	}
	if outer == nil || middle == nil || inner == nil {
		t.Fatalf("missing functions: outer=%v middle=%v inner=%v", outer, middle, inner)
	}
	if got, want := strings.Join(outer.Cells(), ","), "x,y"; got != want {
		t.Errorf("outer cells = %q, want %q", got, want)
	}
	if got, want := strings.Join(middle.FreeVars(), ","), "x,y"; got != want {
		t.Errorf("middle free vars = %q, want %q", got, want)
	}
	if got, want := strings.Join(inner.FreeVars(), ","), "x,y"; got != want {
		t.Errorf("inner free vars = %q, want %q", got, want)
	}
}

func TestFunctionMetadata(t *testing.T) {
	t.Parallel()

	src := "async def f(a, b=1, /, c=2, *args: T, d, e=3, **kw) -> R:\n    yield 1\n"
	res := analyze(t, src)
	if res.HasErrors() {
		t.Fatalf("diagnostics:\n%s", render(res.Diagnostics))
	}
	var fi *semantic.FunctionInfo
	for _, candidate := range res.Info.Functions {
		if candidate.Name == "f" {
			fi = candidate
			break
		}
	}
	if fi == nil {
		t.Fatal("function f not found")
	}
	if !fi.IsAsync || fi.Kind != semantic.AsyncGeneratorFunction {
		t.Errorf("kind = %v async=%v, want async generator", fi.Kind, fi.IsAsync)
	}
	if got, want := fi.Defaults, 3; got != want {
		t.Errorf("defaults = %d, want %d", got, want)
	}
	if got, want := fi.Annotations, 2; got != want {
		t.Errorf("annotations = %d, want %d", got, want)
	}
	if got, want := len(fi.Params), 7; got != want {
		t.Fatalf("params = %d, want %d", got, want)
	}
	if fi.Params[0].Kind != semantic.PositionalOnlyParam || fi.Params[2].Kind != semantic.PositionalParam {
		t.Errorf("positional-only split is wrong: %+v", fi.Params[:3])
	}
	if fi.Params[3].Kind != semantic.VarArgParam || fi.Params[5].Kind != semantic.KeywordOnlyParam || fi.Params[6].Kind != semantic.KwArgParam {
		t.Errorf("parameter kinds are wrong: %+v", fi.Params)
	}
}

func TestMRO(t *testing.T) {
	t.Parallel()

	src := "class A: pass\nclass B(A): pass\nclass C(A): pass\nclass D(B, C): pass\n"
	res := analyze(t, src)
	if res.HasErrors() {
		t.Fatalf("diagnostics:\n%s", render(res.Diagnostics))
	}
	for _, info := range res.Info.Classes {
		if info.Name != "D" {
			continue
		}
		if got, want := strings.Join(info.MRO, ","), "D,B,C,A,object"; got != want {
			t.Fatalf("D MRO = %q, want %q", got, want)
		}
		return
	}
	t.Fatal("class D not found")
}

func TestScopingRules(t *testing.T) {
	t.Parallel()

	src := "x = 1\n" +
		"class C:\n" +
		"    attr = 1\n" +
		"    values = [attr for _ in range(1)]\n" +
		"    def method(self):\n" +
		"        return attr\n" +
		"def f(xs):\n" +
		"    return [x for x in x]\n" +
		"def g(xs):\n" +
		"    return [(y := x) for x in xs]\n"
	res := analyze(t, src)
	if res.HasErrors() {
		t.Fatalf("diagnostics:\n%s", render(res.Diagnostics))
	}

	// Class attributes are not lexical bindings for methods or comprehensions.
	classAttrs := occurrencesOf(res, "attr")
	if len(classAttrs) < 2 {
		t.Fatalf("expected class-body and method attr occurrences, got %d", len(classAttrs))
	}
	for _, occ := range classAttrs {
		if occ.Context != ast.LoadContext {
			continue
		}
		if occ.Resolution == semantic.ClassLocalResolution || occ.Resolution == semantic.FreeResolution {
			t.Errorf("attr at %v resolved as %s in a nested code scope; want global", occ.Name.Span(), occ.Resolution)
		}
	}

	// The first comprehension iterable is evaluated in the enclosing scope;
	// the target and element are local to the comprehension.
	var xOccurrences []*semantic.Occurrence
	for _, occ := range occurrencesOf(res, "x") {
		if occ.Name.Span().Start > len("x = 1\nclass C:") {
			xOccurrences = append(xOccurrences, occ)
		}
	}
	if len(xOccurrences) < 3 {
		t.Fatalf("expected comprehension x occurrences, got %d", len(xOccurrences))
	}
	var sawOuterIter, sawCompTarget, sawCompElt bool
	for _, occ := range xOccurrences {
		switch {
		case occ.Context == ast.LoadContext && occ.Resolution == semantic.GlobalResolution:
			sawOuterIter = true
		case occ.Context == ast.StoreContext && occ.Scope.Kind == semantic.ComprehensionScope:
			sawCompTarget = true
		case occ.Context == ast.LoadContext && occ.Resolution == semantic.LocalResolution && occ.Scope.Kind == semantic.ComprehensionScope:
			sawCompElt = true
		}
	}
	if !sawOuterIter || !sawCompTarget || !sawCompElt {
		t.Errorf("comprehension scoping missing: outerIter=%v target=%v elt=%v", sawOuterIter, sawCompTarget, sawCompElt)
	}

	// A walrus target inside a comprehension belongs to the enclosing function.
	wals := occurrencesOf(res, "y")
	if len(wals) != 1 {
		t.Fatalf("walrus occurrences = %d, want 1", len(wals))
	}
	if wals[0].Scope.Kind != semantic.FunctionScope || wals[0].Scope.Name != "g" {
		t.Errorf("walrus bound in %s %q, want function g", wals[0].Scope.Kind, wals[0].Scope.Name)
	}
}

func TestClassCell(t *testing.T) {
	t.Parallel()

	src := "class C:\n    def m(self):\n        return __class__, super().m()\n"
	res := analyze(t, src)
	if res.HasErrors() {
		t.Fatalf("diagnostics:\n%s", render(res.Diagnostics))
	}
	var classScope *semantic.Scope
	for _, scope := range res.Info.ScopeOf {
		if scope.Kind == semantic.ClassScope {
			classScope = scope
		}
	}
	if classScope == nil || !classScope.ImplicitClassCell {
		t.Fatal("class scope does not own an implicit __class__ cell")
	}
	occ := occurrencesOf(res, "__class__")
	if len(occ) != 1 || occ[0].Resolution != semantic.FreeResolution {
		t.Fatalf("__class__ occurrences = %+v, want one free occurrence", occ)
	}
	if occ[0].Binding == nil || occ[0].Binding.Kind != semantic.ImplicitBinding {
		t.Errorf("__class__ binding = %+v, want implicit class cell", occ[0].Binding)
	}
}

func TestClassCellOnlyForNestedCode(t *testing.T) {
	t.Parallel()

	for _, src := range []string{
		"class C:\n    x = __class__\n",
		"class C:\n    x = super()\n",
		"class C:\n    x = [__class__ for _ in range(1)]\n",
	} {
		res := analyze(t, src)
		if res.HasErrors() {
			t.Fatalf("%q diagnostics:\n%s", src, render(res.Diagnostics))
		}
		for _, scope := range res.Info.ScopeOf {
			if scope.Kind == semantic.ClassScope && scope.ImplicitClassCell {
				t.Errorf("%q created a class cell for a class-body-only reference", src)
			}
		}
	}

	res := analyze(t, "class C:\n    f = lambda: super()\n")
	if res.HasErrors() {
		t.Fatalf("lambda diagnostics:\n%s", render(res.Diagnostics))
	}
	found := false
	for _, scope := range res.Info.ScopeOf {
		if scope.Kind == semantic.ClassScope && scope.ImplicitClassCell {
			found = true
		}
	}
	if !found {
		t.Error("a lambda in the class body should create the class cell")
	}
}

func TestZeroArgumentSuperFreeVariables(t *testing.T) {
	t.Parallel()

	src := "class C:\n    def m(self):\n        def inner():\n            return super()\n        return inner\n"
	res := analyze(t, src)
	if res.HasErrors() {
		t.Fatalf("diagnostics:\n%s", render(res.Diagnostics))
	}
	for _, info := range res.Info.Functions {
		if info.Name == "m" || info.Name == "inner" {
			if !contains(info.FreeVars(), "__class__") {
				t.Errorf("%s free vars = %v, want __class__", info.Name, info.FreeVars())
			}
		}
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestMRODeferredForRuntimeBases(t *testing.T) {
	t.Parallel()

	res := analyze(t, "class C(External):\n    pass\n")
	if res.HasErrors() {
		t.Fatalf("diagnostics:\n%s", render(res.Diagnostics))
	}
	for _, info := range res.Info.Classes {
		if info.Name != "C" {
			continue
		}
		if !info.MRODeferred || info.MRO != nil {
			t.Fatalf("MRO = %v deferred=%v, want deferred", info.MRO, info.MRODeferred)
		}
		return
	}
	t.Fatal("class C not found")
}

func occurrencesOf(res semantic.Result, name string) []*semantic.Occurrence {
	var out []*semantic.Occurrence
	for _, occ := range res.Info.Names {
		if occ.Name.ID == name {
			out = append(out, occ)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name.Span().Start < out[j].Name.Span().Start
	})
	return out
}

func TestTypeParamAnnotations(t *testing.T) {
	t.Parallel()

	src := "def f[T: int]() -> T:\n    return T\nclass C[T]:\n    pass\ntype A[T] = list[T]\n"
	res := analyze(t, src)
	if res.HasErrors() {
		t.Fatalf("diagnostics:\n%s", render(res.Diagnostics))
	}
	if got, want := len(res.Info.Annotations), 3; got != want {
		t.Fatalf("annotations = %d, want %d", got, want)
	}
	for _, info := range res.Info.Annotations {
		if len(info.TypeParams) != 1 || info.TypeParams[0] != "T" {
			t.Errorf("annotation %v type params = %v", info.Kind, info.TypeParams)
		}
	}
}

func FuzzAnalyze(f *testing.F) {
	seeds := []string{
		"x = 1\n",
		"def f(a, *b, **c):\n    return a\n",
		"class C[T](Base):\n    def m(self):\n        return super()\n",
		"match x:\n    case [a, *b]:\n        pass\n",
		"def f():\n    return [(y := x) for x in xs]\n",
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
		parsed := parser.Parse(file, lexed.Tokens)
		if parsed.HasErrors() {
			return
		}
		res := semantic.Analyze(file, parsed.Module)
		_ = semantic.Dump(res.Info)
	})
}
