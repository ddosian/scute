package ast_test

import (
	"math/big"
	"strconv"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/source"
)

func TestPrintHandlesEveryNode(t *testing.T) {
	t.Parallel()

	for _, root := range allNodes() {
		root := root
		t.Run(nodeTypeName(root), func(t *testing.T) {
			t.Parallel()

			first := ast.Sprintf(root, ast.PrintOptions{})
			second := ast.Sprintf(root, ast.PrintOptions{})
			if first != second {
				t.Fatalf("Print is not deterministic:\nfirst:\n%s\nsecond:\n%s", first, second)
			}
			if !strings.HasPrefix(first, nodeTypeName(root)+"\n") {
				t.Fatalf("dump does not start with %q:\n%s", nodeTypeName(root), first)
			}
		})
	}
}

func TestPrintDump(t *testing.T) {
	t.Parallel()

	mod := &ast.Module{
		Body: []ast.Stmt{
			&ast.Assign{
				Targets: []ast.Expr{&ast.Name{ID: "x", Context: ast.StoreContext}},
				Value:   &ast.Constant{Kind: ast.Int, Value: big.NewInt(1), Text: "1"},
			},
			&ast.ExprStmt{Value: &ast.Call{
				Func: &ast.Name{ID: "print", Context: ast.LoadContext},
				Args: []ast.Expr{&ast.Name{ID: "x", Context: ast.LoadContext}},
			}},
		},
		TypeIgnores: []source.Range{{Start: 0, End: 0}},
	}

	const want = `Module
  Body:
    Assign
      Targets:
        Name
          ID: "x"
          Context: Store
      Value:
        Constant
          Kind: Int
          Value: 1
          Text: "1"
    ExprStmt
      Value:
        Call
          Func:
            Name
              ID: "print"
              Context: Load
          Args:
            Name
              ID: "x"
              Context: Load
          Keywords: <nil>
  TypeIgnores:
    0:0
`
	if got := ast.Sprintf(mod, ast.PrintOptions{}); got != want {
		t.Fatalf("unexpected dump:\n--- got ---\n%s--- want ---\n%s", got, want)
	}
}

func TestPrintPositions(t *testing.T) {
	t.Parallel()

	value := &ast.Constant{
		Base:  ast.Base{R: source.Range{Start: 3, End: 7}},
		Kind:  ast.Str,
		Value: "hi",
		Text:  `"hi"`,
	}
	const want = `Constant R=3:7
  Kind: Str
  Value: "hi"
  Text: "\"hi\""
`
	if got := ast.Sprintf(value, ast.PrintOptions{Positions: true}); got != want {
		t.Fatalf("unexpected positioned dump:\n--- got ---\n%s--- want ---\n%s", got, want)
	}
}

func TestPrintConstantValues(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		kind ast.ConstantKind
		val  any
		text string
		want string
	}{
		{"int", ast.Int, big.NewInt(42), "42", "Value: 42"},
		{"float", ast.Float, 1.25, "1.25", "Value: 1.25"},
		{"complex", ast.Complex, complex(1, 2), "1+2j", "Value: (1+2i)"},
		{"str", ast.Str, "hi", `"hi"`, `Value: "hi"`},
		{"bytes", ast.Bytes, []byte("hi"), `b"hi"`, `Value: "hi"`},
		{"bool", ast.Bool, true, "True", "Value: true"},
		{"none", ast.None, nil, "None", "Value: <nil>"},
		{"ellipsis", ast.Ellipsis, nil, "...", "Value: <nil>"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := ast.Sprintf(&ast.Constant{Kind: tc.kind, Value: tc.val, Text: tc.text}, ast.PrintOptions{})
			if !strings.Contains(got, "Kind: "+tc.kind.String()+"\n") {
				t.Errorf("dump missing kind %q:\n%s", tc.kind, got)
			}
			if !strings.Contains(got, tc.want+"\n") {
				t.Errorf("dump missing %q:\n%s", tc.want, got)
			}
			if !strings.Contains(got, "Text: "+strconv.Quote(tc.text)+"\n") {
				t.Errorf("dump missing verbatim text %q:\n%s", tc.text, got)
			}
		})
	}
}

func TestPrintNilSafety(t *testing.T) {
	t.Parallel()

	if got, want := ast.Sprintf(nil, ast.PrintOptions{}), "<nil>\n"; got != want {
		t.Fatalf("Sprintf(nil) = %q, want %q", got, want)
	}

	var b strings.Builder
	ast.Print(&b, nil, ast.PrintOptions{})
	if got, want := b.String(), "<nil>\n"; got != want {
		t.Fatalf("Print(nil) = %q, want %q", got, want)
	}

	dump := ast.Sprintf(&ast.ExprStmt{}, ast.PrintOptions{})
	if !strings.Contains(dump, "Value: <nil>\n") {
		t.Errorf("nil expression field not rendered as <nil>:\n%s", dump)
	}

	dump = ast.Sprintf(&ast.Module{}, ast.PrintOptions{})
	if !strings.Contains(dump, "Body: <nil>\n") {
		t.Errorf("nil body slice not rendered as <nil>:\n%s", dump)
	}
	if !strings.Contains(dump, "TypeIgnores: <nil>\n") {
		t.Errorf("nil type-ignore slice not rendered as <nil>:\n%s", dump)
	}
}
