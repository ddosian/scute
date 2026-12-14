package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// Cells and closure environments emitted as target-independent LLVM IR.
//
// A cell is a one-word heap box holding the current value of a variable that is
// captured by a nested function. CellSlot and FreeSlot slots therefore own a
// `%cellN` alloca holding the cell pointer, not a `%slotN` holding the value.
// Cells are heap-allocated so a closure keeps working after the defining frame
// returns.
//
// The cell starts with the sentinel -1, which is not a valid tagged value. A
// load of -1 raises NameError, matching Python's "referenced before assignment"
// path. `del` of a cell stores the sentinel again.
//
// A function object carries its captured cell pointers after its fixed header
// (see function_ir.go). At function entry bindClosure copies the free cells out
// of the closure object into the function's `%cellN` allocas. Direct and
// indirect calls both pass the function object, so a closure called through a
// name keeps its environment.

const cellUnbound = -1

// freeSlotIndices lists the function's FreeSlot positions in slot order, which
// is the order in which the closure object stores captured cells.
func freeSlotIndices(fn *ir.Function) []int {
	var indices []int
	for index, slot := range fn.Slots {
		if slot.Kind == ir.FreeSlot {
			indices = append(indices, index)
		}
	}
	return indices
}

// bindClosure loads the captured cells from the closure object into the
// function's cell allocas. Functions without free slots ignore the argument.
func (e *emitter) bindClosure(fn *ir.Function) error {
	indices := freeSlotIndices(fn)
	if len(indices) == 0 {
		return nil
	}
	ptr := e.temp()
	e.line("  %s = call ptr @scute_closure_cells(i64 %%closure)", ptr)
	base := 6
	if info := e.defaults[fn]; info != nil {
		base += info.positional
	}
	for capture, slot := range indices {
		cellp := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i64 %d", cellp, ptr, base+capture)
		cell := e.temp()
		e.line("  %s = load i64, ptr %s", cell, cellp)
		e.line("  store i64 %s, ptr %%cell%d", cell, slot)
	}
	return nil
}

// loadCell implements LOAD_CELL/LOAD_FREE, including the unbound check.
func (e *emitter) loadCell(fn *ir.Function, instr *ir.Instruction) error {
	index, ok := slotIndex(fn, instr.Slot)
	if !ok {
		return fmt.Errorf("native: unknown cell slot %q", instr.Slot.Name)
	}
	cell := e.temp()
	e.line("  %s = load i64, ptr %%cell%d", cell, index)
	unbound := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", unbound, cell, cellUnbound)
	fail := e.label("cell_unbound")
	ready := e.label("cell_ready")
	e.line("  br i1 %s, label %%%s, label %%%s", unbound, fail, ready)
	e.line("%s:", fail)
	e.line("  call void @scute_rt_error(ptr %s)", e.msgs.unboundCell)
	e.line("  unreachable")
	e.line("%s:", ready)
	addr := e.temp()
	e.line("  %s = and i64 %s, -8", addr, cell)
	ptr := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", ptr, addr)
	e.assign(instr, fmt.Sprintf("load i64, ptr %s", ptr))
	return nil
}

// storeCell implements STORE_CELL/STORE_FREE.
func (e *emitter) storeCell(fn *ir.Function, instr *ir.Instruction) error {
	index, ok := slotIndex(fn, instr.Slot)
	if !ok {
		return fmt.Errorf("native: unknown cell slot %q", instr.Slot.Name)
	}
	value, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	cell := e.temp()
	e.line("  %s = load i64, ptr %%cell%d", cell, index)
	addr := e.temp()
	e.line("  %s = and i64 %s, -8", addr, cell)
	ptr := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", ptr, addr)
	e.line("  store i64 %s, ptr %s", value, ptr)
	return nil
}

// deleteCell implements DELETE_CELL/DELETE_FREE by restoring the unbound
// sentinel.
func (e *emitter) deleteCell(fn *ir.Function, instr *ir.Instruction) error {
	index, ok := slotIndex(fn, instr.Slot)
	if !ok {
		return fmt.Errorf("native: unknown cell slot %q", instr.Slot.Name)
	}
	cell := e.temp()
	e.line("  %s = load i64, ptr %%cell%d", cell, index)
	addr := e.temp()
	e.line("  %s = and i64 %s, -8", addr, cell)
	ptr := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", ptr, addr)
	e.line("  store i64 %d, ptr %s", cellUnbound, ptr)
	return nil
}

// storeSlotValue writes a value into a parameter's storage, following the cell
// indirection for captured parameters.
func (e *emitter) storeSlotValue(fn *ir.Function, slot *ir.Slot, value string) error {
	index, ok := slotIndex(fn, slot)
	if !ok {
		return fmt.Errorf("native: parameter %q has no slot", slot.Name)
	}
	if slot.Kind == ir.CellSlot || slot.Kind == ir.FreeSlot {
		cell := e.temp()
		e.line("  %s = load i64, ptr %%cell%d", cell, index)
		addr := e.temp()
		e.line("  %s = and i64 %s, -8", addr, cell)
		ptr := e.temp()
		e.line("  %s = inttoptr i64 %s to ptr", ptr, addr)
		e.line("  store i64 %s, ptr %s", value, ptr)
		return nil
	}
	e.line("  store i64 %s, ptr %%slot%d", value, index)
	return nil
}
