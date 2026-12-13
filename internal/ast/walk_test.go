package ast_test

import (
	"testing"

	"github.com/ddosian/scute/internal/ast"
)

func TestWalkVisitsEveryNode(t *testing.T) {
	t.Parallel()

	for _, root := range allNodes() {
		root := root
		t.Run(nodeTypeName(root), func(t *testing.T) {
			t.Parallel()

			var visited []ast.Node
			ast.Walk(root, func(n ast.Node) bool {
				visited = append(visited, n)
				return true
			})
			if len(visited) != 1 || visited[0] != root {
				t.Fatalf("Walk visited %d nodes, want exactly the root; visited: %v", len(visited), visited)
			}
		})
	}
}

func TestWalkChildOrder(t *testing.T) {
	t.Parallel()

	mod := &ast.Module{Body: []ast.Stmt{
		&ast.Assign{
			Targets: []ast.Expr{&ast.Name{ID: "x", Context: ast.StoreContext}},
			Value:   &ast.Constant{Kind: ast.Int, Text: "1"},
		},
		&ast.ExprStmt{Value: &ast.Call{
			Func: &ast.Name{ID: "print", Context: ast.LoadContext},
			Args: []ast.Expr{&ast.Name{ID: "x", Context: ast.LoadContext}},
		}},
	}}

	got := collectDescriptions(mod)
	want := []string{
		"Module",
		"Assign",
		"Name:x",
		"Constant:1",
		"ExprStmt",
		"Call",
		"Name:print",
		"Name:x",
	}
	assertStrings(t, got, want)
}

func TestWalkPrunesChildren(t *testing.T) {
	t.Parallel()

	mod := &ast.Module{Body: []ast.Stmt{
		&ast.Assign{
			Targets: []ast.Expr{&ast.Name{ID: "target"}},
			Value:   &ast.Constant{Kind: ast.Int, Text: "value"},
		},
		&ast.Pass{},
	}}

	var got []string
	ast.Walk(mod, func(n ast.Node) bool {
		got = append(got, describeNode(n))
		if _, ok := n.(*ast.Assign); ok {
			return false // Prune the assign targets and value.
		}
		return true
	})
	want := []string{"Module", "Assign", "Pass"}
	assertStrings(t, got, want)
}

func TestWalkDictSourceOrder(t *testing.T) {
	t.Parallel()

	dict := &ast.Dict{
		Keys: []ast.Expr{
			&ast.Name{ID: "k1"},
			&ast.Name{ID: "k2"},
			nil, // **mapping
		},
		Values: []ast.Expr{
			&ast.Name{ID: "v1"},
			&ast.Name{ID: "v2"},
			&ast.Name{ID: "expansion"},
		},
	}

	got := collectDescriptions(dict)
	want := []string{
		"Dict",
		"Name:k1", "Name:v1",
		"Name:k2", "Name:v2",
		"Name:expansion",
	}
	assertStrings(t, got, want)
}

func TestWalkFunctionDefSourceOrder(t *testing.T) {
	t.Parallel()

	fn := &ast.FunctionDef{
		Name:       "f",
		Decorators: []ast.Expr{&ast.Name{ID: "deco"}},
		TypeParams: []*ast.TypeParam{{Kind: ast.TypeVar, Name: "T", Bound: &ast.Name{ID: "bound"}}},
		Args: &ast.Arguments{
			Args:     []*ast.Arg{{Name: "a", Annotation: &ast.Name{ID: "ann"}}},
			Defaults: []ast.Expr{&ast.Name{ID: "default"}},
		},
		Returns: &ast.Name{ID: "ret"},
		Body:    []ast.Stmt{&ast.Pass{}},
	}

	got := collectDescriptions(fn)
	want := []string{
		"FunctionDef",
		"Name:deco",
		"TypeParam:T",
		"Name:bound",
		"Arguments",
		"Arg:a",
		"Name:ann",
		"Name:default",
		"Name:ret",
		"Pass",
	}
	assertStrings(t, got, want)
}

func TestWalkNilRoot(t *testing.T) {
	t.Parallel()

	called := false
	ast.Walk(nil, func(ast.Node) bool {
		called = true
		return true
	})
	if called {
		t.Fatal("Walk(nil) called the visitor")
	}
}

func collectDescriptions(root ast.Node) []string {
	var got []string
	ast.Walk(root, func(n ast.Node) bool {
		got = append(got, describeNode(n))
		return true
	})
	return got
}

func describeNode(n ast.Node) string {
	switch n := n.(type) {
	case *ast.Name:
		return "Name:" + n.ID
	case *ast.Constant:
		return "Constant:" + n.Text
	case *ast.Arg:
		return "Arg:" + n.Name
	case *ast.TypeParam:
		return "TypeParam:" + n.Name
	default:
		return nodeTypeName(n)
	}
}

func assertStrings(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d entries %q, want %d entries %q", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("entry %d = %q, want %q (full sequence: %q)", i, got[i], want[i], got)
		}
	}
}
