package ast

import (
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"

	"github.com/ddosian/scute/internal/source"
)

// PrintOptions controls the AST dump format.
type PrintOptions struct {
	// Positions includes each node's byte range in its header.
	Positions bool
}

// Print writes a stable, readable dump of root to w. The format is part of the
// test interface: changes require updating golden files. Field names are
// printed, nil interfaces and nil slices appear as <nil>, slices print one
// element per line, operators use their CPython names, and constants include
// their kind plus value and source text.
//
// Print ignores write errors because it has no error return; callers that need
// to detect them should use [Sprintf] and write the result themselves.
func Print(w io.Writer, root Node, opts PrintOptions) {
	_, _ = io.WriteString(w, Sprintf(root, opts))
}

// Sprintf returns the [Print] dump of root as a string.
func Sprintf(root Node, opts PrintOptions) string {
	var p printer
	p.positions = opts.Positions
	p.node(root)
	return p.b.String()
}

type printer struct {
	b         strings.Builder
	positions bool
	depth     int
}

func (p *printer) indent() {
	for i := 0; i < p.depth; i++ {
		p.b.WriteString("  ")
	}
}

func (p *printer) line(format string, args ...any) {
	p.indent()
	fmt.Fprintf(&p.b, format, args...)
	p.b.WriteByte('\n')
}

func (p *printer) header(n Node, name string) {
	if !p.positions {
		p.line("%s", name)
		return
	}
	r := n.Span()
	p.line("%s R=%d:%d", name, r.Start, r.End)
}

// field prints a named child node, or <nil> when child is an untyped nil
// interface. Typed nil pointers are invalid AST and are not treated as nil.
func (p *printer) field(name string, child Node) {
	if child == nil {
		p.line("%s: <nil>", name)
		return
	}
	p.line("%s:", name)
	p.depth++
	p.node(child)
	p.depth--
}

// list prints a named child slice. A nil slice is <nil>; an empty slice is [].
// It is a free function because Go methods cannot have type parameters.
func list[T Node](p *printer, name string, items []T) {
	if items == nil {
		p.line("%s: <nil>", name)
		return
	}
	if len(items) == 0 {
		p.line("%s: []", name)
		return
	}
	p.line("%s:", name)
	p.depth++
	for _, item := range items {
		p.node(item)
	}
	p.depth--
}

func (p *printer) str(name, value string) {
	p.line("%s: %q", name, value)
}

func (p *printer) boolean(name string, value bool) {
	p.line("%s: %t", name, value)
}

func (p *printer) integer(name string, value int) {
	p.line("%s: %d", name, value)
}

func (p *printer) names(name string, values []string) {
	if values == nil {
		p.line("%s: <nil>", name)
		return
	}
	if len(values) == 0 {
		p.line("%s: []", name)
		return
	}
	p.line("%s:", name)
	p.depth++
	for _, value := range values {
		p.line("%q", value)
	}
	p.depth--
}

func (p *printer) compareOps(name string, ops []CompareOp) {
	if ops == nil {
		p.line("%s: <nil>", name)
		return
	}
	if len(ops) == 0 {
		p.line("%s: []", name)
		return
	}
	p.line("%s:", name)
	p.depth++
	for _, op := range ops {
		p.line("%s", op)
	}
	p.depth--
}

func (p *printer) ranges(name string, ranges []source.Range) {
	if ranges == nil {
		p.line("%s: <nil>", name)
		return
	}
	if len(ranges) == 0 {
		p.line("%s: []", name)
		return
	}
	p.line("%s:", name)
	p.depth++
	for _, r := range ranges {
		p.line("%d:%d", r.Start, r.End)
	}
	p.depth--
}

func (p *printer) argsField(name string, args *Arguments) {
	if args == nil {
		p.line("%s: <nil>", name)
		return
	}
	p.field(name, args)
}

func (p *printer) argField(name string, arg *Arg) {
	if arg == nil {
		p.line("%s: <nil>", name)
		return
	}
	p.field(name, arg)
}

func (p *printer) node(n Node) {
	if n == nil {
		p.line("<nil>")
		return
	}

	switch n := n.(type) {
	case *Module:
		p.header(n, "Module")
		p.depth++
		list(p, "Body", n.Body)
		p.ranges("TypeIgnores", n.TypeIgnores)
		p.depth--

	case *ExprStmt:
		p.header(n, "ExprStmt")
		p.depth++
		p.field("Value", n.Value)
		p.depth--
	case *Assign:
		p.header(n, "Assign")
		p.depth++
		list(p, "Targets", n.Targets)
		p.field("Value", n.Value)
		p.depth--
	case *AugAssign:
		p.header(n, "AugAssign")
		p.depth++
		p.field("Target", n.Target)
		p.line("Op: %s", n.Op)
		p.field("Value", n.Value)
		p.depth--
	case *AnnAssign:
		p.header(n, "AnnAssign")
		p.depth++
		p.field("Target", n.Target)
		p.field("Annotation", n.Annotation)
		p.field("Value", n.Value)
		p.boolean("Simple", n.Simple)
		p.depth--
	case *Del:
		p.header(n, "Del")
		p.depth++
		list(p, "Targets", n.Targets)
		p.depth--
	case *Pass:
		p.header(n, "Pass")
	case *Break:
		p.header(n, "Break")
	case *Continue:
		p.header(n, "Continue")
	case *Return:
		p.header(n, "Return")
		p.depth++
		p.field("Value", n.Value)
		p.depth--
	case *Raise:
		p.header(n, "Raise")
		p.depth++
		p.field("Exc", n.Exc)
		p.field("Cause", n.Cause)
		p.depth--
	case *Assert:
		p.header(n, "Assert")
		p.depth++
		p.field("Test", n.Test)
		p.field("Msg", n.Msg)
		p.depth--
	case *Global:
		p.header(n, "Global")
		p.depth++
		p.names("Names", n.Names)
		p.depth--
	case *Nonlocal:
		p.header(n, "Nonlocal")
		p.depth++
		p.names("Names", n.Names)
		p.depth--
	case *Import:
		p.header(n, "Import")
		p.depth++
		list(p, "Names", n.Names)
		p.depth--
	case *ImportFrom:
		p.header(n, "ImportFrom")
		p.depth++
		p.str("Module", n.Module)
		list(p, "Names", n.Names)
		p.integer("Level", n.Level)
		p.depth--
	case *If:
		p.header(n, "If")
		p.depth++
		p.field("Test", n.Test)
		list(p, "Body", n.Body)
		list(p, "Else", n.Else)
		p.depth--
	case *While:
		p.header(n, "While")
		p.depth++
		p.field("Test", n.Test)
		list(p, "Body", n.Body)
		list(p, "Else", n.Else)
		p.depth--
	case *For:
		p.header(n, "For")
		p.depth++
		p.field("Target", n.Target)
		p.field("Iter", n.Iter)
		list(p, "Body", n.Body)
		list(p, "Else", n.Else)
		p.boolean("Async", n.Async)
		p.depth--
	case *With:
		p.header(n, "With")
		p.depth++
		list(p, "Items", n.Items)
		list(p, "Body", n.Body)
		p.boolean("Async", n.Async)
		p.depth--
	case *FunctionDef:
		p.header(n, "FunctionDef")
		p.depth++
		p.str("Name", n.Name)
		list(p, "TypeParams", n.TypeParams)
		p.argsField("Args", n.Args)
		p.field("Returns", n.Returns)
		list(p, "Body", n.Body)
		list(p, "Decorators", n.Decorators)
		p.boolean("Async", n.Async)
		p.depth--
	case *ClassDef:
		p.header(n, "ClassDef")
		p.depth++
		p.str("Name", n.Name)
		list(p, "TypeParams", n.TypeParams)
		list(p, "Bases", n.Bases)
		list(p, "Keywords", n.Keywords)
		list(p, "Body", n.Body)
		list(p, "Decorators", n.Decorators)
		p.depth--
	case *Try:
		p.header(n, "Try")
		p.depth++
		list(p, "Body", n.Body)
		list(p, "Handlers", n.Handlers)
		list(p, "Else", n.Else)
		list(p, "Finally", n.Finally)
		p.boolean("Star", n.Star)
		p.depth--
	case *Match:
		p.header(n, "Match")
		p.depth++
		p.field("Subject", n.Subject)
		list(p, "Cases", n.Cases)
		p.depth--
	case *MatchCase:
		p.header(n, "MatchCase")
		p.depth++
		p.field("Pattern", n.Pattern)
		p.field("Guard", n.Guard)
		list(p, "Body", n.Body)
		p.depth--
	case *TypeAlias:
		p.header(n, "TypeAlias")
		p.depth++
		p.field("Name", n.Name)
		list(p, "TypeParams", n.TypeParams)
		p.field("Value", n.Value)
		p.depth--

	case *Name:
		p.header(n, "Name")
		p.depth++
		p.str("ID", n.ID)
		p.line("Context: %s", n.Context)
		p.depth--
	case *Constant:
		p.header(n, "Constant")
		p.depth++
		p.line("Kind: %s", n.Kind)
		p.line("Value: %s", constantValue(n.Value))
		p.str("Text", n.Text)
		p.depth--
	case *Attribute:
		p.header(n, "Attribute")
		p.depth++
		p.field("Value", n.Value)
		p.str("Attr", n.Attr)
		p.line("Context: %s", n.Context)
		p.depth--
	case *Subscript:
		p.header(n, "Subscript")
		p.depth++
		p.field("Value", n.Value)
		p.field("Slice", n.Slice)
		p.line("Context: %s", n.Context)
		p.depth--
	case *Slice:
		p.header(n, "Slice")
		p.depth++
		p.field("Lower", n.Lower)
		p.field("Upper", n.Upper)
		p.field("Step", n.Step)
		p.depth--
	case *Call:
		p.header(n, "Call")
		p.depth++
		p.field("Func", n.Func)
		list(p, "Args", n.Args)
		list(p, "Keywords", n.Keywords)
		p.depth--
	case *BinOp:
		p.header(n, "BinOp")
		p.depth++
		p.field("Left", n.Left)
		p.line("Op: %s", n.Op)
		p.field("Right", n.Right)
		p.depth--
	case *UnaryOp:
		p.header(n, "UnaryOp")
		p.depth++
		p.line("Op: %s", n.Op)
		p.field("Operand", n.Operand)
		p.depth--
	case *BoolOp:
		p.header(n, "BoolOp")
		p.depth++
		p.line("Op: %s", n.Op)
		list(p, "Values", n.Values)
		p.depth--
	case *Compare:
		p.header(n, "Compare")
		p.depth++
		p.field("Left", n.Left)
		p.compareOps("Ops", n.Ops)
		list(p, "Comparators", n.Comparators)
		p.depth--
	case *IfExp:
		p.header(n, "IfExp")
		p.depth++
		p.field("Test", n.Test)
		p.field("Body", n.Body)
		p.field("OrElse", n.OrElse)
		p.depth--
	case *Lambda:
		p.header(n, "Lambda")
		p.depth++
		p.argsField("Args", n.Args)
		p.field("Body", n.Body)
		p.depth--
	case *List:
		p.header(n, "List")
		p.depth++
		list(p, "Elts", n.Elts)
		p.line("Context: %s", n.Context)
		p.depth--
	case *Tuple:
		p.header(n, "Tuple")
		p.depth++
		list(p, "Elts", n.Elts)
		p.line("Context: %s", n.Context)
		p.depth--
	case *Set:
		p.header(n, "Set")
		p.depth++
		list(p, "Elts", n.Elts)
		p.depth--
	case *Dict:
		p.header(n, "Dict")
		p.depth++
		list(p, "Keys", n.Keys)
		list(p, "Values", n.Values)
		p.depth--
	case *ListComp:
		p.header(n, "ListComp")
		p.depth++
		p.field("Elt", n.Elt)
		list(p, "Generators", n.Generators)
		p.depth--
	case *SetComp:
		p.header(n, "SetComp")
		p.depth++
		p.field("Elt", n.Elt)
		list(p, "Generators", n.Generators)
		p.depth--
	case *DictComp:
		p.header(n, "DictComp")
		p.depth++
		p.field("Key", n.Key)
		p.field("Value", n.Value)
		list(p, "Generators", n.Generators)
		p.depth--
	case *GeneratorExp:
		p.header(n, "GeneratorExp")
		p.depth++
		p.field("Elt", n.Elt)
		list(p, "Generators", n.Generators)
		p.depth--
	case *Starred:
		p.header(n, "Starred")
		p.depth++
		p.field("Value", n.Value)
		p.line("Context: %s", n.Context)
		p.depth--
	case *Await:
		p.header(n, "Await")
		p.depth++
		p.field("Value", n.Value)
		p.depth--
	case *Yield:
		p.header(n, "Yield")
		p.depth++
		p.field("Value", n.Value)
		p.depth--
	case *YieldFrom:
		p.header(n, "YieldFrom")
		p.depth++
		p.field("Value", n.Value)
		p.depth--
	case *NamedExpr:
		p.header(n, "NamedExpr")
		p.depth++
		p.field("Target", n.Target)
		p.field("Value", n.Value)
		p.depth--
	case *JoinedStr:
		p.header(n, "JoinedStr")
		p.depth++
		list(p, "Values", n.Values)
		p.depth--
	case *FormattedValue:
		p.header(n, "FormattedValue")
		p.depth++
		p.field("Value", n.Value)
		p.line("Conversion: %s", n.Conversion)
		p.field("FormatSpec", n.FormatSpec)
		p.depth--

	case *Arguments:
		p.header(n, "Arguments")
		p.depth++
		list(p, "PosOnlyArgs", n.PosOnlyArgs)
		list(p, "Args", n.Args)
		p.argField("VarArg", n.VarArg)
		list(p, "KwOnlyArgs", n.KwOnlyArgs)
		list(p, "KwDefaults", n.KwDefaults)
		p.argField("KwArg", n.KwArg)
		list(p, "Defaults", n.Defaults)
		p.depth--
	case *Arg:
		p.header(n, "Arg")
		p.depth++
		p.str("Name", n.Name)
		p.field("Annotation", n.Annotation)
		p.depth--
	case *Comprehension:
		p.header(n, "Comprehension")
		p.depth++
		p.field("Target", n.Target)
		p.field("Iter", n.Iter)
		list(p, "Ifs", n.Ifs)
		p.boolean("Async", n.Async)
		p.depth--
	case *Keyword:
		p.header(n, "Keyword")
		p.depth++
		p.str("Arg", n.Arg)
		p.field("Value", n.Value)
		p.depth--
	case *Alias:
		p.header(n, "Alias")
		p.depth++
		p.str("Name", n.Name)
		p.str("AsName", n.AsName)
		p.depth--
	case *ExceptHandler:
		p.header(n, "ExceptHandler")
		p.depth++
		p.field("Type", n.Type)
		p.str("Name", n.Name)
		list(p, "Body", n.Body)
		p.depth--
	case *WithItem:
		p.header(n, "WithItem")
		p.depth++
		p.field("Context", n.Context)
		p.field("OptionalVars", n.OptionalVars)
		p.depth--
	case *TypeParam:
		p.header(n, "TypeParam")
		p.depth++
		p.line("Kind: %s", n.Kind)
		p.str("Name", n.Name)
		p.field("Bound", n.Bound)
		p.depth--

	case *MatchValue:
		p.header(n, "MatchValue")
		p.depth++
		p.field("Value", n.Value)
		p.depth--
	case *MatchSingleton:
		p.header(n, "MatchSingleton")
		p.depth++
		p.line("Kind: %s", n.Kind)
		p.line("Value: %s", constantValue(n.Value))
		p.depth--
	case *MatchSequence:
		p.header(n, "MatchSequence")
		p.depth++
		list(p, "Patterns", n.Patterns)
		p.depth--
	case *MatchMapping:
		p.header(n, "MatchMapping")
		p.depth++
		list(p, "Keys", n.Keys)
		list(p, "Patterns", n.Patterns)
		p.str("Rest", n.Rest)
		p.depth--
	case *MatchClass:
		p.header(n, "MatchClass")
		p.depth++
		p.field("Class", n.Class)
		list(p, "Patterns", n.Patterns)
		p.names("KwdAttrs", n.KwdAttrs)
		list(p, "KwdPatterns", n.KwdPatterns)
		p.depth--
	case *MatchStar:
		p.header(n, "MatchStar")
		p.depth++
		p.str("Name", n.Name)
		p.depth--
	case *MatchAs:
		p.header(n, "MatchAs")
		p.depth++
		p.field("Pattern", n.Pattern)
		p.str("Name", n.Name)
		p.depth--
	case *MatchOr:
		p.header(n, "MatchOr")
		p.depth++
		list(p, "Patterns", n.Patterns)
		p.depth--

	default:
		panic(fmt.Sprintf("ast: Print: unhandled node type %T", n))
	}
}

// constantValue formats a Constant.Value deterministically. The value is nil
// until literal decoding lands; it does not parse Constant.Text.
func constantValue(value any) string {
	switch value := value.(type) {
	case nil:
		return "<nil>"
	case *big.Int:
		if value == nil {
			return "<nil>"
		}
		return value.String()
	case bool:
		return strconv.FormatBool(value)
	case string:
		return strconv.Quote(value)
	case []byte:
		return strconv.Quote(string(value))
	case int:
		return strconv.Itoa(value)
	case int64:
		return strconv.FormatInt(value, 10)
	case float64:
		return strconv.FormatFloat(value, 'g', -1, 64)
	case complex128:
		return fmt.Sprint(value)
	default:
		return fmt.Sprint(value)
	}
}
