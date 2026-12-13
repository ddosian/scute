package ast

import "fmt"

// Walk traverses root in pre-order, calling visit for each node. Returning
// false from visit prunes that node's children but not its already-started
// siblings. A nil root is a no-op.
//
// Children are visited in source order wherever the AST preserves it. For
// nodes whose CPython representation stores parallel slices (Dict,
// MatchMapping, MatchClass), related entries are interleaved so key and value
// appear next to each other. Slices are visited in order, giving deterministic
// traversal for dumps and analyses.
//
// Walk panics on a node type it does not know. Node construction is private to
// this package, so that can only mean a new node was added without updating
// Walk: a compiler bug, not a condition callers need to handle.
func Walk(root Node, visit func(Node) bool) {
	if root == nil {
		return
	}
	walk(root, visit)
}

func walk(n Node, visit func(Node) bool) {
	if n == nil || !visit(n) {
		return
	}

	switch n := n.(type) {
	case *Module:
		walkList(n.Body, visit)

	case *ExprStmt:
		walk(n.Value, visit)
	case *Assign:
		walkList(n.Targets, visit)
		walk(n.Value, visit)
	case *AugAssign:
		walk(n.Target, visit)
		walk(n.Value, visit)
	case *AnnAssign:
		walk(n.Target, visit)
		walk(n.Annotation, visit)
		walk(n.Value, visit)
	case *Del:
		walkList(n.Targets, visit)
	case *Pass, *Break, *Continue:
		// No children.
	case *Return:
		walk(n.Value, visit)
	case *Raise:
		walk(n.Exc, visit)
		walk(n.Cause, visit)
	case *Assert:
		walk(n.Test, visit)
		walk(n.Msg, visit)
	case *Global, *Nonlocal:
		// No children.
	case *Import:
		walkList(n.Names, visit)
	case *ImportFrom:
		walkList(n.Names, visit)
	case *If:
		walk(n.Test, visit)
		walkList(n.Body, visit)
		walkList(n.Else, visit)
	case *While:
		walk(n.Test, visit)
		walkList(n.Body, visit)
		walkList(n.Else, visit)
	case *For:
		walk(n.Target, visit)
		walk(n.Iter, visit)
		walkList(n.Body, visit)
		walkList(n.Else, visit)
	case *With:
		walkList(n.Items, visit)
		walkList(n.Body, visit)
	case *FunctionDef:
		// Decorators appear before the def in source order.
		walkList(n.Decorators, visit)
		walkList(n.TypeParams, visit)
		walkArguments(n.Args, visit)
		walk(n.Returns, visit)
		walkList(n.Body, visit)
	case *ClassDef:
		walkList(n.Decorators, visit)
		walkList(n.TypeParams, visit)
		walkList(n.Bases, visit)
		walkList(n.Keywords, visit)
		walkList(n.Body, visit)
	case *Try:
		walkList(n.Body, visit)
		walkList(n.Handlers, visit)
		walkList(n.Else, visit)
		walkList(n.Finally, visit)
	case *Match:
		walk(n.Subject, visit)
		walkList(n.Cases, visit)
	case *MatchCase:
		walk(n.Pattern, visit)
		walk(n.Guard, visit)
		walkList(n.Body, visit)
	case *TypeAlias:
		walk(n.Name, visit)
		walkList(n.TypeParams, visit)
		walk(n.Value, visit)

	case *Name, *Constant:
		// No children.
	case *Attribute:
		walk(n.Value, visit)
	case *Subscript:
		walk(n.Value, visit)
		walk(n.Slice, visit)
	case *Slice:
		walk(n.Lower, visit)
		walk(n.Upper, visit)
		walk(n.Step, visit)
	case *Call:
		walk(n.Func, visit)
		walkList(n.Args, visit)
		walkList(n.Keywords, visit)
	case *BinOp:
		walk(n.Left, visit)
		walk(n.Right, visit)
	case *UnaryOp:
		walk(n.Operand, visit)
	case *BoolOp:
		walkList(n.Values, visit)
	case *Compare:
		walk(n.Left, visit)
		walkList(n.Comparators, visit)
	case *IfExp:
		walk(n.Test, visit)
		walk(n.Body, visit)
		walk(n.OrElse, visit)
	case *Lambda:
		walkArguments(n.Args, visit)
		walk(n.Body, visit)
	case *List:
		walkList(n.Elts, visit)
	case *Tuple:
		walkList(n.Elts, visit)
	case *Set:
		walkList(n.Elts, visit)
	case *Dict:
		walkDict(n.Keys, n.Values, visit)
	case *ListComp:
		walk(n.Elt, visit)
		walkList(n.Generators, visit)
	case *SetComp:
		walk(n.Elt, visit)
		walkList(n.Generators, visit)
	case *DictComp:
		walk(n.Key, visit)
		walk(n.Value, visit)
		walkList(n.Generators, visit)
	case *GeneratorExp:
		walk(n.Elt, visit)
		walkList(n.Generators, visit)
	case *Starred:
		walk(n.Value, visit)
	case *Await:
		walk(n.Value, visit)
	case *Yield:
		walk(n.Value, visit)
	case *YieldFrom:
		walk(n.Value, visit)
	case *NamedExpr:
		walk(n.Target, visit)
		walk(n.Value, visit)
	case *JoinedStr:
		walkList(n.Values, visit)
	case *FormattedValue:
		walk(n.Value, visit)
		walk(n.FormatSpec, visit)

	case *Arguments:
		walkList(n.PosOnlyArgs, visit)
		walkList(n.Args, visit)
		walkArg(n.VarArg, visit)
		walkList(n.KwOnlyArgs, visit)
		walkArg(n.KwArg, visit)
		walkList(n.Defaults, visit)
		walkList(n.KwDefaults, visit)
	case *Arg:
		walk(n.Annotation, visit)
	case *Comprehension:
		walk(n.Target, visit)
		walk(n.Iter, visit)
		walkList(n.Ifs, visit)
	case *Keyword:
		walk(n.Value, visit)
	case *Alias:
		// No children.
	case *ExceptHandler:
		walk(n.Type, visit)
		walkList(n.Body, visit)
	case *WithItem:
		walk(n.Context, visit)
		walk(n.OptionalVars, visit)
	case *TypeParam:
		walk(n.Bound, visit)

	case *MatchValue:
		walk(n.Value, visit)
	case *MatchSingleton:
		// No children.
	case *MatchSequence:
		walkList(n.Patterns, visit)
	case *MatchMapping:
		walkMapping(n.Keys, n.Patterns, visit)
	case *MatchClass:
		walk(n.Class, visit)
		walkList(n.Patterns, visit)
		walkList(n.KwdPatterns, visit)
	case *MatchStar:
		// No children.
	case *MatchAs:
		walk(n.Pattern, visit)
	case *MatchOr:
		walkList(n.Patterns, visit)

	default:
		panic(fmt.Sprintf("ast: Walk: unhandled node type %T", n))
	}
}

func walkList[T Node](nodes []T, visit func(Node) bool) {
	for _, n := range nodes {
		walk(n, visit)
	}
}

// walkArguments and walkArg check concrete nil pointers before converting them
// to Node: a typed nil in a non-nil interface would otherwise reach visit.
func walkArguments(args *Arguments, visit func(Node) bool) {
	if args != nil {
		walk(args, visit)
	}
}

func walkArg(arg *Arg, visit func(Node) bool) {
	if arg != nil {
		walk(arg, visit)
	}
}

// walkDict visits dictionary keys and values in source order, tolerating a
// malformed tree whose parallel slices differ in length.
func walkDict(keys, values []Expr, visit func(Node) bool) {
	for i := 0; i < len(keys) || i < len(values); i++ {
		if i < len(keys) {
			walk(keys[i], visit)
		}
		if i < len(values) {
			walk(values[i], visit)
		}
	}
}

// walkMapping visits mapping-pattern keys and subpatterns in source order.
func walkMapping(keys []Expr, patterns []Pattern, visit func(Node) bool) {
	for i := 0; i < len(keys) || i < len(patterns); i++ {
		if i < len(keys) {
			walk(keys[i], visit)
		}
		if i < len(patterns) {
			walk(patterns[i], visit)
		}
	}
}
