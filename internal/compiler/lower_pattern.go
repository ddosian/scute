package compiler

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/semantic"
)

func (l *lowerer) lowerMatch(ctx *lowerContext, n *ast.Match) {
	subject := l.lowerExpr(ctx, n.Subject)
	after := l.newBlock(ctx, "match.after", n.Span())
	current := ctx.block

	for _, c := range n.Cases {
		caseBlock := l.newBlock(ctx, "match.case", c.Span())
		ctx.block = current
		l.terminateJump(ctx, caseBlock, c.Span())
		ctx.block = caseBlock

		pattern := l.lowerPattern(ctx, c.Pattern)
		success := l.newBlock(ctx, "match.success", c.Span())
		failure := l.newBlock(ctx, "match.failure", c.Span())
		instr := l.emit(ctx, ir.OpMatchPattern, c.Span())
		instr.Args = []*ir.Value{subject}
		instr.Blocks = []*ir.Block{success, failure}
		instr.Pattern = pattern
		ctx.block = nil

		ctx.block = success
		if c.Guard != nil {
			guard := l.lowerExpr(ctx, c.Guard)
			truth := l.emitResult(ctx, ir.OpTruth, c.Guard.Span(), ir.BoolType)
			truth.Def.Args = []*ir.Value{guard}
			bodyBlock := l.newBlock(ctx, "match.body", c.Span())
			l.terminateBranch(ctx, truth, bodyBlock, failure, c.Span())
			ctx.block = bodyBlock
		}
		l.lowerStmts(ctx, c.Body)
		if ctx.block != nil {
			l.terminateJump(ctx, after, c.Span())
		}
		current = failure
	}

	ctx.block = current
	l.terminateJump(ctx, after, n.Span())
	ctx.block = after
}

func (l *lowerer) lowerPattern(ctx *lowerContext, pattern ast.Pattern) *ir.Pattern {
	if pattern == nil {
		l.bug("nil pattern reached lowering")
	}
	switch n := pattern.(type) {
	case *ast.MatchValue:
		return &ir.Pattern{
			Kind:  ir.PatternValue,
			Span:  n.Span(),
			Value: l.lowerExpr(ctx, n.Value),
		}
	case *ast.MatchSingleton:
		value, _ := n.Value.(bool)
		return &ir.Pattern{
			Kind: ir.PatternSingleton,
			Span: n.Span(),
			Type: irType(n.Kind),
			Bool: value,
		}
	case *ast.MatchSequence:
		out := &ir.Pattern{Kind: ir.PatternSequence, Span: n.Span()}
		for _, sub := range n.Patterns {
			out.Patterns = append(out.Patterns, l.lowerPattern(ctx, sub))
		}
		return out
	case *ast.MatchMapping:
		out := &ir.Pattern{Kind: ir.PatternMapping, Span: n.Span()}
		for _, key := range n.Keys {
			out.Keys = append(out.Keys, l.lowerExpr(ctx, key))
		}
		for _, sub := range n.Patterns {
			out.Patterns = append(out.Patterns, l.lowerPattern(ctx, sub))
		}
		out.Rest = l.patternCapture(ctx, n.Rest)
		return out
	case *ast.MatchClass:
		out := &ir.Pattern{
			Kind:  ir.PatternClass,
			Span:  n.Span(),
			Class: l.lowerExpr(ctx, n.Class),
		}
		for _, sub := range n.Patterns {
			out.Patterns = append(out.Patterns, l.lowerPattern(ctx, sub))
		}
		out.KwdAttrs = append(out.KwdAttrs, n.KwdAttrs...)
		for _, sub := range n.KwdPatterns {
			out.KwdPatterns = append(out.KwdPatterns, l.lowerPattern(ctx, sub))
		}
		return out
	case *ast.MatchStar:
		return &ir.Pattern{
			Kind:    ir.PatternStar,
			Span:    n.Span(),
			Capture: l.patternCapture(ctx, n.Name),
		}
	case *ast.MatchAs:
		out := &ir.Pattern{Kind: ir.PatternAs, Span: n.Span()}
		if n.Pattern != nil {
			out.Patterns = []*ir.Pattern{l.lowerPattern(ctx, n.Pattern)}
		}
		out.Capture = l.patternCapture(ctx, n.Name)
		return out
	case *ast.MatchOr:
		out := &ir.Pattern{Kind: ir.PatternOr, Span: n.Span()}
		for _, sub := range n.Patterns {
			out.Patterns = append(out.Patterns, l.lowerPattern(ctx, sub))
		}
		return out
	default:
		l.bug("unsupported pattern %T", pattern)
	}
	return nil
}

func (l *lowerer) patternCapture(ctx *lowerContext, name string) *ir.Capture {
	if name == "" {
		return nil
	}
	capture := &ir.Capture{Name: name}
	if ctx.scope == nil {
		capture.Store = ir.StoreGlobal
		return capture
	}
	if ctx.scope.Kind == semantic.ModuleScope {
		capture.Store = ir.StoreGlobal
		return capture
	}
	if _, ok := ctx.scope.Globals[name]; ok {
		capture.Store = ir.StoreGlobal
		return capture
	}
	if _, ok := ctx.scope.Nonlocals[name]; ok {
		capture.Store = ir.StoreFree
		capture.Slot = l.slots[ctx.scope].free[name]
		if capture.Slot == nil {
			l.bug("no free slot for pattern capture %q", name)
		}
		return capture
	}
	if ctx.scope.Kind == semantic.ClassScope {
		capture.Store = ir.StoreName
		return capture
	}
	binding := ctx.scope.Bindings[name]
	if binding == nil {
		l.bug("pattern capture %q has no binding", name)
	}
	slot := l.slots[ctx.scope].binding[binding]
	if slot == nil {
		l.bug("pattern capture %q has no slot", name)
	}
	if binding.IsCell {
		capture.Store = ir.StoreCell
	} else {
		capture.Store = ir.StoreLocal
	}
	capture.Slot = slot
	return capture
}
