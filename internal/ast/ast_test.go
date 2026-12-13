package ast_test

import (
	"fmt"
	"math/big"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/source"
)

// allNodes returns one zero-valued pointer for every concrete AST node type.
// Walk and Print must handle each entry; TestWalkVisitsEveryNode and
// TestPrintHandlesEveryNode fail (Walk/Print panic) when a type is missing from
// their dispatch. Keep this table in sync with the package.
func allNodes() []ast.Node {
	return []ast.Node{
		&ast.Module{},

		&ast.ExprStmt{},
		&ast.Assign{},
		&ast.AugAssign{},
		&ast.AnnAssign{},
		&ast.Del{},
		&ast.Pass{},
		&ast.Break{},
		&ast.Continue{},
		&ast.Return{},
		&ast.Raise{},
		&ast.Assert{},
		&ast.Global{},
		&ast.Nonlocal{},
		&ast.Import{},
		&ast.ImportFrom{},
		&ast.If{},
		&ast.While{},
		&ast.For{},
		&ast.With{},
		&ast.FunctionDef{},
		&ast.ClassDef{},
		&ast.Try{},
		&ast.Match{},
		&ast.MatchCase{},
		&ast.TypeAlias{},

		&ast.Name{},
		&ast.Constant{},
		&ast.Attribute{},
		&ast.Subscript{},
		&ast.Slice{},
		&ast.Call{},
		&ast.BinOp{},
		&ast.UnaryOp{},
		&ast.BoolOp{},
		&ast.Compare{},
		&ast.IfExp{},
		&ast.Lambda{},
		&ast.List{},
		&ast.Tuple{},
		&ast.Set{},
		&ast.Dict{},
		&ast.ListComp{},
		&ast.SetComp{},
		&ast.DictComp{},
		&ast.GeneratorExp{},
		&ast.Starred{},
		&ast.Await{},
		&ast.Yield{},
		&ast.YieldFrom{},
		&ast.NamedExpr{},
		&ast.JoinedStr{},
		&ast.FormattedValue{},

		&ast.Arguments{},
		&ast.Arg{},
		&ast.Comprehension{},
		&ast.Keyword{},
		&ast.Alias{},
		&ast.ExceptHandler{},
		&ast.WithItem{},
		&ast.TypeParam{},

		&ast.MatchValue{},
		&ast.MatchSingleton{},
		&ast.MatchSequence{},
		&ast.MatchMapping{},
		&ast.MatchClass{},
		&ast.MatchStar{},
		&ast.MatchAs{},
		&ast.MatchOr{},
	}
}

func TestAllNodesTable(t *testing.T) {
	t.Parallel()

	nodes := allNodes()
	if got, want := len(nodes), 69; got != want {
		t.Fatalf("allNodes has %d entries, want %d; update the table (and Walk/Print) when adding a node type", got, want)
	}
	seen := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		name := nodeTypeName(node)
		if seen[name] {
			t.Errorf("duplicate node type %q in allNodes", name)
		}
		seen[name] = true
	}
}

func TestOperatorStrings(t *testing.T) {
	t.Parallel()

	binary := []struct {
		op   ast.BinaryOp
		want string
	}{
		{ast.Add, "Add"}, {ast.Sub, "Sub"}, {ast.Mult, "Mult"},
		{ast.MatMult, "MatMult"}, {ast.Div, "Div"}, {ast.Mod, "Mod"},
		{ast.Pow, "Pow"}, {ast.LShift, "LShift"}, {ast.RShift, "RShift"},
		{ast.BitOr, "BitOr"}, {ast.BitXor, "BitXor"}, {ast.BitAnd, "BitAnd"},
		{ast.FloorDiv, "FloorDiv"},
	}
	for _, tc := range binary {
		if got := tc.op.String(); got != tc.want {
			t.Errorf("BinaryOp %d String() = %q, want %q", tc.op, got, tc.want)
		}
	}

	unary := []struct {
		op   ast.UnaryOperator
		want string
	}{
		{ast.Invert, "Invert"}, {ast.Not, "Not"}, {ast.UAdd, "UAdd"}, {ast.USub, "USub"},
	}
	for _, tc := range unary {
		if got := tc.op.String(); got != tc.want {
			t.Errorf("UnaryOperator %d String() = %q, want %q", tc.op, got, tc.want)
		}
	}

	boolean := []struct {
		op   ast.BoolOperator
		want string
	}{
		{ast.And, "And"}, {ast.Or, "Or"},
	}
	for _, tc := range boolean {
		if got := tc.op.String(); got != tc.want {
			t.Errorf("BoolOperator %d String() = %q, want %q", tc.op, got, tc.want)
		}
	}

	compare := []struct {
		op   ast.CompareOp
		want string
	}{
		{ast.Eq, "Eq"}, {ast.NotEq, "NotEq"}, {ast.Lt, "Lt"}, {ast.LtE, "LtE"},
		{ast.Gt, "Gt"}, {ast.GtE, "GtE"}, {ast.Is, "Is"}, {ast.IsNot, "IsNot"},
		{ast.In, "In"}, {ast.NotIn, "NotIn"},
	}
	for _, tc := range compare {
		if got := tc.op.String(); got != tc.want {
			t.Errorf("CompareOp %d String() = %q, want %q", tc.op, got, tc.want)
		}
	}
}

func TestContextKindConversionStrings(t *testing.T) {
	t.Parallel()

	contexts := []struct {
		ctx  ast.ExprContext
		want string
	}{
		{ast.LoadContext, "Load"},
		{ast.StoreContext, "Store"},
		{ast.DelContext, "Del"},
	}
	for _, tc := range contexts {
		if got := tc.ctx.String(); got != tc.want {
			t.Errorf("ExprContext %d String() = %q, want %q", tc.ctx, got, tc.want)
		}
	}

	kinds := []struct {
		kind ast.ConstantKind
		want string
	}{
		{ast.UnknownConstant, "Unknown"},
		{ast.Int, "Int"}, {ast.Float, "Float"}, {ast.Complex, "Complex"},
		{ast.Str, "Str"}, {ast.Bytes, "Bytes"}, {ast.Bool, "Bool"},
		{ast.None, "None"}, {ast.Ellipsis, "Ellipsis"},
	}
	for _, tc := range kinds {
		if got := tc.kind.String(); got != tc.want {
			t.Errorf("ConstantKind %d String() = %q, want %q", tc.kind, got, tc.want)
		}
	}

	params := []struct {
		kind ast.TypeParamKind
		want string
	}{
		{ast.TypeVar, "TypeVar"},
		{ast.ParamSpec, "ParamSpec"},
		{ast.TypeVarTuple, "TypeVarTuple"},
	}
	for _, tc := range params {
		if got := tc.kind.String(); got != tc.want {
			t.Errorf("TypeParamKind %d String() = %q, want %q", tc.kind, got, tc.want)
		}
	}

	conversions := []struct {
		conv ast.Conversion
		want string
	}{
		{ast.NoConversion, "None"},
		{ast.StrConversion, "Str"},
		{ast.ReprConversion, "Repr"},
		{ast.ASCIIConversion, "ASCII"},
	}
	for _, tc := range conversions {
		if got := tc.conv.String(); got != tc.want {
			t.Errorf("Conversion %d String() = %q, want %q", tc.conv, got, tc.want)
		}
	}
}

func TestSpanPropagation(t *testing.T) {
	t.Parallel()

	leftRange := source.Range{Start: 0, End: 1}
	rightRange := source.Range{Start: 4, End: 5}
	rootRange := source.Range{Start: 0, End: 5}

	left := &ast.Name{Base: ast.Base{R: leftRange}, ID: "a", Context: ast.LoadContext}
	right := &ast.Constant{
		Base:  ast.Base{R: rightRange},
		Kind:  ast.Int,
		Value: big.NewInt(1),
		Text:  "1",
	}
	root := &ast.BinOp{Base: ast.Base{R: rootRange}, Left: left, Op: ast.Add, Right: right}

	if got := root.Span(); got != rootRange {
		t.Fatalf("root.Span() = %v, want %v", got, rootRange)
	}
	spans := make(map[ast.Node]source.Range)
	ast.Walk(root, func(n ast.Node) bool {
		spans[n] = n.Span()
		return true
	})
	want := []struct {
		node ast.Node
		span source.Range
	}{
		{root, rootRange},
		{left, leftRange},
		{right, rightRange},
	}
	for _, tc := range want {
		if got := spans[tc.node]; got != tc.span {
			t.Errorf("%T.Span() during Walk = %v, want %v", tc.node, got, tc.span)
		}
	}

	newRange := source.Range{Start: 10, End: 11}
	left.SetSpan(newRange)
	if got := left.Span(); got != newRange {
		t.Errorf("SetSpan did not update span: got %v, want %v", got, newRange)
	}
}

func nodeTypeName(n ast.Node) string {
	return strings.TrimPrefix(fmt.Sprintf("%T", n), "*ast.")
}
