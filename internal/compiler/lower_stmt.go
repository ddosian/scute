package compiler

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/semantic"
	"github.com/ddosian/scute/internal/source"
)

func (l *lowerer) lowerStmts(ctx *lowerContext, stmts []ast.Stmt) {
	for _, stmt := range stmts {
		if ctx.block == nil {
			return
		}
		l.lowerStmt(ctx, stmt)
	}
}

func (l *lowerer) lowerStmt(ctx *lowerContext, stmt ast.Stmt) {
	switch n := stmt.(type) {
	case *ast.ExprStmt:
		l.lowerExpr(ctx, n.Value)
	case *ast.Assign:
		value := l.lowerExpr(ctx, n.Value)
		for _, target := range n.Targets {
			l.lowerTarget(ctx, target, value, false)
		}
	case *ast.AugAssign:
		l.lowerAugAssign(ctx, n)
	case *ast.AnnAssign:
		l.lowerAnnAssign(ctx, n)
	case *ast.Del:
		for _, target := range n.Targets {
			l.lowerTarget(ctx, target, nil, true)
		}
	case *ast.Pass:
		l.emit(ctx, ir.OpNop, n.Span())
	case *ast.Break:
		if ctx.loop == nil {
			l.bug("break outside loop survived semantic analysis")
		}
		l.transferWithCleanup(ctx, ctx.loop.breakBlock, ctx.loop.cleanupLen, n.Span())
	case *ast.Continue:
		if ctx.loop == nil {
			l.bug("continue outside loop survived semantic analysis")
		}
		l.transferWithCleanup(ctx, ctx.loop.continueBlock, ctx.loop.cleanupLen, n.Span())
	case *ast.Return:
		var value *ir.Value
		if n.Value != nil {
			value = l.lowerExpr(ctx, n.Value)
		}
		l.returnWithCleanup(ctx, value, n.Span())
	case *ast.Raise:
		if n.Exc == nil {
			// A bare raise inside an except clause re-raises that clause's
			// caught exception directly; this keeps nested handlers from
			// rebinding which exception `raise` refers to. Elsewhere the
			// runtime's active-exception slot is the right source.
			if count := len(ctx.excepts); count > 0 {
				l.terminateRaise(ctx, ctx.excepts[count-1], nil, n.Span(), true)
				return
			}
			l.terminateRaise(ctx, nil, nil, n.Span(), true)
			return
		}
		exc := l.lowerExpr(ctx, n.Exc)
		var cause *ir.Value
		if n.Cause != nil {
			cause = l.lowerExpr(ctx, n.Cause)
		}
		l.terminateRaise(ctx, exc, cause, n.Span(), false)
	case *ast.Assert:
		l.lowerAssert(ctx, n)
	case *ast.Global, *ast.Nonlocal:
		// Declarations are represented in the semantic metadata and slots.
	case *ast.Import:
		l.lowerImport(ctx, n)
	case *ast.ImportFrom:
		l.lowerImportFrom(ctx, n)
	case *ast.If:
		l.lowerIf(ctx, n)
	case *ast.While:
		l.lowerWhile(ctx, n)
	case *ast.For:
		l.lowerFor(ctx, n)
	case *ast.With:
		l.lowerWith(ctx, n)
	case *ast.FunctionDef:
		l.lowerFunctionDef(ctx, n)
	case *ast.ClassDef:
		l.lowerClassDef(ctx, n)
	case *ast.Try:
		l.lowerTry(ctx, n)
	case *ast.Match:
		l.lowerMatch(ctx, n)
	case *ast.TypeAlias:
		l.lowerTypeAlias(ctx, n)
	default:
		l.bug("unsupported statement %T", stmt)
	}
}

func (l *lowerer) lowerTarget(ctx *lowerContext, target ast.Expr, value *ir.Value, deletion bool) {
	switch n := target.(type) {
	case *ast.Name:
		if deletion {
			l.deleteName(ctx, n)
		} else {
			l.storeName(ctx, n, value)
		}
	case *ast.Tuple:
		l.lowerSequenceTarget(ctx, n.Elts, value, deletion)
	case *ast.List:
		l.lowerSequenceTarget(ctx, n.Elts, value, deletion)
	case *ast.Starred:
		if deletion {
			l.bug("starred deletion survived semantic analysis")
		}
		l.lowerTarget(ctx, n.Value, value, false)
	case *ast.Attribute:
		object := l.lowerExpr(ctx, n.Value)
		if deletion {
			instr := l.emit(ctx, ir.OpDeleteAttr, n.Span())
			instr.Args = []*ir.Value{object}
			instr.Name = n.Attr
			return
		}
		instr := l.emit(ctx, ir.OpStoreAttr, n.Span())
		instr.Args = []*ir.Value{object, value}
		instr.Name = n.Attr
	case *ast.Subscript:
		object := l.lowerExpr(ctx, n.Value)
		index := l.lowerExpr(ctx, n.Slice)
		if deletion {
			instr := l.emit(ctx, ir.OpDeleteItem, n.Span())
			instr.Args = []*ir.Value{object, index}
			return
		}
		instr := l.emit(ctx, ir.OpStoreItem, n.Span())
		instr.Args = []*ir.Value{object, index, value}
	default:
		l.bug("unsupported assignment target %T", target)
	}
}

func (l *lowerer) lowerSequenceTarget(ctx *lowerContext, elts []ast.Expr, value *ir.Value, deletion bool) {
	if deletion {
		for _, elt := range elts {
			l.lowerTarget(ctx, elt, nil, true)
		}
		return
	}
	starIndex := -1
	for i, elt := range elts {
		if _, ok := elt.(*ast.Starred); ok {
			starIndex = i
			break
		}
	}
	if starIndex < 0 {
		instr := l.emit(ctx, ir.OpUnpack, targetSpan(elts))
		instr.Args = []*ir.Value{value}
		instr.Ints = []int{len(elts), 0, 0}
		for range elts {
			result := l.newValue(ir.DynType)
			result.Def = instr
			instr.Results = append(instr.Results, result)
		}
		for i, elt := range elts {
			l.lowerTarget(ctx, elt, instr.Results[i], false)
		}
		return
	}
	before := starIndex
	after := len(elts) - starIndex - 1
	instr := l.emit(ctx, ir.OpUnpack, targetSpan(elts))
	instr.Args = []*ir.Value{value}
	instr.Ints = []int{before, after, 1}
	for i := 0; i < before+after+1; i++ {
		result := l.newValue(ir.DynType)
		result.Def = instr
		instr.Results = append(instr.Results, result)
	}
	for i := 0; i < before; i++ {
		l.lowerTarget(ctx, elts[i], instr.Results[i], false)
	}
	l.lowerTarget(ctx, elts[starIndex].(*ast.Starred).Value, instr.Results[before], false)
	for i := 0; i < after; i++ {
		l.lowerTarget(ctx, elts[starIndex+1+i], instr.Results[before+1+i], false)
	}
}

func targetSpan(elts []ast.Expr) source.Range {
	if len(elts) == 0 {
		return source.Range{}
	}
	return source.Range{Start: elts[0].Span().Start, End: elts[len(elts)-1].Span().End}
}

func (l *lowerer) lowerAugAssign(ctx *lowerContext, n *ast.AugAssign) {
	switch target := n.Target.(type) {
	case *ast.Name:
		current := l.loadName(ctx, target)
		value := l.lowerExpr(ctx, n.Value)
		result := l.lowerInPlaceBinary(ctx, current, value, n.Op, n.Span())
		l.storeName(ctx, target, result)
	case *ast.Attribute:
		object := l.lowerExpr(ctx, target.Value)
		load := l.emit(ctx, ir.OpLoadAttr, target.Span())
		load.Args = []*ir.Value{object}
		load.Name = target.Attr
		current := l.resultFor(load, ir.DynType)
		value := l.lowerExpr(ctx, n.Value)
		result := l.lowerInPlaceBinary(ctx, current, value, n.Op, n.Span())
		store := l.emit(ctx, ir.OpStoreAttr, target.Span())
		store.Args = []*ir.Value{object, result}
		store.Name = target.Attr
	case *ast.Subscript:
		object := l.lowerExpr(ctx, target.Value)
		index := l.lowerExpr(ctx, target.Slice)
		load := l.emit(ctx, ir.OpLoadItem, target.Span())
		load.Args = []*ir.Value{object, index}
		current := l.resultFor(load, ir.DynType)
		value := l.lowerExpr(ctx, n.Value)
		result := l.lowerInPlaceBinary(ctx, current, value, n.Op, n.Span())
		store := l.emit(ctx, ir.OpStoreItem, target.Span())
		store.Args = []*ir.Value{object, index, result}
	default:
		l.bug("unsupported augmented assignment target %T", n.Target)
	}
}

func (l *lowerer) lowerBinary(ctx *lowerContext, left, right *ir.Value, op ast.BinaryOp, span source.Range) *ir.Value {
	instr := l.emit(ctx, ir.OpBinary, span)
	instr.Args = []*ir.Value{left, right}
	instr.Int = binaryOpCode(op)
	return l.resultFor(instr, ir.DynType)
}

// lowerInPlaceBinary lowers an augmented assignment. The target is still
// rebound to the result, as in Python; the distinct opcode lets the backend
// call an in-place hook such as __iadd__ before falling back to the binary
// operator, so a mutable user object can update itself and keep its identity.
func (l *lowerer) lowerInPlaceBinary(ctx *lowerContext, left, right *ir.Value, op ast.BinaryOp, span source.Range) *ir.Value {
	instr := l.emit(ctx, ir.OpInPlaceBinary, span)
	instr.Args = []*ir.Value{left, right}
	instr.Int = binaryOpCode(op)
	return l.resultFor(instr, ir.DynType)
}

func (l *lowerer) lowerAnnAssign(ctx *lowerContext, n *ast.AnnAssign) {
	moduleOrClass := ctx.scope != nil && (ctx.scope.Kind == semantic.ModuleScope || ctx.scope.Kind == semantic.ClassScope)
	if n.Value != nil {
		value := l.lowerExpr(ctx, n.Value)
		l.lowerTarget(ctx, n.Target, value, false)
		if moduleOrClass {
			annotation := l.lowerExpr(ctx, n.Annotation)
			if name, ok := n.Target.(*ast.Name); ok {
				instr := l.emit(ctx, ir.OpStoreAnnotation, n.Span())
				instr.Name = name.ID
				instr.Args = []*ir.Value{annotation}
			}
		}
		return
	}
	if name, ok := n.Target.(*ast.Name); ok {
		if moduleOrClass {
			annotation := l.lowerExpr(ctx, n.Annotation)
			instr := l.emit(ctx, ir.OpStoreAnnotation, n.Span())
			instr.Name = name.ID
			instr.Args = []*ir.Value{annotation}
		}
		return
	}
	// Attribute and subscript annotations evaluate the target reference (but do
	// not assign), then the annotation outside function bodies.
	l.lowerTargetReference(ctx, n.Target)
	if moduleOrClass {
		l.lowerExpr(ctx, n.Annotation)
	}
}

func (l *lowerer) lowerTargetReference(ctx *lowerContext, target ast.Expr) {
	switch n := target.(type) {
	case *ast.Attribute:
		l.lowerExpr(ctx, n.Value)
	case *ast.Subscript:
		l.lowerExpr(ctx, n.Value)
		l.lowerExpr(ctx, n.Slice)
	}
}

func (l *lowerer) lowerAssert(ctx *lowerContext, n *ast.Assert) {
	test := l.lowerExpr(ctx, n.Test)
	truth := l.emitResult(ctx, ir.OpTruth, n.Span(), ir.BoolType)
	truth.Def.Args = []*ir.Value{test}
	failBlock := l.newBlock(ctx, "assert.fail", n.Span())
	passBlock := l.newBlock(ctx, "assert.pass", n.Span())
	l.terminateBranch(ctx, truth, passBlock, failBlock, n.Span())

	ctx.block = failBlock
	callee := l.loadGlobal(ctx, "AssertionError", n.Span())
	var args []ir.CallArg
	if n.Msg != nil {
		args = append(args, ir.CallArg{Value: l.lowerExpr(ctx, n.Msg), Kind: ir.PositionalArg})
	}
	call := l.emit(ctx, ir.OpCall, n.Span())
	call.Args = []*ir.Value{callee}
	call.Call = args
	exc := l.resultFor(call, ir.DynType)
	l.terminateRaise(ctx, exc, nil, n.Span(), false)

	ctx.block = passBlock
}

func (l *lowerer) lowerImport(ctx *lowerContext, n *ast.Import) {
	for _, alias := range n.Names {
		instr := l.emit(ctx, ir.OpImport, n.Span())
		instr.Imports = []ir.ImportSpec{{Module: alias.Name, AsName: alias.AsName}}
		value := l.resultFor(instr, ir.DynType)
		bound := alias.AsName
		if bound == "" {
			bound = firstComponent(alias.Name)
		}
		l.storeByName(ctx, bound, value, alias.Span())
	}
}

func (l *lowerer) lowerImportFrom(ctx *lowerContext, n *ast.ImportFrom) {
	for _, alias := range n.Names {
		if alias.Name == "*" {
			instr := l.emit(ctx, ir.OpImportStar, n.Span())
			instr.Name = n.Module
			instr.Int = n.Level
			continue
		}
		instr := l.emit(ctx, ir.OpImport, n.Span())
		instr.Imports = []ir.ImportSpec{{
			Module: n.Module,
			Name:   alias.Name,
			AsName: alias.AsName,
			Level:  n.Level,
		}}
		value := l.resultFor(instr, ir.DynType)
		bound := alias.AsName
		if bound == "" {
			bound = alias.Name
		}
		l.storeByName(ctx, bound, value, alias.Span())
	}
}

func firstComponent(name string) string {
	for i := 0; i < len(name); i++ {
		if name[i] == '.' {
			return name[:i]
		}
	}
	return name
}

func (l *lowerer) lowerIf(ctx *lowerContext, n *ast.If) {
	test := l.lowerExpr(ctx, n.Test)
	truth := l.emitResult(ctx, ir.OpTruth, n.Span(), ir.BoolType)
	truth.Def.Args = []*ir.Value{test}
	thenBlock := l.newBlock(ctx, "if.then", n.Span())
	elseBlock := l.newBlock(ctx, "if.else", n.Span())
	l.terminateBranch(ctx, truth, thenBlock, elseBlock, n.Span())

	ctx.block = thenBlock
	l.lowerStmts(ctx, n.Body)
	thenEnd := ctx.block

	ctx.block = elseBlock
	l.lowerStmts(ctx, n.Else)
	elseEnd := ctx.block

	l.join(ctx, n.Span(), thenEnd, elseEnd)
}

func (l *lowerer) join(ctx *lowerContext, span source.Range, ends ...*ir.Block) {
	any := false
	for _, end := range ends {
		if end != nil {
			any = true
			break
		}
	}
	if !any {
		ctx.block = nil
		return
	}
	merge := l.newBlock(ctx, "join", span)
	for _, end := range ends {
		if end == nil {
			continue
		}
		ctx.block = end
		l.terminateJump(ctx, merge, span)
	}
	ctx.block = merge
}

func (l *lowerer) lowerWhile(ctx *lowerContext, n *ast.While) {
	condBlock := l.newBlock(ctx, "while.cond", n.Span())
	bodyBlock := l.newBlock(ctx, "while.body", n.Span())
	elseBlock := l.newBlock(ctx, "while.else", n.Span())
	afterBlock := l.newBlock(ctx, "while.after", n.Span())
	l.terminateJump(ctx, condBlock, n.Span())

	ctx.block = condBlock
	test := l.lowerExpr(ctx, n.Test)
	truth := l.emitResult(ctx, ir.OpTruth, n.Test.Span(), ir.BoolType)
	truth.Def.Args = []*ir.Value{test}
	l.terminateBranch(ctx, truth, bodyBlock, elseBlock, n.Span())

	ctx.block = bodyBlock
	savedLoop := ctx.loop
	ctx.loop = &loopTarget{breakBlock: afterBlock, continueBlock: condBlock, cleanupLen: len(ctx.cleanups)}
	l.lowerStmts(ctx, n.Body)
	ctx.loop = savedLoop
	if ctx.block != nil {
		l.terminateJump(ctx, condBlock, n.Span())
	}

	ctx.block = elseBlock
	l.lowerStmts(ctx, n.Else)
	if ctx.block != nil {
		l.terminateJump(ctx, afterBlock, n.Span())
	}
	ctx.block = afterBlock
}

func (l *lowerer) lowerFor(ctx *lowerContext, n *ast.For) {
	iterable := l.lowerExpr(ctx, n.Iter)
	getIter := l.emit(ctx, ir.OpGetIter, n.Iter.Span())
	getIter.Args = []*ir.Value{iterable}
	getIter.Async = n.Async
	iterator := l.resultFor(getIter, ir.DynType)

	loopBlock := l.newBlock(ctx, "for.loop", n.Span())
	bodyBlock := l.newBlock(ctx, "for.body", n.Span())
	elseBlock := l.newBlock(ctx, "for.else", n.Span())
	afterBlock := l.newBlock(ctx, "for.after", n.Span())
	l.terminateJump(ctx, loopBlock, n.Span())

	ctx.block = loopBlock
	next := l.emitResults(ctx, ir.OpIterNext, n.Span(), ir.DynType, ir.BoolType)
	next[0].Def.Args = []*ir.Value{iterator}
	next[0].Def.Async = n.Async
	l.terminateBranch(ctx, next[1], elseBlock, bodyBlock, n.Span())

	ctx.block = bodyBlock
	l.lowerTarget(ctx, n.Target, next[0], false)
	savedLoop := ctx.loop
	ctx.loop = &loopTarget{breakBlock: afterBlock, continueBlock: loopBlock, cleanupLen: len(ctx.cleanups)}
	l.lowerStmts(ctx, n.Body)
	ctx.loop = savedLoop
	if ctx.block != nil {
		l.terminateJump(ctx, loopBlock, n.Span())
	}

	ctx.block = elseBlock
	l.lowerStmts(ctx, n.Else)
	if ctx.block != nil {
		l.terminateJump(ctx, afterBlock, n.Span())
	}
	ctx.block = afterBlock
}

func (l *lowerer) lowerFunctionDef(ctx *lowerContext, n *ast.FunctionDef) {
	var decorators []*ir.Value
	for _, decorator := range n.Decorators {
		decorators = append(decorators, l.lowerExpr(ctx, decorator))
	}
	defaults, kwDefaults := l.lowerDefaultValues(ctx, n.Args)
	annotations := l.lowerFunctionAnnotations(ctx, n)

	unit := l.functionUnit(n, ctx)
	cells := l.closureCells(unit, ctx)
	makeInstr := l.emit(ctx, ir.OpMakeFunction, n.Span())
	makeInstr.Func = unit
	makeInstr.Cells = cells
	makeInstr.Defaults = defaults
	makeInstr.KwDefaults = kwDefaults
	makeInstr.Annotations = annotations
	value := l.resultFor(makeInstr, ir.DynType)

	for i := len(decorators) - 1; i >= 0; i-- {
		call := l.emit(ctx, ir.OpCall, n.Span())
		call.Args = []*ir.Value{decorators[i]}
		call.Call = []ir.CallArg{{Value: value, Kind: ir.PositionalArg}}
		value = l.resultFor(call, ir.DynType)
	}
	l.storeByName(ctx, n.Name, value, n.Span())
}

func (l *lowerer) lowerFunctionAnnotations(ctx *lowerContext, n *ast.FunctionDef) []*ir.Value {
	fi := l.info.Functions[n]
	if fi == nil {
		return nil
	}
	out := make([]*ir.Value, len(fi.Params)+1)
	for i, param := range fi.Params {
		if param.Annotation != nil {
			out[i] = l.lowerExpr(ctx, param.Annotation)
		}
	}
	if n.Returns != nil {
		out[len(fi.Params)] = l.lowerExpr(ctx, n.Returns)
	}
	return out
}

func (l *lowerer) lowerClassDef(ctx *lowerContext, n *ast.ClassDef) {
	var decorators []*ir.Value
	for _, decorator := range n.Decorators {
		decorators = append(decorators, l.lowerExpr(ctx, decorator))
	}
	var bases []*ir.Value
	var baseStars []int
	for _, base := range n.Bases {
		starred := 0
		if star, ok := base.(*ast.Starred); ok {
			starred = 1
			base = star.Value
		}
		bases = append(bases, l.lowerExpr(ctx, base))
		baseStars = append(baseStars, starred)
	}
	var keywords []ir.CallArg
	for _, keyword := range n.Keywords {
		value := l.lowerExpr(ctx, keyword.Value)
		if keyword.Arg == "" {
			keywords = append(keywords, ir.CallArg{Value: value, Kind: ir.DoubleStarArg})
		} else {
			keywords = append(keywords, ir.CallArg{Value: value, Name: keyword.Arg, Kind: ir.KeywordArg})
		}
	}

	unit := l.functionUnit(n, ctx)
	cells := l.closureCells(unit, ctx)
	build := l.emit(ctx, ir.OpBuildClass, n.Span())
	build.Func = unit
	build.Cells = cells
	build.Name = n.Name
	build.Args = bases
	for _, star := range baseStars {
		if star != 0 {
			build.Ints = baseStars
			break
		}
	}
	build.Call = keywords
	value := l.resultFor(build, ir.DynType)

	for i := len(decorators) - 1; i >= 0; i-- {
		call := l.emit(ctx, ir.OpCall, n.Span())
		call.Args = []*ir.Value{decorators[i]}
		call.Call = []ir.CallArg{{Value: value, Kind: ir.PositionalArg}}
		value = l.resultFor(call, ir.DynType)
	}
	l.storeByName(ctx, n.Name, value, n.Span())
}

func (l *lowerer) lowerTypeAlias(ctx *lowerContext, n *ast.TypeAlias) {
	unit := l.functionUnit(n, ctx)
	cells := l.closureCells(unit, ctx)
	instr := l.emit(ctx, ir.OpMakeTypeAlias, n.Span())
	instr.Func = unit
	instr.Cells = cells
	if name, ok := n.Name.(*ast.Name); ok {
		instr.Name = name.ID
	}
	value := l.resultFor(instr, ir.DynType)
	l.lowerTarget(ctx, n.Name, value, false)
}
