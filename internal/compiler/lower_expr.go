package compiler

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/source"
)

func (l *lowerer) lowerExpr(ctx *lowerContext, expr ast.Expr) *ir.Value {
	if expr == nil {
		return nil
	}
	switch n := expr.(type) {
	case *ast.Name:
		if n.Context == ast.LoadContext {
			return l.loadName(ctx, n)
		}
		l.bug("store/del name lowered as expression")
	case *ast.Constant:
		return l.lowerConstant(ctx, n)
	case *ast.Attribute:
		value := l.lowerExpr(ctx, n.Value)
		instr := l.emit(ctx, ir.OpLoadAttr, n.Span())
		instr.Args = []*ir.Value{value}
		instr.Name = n.Attr
		return l.resultFor(instr, ir.DynType)
	case *ast.Subscript:
		value := l.lowerExpr(ctx, n.Value)
		index := l.lowerExpr(ctx, n.Slice)
		instr := l.emit(ctx, ir.OpLoadItem, n.Span())
		instr.Args = []*ir.Value{value, index}
		return l.resultFor(instr, ir.DynType)
	case *ast.Slice:
		lower := l.lowerOptional(ctx, n.Lower)
		upper := l.lowerOptional(ctx, n.Upper)
		step := l.lowerOptional(ctx, n.Step)
		instr := l.emit(ctx, ir.OpBuildSlice, n.Span())
		instr.Args = []*ir.Value{lower, upper, step}
		return l.resultFor(instr, ir.DynType)
	case *ast.Call:
		return l.lowerCall(ctx, n)
	case *ast.BinOp:
		left := l.lowerExpr(ctx, n.Left)
		right := l.lowerExpr(ctx, n.Right)
		instr := l.emit(ctx, ir.OpBinary, n.Span())
		instr.Args = []*ir.Value{left, right}
		instr.Int = binaryOpCode(n.Op)
		return l.resultFor(instr, ir.DynType)
	case *ast.UnaryOp:
		operand := l.lowerExpr(ctx, n.Operand)
		instr := l.emit(ctx, ir.OpUnary, n.Span())
		instr.Args = []*ir.Value{operand}
		instr.Int = unaryOpCode(n.Op)
		return l.resultFor(instr, ir.DynType)
	case *ast.BoolOp:
		return l.lowerBool(ctx, n)
	case *ast.Compare:
		return l.lowerCompare(ctx, n)
	case *ast.IfExp:
		return l.lowerIfExp(ctx, n)
	case *ast.Lambda:
		return l.lowerLambda(ctx, n)
	case *ast.List:
		items := l.lowerItems(ctx, n.Elts)
		instr := l.emit(ctx, ir.OpBuildList, n.Span())
		instr.Items = items
		return l.resultFor(instr, ir.DynType)
	case *ast.Tuple:
		items := l.lowerItems(ctx, n.Elts)
		instr := l.emit(ctx, ir.OpBuildTuple, n.Span())
		instr.Items = items
		return l.resultFor(instr, ir.DynType)
	case *ast.Set:
		items := l.lowerItems(ctx, n.Elts)
		instr := l.emit(ctx, ir.OpBuildSet, n.Span())
		instr.Items = items
		return l.resultFor(instr, ir.DynType)
	case *ast.Dict:
		var entries []ir.MapItem
		for i, key := range n.Keys {
			if key == nil {
				value := l.lowerExpr(ctx, n.Values[i])
				entries = append(entries, ir.MapItem{Value: value, Unpack: true})
				continue
			}
			keyValue := l.lowerExpr(ctx, key)
			value := l.lowerExpr(ctx, n.Values[i])
			entries = append(entries, ir.MapItem{Key: keyValue, Value: value})
		}
		instr := l.emit(ctx, ir.OpBuildMap, n.Span())
		instr.Map = entries
		return l.resultFor(instr, ir.DynType)
	case *ast.ListComp, *ast.SetComp, *ast.DictComp, *ast.GeneratorExp:
		return l.lowerComprehensionExpr(ctx, n)
	case *ast.Starred:
		return l.lowerExpr(ctx, n.Value)
	case *ast.Await:
		value := l.lowerExpr(ctx, n.Value)
		instr := l.emit(ctx, ir.OpAwait, n.Span())
		instr.Args = []*ir.Value{value}
		return l.resultFor(instr, ir.DynType)
	case *ast.Yield:
		var value *ir.Value
		if n.Value != nil {
			value = l.lowerExpr(ctx, n.Value)
		}
		instr := l.emit(ctx, ir.OpYield, n.Span())
		if value != nil {
			instr.Args = []*ir.Value{value}
		}
		return l.resultFor(instr, ir.DynType)
	case *ast.YieldFrom:
		value := l.lowerExpr(ctx, n.Value)
		instr := l.emit(ctx, ir.OpYieldFrom, n.Span())
		instr.Args = []*ir.Value{value}
		return l.resultFor(instr, ir.DynType)
	case *ast.NamedExpr:
		value := l.lowerExpr(ctx, n.Value)
		l.lowerTarget(ctx, n.Target, value, false)
		return value
	case *ast.JoinedStr:
		var values []*ir.Value
		for _, part := range n.Values {
			values = append(values, l.lowerExpr(ctx, part))
		}
		instr := l.emit(ctx, ir.OpBuildString, n.Span())
		instr.Args = values
		return l.resultFor(instr, ir.StrType)
	case *ast.FormattedValue:
		value := l.lowerExpr(ctx, n.Value)
		args := []*ir.Value{value}
		if n.FormatSpec != nil {
			args = append(args, l.lowerExpr(ctx, n.FormatSpec))
		}
		instr := l.emit(ctx, ir.OpFormattedValue, n.Span())
		instr.Args = args
		instr.Int = int(n.Conversion)
		return l.resultFor(instr, ir.StrType)
	default:
		l.bug("unsupported expression %T", expr)
	}
	return nil
}

func (l *lowerer) lowerOptional(ctx *lowerContext, expr ast.Expr) *ir.Value {
	if expr == nil {
		return nil
	}
	return l.lowerExpr(ctx, expr)
}

func (l *lowerer) lowerConstant(ctx *lowerContext, c *ast.Constant) *ir.Value {
	lit := ir.Literal{Type: irType(c.Kind), Raw: c.Text}
	if c.Kind == ast.Bool {
		lit.Bool = c.Text == "True"
		lit.Raw = ""
	}
	return l.emitConst(ctx, lit, c.Span())
}

func irType(kind ast.ConstantKind) ir.Type {
	switch kind {
	case ast.Int:
		return ir.IntType
	case ast.Float:
		return ir.FloatType
	case ast.Complex:
		return ir.ComplexType
	case ast.Str:
		return ir.StrType
	case ast.Bytes:
		return ir.BytesType
	case ast.Bool:
		return ir.BoolType
	case ast.None:
		return ir.NoneType
	case ast.Ellipsis:
		return ir.EllipsisType
	default:
		return ir.DynType
	}
}

func (l *lowerer) lowerCall(ctx *lowerContext, call *ast.Call) *ir.Value {
	callee := l.lowerExpr(ctx, call.Func)
	var args []ir.CallArg
	for _, arg := range call.Args {
		if starred, ok := arg.(*ast.Starred); ok {
			args = append(args, ir.CallArg{Value: l.lowerExpr(ctx, starred.Value), Kind: ir.StarArg})
			continue
		}
		args = append(args, ir.CallArg{Value: l.lowerExpr(ctx, arg), Kind: ir.PositionalArg})
	}
	for _, keyword := range call.Keywords {
		value := l.lowerExpr(ctx, keyword.Value)
		if keyword.Arg == "" {
			args = append(args, ir.CallArg{Value: value, Kind: ir.DoubleStarArg})
		} else {
			args = append(args, ir.CallArg{Value: value, Name: keyword.Arg, Kind: ir.KeywordArg})
		}
	}
	instr := l.emit(ctx, ir.OpCall, call.Span())
	instr.Args = []*ir.Value{callee}
	instr.Call = args
	return l.resultFor(instr, ir.DynType)
}

func (l *lowerer) lowerItems(ctx *lowerContext, elts []ast.Expr) []ir.Item {
	items := make([]ir.Item, 0, len(elts))
	for _, elt := range elts {
		if starred, ok := elt.(*ast.Starred); ok {
			items = append(items, ir.Item{Value: l.lowerExpr(ctx, starred.Value), Starred: true})
			continue
		}
		items = append(items, ir.Item{Value: l.lowerExpr(ctx, elt)})
	}
	return items
}

func (l *lowerer) tempSlot(fn *ir.Function, name string, typ ir.Type, span source.Range) *ir.Slot {
	return l.newSlot(fn, name, ir.LocalSlot, typ, span)
}

func (l *lowerer) lowerBool(ctx *lowerContext, expr *ast.BoolOp) *ir.Value {
	return l.lowerBoolValues(ctx, boolOpIsAnd(expr.Op), expr.Values, expr.Span())
}

func (l *lowerer) lowerBoolValues(ctx *lowerContext, and bool, values []ast.Expr, span source.Range) *ir.Value {
	first := l.lowerExpr(ctx, values[0])
	if len(values) == 1 {
		return first
	}
	temp := l.tempSlot(ctx.fn, ".bool", ir.DynType, span)
	evalBlock := l.newBlock(ctx, "bool.eval", span)
	shortBlock := l.newBlock(ctx, "bool.short", span)
	mergeBlock := l.newBlock(ctx, "bool.merge", span)

	truth := l.emitResult(ctx, ir.OpTruth, span, ir.BoolType)
	truth.Def.Args = []*ir.Value{first}
	if and {
		l.terminateBranch(ctx, truth, evalBlock, shortBlock, span)
	} else {
		l.terminateBranch(ctx, truth, shortBlock, evalBlock, span)
	}

	ctx.block = shortBlock
	l.storeLocal(ctx, temp, first, span)
	l.terminateJump(ctx, mergeBlock, span)

	ctx.block = evalBlock
	rest := l.lowerBoolValues(ctx, and, values[1:], span)
	l.storeLocal(ctx, temp, rest, span)
	l.terminateJump(ctx, mergeBlock, span)

	ctx.block = mergeBlock
	instr := l.emit(ctx, ir.OpLoadLocal, span)
	instr.Slot = temp
	return l.resultFor(instr, temp.Type)
}

func boolOpIsAnd(op ast.BoolOperator) bool { return op == ast.And }

func (l *lowerer) lowerCompare(ctx *lowerContext, cmp *ast.Compare) *ir.Value {
	left := l.lowerExpr(ctx, cmp.Left)
	if len(cmp.Comparators) == 1 {
		right := l.lowerExpr(ctx, cmp.Comparators[0])
		instr := l.emit(ctx, ir.OpCompare, cmp.Span())
		instr.Args = []*ir.Value{left, right}
		instr.Int = compareOpCode(cmp.Ops[0])
		return l.resultFor(instr, ir.BoolType)
	}

	temp := l.tempSlot(ctx.fn, ".cmp", ir.BoolType, cmp.Span())
	falseBlock := l.newBlock(ctx, "cmp.false", cmp.Span())
	mergeBlock := l.newBlock(ctx, "cmp.merge", cmp.Span())

	for i, comparator := range cmp.Comparators {
		right := l.lowerExpr(ctx, comparator)
		instr := l.emit(ctx, ir.OpCompare, cmp.Span())
		instr.Args = []*ir.Value{left, right}
		instr.Int = compareOpCode(cmp.Ops[i])
		comparison := l.resultFor(instr, ir.BoolType)
		if i == len(cmp.Comparators)-1 {
			trueBlock := l.newBlock(ctx, "cmp.true", cmp.Span())
			l.terminateBranch(ctx, comparison, trueBlock, falseBlock, cmp.Span())
			ctx.block = trueBlock
			l.storeLocal(ctx, temp, l.boolConst(ctx, true, cmp.Span()), cmp.Span())
			l.terminateJump(ctx, mergeBlock, cmp.Span())
			break
		}
		next := l.newBlock(ctx, "cmp.next", cmp.Span())
		l.terminateBranch(ctx, comparison, next, falseBlock, cmp.Span())
		ctx.block = next
		left = right
	}

	ctx.block = falseBlock
	l.storeLocal(ctx, temp, l.boolConst(ctx, false, cmp.Span()), cmp.Span())
	l.terminateJump(ctx, mergeBlock, cmp.Span())

	ctx.block = mergeBlock
	load := l.emit(ctx, ir.OpLoadLocal, cmp.Span())
	load.Slot = temp
	return l.resultFor(load, ir.BoolType)
}

func (l *lowerer) lowerIfExp(ctx *lowerContext, expr *ast.IfExp) *ir.Value {
	test := l.lowerExpr(ctx, expr.Test)
	truth := l.emitResult(ctx, ir.OpTruth, expr.Span(), ir.BoolType)
	truth.Def.Args = []*ir.Value{test}

	temp := l.tempSlot(ctx.fn, ".ifexp", ir.DynType, expr.Span())
	thenBlock := l.newBlock(ctx, "ifexp.then", expr.Span())
	elseBlock := l.newBlock(ctx, "ifexp.else", expr.Span())
	mergeBlock := l.newBlock(ctx, "ifexp.merge", expr.Span())
	l.terminateBranch(ctx, truth, thenBlock, elseBlock, expr.Span())

	ctx.block = thenBlock
	body := l.lowerExpr(ctx, expr.Body)
	l.storeLocal(ctx, temp, body, expr.Span())
	l.terminateJump(ctx, mergeBlock, expr.Span())

	ctx.block = elseBlock
	orelse := l.lowerExpr(ctx, expr.OrElse)
	l.storeLocal(ctx, temp, orelse, expr.Span())
	l.terminateJump(ctx, mergeBlock, expr.Span())

	ctx.block = mergeBlock
	load := l.emit(ctx, ir.OpLoadLocal, expr.Span())
	load.Slot = temp
	return l.resultFor(load, ir.DynType)
}

func (l *lowerer) lowerLambda(ctx *lowerContext, expr *ast.Lambda) *ir.Value {
	defaults, kwDefaults := l.lowerDefaultValues(ctx, expr.Args)
	unit := l.functionUnit(expr, ctx)
	cells := l.closureCells(unit, ctx)
	instr := l.emit(ctx, ir.OpMakeFunction, expr.Span())
	instr.Func = unit
	instr.Cells = cells
	instr.Defaults = defaults
	instr.KwDefaults = kwDefaults
	return l.resultFor(instr, ir.DynType)
}

func (l *lowerer) lowerDefaultValues(ctx *lowerContext, args *ast.Arguments) ([]*ir.Value, []*ir.Value) {
	var defaults, kwDefaults []*ir.Value
	if args == nil {
		return nil, nil
	}
	for _, def := range args.Defaults {
		defaults = append(defaults, l.lowerExpr(ctx, def))
	}
	// Keep KwDefaults parallel to the keyword-only parameters: a nil entry
	// marks a parameter without a default instead of shifting later ones.
	for _, def := range args.KwDefaults {
		if def == nil {
			kwDefaults = append(kwDefaults, nil)
			continue
		}
		kwDefaults = append(kwDefaults, l.lowerExpr(ctx, def))
	}
	return defaults, kwDefaults
}

func unaryOpCode(op ast.UnaryOperator) int {
	switch op {
	case ast.Invert:
		return int(ir.UnaryInvert)
	case ast.Not:
		return int(ir.UnaryNot)
	case ast.UAdd:
		return int(ir.UnaryUAdd)
	case ast.USub:
		return int(ir.UnaryUSub)
	default:
		return 0
	}
}

func binaryOpCode(op ast.BinaryOp) int {
	switch op {
	case ast.Add:
		return int(ir.BinaryAdd)
	case ast.Sub:
		return int(ir.BinarySub)
	case ast.Mult:
		return int(ir.BinaryMult)
	case ast.MatMult:
		return int(ir.BinaryMatMult)
	case ast.Div:
		return int(ir.BinaryDiv)
	case ast.Mod:
		return int(ir.BinaryMod)
	case ast.Pow:
		return int(ir.BinaryPow)
	case ast.LShift:
		return int(ir.BinaryLShift)
	case ast.RShift:
		return int(ir.BinaryRShift)
	case ast.BitOr:
		return int(ir.BinaryBitOr)
	case ast.BitXor:
		return int(ir.BinaryBitXor)
	case ast.BitAnd:
		return int(ir.BinaryBitAnd)
	case ast.FloorDiv:
		return int(ir.BinaryFloorDiv)
	default:
		return 0
	}
}

func compareOpCode(op ast.CompareOp) int {
	switch op {
	case ast.Eq:
		return int(ir.CompareEq)
	case ast.NotEq:
		return int(ir.CompareNotEq)
	case ast.Lt:
		return int(ir.CompareLt)
	case ast.LtE:
		return int(ir.CompareLtE)
	case ast.Gt:
		return int(ir.CompareGt)
	case ast.GtE:
		return int(ir.CompareGtE)
	case ast.Is:
		return int(ir.CompareIs)
	case ast.IsNot:
		return int(ir.CompareIsNot)
	case ast.In:
		return int(ir.CompareIn)
	case ast.NotIn:
		return int(ir.CompareNotIn)
	default:
		return 0
	}
}
