package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// emitSuperCall lowers super() and super(C, obj).
//
// The zero-argument form reads the implicit __class__ cell captured by the
// enclosing class and the current frame's first positional argument, exactly as
// CPython's compiler-assisted zero-argument super does. Explicit super(C, obj)
// uses the two evaluated arguments. Both produce a super proxy value.
func (e *emitter) emitSuperCall(fn *ir.Function, instr *ir.Instruction) error {
	for _, arg := range instr.Call {
		if arg.Kind != ir.PositionalArg {
			return fmt.Errorf("native: super() does not accept keyword arguments")
		}
	}
	switch len(instr.Call) {
	case 0:
		return e.zeroArgSuper(fn, instr)
	case 2:
		start, err := e.value(instr.Call[0].Value)
		if err != nil {
			return err
		}
		object, err := e.value(instr.Call[1].Value)
		if err != nil {
			return err
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_super_new(i64 %s, i64 %s)", start, object))
		e.markSuper(instr)
		return nil
	default:
		return fmt.Errorf("native: super() with this many arguments is not supported yet")
	}
}

// zeroArgSuper loads the __class__ cell and the frame's first argument.
func (e *emitter) zeroArgSuper(fn *ir.Function, instr *ir.Instruction) error {
	index, ok := classCellIndex(fn.Slots)
	if !ok {
		return fmt.Errorf("native: zero-argument super() outside a method is not supported; use super(C, obj)")
	}
	cell := e.temp()
	e.line("  %s = load i64, ptr %%cell%d", cell, index)
	unbound := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", unbound, cell, cellUnbound)
	missing := e.label("super_unbound")
	ready := e.label("super_ready")
	e.line("  br i1 %s, label %%%s, label %%%s", unbound, missing, ready)
	e.line("%s:", missing)
	e.line("  call void @scute_rt_error(ptr %s)", e.msgs.superNoCell)
	e.line("  unreachable")
	e.line("%s:", ready)
	address := e.temp()
	e.line("  %s = and i64 %s, -8", address, cell)
	pointer := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", pointer, address)
	start := e.temp()
	e.line("  %s = load i64, ptr %s", start, pointer)

	if e.genSpill {
		// Generator resume code has no argc/argv; the first positional
		// parameter lives in the generator's heap frame slot.
		layout, err := e.layoutOf(fn)
		if err != nil {
			return err
		}
		if len(layout.positional) == 0 {
			e.line("  call void @scute_rt_error(ptr %s)", e.msgs.superNoArgs)
			e.line("  unreachable")
			return nil
		}
		self, err := e.slotValue(fn, layout.positional[0])
		if err != nil {
			return err
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_super_new(i64 %s, i64 %s)", start, self))
		e.markSuper(instr)
		return nil
	}

	hasArg := e.temp()
	e.line("  %s = icmp sgt i32 %%argc, 0", hasArg)
	haveArg := e.label("super_arg")
	noArg := e.label("super_noarg")
	e.line("  br i1 %s, label %%%s, label %%%s", hasArg, haveArg, noArg)
	e.line("%s:", haveArg)
	argAddress := e.temp()
	e.line("  %s = getelementptr i64, ptr %%argv, i64 0", argAddress)
	self := e.temp()
	e.line("  %s = load i64, ptr %s", self, argAddress)
	result := e.temp()
	e.line("  %s = call i64 @scute_super_new(i64 %s, i64 %s)", result, start, self)
	done := e.label("super_done")
	e.line("  br label %%%s", done)
	e.line("%s:", noArg)
	e.line("  call void @scute_rt_error(ptr %s)", e.msgs.superNoArgs)
	e.line("  unreachable")
	e.line("%s:", done)
	e.assign(instr, fmt.Sprintf("add i64 0, %s", result))
	e.markSuper(instr)
	return nil
}

// slotValue loads a parameter's current value from a generator frame slot,
// following the cell indirection for captured parameters.
func (e *emitter) slotValue(fn *ir.Function, slot *ir.Slot) (string, error) {
	index, ok := slotIndex(fn, slot)
	if !ok {
		return "", fmt.Errorf("native: slot %q is missing", slot.Name)
	}
	if slot.Kind != ir.CellSlot && slot.Kind != ir.FreeSlot {
		value := e.temp()
		e.line("  %s = load i64, ptr %%slot%d", value, index)
		return value, nil
	}
	cell := e.temp()
	e.line("  %s = load i64, ptr %%cell%d", cell, index)
	address := e.temp()
	e.line("  %s = and i64 %s, -8", address, cell)
	pointer := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", pointer, address)
	value := e.temp()
	e.line("  %s = load i64, ptr %s", value, pointer)
	return value, nil
}

// markSuper records a super result so LOAD_ATTR always uses the object
// attribute protocol instead of a built-in method helper.
func (e *emitter) markSuper(instr *ir.Instruction) {
	if len(instr.Results) > 0 && instr.Results[0] != nil {
		e.superValues[instr.Results[0].ID] = true
	}
}

// classCellIndex finds the __class__ cell slot of a function. Class bodies own
// a CellSlot; methods capture a FreeSlot from their class body.
func classCellIndex(slots []*ir.Slot) (int, bool) {
	for index, slot := range slots {
		if slot.Name != "__class__" {
			continue
		}
		if slot.Kind == ir.CellSlot || slot.Kind == ir.FreeSlot {
			return index, true
		}
	}
	return 0, false
}
