package ir

import (
	"fmt"
	"strings"
)

// VerifyError describes the first IR invariant violation found.
type VerifyError struct {
	Function    *Function
	Block       *Block
	Instruction *Instruction
	Message     string
}

// Error implements error.
func (e *VerifyError) Error() string {
	var b strings.Builder
	b.WriteString("ir: ")
	if e.Function != nil {
		fmt.Fprintf(&b, "function @f%d (%s): ", e.Function.ID, e.Function.Name)
	}
	if e.Block != nil {
		fmt.Fprintf(&b, "block b%d: ", e.Block.ID)
	}
	if e.Instruction != nil {
		fmt.Fprintf(&b, "%s: ", e.Instruction.Op)
	}
	b.WriteString(e.Message)
	return b.String()
}

// Verify checks the structural, SSA, CFG and frame invariants of p.
func Verify(p *Program) error {
	if p == nil {
		return &VerifyError{Message: "nil program"}
	}
	if p.Module == nil {
		return &VerifyError{Message: "program has no module unit"}
	}
	if len(p.Functions) == 0 {
		return &VerifyError{Message: "program has no functions"}
	}

	functionSet := make(map[*Function]bool, len(p.Functions))
	functionIDs := make(map[int]bool, len(p.Functions))
	for _, fn := range p.Functions {
		if fn == nil {
			return &VerifyError{Message: "nil function in program"}
		}
		if functionSet[fn] {
			return &VerifyError{Function: fn, Message: "function listed twice"}
		}
		if functionIDs[fn.ID] {
			return &VerifyError{Function: fn, Message: "duplicate function id"}
		}
		functionSet[fn] = true
		functionIDs[fn.ID] = true
	}
	if !functionSet[p.Module] {
		return &VerifyError{Function: p.Module, Message: "module unit is not in the function list"}
	}
	if p.Module.Kind != ModuleUnit || p.Module.Parent != nil {
		return &VerifyError{Function: p.Module, Message: "module unit has the wrong kind or parent"}
	}
	moduleFunctions := make(map[*Function]bool, len(p.Modules))
	moduleNames := make(map[string]bool, len(p.Modules))
	hasEntry := false
	for i := range p.Modules {
		info := &p.Modules[i]
		if info.Name == "" {
			return &VerifyError{Message: "module info has no name"}
		}
		if moduleNames[info.Name] {
			return &VerifyError{Function: info.Function, Message: "duplicate module name " + info.Name}
		}
		moduleNames[info.Name] = true
		if info.Function == nil {
			return &VerifyError{Message: "module info " + info.Name + " has no function"}
		}
		if info.Function.Kind != ModuleUnit || info.Function.Parent != nil {
			return &VerifyError{Function: info.Function, Message: "module info function has the wrong kind or parent"}
		}
		if !functionSet[info.Function] {
			return &VerifyError{Function: info.Function, Message: "module info function is not in the function list"}
		}
		if moduleFunctions[info.Function] {
			return &VerifyError{Function: info.Function, Message: "module function listed twice"}
		}
		moduleFunctions[info.Function] = true
		if info.Function == p.Module {
			hasEntry = true
		}
		if info.IsPackage && info.PackagePath == "" && len(info.PackagePaths) == 0 {
			return &VerifyError{Function: info.Function, Message: "package module " + info.Name + " has no __path__"}
		}
		for _, path := range info.PackagePaths {
			if path == "" {
				return &VerifyError{Function: info.Function, Message: "package module " + info.Name + " has an empty __path__ entry"}
			}
		}
		for _, name := range info.All {
			if name == "" {
				return &VerifyError{Function: info.Function, Message: "module " + info.Name + " has an empty __all__ entry"}
			}
		}
		for j, name := range info.Exports {
			if name == "" {
				return &VerifyError{Function: info.Function, Message: "module export has an empty name"}
			}
			if j > 0 && info.Exports[j-1] >= name {
				return &VerifyError{Function: info.Function, Message: "module exports are not sorted and unique"}
			}
		}
	}
	if len(p.Modules) > 0 && !hasEntry {
		return &VerifyError{Function: p.Module, Message: "entry module is missing from the module list"}
	}
	for _, fn := range p.Functions {
		if fn == p.Module || moduleFunctions[fn] {
			continue
		}
		if fn.Parent == nil || !functionSet[fn.Parent] {
			return &VerifyError{Function: fn, Message: "parent function is missing"}
		}
		if fn.Kind == ModuleUnit {
			return &VerifyError{Function: fn, Message: "nested module unit"}
		}
	}

	for _, fn := range p.Functions {
		if err := verifyFunction(fn, p, functionSet); err != nil {
			return err
		}
	}
	return nil
}

func verifyFunction(fn *Function, program *Program, functions map[*Function]bool) error {
	if fn.Entry == nil {
		return fail(fn, nil, nil, "entry block is nil")
	}
	blocks := make(map[*Block]bool, len(fn.Blocks))
	blockIDs := make(map[int]bool, len(fn.Blocks))
	for _, block := range fn.Blocks {
		if block == nil {
			return fail(fn, nil, nil, "nil block")
		}
		if blocks[block] {
			return fail(fn, block, nil, "block listed twice")
		}
		if blockIDs[block.ID] {
			return fail(fn, block, nil, "duplicate block id")
		}
		if block.Function != fn {
			return fail(fn, block, nil, "block belongs to another function")
		}
		blocks[block] = true
		blockIDs[block.ID] = true
	}
	if !blocks[fn.Entry] {
		return fail(fn, nil, nil, "entry block is not in the block list")
	}

	slots := make(map[*Slot]bool, len(fn.Slots))
	slotIDs := make(map[int]bool, len(fn.Slots))
	for _, slot := range fn.Slots {
		if slot == nil {
			return fail(fn, nil, nil, "nil slot")
		}
		if slots[slot] {
			return fail(fn, nil, nil, "slot listed twice")
		}
		if slotIDs[slot.ID] {
			return fail(fn, nil, nil, "%s", fmt.Sprintf("duplicate slot id %d", slot.ID))
		}
		slots[slot] = true
		slotIDs[slot.ID] = true
	}
	for _, param := range fn.Params {
		if param == nil || !slots[param] {
			return fail(fn, nil, nil, "parameter slot is not declared")
		}
		if param.Param == NoParam {
			return fail(fn, nil, nil, "%s", fmt.Sprintf("parameter slot %s has no parameter kind", slotName(param)))
		}
		if !param.Hidden && param.Kind != LocalSlot && param.Kind != CellSlot {
			return fail(fn, nil, nil, "%s", fmt.Sprintf("parameter slot %s has invalid kind", slotName(param)))
		}
	}

	regions := make(map[*ExceptionRegion]bool, len(fn.Regions))
	for _, region := range fn.Regions {
		if region == nil {
			return fail(fn, nil, nil, "nil exception region")
		}
		if regions[region] {
			return fail(fn, nil, nil, "exception region listed twice")
		}
		if region.Handler == nil || !blocks[region.Handler] {
			return fail(fn, nil, nil, "exception region handler is not a function block")
		}
		regions[region] = true
	}

	values := make(map[*Value]*Instruction)
	valueIDs := make(map[int]*Value)
	for _, block := range fn.Blocks {
		if len(block.Instructions) == 0 {
			return fail(fn, block, nil, "empty block")
		}
		for _, region := range block.ExceptionRegions {
			if region == nil || !regions[region] {
				return fail(fn, block, nil, "block refers to an undeclared exception region")
			}
		}
		for i, instr := range block.Instructions {
			if instr == nil {
				return fail(fn, block, nil, "nil instruction")
			}
			if i != len(block.Instructions)-1 && instr.Op.IsTerminator() {
				return fail(fn, block, instr, "terminator is not the last instruction")
			}
			for _, result := range instr.Results {
				if result == nil {
					return fail(fn, block, instr, "nil result value")
				}
				if existing, ok := values[result]; ok && existing != instr {
					return fail(fn, block, instr, "value defined by multiple instructions")
				}
				if existing, ok := valueIDs[result.ID]; ok && existing != result {
					return fail(fn, block, instr, "duplicate value id")
				}
				if result.Def != nil && result.Def != instr {
					return fail(fn, block, instr, "result has the wrong defining instruction")
				}
				values[result] = instr
				valueIDs[result.ID] = result
			}
		}
		last := block.Instructions[len(block.Instructions)-1]
		if !last.Op.IsTerminator() {
			return fail(fn, block, last, "block does not end with a terminator")
		}
	}

	for _, block := range fn.Blocks {
		for _, instr := range block.Instructions {
			if err := verifyInstruction(fn, program, functions, blocks, slots, values, regions, block, instr); err != nil {
				return err
			}
		}
	}

	if err := verifyCFGAndDominance(fn, blocks, values); err != nil {
		return err
	}
	return nil
}

func fail(fn *Function, block *Block, instr *Instruction, format string, args ...any) error {
	return &VerifyError{
		Function:    fn,
		Block:       block,
		Instruction: instr,
		Message:     fmt.Sprintf(format, args...),
	}
}
