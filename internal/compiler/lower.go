package compiler

import (
	"fmt"
	"math/big"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/semantic"
	"github.com/ddosian/scute/internal/source"
)

// loweringFailure marks a compiler bug discovered while lowering valid AST.
type loweringFailure string

func (e loweringFailure) Error() string { return "lowering: " + string(e) }

// lowerProgram lowers a semantically analysed module into verified-ready IR.
// Lowering failures are compiler bugs: they are returned as operational errors,
// never as user diagnostics.
func lowerProgram(file *source.File, mod *ast.Module, info *semantic.Info) (*ir.Program, error) {
	globals := moduleGlobalsForAST(info, mod, nil)
	return lowerProgramModules([]moduleSource{{
		name:    "__main__",
		file:    file,
		mod:     mod,
		info:    info,
		globals: globals,
		exports: moduleExports(globals),
	}})
}

type lowerer struct {
	file *source.File
	info *semantic.Info
	prog *ir.Program

	moduleName    string
	moduleGlobals map[string]bool

	units map[ast.Node]*ir.Function
	slots map[*semantic.Scope]*scopeSlots

	nextValue  int
	nextSlot   int
	nextBlock  int
	nextFunc   int
	nextRegion int
}

type scopeSlots struct {
	binding map[*semantic.Binding]*ir.Slot
	local   map[string]*ir.Slot
	free    map[string]*ir.Slot
}

type lowerContext struct {
	fn       *ir.Function
	scope    *semantic.Scope
	block    *ir.Block
	loop     *loopTarget
	regions  []*ir.ExceptionRegion
	cleanups []cleanup
	// excepts holds the caught exception value of each enclosing except
	// clause in this unit. A bare `raise` inside a handler re-raises the
	// innermost one directly, so a nested handler cannot change which
	// exception it refers to.
	excepts []*ir.Value
}

type loopTarget struct {
	breakBlock    *ir.Block
	continueBlock *ir.Block
	cleanupLen    int
}

type cleanupKind uint8

const (
	cleanupWith cleanupKind = iota
	cleanupFinally
	cleanupExceptName
	cleanupExceptState
)

type cleanup struct {
	kind    cleanupKind
	name    string
	manager *ir.Value
	exit    *ir.Value
	async   bool
	body    []ast.Stmt
	span    source.Range
	// pops is the number of handled-exception entries a cleanupExceptState
	// action removes. CATCH/PUSH_EXCEPT push one entry each; a clause that
	// nested another handler unwinds every entry it owns.
	pops int
	// regions are the exception regions that must not protect the cleanup
	// itself. A with exit must not be caught by its own body handler, and a
	// finally suite running for a return must not be caught by the try's
	// except clauses.
	regions []*ir.ExceptionRegion
}

func (l *lowerer) bug(format string, args ...any) {
	panic(loweringFailure(fmt.Sprintf(format, args...)))
}

// newUnit creates an IR function unit and its slots. Body lowering is the
// caller's responsibility.
func (l *lowerer) newUnit(parent *ir.Function, kind ir.FunctionKind, name, qualname string, span source.Range, scope *semantic.Scope, fi *semantic.FunctionInfo, hiddenFirst bool) *ir.Function {
	fn := &ir.Function{
		ID:       l.nextFunc,
		Name:     name,
		Qualname: qualname,
		Kind:     kind,
		Span:     span,
		Parent:   parent,
	}
	l.nextFunc++
	if parent != nil {
		parent.Children = append(parent.Children, fn)
	}
	l.prog.Functions = append(l.prog.Functions, fn)

	ss := &scopeSlots{
		binding: make(map[*semantic.Binding]*ir.Slot),
		local:   make(map[string]*ir.Slot),
		free:    make(map[string]*ir.Slot),
	}
	l.slots[scope] = ss

	if hiddenFirst {
		slot := l.newSlot(fn, ".__iter0", ir.LocalSlot, ir.DynType, span)
		slot.Param = ir.PositionalParam
		slot.Hidden = true
		ss.local[slot.Name] = slot
		fn.Params = append(fn.Params, slot)
	}

	if scope != nil {
		for _, name := range sortedNameKeys(scope.Bindings) {
			binding := scope.Bindings[name]
			if (kind == ir.ClassBodyUnit || kind == ir.ModuleUnit) && !binding.IsCell {
				continue
			}
			slotKind := ir.LocalSlot
			if binding.IsCell {
				slotKind = ir.CellSlot
			}
			slot := l.newSlot(fn, name, slotKind, ir.DynType, binding.Def)
			ss.binding[binding] = slot
			ss.local[name] = slot
		}
		for _, name := range sortedNameKeys(scope.Free) {
			binding := scope.Free[name]
			if binding != nil && binding.Kind == semantic.TypeParamBinding {
				// PEP 695 runtime support is deferred; type parameters lower as
				// dynamic global lookups rather than fabricated frames.
				continue
			}
			slot := l.newSlot(fn, name, ir.FreeSlot, ir.DynType, source.Range{})
			ss.free[name] = slot
		}
	}

	if fi != nil {
		for _, param := range fi.Params {
			slot := ss.local[param.Name]
			if slot == nil {
				continue
			}
			slot.Param = irParamKind(param.Kind)
			slot.Span = param.Span
			fn.Params = append(fn.Params, slot)
		}
		fn.IsAsync = fi.IsAsync
		switch fi.Kind {
		case semantic.GeneratorFunction:
			fn.IsGenerator = true
		case semantic.CoroutineFunction:
			fn.IsCoroutine = true
		case semantic.AsyncGeneratorFunction:
			fn.IsGenerator = true
			fn.IsAsync = true
			fn.IsAsyncGenerator = true
		}
	}
	if annotation := l.info.Annotations[nodeOf(scope)]; annotation != nil {
		fn.TypeParams = append(fn.TypeParams, annotation.TypeParams...)
	}
	return fn
}

func (l *lowerer) newSlot(fn *ir.Function, name string, kind ir.SlotKind, typ ir.Type, span source.Range) *ir.Slot {
	slot := &ir.Slot{ID: l.nextSlot, Name: name, Kind: kind, Type: typ, Span: span}
	l.nextSlot++
	fn.Slots = append(fn.Slots, slot)
	return slot
}

func (l *lowerer) newBlock(ctx *lowerContext, name string, span source.Range) *ir.Block {
	block := &ir.Block{
		ID:               l.nextBlock,
		Name:             name,
		Function:         ctx.fn,
		Span:             span,
		ExceptionRegions: append([]*ir.ExceptionRegion(nil), ctx.regions...),
	}
	l.nextBlock++
	ctx.fn.Blocks = append(ctx.fn.Blocks, block)
	return block
}

func (l *lowerer) unitContext(fn *ir.Function, scope *semantic.Scope) *lowerContext {
	block := &ir.Block{ID: l.nextBlock, Name: "entry", Function: fn, Span: fn.Span}
	l.nextBlock++
	return &lowerContext{fn: fn, scope: scope, block: block}
}

func (l *lowerer) newValue(typ ir.Type) *ir.Value {
	value := &ir.Value{ID: l.nextValue, Type: typ}
	l.nextValue++
	return value
}

func (l *lowerer) emit(ctx *lowerContext, op ir.Op, span source.Range) *ir.Instruction {
	if ctx.block == nil {
		l.bug("emit %s with no active block", op)
	}
	instr := &ir.Instruction{Op: op, Span: span}
	ctx.block.Instructions = append(ctx.block.Instructions, instr)
	return instr
}

func (l *lowerer) emitResult(ctx *lowerContext, op ir.Op, span source.Range, typ ir.Type) *ir.Value {
	instr := l.emit(ctx, op, span)
	value := l.newValue(typ)
	value.Def = instr
	instr.Results = []*ir.Value{value}
	return value
}

func (l *lowerer) emitResults(ctx *lowerContext, op ir.Op, span source.Range, types ...ir.Type) []*ir.Value {
	instr := l.emit(ctx, op, span)
	values := make([]*ir.Value, len(types))
	for i, typ := range types {
		value := l.newValue(typ)
		value.Def = instr
		values[i] = value
	}
	instr.Results = values
	return values
}

func (l *lowerer) emitConst(ctx *lowerContext, lit ir.Literal, span source.Range) *ir.Value {
	instr := l.emit(ctx, ir.OpConst, span)
	instr.Literal = lit
	value := l.newValue(lit.Type)
	value.Def = instr
	instr.Results = []*ir.Value{value}
	return value
}

func (l *lowerer) none(ctx *lowerContext, span source.Range) *ir.Value {
	return l.emitConst(ctx, ir.Literal{Type: ir.NoneType}, span)
}

func (l *lowerer) boolConst(ctx *lowerContext, value bool, span source.Range) *ir.Value {
	return l.emitConst(ctx, ir.Literal{Type: ir.BoolType, Bool: value}, span)
}

func (l *lowerer) intConst(ctx *lowerContext, value int, span source.Range) *ir.Value {
	return l.emitConst(ctx, ir.Literal{Type: ir.IntType, Int: big.NewInt(int64(value))}, span)
}

func (l *lowerer) terminateJump(ctx *lowerContext, target *ir.Block, span source.Range) {
	instr := l.emit(ctx, ir.OpJump, span)
	instr.Blocks = []*ir.Block{target}
	ctx.block = nil
}

func (l *lowerer) terminateBranch(ctx *lowerContext, cond *ir.Value, thenBlock, elseBlock *ir.Block, span source.Range) {
	instr := l.emit(ctx, ir.OpBranch, span)
	instr.Args = []*ir.Value{cond}
	instr.Blocks = []*ir.Block{thenBlock, elseBlock}
	ctx.block = nil
}

func (l *lowerer) terminateReturn(ctx *lowerContext, value *ir.Value) {
	instr := l.emit(ctx, ir.OpReturn, currentSpan(ctx, value))
	if value != nil {
		instr.Args = []*ir.Value{value}
	}
	ctx.block = nil
}

func (l *lowerer) terminateRaise(ctx *lowerContext, exc, cause *ir.Value, span source.Range, bare bool) {
	if bare {
		instr := l.emit(ctx, ir.OpReraise, span)
		if exc != nil {
			instr.Args = []*ir.Value{exc}
		}
		ctx.block = nil
		return
	}
	instr := l.emit(ctx, ir.OpRaise, span)
	instr.Args = []*ir.Value{exc}
	if cause != nil {
		instr.Args = append(instr.Args, cause)
	}
	ctx.block = nil
}

func currentSpan(ctx *lowerContext, fallback *ir.Value) source.Range {
	if ctx.block != nil {
		return ctx.block.Span
	}
	return source.Range{}
}

// unitContextWithEntry finishes setting up a unit's entry block.
func (l *lowerer) unitContextWithEntry(fn *ir.Function, scope *semantic.Scope) *lowerContext {
	ctx := l.unitContext(fn, scope)
	fn.Blocks = append(fn.Blocks, ctx.block)
	fn.Entry = ctx.block
	return ctx
}

func (l *lowerer) loadName(ctx *lowerContext, name *ast.Name) *ir.Value {
	occ := l.info.Names[name]
	if occ == nil {
		return l.loadByName(ctx, name.ID, name.Span())
	}
	ss := l.slots[occ.Scope]
	if occ.Binding != nil && occ.Binding.Kind == semantic.TypeParamBinding {
		return l.loadGlobal(ctx, name.ID, name.Span())
	}
	if ss == nil {
		return l.loadByName(ctx, name.ID, name.Span())
	}
	switch occ.Resolution {
	case semantic.LocalResolution:
		if occ.Binding != nil && occ.Binding.IsCell {
			slot := ss.binding[occ.Binding]
			if slot == nil {
				l.bug("no cell slot for %q", name.ID)
			}
			instr := l.emit(ctx, ir.OpLoadCell, name.Span())
			instr.Slot = slot
			return l.resultFor(instr, slot.Type)
		}
		slot := ss.local[name.ID]
		if slot == nil {
			l.bug("no local slot for %q", name.ID)
		}
		instr := l.emit(ctx, ir.OpLoadLocal, name.Span())
		instr.Slot = slot
		return l.resultFor(instr, slot.Type)
	case semantic.ClassLocalResolution:
		instr := l.emit(ctx, ir.OpLoadName, name.Span())
		instr.Name = name.ID
		return l.resultFor(instr, ir.DynType)
	case semantic.FreeResolution:
		if occ.Binding != nil && occ.Binding.Kind == semantic.TypeParamBinding {
			return l.loadGlobal(ctx, name.ID, name.Span())
		}
		slot := ss.free[name.ID]
		if slot == nil {
			l.bug("no free slot for %q", name.ID)
		}
		instr := l.emit(ctx, ir.OpLoadFree, name.Span())
		instr.Slot = slot
		return l.resultFor(instr, slot.Type)
	case semantic.GlobalResolution:
		if ctx.scope != nil && ctx.scope.Kind == semantic.ClassScope {
			// A class body reads any name it does not bind itself through the
			// class namespace first. That includes names a metaclass injected
			// with __prepare__, so the global fallback must be LOAD_NAME rather
			// than LOAD_GLOBAL (P7.09).
			instr := l.emit(ctx, ir.OpLoadName, name.Span())
			instr.Name = name.ID
			return l.resultFor(instr, ir.DynType)
		}
		return l.loadGlobal(ctx, name.ID, name.Span())
	default:
		return l.loadByName(ctx, name.ID, name.Span())
	}
}

func (l *lowerer) loadGlobal(ctx *lowerContext, name string, span source.Range) *ir.Value {
	instr := l.emit(ctx, ir.OpLoadGlobal, span)
	instr.Name = l.globalKey(name)
	return l.resultFor(instr, ir.DynType)
}

func (l *lowerer) loadByName(ctx *lowerContext, name string, span source.Range) *ir.Value {
	ss := l.slots[ctx.scope]
	if ss != nil {
		if slot := ss.local[name]; slot != nil {
			op := ir.OpLoadLocal
			if slot.Kind == ir.CellSlot {
				op = ir.OpLoadCell
			}
			instr := l.emit(ctx, op, span)
			instr.Slot = slot
			return l.resultFor(instr, slot.Type)
		}
		if slot := ss.free[name]; slot != nil {
			instr := l.emit(ctx, ir.OpLoadFree, span)
			instr.Slot = slot
			return l.resultFor(instr, slot.Type)
		}
	}
	if ctx.scope != nil && ctx.scope.Kind == semantic.ClassScope {
		instr := l.emit(ctx, ir.OpLoadName, span)
		instr.Name = name
		return l.resultFor(instr, ir.DynType)
	}
	return l.loadGlobal(ctx, name, span)
}

func (l *lowerer) resultFor(instr *ir.Instruction, typ ir.Type) *ir.Value {
	value := l.newValue(typ)
	value.Def = instr
	instr.Results = []*ir.Value{value}
	return value
}

func (l *lowerer) storeName(ctx *lowerContext, name *ast.Name, value *ir.Value) {
	occ := l.info.Names[name]
	if occ == nil {
		l.storeByName(ctx, name.ID, value, name.Span())
		return
	}
	ss := l.slots[occ.Scope]
	if occ.Binding != nil && occ.Binding.Kind == semantic.TypeParamBinding {
		l.storeGlobal(ctx, name.ID, value, name.Span())
		return
	}
	if ss == nil {
		l.storeByName(ctx, name.ID, value, name.Span())
		return
	}
	switch occ.Resolution {
	case semantic.LocalResolution:
		if occ.Scope != ctx.scope {
			// A walrus target inside a comprehension writes the enclosing cell.
			if slot := l.slots[ctx.scope].free[name.ID]; slot != nil {
				l.storeFree(ctx, slot, value, name.Span())
				return
			}
		}
		if occ.Binding != nil && occ.Binding.IsCell {
			slot := ss.binding[occ.Binding]
			if slot == nil {
				l.bug("no cell slot for %q", name.ID)
			}
			l.storeCell(ctx, slot, value, name.Span())
			return
		}
		slot := ss.local[name.ID]
		if slot == nil {
			l.bug("no local slot for %q", name.ID)
		}
		l.storeLocal(ctx, slot, value, name.Span())
	case semantic.ClassLocalResolution:
		instr := l.emit(ctx, ir.OpStoreName, name.Span())
		instr.Name = name.ID
		instr.Args = []*ir.Value{value}
	case semantic.FreeResolution:
		if occ.Binding != nil && occ.Binding.Kind == semantic.TypeParamBinding {
			l.storeGlobal(ctx, name.ID, value, name.Span())
			return
		}
		slot := ss.free[name.ID]
		if slot == nil {
			l.bug("no free slot for %q", name.ID)
		}
		l.storeFree(ctx, slot, value, name.Span())
	case semantic.GlobalResolution:
		l.storeGlobal(ctx, name.ID, value, name.Span())
	default:
		l.storeByName(ctx, name.ID, value, name.Span())
	}
}

func (l *lowerer) storeByName(ctx *lowerContext, name string, value *ir.Value, span source.Range) {
	if ctx.scope != nil {
		if ctx.scope.Kind == semantic.ModuleScope {
			l.storeGlobal(ctx, name, value, span)
			return
		}
		if _, ok := ctx.scope.Globals[name]; ok {
			l.storeGlobal(ctx, name, value, span)
			return
		}
		if _, ok := ctx.scope.Nonlocals[name]; ok {
			if slot := l.slots[ctx.scope].free[name]; slot != nil {
				l.storeFree(ctx, slot, value, span)
				return
			}
		}
		if binding := ctx.scope.Bindings[name]; binding != nil {
			if ctx.scope.Kind == semantic.ClassScope {
				instr := l.emit(ctx, ir.OpStoreName, span)
				instr.Name = name
				instr.Args = []*ir.Value{value}
				return
			}
			slot := l.slots[ctx.scope].binding[binding]
			if slot != nil {
				if binding.IsCell {
					l.storeCell(ctx, slot, value, span)
				} else {
					l.storeLocal(ctx, slot, value, span)
				}
				return
			}
		}
		if slot := l.slots[ctx.scope].free[name]; slot != nil {
			l.storeFree(ctx, slot, value, span)
			return
		}
	}
	l.storeGlobal(ctx, name, value, span)
}

// deleteByName emits the delete form of storeByName. It is used for the
// implicit cleanup of `except E as name`, which unbinds the name on every exit
// path exactly as CPython does.
func (l *lowerer) deleteByName(ctx *lowerContext, name string, span source.Range) {
	if ctx.scope != nil {
		if ctx.scope.Kind == semantic.ModuleScope {
			l.deleteGlobal(ctx, name, span)
			return
		}
		if _, ok := ctx.scope.Globals[name]; ok {
			l.deleteGlobal(ctx, name, span)
			return
		}
		if _, ok := ctx.scope.Nonlocals[name]; ok {
			if slot := l.slots[ctx.scope].free[name]; slot != nil {
				instr := l.emit(ctx, ir.OpDeleteFree, span)
				instr.Slot = slot
				return
			}
		}
		if binding := ctx.scope.Bindings[name]; binding != nil {
			if ctx.scope.Kind == semantic.ClassScope {
				instr := l.emit(ctx, ir.OpDeleteName, span)
				instr.Name = name
				return
			}
			slot := l.slots[ctx.scope].binding[binding]
			if slot != nil {
				op := ir.OpDeleteLocal
				if binding.IsCell {
					op = ir.OpDeleteCell
				}
				instr := l.emit(ctx, op, span)
				instr.Slot = slot
				return
			}
		}
		if slot := l.slots[ctx.scope].free[name]; slot != nil {
			instr := l.emit(ctx, ir.OpDeleteFree, span)
			instr.Slot = slot
			return
		}
	}
	l.deleteGlobal(ctx, name, span)
}

func (l *lowerer) deleteName(ctx *lowerContext, name *ast.Name) {
	occ := l.info.Names[name]
	if occ == nil {
		l.deleteGlobal(ctx, name.ID, name.Span())
		return
	}
	ss := l.slots[occ.Scope]
	if occ.Binding != nil && occ.Binding.Kind == semantic.TypeParamBinding {
		l.deleteGlobal(ctx, name.ID, name.Span())
		return
	}
	if ss == nil {
		l.deleteGlobal(ctx, name.ID, name.Span())
		return
	}
	switch occ.Resolution {
	case semantic.LocalResolution:
		op := ir.OpDeleteLocal
		var slot *ir.Slot
		if occ.Binding != nil && occ.Binding.IsCell {
			op = ir.OpDeleteCell
			slot = ss.binding[occ.Binding]
		} else {
			slot = ss.local[name.ID]
		}
		if slot == nil {
			l.bug("no slot for deleted name %q", name.ID)
		}
		instr := l.emit(ctx, op, name.Span())
		instr.Slot = slot
	case semantic.ClassLocalResolution:
		instr := l.emit(ctx, ir.OpDeleteName, name.Span())
		instr.Name = name.ID
	case semantic.FreeResolution:
		if occ.Binding != nil && occ.Binding.Kind == semantic.TypeParamBinding {
			l.deleteGlobal(ctx, name.ID, name.Span())
			return
		}
		slot := ss.free[name.ID]
		if slot == nil {
			l.bug("no free slot for deleted name %q", name.ID)
		}
		instr := l.emit(ctx, ir.OpDeleteFree, name.Span())
		instr.Slot = slot
	case semantic.GlobalResolution:
		l.deleteGlobal(ctx, name.ID, name.Span())
	}
}

func (l *lowerer) storeLocal(ctx *lowerContext, slot *ir.Slot, value *ir.Value, span source.Range) {
	instr := l.emit(ctx, ir.OpStoreLocal, span)
	instr.Slot = slot
	instr.Args = []*ir.Value{value}
}

func (l *lowerer) storeCell(ctx *lowerContext, slot *ir.Slot, value *ir.Value, span source.Range) {
	instr := l.emit(ctx, ir.OpStoreCell, span)
	instr.Slot = slot
	instr.Args = []*ir.Value{value}
}

func (l *lowerer) storeFree(ctx *lowerContext, slot *ir.Slot, value *ir.Value, span source.Range) {
	instr := l.emit(ctx, ir.OpStoreFree, span)
	instr.Slot = slot
	instr.Args = []*ir.Value{value}
}

func (l *lowerer) storeGlobal(ctx *lowerContext, name string, value *ir.Value, span source.Range) {
	instr := l.emit(ctx, ir.OpStoreGlobal, span)
	instr.Name = l.globalKey(name)
	instr.Args = []*ir.Value{value}
}

func (l *lowerer) deleteGlobal(ctx *lowerContext, name string, span source.Range) {
	instr := l.emit(ctx, ir.OpDeleteGlobal, span)
	instr.Name = l.globalKey(name)
}
