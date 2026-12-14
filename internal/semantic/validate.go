package semantic

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/source"
)

// validationContext describes where an AST node executes for the rules that
// depend on function, async, loop and comprehension nesting.
type validationContext struct {
	scope              *Scope
	inFunction         bool
	isAsync            bool
	inLoop             int
	inComprehension    bool
	inClassBody        bool
	inExceptStar       bool
	function           *FunctionInfo
	suppressWalrusComp bool
	annotationLabel    string
}

func (b *builder) validateAll() {
	b.validateStmts(validationContext{scope: b.info.Module}, b.info.Module.Node.(*ast.Module).Body)
}

func (b *builder) validateStmts(ctx validationContext, stmts []ast.Stmt) {
	for _, stmt := range stmts {
		b.validateStmt(ctx, stmt)
	}
}

func (b *builder) validateStmt(ctx validationContext, stmt ast.Stmt) {
	switch n := stmt.(type) {
	case *ast.ExprStmt:
		b.validateExpr(ctx, n.Value)
	case *ast.Assign:
		for _, target := range n.Targets {
			b.validateExpr(ctx, target)
		}
		b.validateExpr(ctx, n.Value)
	case *ast.AugAssign:
		b.validateExpr(ctx, n.Target)
		b.validateExpr(ctx, n.Value)
	case *ast.AnnAssign:
		b.validateExpr(ctx, n.Target)
		b.validateExpr(ctx, n.Annotation)
		b.validateExpr(ctx, n.Value)
	case *ast.Del:
		for _, target := range n.Targets {
			b.validateExpr(ctx, target)
		}
	case *ast.Pass, *ast.Global, *ast.Nonlocal, *ast.Import:
		// Nothing to validate.
	case *ast.Break:
		if ctx.inExceptStar {
			b.errorf(n.Span(), CodeControlFlowInExceptStar,
				"'break' cannot appear in an except* block")
		} else if ctx.inLoop == 0 {
			b.errorf(n.Span(), CodeBreakOutsideLoop, "break outside loop")
		}
	case *ast.Continue:
		if ctx.inExceptStar {
			b.errorf(n.Span(), CodeControlFlowInExceptStar,
				"'continue' cannot appear in an except* block")
		} else if ctx.inLoop == 0 {
			b.errorf(n.Span(), CodeContinueOutsideLoop, "continue outside loop")
		}
	case *ast.Return:
		if ctx.inExceptStar {
			b.errorf(n.Span(), CodeControlFlowInExceptStar,
				"'return' cannot appear in an except* block")
		} else if !ctx.inFunction {
			b.errorf(n.Span(), CodeReturnOutsideFunction,
				"return outside function")
		} else if ctx.function != nil && ctx.function.Kind == AsyncGeneratorFunction && n.Value != nil {
			b.errorf(n.Span(), CodeReturnValueAsyncGenerator,
				"return with value in async generator")
		}
		b.validateExpr(ctx, n.Value)
	case *ast.Raise:
		b.validateExpr(ctx, n.Exc)
		b.validateExpr(ctx, n.Cause)
	case *ast.Assert:
		b.validateExpr(ctx, n.Test)
		b.validateExpr(ctx, n.Msg)
	case *ast.ImportFrom:
		// Import * placement is checked while collecting bindings.
	case *ast.If:
		b.validateExpr(ctx, n.Test)
		b.validateStmts(ctx, n.Body)
		b.validateStmts(ctx, n.Else)
	case *ast.While:
		b.validateExpr(ctx, n.Test)
		body := ctx
		body.inLoop++
		b.validateStmts(body, n.Body)
		b.validateStmts(ctx, n.Else)
	case *ast.For:
		if n.Async && !ctx.isAsync {
			b.errorf(n.Span(), CodeAsyncForOutsideAsync,
				"async for outside async function")
		}
		b.validateExpr(ctx, n.Target)
		b.validateExpr(ctx, n.Iter)
		body := ctx
		body.inLoop++
		b.validateStmts(body, n.Body)
		b.validateStmts(ctx, n.Else)
	case *ast.With:
		if n.Async && !ctx.isAsync {
			b.errorf(n.Span(), CodeAsyncWithOutsideAsync,
				"async with outside async function")
		}
		for _, item := range n.Items {
			b.validateExpr(ctx, item.Context)
			b.validateExpr(ctx, item.OptionalVars)
		}
		b.validateStmts(ctx, n.Body)
	case *ast.FunctionDef:
		b.validateFunctionDef(ctx, n)
	case *ast.ClassDef:
		b.validateClassDef(ctx, n)
	case *ast.Try:
		b.validateStmts(ctx, n.Body)
		for _, handler := range n.Handlers {
			b.validateExpr(ctx, handler.Type)
			handlerCtx := ctx
			if n.Star {
				// CPython rejects return/break/continue directly inside an
				// except* clause; a nested function starts a fresh context.
				handlerCtx.inExceptStar = true
			}
			b.validateStmts(handlerCtx, handler.Body)
		}
		b.validateStmts(ctx, n.Else)
		b.validateStmts(ctx, n.Finally)
	case *ast.Match:
		b.validateExpr(ctx, n.Subject)
		for _, c := range n.Cases {
			b.validateExpr(ctx, c.Guard)
			b.validateStmts(ctx, c.Body)
		}
	case *ast.TypeAlias:
		info := b.info.Annotations[n]
		actx := validationContext{scope: info.Scope, annotationLabel: "within a type alias"}
		for _, param := range n.TypeParams {
			boundCtx := actx
			boundCtx.annotationLabel = "within a TypeVar bound"
			b.validateExpr(boundCtx, param.Bound)
		}
		b.validateExpr(actx, n.Value)
	}
}

func (b *builder) validateFunctionDef(ctx validationContext, n *ast.FunctionDef) {
	for _, decorator := range n.Decorators {
		b.validateExpr(ctx, decorator)
	}
	b.validateDefaults(ctx, n.Args)
	if len(n.TypeParams) > 0 {
		info := b.info.Annotations[n]
		actx := validationContext{scope: info.Scope, annotationLabel: "within the definition of a generic"}
		for _, param := range n.TypeParams {
			boundCtx := actx
			boundCtx.annotationLabel = "within a TypeVar bound"
			b.validateExpr(boundCtx, param.Bound)
		}
		b.validateAnnotations(actx, n.Args, n.Returns)
	} else {
		b.validateAnnotations(ctx, n.Args, n.Returns)
	}

	scope := b.info.ScopeOf[n]
	fi := b.info.Functions[n]
	child := validationContext{
		scope:      scope,
		inFunction: true,
		isAsync:    n.Async,
		function:   fi,
	}
	b.validateStmts(child, n.Body)
}

func (b *builder) validateClassDef(ctx validationContext, n *ast.ClassDef) {
	for _, decorator := range n.Decorators {
		b.validateExpr(ctx, decorator)
	}
	if len(n.TypeParams) > 0 {
		info := b.info.Annotations[n]
		actx := validationContext{scope: info.Scope, annotationLabel: "within the definition of a generic"}
		for _, param := range n.TypeParams {
			boundCtx := actx
			boundCtx.annotationLabel = "within a TypeVar bound"
			b.validateExpr(boundCtx, param.Bound)
		}
		for _, base := range n.Bases {
			b.validateExpr(actx, base)
		}
		b.checkRepeatedKeywords(n.Keywords)
		for _, keyword := range n.Keywords {
			b.validateExpr(actx, keyword.Value)
		}
	} else {
		for _, base := range n.Bases {
			b.validateExpr(ctx, base)
		}
		b.checkRepeatedKeywords(n.Keywords)
		for _, keyword := range n.Keywords {
			b.validateExpr(ctx, keyword.Value)
		}
	}

	child := validationContext{
		scope:       b.info.ScopeOf[n],
		inFunction:  false,
		isAsync:     false,
		inClassBody: true,
	}
	b.validateStmts(child, n.Body)
}

func (b *builder) validateExpr(ctx validationContext, expr ast.Expr) {
	if expr == nil {
		return
	}
	switch n := expr.(type) {
	case *ast.Name, *ast.Constant:
		// No children.
	case *ast.Attribute:
		b.validateExpr(ctx, n.Value)
	case *ast.Subscript:
		b.validateExpr(ctx, n.Value)
		b.validateExpr(ctx, n.Slice)
	case *ast.Slice:
		b.validateExpr(ctx, n.Lower)
		b.validateExpr(ctx, n.Upper)
		b.validateExpr(ctx, n.Step)
	case *ast.Call:
		b.checkRepeatedKeywords(n.Keywords)
		if isZeroArgSuper(n) {
			b.addImplicitClassReference(ctx.scope)
		}
		b.validateExpr(ctx, n.Func)
		for _, arg := range n.Args {
			b.validateExpr(ctx, arg)
		}
		for _, keyword := range n.Keywords {
			b.validateExpr(ctx, keyword.Value)
		}
	case *ast.BinOp:
		b.validateExpr(ctx, n.Left)
		b.validateExpr(ctx, n.Right)
	case *ast.UnaryOp:
		b.validateExpr(ctx, n.Operand)
	case *ast.BoolOp:
		for _, value := range n.Values {
			b.validateExpr(ctx, value)
		}
	case *ast.Compare:
		b.validateExpr(ctx, n.Left)
		for _, comparator := range n.Comparators {
			b.validateExpr(ctx, comparator)
		}
	case *ast.IfExp:
		b.validateExpr(ctx, n.Test)
		b.validateExpr(ctx, n.Body)
		b.validateExpr(ctx, n.OrElse)
	case *ast.Lambda:
		b.validateDefaults(ctx, n.Args)
		fi := b.info.Functions[n]
		child := validationContext{
			scope:      b.info.ScopeOf[n],
			inFunction: true,
			isAsync:    false,
			function:   fi,
		}
		b.validateExpr(child, n.Body)
	case *ast.List:
		for _, elt := range n.Elts {
			b.validateExpr(ctx, elt)
		}
	case *ast.Tuple:
		for _, elt := range n.Elts {
			b.validateExpr(ctx, elt)
		}
	case *ast.Set:
		for _, elt := range n.Elts {
			b.validateExpr(ctx, elt)
		}
	case *ast.Dict:
		for _, key := range n.Keys {
			b.validateExpr(ctx, key)
		}
		for _, value := range n.Values {
			b.validateExpr(ctx, value)
		}
	case *ast.ListComp:
		b.validateComprehension(ctx, n, n.Elt, nil, nil, n.Generators)
	case *ast.SetComp:
		b.validateComprehension(ctx, n, n.Elt, nil, nil, n.Generators)
	case *ast.DictComp:
		b.validateComprehension(ctx, n, nil, n.Key, n.Value, n.Generators)
	case *ast.GeneratorExp:
		b.validateComprehension(ctx, n, n.Elt, nil, nil, n.Generators)
	case *ast.Starred:
		b.validateExpr(ctx, n.Value)
	case *ast.Await:
		if ctx.annotationLabel != "" {
			b.errorf(n.Span(), CodeAnnotationAwait,
				"await expression cannot be used %s", ctx.annotationLabel)
		} else if !ctx.isAsync {
			b.errorf(n.Span(), CodeAwaitOutsideAsync, "await outside async function")
		}
		b.validateExpr(ctx, n.Value)
	case *ast.Yield:
		b.validateYield(ctx, n.Span(), false)
		b.validateExpr(ctx, n.Value)
	case *ast.YieldFrom:
		b.validateYield(ctx, n.Span(), true)
		b.validateExpr(ctx, n.Value)
	case *ast.NamedExpr:
		switch {
		case ctx.annotationLabel != "":
			if ctx.inComprehension {
				b.errorf(n.Span(), CodeAnnotationNamedExpr,
					"assignment expression within a comprehension cannot be used %s", ctx.annotationLabel)
			} else {
				b.errorf(n.Span(), CodeAnnotationNamedExpr,
					"named expression cannot be used %s", ctx.annotationLabel)
			}
		case ctx.inComprehension && !ctx.suppressWalrusComp:
			target := b.info.Names[n.Target.(*ast.Name)]
			if target != nil && target.Scope.Kind == ClassScope {
				b.errorf(n.Span(), CodeWalrusInClassComp,
					"assignment expression within a comprehension cannot be used in a class body")
			}
			for scope := ctx.scope; scope != nil && scope.Kind == ComprehensionScope; scope = scope.Parent {
				if binding := scope.Bindings[n.Target.(*ast.Name).ID]; binding != nil {
					b.errorf(n.Span(), CodeWalrusRebindComprehension,
						"assignment expression cannot rebind comprehension iteration variable %q", binding.Name)
					break
				}
			}
		}
		b.validateExpr(ctx, n.Value)
	case *ast.JoinedStr:
		for _, value := range n.Values {
			b.validateExpr(ctx, value)
		}
	case *ast.FormattedValue:
		b.validateExpr(ctx, n.Value)
		b.validateExpr(ctx, n.FormatSpec)
	}
}

func (b *builder) validateYield(ctx validationContext, span source.Range, from bool) {
	if ctx.inComprehension {
		b.errorf(span, CodeYieldInComprehension,
			"yield is not allowed inside a comprehension")
		return
	}
	if ctx.annotationLabel != "" {
		b.errorf(span, CodeAnnotationYield,
			"yield expression cannot be used %s", ctx.annotationLabel)
		return
	}
	if !ctx.inFunction {
		b.errorf(span, CodeYieldOutsideFunction, "yield outside function")
		return
	}
	if from && ctx.isAsync {
		b.errorf(span, CodeYieldFromInAsync, "yield from inside async function")
	}
}

func (b *builder) validateComprehension(ctx validationContext, node ast.Expr, elt, key, value ast.Expr, gens []*ast.Comprehension) {
	async := false
	for _, gen := range gens {
		if gen.Async {
			async = true
			break
		}
	}
	if async && !ctx.isAsync {
		b.errorf(node.Span(), CodeAsyncCompOutsideAsync,
			"asynchronous comprehension outside of an asynchronous function")
	}

	compScope := b.info.ScopeOf[node]
	compCtx := validationContext{
		scope:           compScope,
		inFunction:      true,
		isAsync:         ctx.isAsync,
		inComprehension: true,
		function:        ctx.function,
		annotationLabel: ctx.annotationLabel,
	}

	for i, gen := range gens {
		genCtx := compCtx
		if i == 0 {
			genCtx = ctx
		}
		if span, ok := firstWalrus(gen.Iter); ok {
			b.errorf(span, CodeWalrusInIterable,
				"assignment expression cannot be used in a comprehension iterable expression")
			genCtx.suppressWalrusComp = true
		}
		b.validateExpr(genCtx, gen.Iter)
		for _, cond := range gen.Ifs {
			b.validateExpr(compCtx, cond)
		}
	}
	if key != nil {
		b.validateExpr(compCtx, key)
		b.validateExpr(compCtx, value)
	} else {
		b.validateExpr(compCtx, elt)
	}
}

func (b *builder) validateDefaults(ctx validationContext, args *ast.Arguments) {
	if args == nil {
		return
	}
	for _, def := range args.Defaults {
		b.validateExpr(ctx, def)
	}
	for _, def := range args.KwDefaults {
		b.validateExpr(ctx, def)
	}
}

func (b *builder) validateAnnotations(ctx validationContext, args *ast.Arguments, returns ast.Expr) {
	if args != nil {
		for _, param := range allParams(args) {
			b.validateExpr(ctx, param.Annotation)
		}
	}
	b.validateExpr(ctx, returns)
}

func (b *builder) checkRepeatedKeywords(keywords []*ast.Keyword) {
	seen := make(map[string]source.Range, len(keywords))
	for _, keyword := range keywords {
		if keyword.Arg == "" {
			continue
		}
		if first, exists := seen[keyword.Arg]; exists {
			b.errorf(keyword.Span(), CodeDuplicateKeyword,
				"keyword argument repeated: %s", keyword.Arg)
			b.notef(first, CodeDuplicateKeyword,
				"first %q keyword argument appears here", keyword.Arg)
			continue
		}
		seen[keyword.Arg] = keyword.Span()
	}
}

// firstWalrus returns the first assignment-expression node in expr.
func firstWalrus(expr ast.Expr) (source.Range, bool) {
	var found source.Range
	ok := false
	ast.Walk(expr, func(node ast.Node) bool {
		if ok {
			return false
		}
		if named, isNamed := node.(*ast.NamedExpr); isNamed {
			found = named.Span()
			ok = true
			return false
		}
		return true
	})
	return found, ok
}
