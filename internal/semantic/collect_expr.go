package semantic

import "github.com/ddosian/scute/internal/ast"

func (b *builder) collectExpr(s *Scope, expr ast.Expr) {
	if expr == nil {
		return
	}
	switch n := expr.(type) {
	case *ast.Name:
		if n.Context == ast.LoadContext {
			b.addOccurrence(s, n, ast.LoadContext)
		} else {
			b.collectTarget(s, n, n.Context)
		}
	case *ast.Constant:
		// No children.
	case *ast.Attribute:
		b.collectExpr(s, n.Value)
	case *ast.Subscript:
		b.collectExpr(s, n.Value)
		b.collectExpr(s, n.Slice)
	case *ast.Slice:
		b.collectExpr(s, n.Lower)
		b.collectExpr(s, n.Upper)
		b.collectExpr(s, n.Step)
	case *ast.Call:
		b.collectExpr(s, n.Func)
		for _, arg := range n.Args {
			b.collectExpr(s, arg)
		}
		for _, keyword := range n.Keywords {
			b.collectExpr(s, keyword.Value)
		}
	case *ast.BinOp:
		b.collectExpr(s, n.Left)
		b.collectExpr(s, n.Right)
	case *ast.UnaryOp:
		b.collectExpr(s, n.Operand)
	case *ast.BoolOp:
		for _, value := range n.Values {
			b.collectExpr(s, value)
		}
	case *ast.Compare:
		b.collectExpr(s, n.Left)
		for _, comparator := range n.Comparators {
			b.collectExpr(s, comparator)
		}
	case *ast.IfExp:
		b.collectExpr(s, n.Test)
		b.collectExpr(s, n.Body)
		b.collectExpr(s, n.OrElse)
	case *ast.Lambda:
		b.collectLambda(s, n)
	case *ast.List, *ast.Tuple, *ast.Set:
		switch v := n.(type) {
		case *ast.List:
			for _, elt := range v.Elts {
				b.collectExpr(s, elt)
			}
		case *ast.Tuple:
			for _, elt := range v.Elts {
				b.collectExpr(s, elt)
			}
		case *ast.Set:
			for _, elt := range v.Elts {
				b.collectExpr(s, elt)
			}
		}
	case *ast.Dict:
		for _, key := range n.Keys {
			b.collectExpr(s, key)
		}
		for _, value := range n.Values {
			b.collectExpr(s, value)
		}
	case *ast.ListComp:
		b.createComprehension(s, n, n.Elt, nil, nil, n.Generators)
	case *ast.SetComp:
		b.createComprehension(s, n, n.Elt, nil, nil, n.Generators)
	case *ast.DictComp:
		b.createComprehension(s, n, nil, n.Key, n.Value, n.Generators)
	case *ast.GeneratorExp:
		b.createComprehension(s, n, n.Elt, nil, nil, n.Generators)
	case *ast.Starred:
		b.collectExpr(s, n.Value)
	case *ast.Await:
		s.HasAwait = true
		b.collectExpr(s, n.Value)
	case *ast.Yield:
		s.HasYield = true
		b.collectExpr(s, n.Value)
	case *ast.YieldFrom:
		s.HasYield = true
		s.HasYieldFrom = true
		b.collectExpr(s, n.Value)
	case *ast.NamedExpr:
		targetScope := nearestNonComprehension(s)
		if targetScope != nil {
			b.collectTarget(targetScope, n.Target, ast.StoreContext)
			if s.Kind == ComprehensionScope && targetScope != s && targetScope.Kind != ModuleScope {
				if name, ok := n.Target.(*ast.Name); ok {
					if binding := targetScope.Bindings[name.ID]; binding != nil {
						binding.IsCell = true
						targetScope.Cells[name.ID] = binding
						b.markFree(s, targetScope, binding, name.ID)
					}
				}
			}
		}
		b.collectExpr(s, n.Value)
	case *ast.JoinedStr:
		for _, value := range n.Values {
			b.collectExpr(s, value)
		}
	case *ast.FormattedValue:
		b.collectExpr(s, n.Value)
		b.collectExpr(s, n.FormatSpec)
	}
}

func (b *builder) collectLambda(parent *Scope, n *ast.Lambda) {
	b.collectDefaults(parent, n.Args)
	qualname := b.qualname(parent, "<lambda>")
	ls := b.newScope(LambdaScope, n, "<lambda>", qualname, parent)
	fi := &FunctionInfo{
		Node:     n,
		Scope:    ls,
		Name:     "<lambda>",
		Qualname: qualname,
		IsLambda: true,
	}
	b.info.Functions[n] = fi
	b.populateParameters(ls, n.Args, fi)
	fi.Defaults = countDefaults(n.Args)
	b.buildScope(ls)
}

func (b *builder) createComprehension(parent *Scope, node ast.Expr, elt, key, value ast.Expr, gens []*ast.Comprehension) {
	if len(gens) == 0 {
		return
	}
	// The first iterable is evaluated in the enclosing scope.
	b.collectExpr(parent, gens[0].Iter)

	label := comprehensionLabel(node)
	cs := b.newScope(ComprehensionScope, node, label, b.qualname(parent, label), parent)
	for _, gen := range gens {
		b.collectTarget(cs, gen.Target, ast.StoreContext)
	}
	b.buildComprehension(cs, elt, key, value, gens)
}

func (b *builder) buildComprehension(s *Scope, elt, key, value ast.Expr, gens []*ast.Comprehension) {
	for i, gen := range gens {
		if i > 0 {
			b.collectExpr(s, gen.Iter)
		}
		for _, cond := range gen.Ifs {
			b.collectExpr(s, cond)
		}
	}
	if key != nil {
		b.collectExpr(s, key)
		b.collectExpr(s, value)
	} else {
		b.collectExpr(s, elt)
	}
}

func (b *builder) collectTarget(s *Scope, expr ast.Expr, ctx ast.ExprContext) {
	if expr == nil {
		return
	}
	switch n := expr.(type) {
	case *ast.Name:
		kind := bindingKindForScope(s)
		if ctx == ast.DelContext && s.Kind != FunctionScope && s.Kind != LambdaScope {
			// Deletion does not create a module or class binding, but it still
			// counts as a prior assignment for global/nonlocal checks.
			if n.ID == "__debug__" {
				b.errorf(n.Span(), CodeCannotAssignDebug, "cannot delete __debug__")
			}
			s.Defs = append(s.Defs, Definition{Name: n.ID, Kind: LocalBinding, Span: n.Span()})
			b.addOccurrence(s, n, ctx)
			return
		}
		b.addBinding(s, n.ID, kind, n.Span())
		b.addOccurrence(s, n, ctx)
	case *ast.Tuple:
		for _, elt := range n.Elts {
			b.collectTarget(s, elt, ctx)
		}
	case *ast.List:
		for _, elt := range n.Elts {
			b.collectTarget(s, elt, ctx)
		}
	case *ast.Starred:
		b.collectTarget(s, n.Value, ctx)
	case *ast.Attribute:
		b.collectExpr(s, n.Value)
	case *ast.Subscript:
		b.collectExpr(s, n.Value)
		b.collectExpr(s, n.Slice)
	default:
		b.collectExpr(s, expr)
	}
}

func bindingKindForScope(s *Scope) BindingKind {
	switch s.Kind {
	case ClassScope:
		return ClassBinding
	case ComprehensionScope:
		return ComprehensionBinding
	default:
		return LocalBinding
	}
}
