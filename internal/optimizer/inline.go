package optimizer

import (
	"fmt"
	"math/big"

	"github.com/ddosian/scute/internal/ir"
)

// Selective inlining of small direct function calls.
//
// The pass deliberately accepts only callees whose observable semantics cannot
// be affected by removing their native call frame:
//
//   - the callee is a plain function or lambda, not async/generator/coroutine,
//     has no hidden parameters, no closures or cells, no exception regions and
//     no child units;
//   - every parameter is positional, has no default, and the call passes
//     exactly one positional argument per parameter with no keywords or star
//     expansion;
//   - the callee body is small and contains only non-raising instructions
//     (constants, definitely-bound local loads/stores, `is`/`is not`
//     comparisons, truth tests of statically built-in types, jumps, branches on
//     Bool values, and returns). Calls, arithmetic, attribute/item access,
//     global lookups, exceptions and displays are rejected, so an inlined body
//     can never raise and therefore can never need the callee's traceback
//     frame.
//
// Direct calls are resolved the same way the native backend resolves them: a
// call whose callee value is a MAKE_FUNCTION result, or a global load of a name
// with a single MAKE_FUNCTION global store. The callee's instructions are
// cloned with fresh block, value and slot identifiers and fresh instruction
// objects; no callee IR is mutated. Caller control flow is split at the call
// into a prepared entry, cloned callee blocks, and a continuation that receives
// every return value through a fresh local slot. Calls are inlined up to a
// bounded per-function growth budget, in deterministic function/block/
// instruction order.
const (
	maxInlineCalleeInstructions = 24
	maxInlineCalleeBlocks       = 8
	maxInlineCallerGrowth       = 256
	maxInlineCallerInstructions = 4096
)

// inlineFunctions runs the inlining pass with a fresh analysis cache.
func inlineFunctions(p *ir.Program) (int, error) {
	return inlineFunctionsWith(p, newProgramAnalysis())
}

func inlineFunctionsWith(p *ir.Program, analysis *programAnalysis) (int, error) {
	if p == nil {
		return 0, errNilProgram
	}
	targets := directCallTargets(p)
	definitionProblems := functionDefinitionProblems(p)
	changes := 0
	for _, fn := range p.Functions {
		if fn == nil {
			continue
		}
		added := 0
	scan:
		for blockIndex := 0; blockIndex < len(fn.Blocks); blockIndex++ {
			block := fn.Blocks[blockIndex]
			if block == nil {
				continue
			}
			for instrIndex := 0; instrIndex < len(block.Instructions); instrIndex++ {
				if added >= maxInlineCallerGrowth {
					break scan
				}
				call := block.Instructions[instrIndex]
				if call == nil || call.Op != ir.OpCall {
					continue
				}
				plan := planInline(fn, block, instrIndex, call, targets, definitionProblems, added)
				if plan == nil {
					continue
				}
				if err := applyInline(fn, block, instrIndex, call, plan); err != nil {
					return changes, err
				}
				changes++
				added += plan.estimate
				analysis.invalidate(fn)
				// The original suffix after the call now lives in the
				// continuation block appended to fn.Blocks, so continuing in
				// this block would only revisit the new jump.
				break
			}
		}
	}
	return changes, nil
}

// inlinePlan describes one validated call expansion.
type inlinePlan struct {
	callee          *ir.Function
	reachable       []*ir.Block
	returnCount     int
	zeroReturnCount int
	estimate        int
}

// directCallTargets mirrors the native backend's static callee resolution. It
// maps SSA values that are statically known to refer to one IR function:
// MAKE_FUNCTION results and global loads of names with a single global store of
// such a value.
func directCallTargets(p *ir.Program) map[*ir.Value]*ir.Function {
	targets := make(map[*ir.Value]*ir.Function)
	valueFunc := make(map[*ir.Value]*ir.Function)
	for _, fn := range p.Functions {
		if fn == nil {
			continue
		}
		for _, block := range fn.Blocks {
			if block == nil {
				continue
			}
			for _, instr := range block.Instructions {
				if instr == nil || instr.Op != ir.OpMakeFunction || instr.Func == nil {
					continue
				}
				for _, result := range instr.Results {
					if result != nil {
						valueFunc[result] = instr.Func
						targets[result] = instr.Func
					}
				}
			}
		}
	}

	type globalStore struct {
		count int
		fn    *ir.Function
	}
	stores := make(map[string]*globalStore)
	patternGlobals := make(map[string]bool)
	for _, fn := range p.Functions {
		if fn == nil {
			continue
		}
		module := moduleNameOf(p, fn)
		for _, block := range fn.Blocks {
			if block == nil {
				continue
			}
			for _, instr := range block.Instructions {
				if instr == nil {
					continue
				}
				if instr.Pattern != nil {
					for _, name := range patternGlobalCaptureNames(instr.Pattern) {
						patternGlobals[ir.ModuleGlobalName(module, name)] = true
					}
				}
				if instr.Op != ir.OpStoreGlobal || instr.Name == "" || len(instr.Args) != 1 || instr.Args[0] == nil {
					continue
				}
				info := stores[instr.Name]
				if info == nil {
					info = &globalStore{}
					stores[instr.Name] = info
				}
				info.count++
				if target, ok := valueFunc[instr.Args[0]]; ok {
					info.fn = target
				}
			}
		}
	}
	globalFuncs := make(map[string]*ir.Function)
	for name, info := range stores {
		if info.count == 1 && info.fn != nil && !patternGlobals[name] {
			globalFuncs[name] = info.fn
		}
	}
	for _, fn := range p.Functions {
		if fn == nil {
			continue
		}
		for _, block := range fn.Blocks {
			if block == nil {
				continue
			}
			for _, instr := range block.Instructions {
				if instr == nil || instr.Op != ir.OpLoadGlobal {
					continue
				}
				target, ok := globalFuncs[instr.Name]
				if !ok {
					continue
				}
				for _, result := range instr.Results {
					if result != nil {
						targets[result] = target
					}
				}
			}
		}
	}
	return targets
}

// moduleNameOf mirrors the native backend's module naming for global keys.
func moduleNameOf(p *ir.Program, fn *ir.Function) string {
	for fn != nil && fn.Kind != ir.ModuleUnit {
		fn = fn.Parent
	}
	if fn == nil {
		return ""
	}
	for i := range p.Modules {
		if p.Modules[i].Function == fn {
			return p.Modules[i].Name
		}
	}
	if fn == p.Module {
		return "__main__"
	}
	return ""
}

// patternGlobalCaptureNames returns every name captured into a global slot by
// a pattern.
func patternGlobalCaptureNames(pattern *ir.Pattern) []string {
	seen := make(map[string]bool)
	var names []string
	var walk func(*ir.Pattern)
	walk = func(p *ir.Pattern) {
		if p == nil {
			return
		}
		record := func(capture *ir.Capture) {
			if capture != nil && capture.Store == ir.StoreGlobal && capture.Name != "" && !seen[capture.Name] {
				seen[capture.Name] = true
				names = append(names, capture.Name)
			}
		}
		switch p.Kind {
		case ir.PatternMapping:
			for _, sub := range p.Patterns {
				walk(sub)
			}
			record(p.Rest)
		case ir.PatternStar:
			record(p.Capture)
		case ir.PatternAs:
			for _, sub := range p.Patterns {
				walk(sub)
			}
			record(p.Capture)
		case ir.PatternSequence, ir.PatternOr:
			for _, sub := range p.Patterns {
				walk(sub)
			}
		case ir.PatternClass:
			for _, sub := range p.Patterns {
				walk(sub)
			}
			for _, sub := range p.KwdPatterns {
				walk(sub)
			}
		case ir.PatternValue, ir.PatternSingleton:
		}
	}
	walk(pattern)
	return names
}

// functionDefinitionProblems records functions whose MAKE_FUNCTION definition
// carries defaults, keyword defaults or closure cells. Such callees are never
// inlined because their call sites rely on the function object's binding state.
func functionDefinitionProblems(p *ir.Program) map[*ir.Function]bool {
	problems := make(map[*ir.Function]bool)
	for _, fn := range p.Functions {
		if fn == nil {
			continue
		}
		for _, block := range fn.Blocks {
			if block == nil {
				continue
			}
			for _, instr := range block.Instructions {
				if instr == nil || instr.Op != ir.OpMakeFunction || instr.Func == nil {
					continue
				}
				if len(instr.Defaults) != 0 || len(instr.KwDefaults) != 0 || len(instr.Cells) != 0 {
					problems[instr.Func] = true
				}
			}
		}
	}
	return problems
}

// planInline checks a single call site and returns its expansion plan when the
// callee and call satisfy the conservative inlining contract.
func planInline(
	caller *ir.Function,
	block *ir.Block,
	instrIndex int,
	call *ir.Instruction,
	targets map[*ir.Value]*ir.Function,
	definitionProblems map[*ir.Function]bool,
	added int,
) *inlinePlan {
	if len(call.Args) != 1 || call.Args[0] == nil || len(call.Results) != 1 || call.Results[0] == nil {
		return nil
	}
	callee := targets[call.Args[0]]
	if callee == nil || callee == caller || definitionProblems[callee] {
		return nil
	}
	if callee.Kind != ir.FunctionUnit && callee.Kind != ir.LambdaUnit {
		return nil
	}
	if callee.IsAsync || callee.IsGenerator || callee.IsCoroutine || callee.IsAsyncGenerator {
		return nil
	}
	if len(callee.Children) != 0 || len(callee.Regions) != 0 || callee.Entry == nil || len(callee.Blocks) == 0 {
		return nil
	}

	// Slots and parameters: simple positional parameters only, no cells/free
	// variables and no hidden comprehension parameters.
	slotSet := make(map[*ir.Slot]bool, len(callee.Slots))
	for _, slot := range callee.Slots {
		if slot == nil || slot.Kind != ir.LocalSlot {
			return nil
		}
		if slotSet[slot] {
			return nil
		}
		slotSet[slot] = true
	}
	seenParams := make(map[*ir.Slot]bool, len(callee.Params))
	for _, param := range callee.Params {
		if param == nil || !slotSet[param] || seenParams[param] || param.Hidden {
			return nil
		}
		if param.Param != ir.PositionalOnlyParam && param.Param != ir.PositionalParam {
			return nil
		}
		seenParams[param] = true
	}
	for slot := range slotSet {
		if slot.Param != ir.NoParam && !seenParams[slot] {
			return nil
		}
	}
	if len(call.Call) != len(callee.Params) {
		return nil
	}
	for i, arg := range call.Call {
		if arg.Value == nil || arg.Kind != ir.PositionalArg || arg.Name != "" {
			return nil
		}
		if !arg.Value.Type.AssignableTo(callee.Params[i].Type) {
			return nil
		}
	}

	// Reachable callee blocks, in callee layout order.
	reachableSet := map[*ir.Block]bool{callee.Entry: true}
	queue := []*ir.Block{callee.Entry}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, next := range successors(current) {
			if next != nil && !reachableSet[next] {
				reachableSet[next] = true
				queue = append(queue, next)
			}
		}
	}
	var reachable []*ir.Block
	for _, calleeBlock := range callee.Blocks {
		if reachableSet[calleeBlock] {
			reachable = append(reachable, calleeBlock)
		}
	}
	if len(reachable) == 0 || len(reachable) > maxInlineCalleeBlocks {
		return nil
	}

	resultType := call.Results[0].Type
	instrCount := 0
	returnCount := 0
	zeroReturnCount := 0
	for _, calleeBlock := range reachable {
		if calleeBlock == nil || len(calleeBlock.Instructions) == 0 || len(calleeBlock.ExceptionRegions) != 0 {
			return nil
		}
		for _, instr := range calleeBlock.Instructions {
			if !inlineSafeInstruction(instr) {
				return nil
			}
			instrCount++
			if instr.Op == ir.OpReturn {
				returnCount++
				if len(instr.Args) == 0 {
					zeroReturnCount++
					if !ir.NoneType.AssignableTo(resultType) {
						return nil
					}
				} else if instr.Args[0] == nil || !instr.Args[0].Type.AssignableTo(resultType) {
					return nil
				}
			}
		}
	}
	if instrCount > maxInlineCalleeInstructions || returnCount == 0 {
		return nil
	}
	if !inlineLocalsBound(callee, reachable) {
		return nil
	}

	estimate := len(callee.Params) + instrCount + returnCount + zeroReturnCount + 3
	if estimate > maxInlineCallerGrowth-added {
		return nil
	}
	if countFunctionInstructions(caller)+estimate > maxInlineCallerInstructions {
		return nil
	}

	// Moving suffix values into a new continuation block must not break
	// dominance for exception handlers protected by the original call block.
	// Any path starting at one of those handlers bypasses the continuation,
	// including normal successors of the handler; reject uses of suffix
	// values on that bypass region.
	if len(block.ExceptionRegions) != 0 {
		suffixValues := map[*ir.Value]bool{call.Results[0]: true}
		for i := instrIndex + 1; i < len(block.Instructions); i++ {
			for _, result := range block.Instructions[i].Results {
				if result != nil {
					suffixValues[result] = true
				}
			}
		}
		bypass := make(map[*ir.Block]bool)
		var queue []*ir.Block
		push := func(target *ir.Block) {
			if target != nil && !bypass[target] {
				bypass[target] = true
				queue = append(queue, target)
			}
		}
		for _, region := range block.ExceptionRegions {
			if region != nil {
				push(region.Handler)
			}
		}
		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]
			for _, next := range successors(current) {
				push(next)
			}
			for _, region := range current.ExceptionRegions {
				if region != nil {
					push(region.Handler)
				}
			}
		}
		usedInBypass := make(map[*ir.Value]bool)
		for bypassBlock := range bypass {
			if bypassBlock == nil || bypassBlock == block {
				continue
			}
			for _, instr := range bypassBlock.Instructions {
				instructionUses(instr, usedInBypass)
			}
		}
		for value := range suffixValues {
			if usedInBypass[value] {
				return nil
			}
		}
	}

	return &inlinePlan{
		callee:          callee,
		reachable:       reachable,
		returnCount:     returnCount,
		zeroReturnCount: zeroReturnCount,
		estimate:        estimate,
	}
}

// inlineSafeInstruction reports whether instr is a non-raising instruction
// whose cloning needs no exception frame or call machinery.
func inlineSafeInstruction(instr *ir.Instruction) bool {
	if instr == nil {
		return false
	}
	if instr.Pattern != nil || instr.Func != nil || len(instr.Cells) != 0 ||
		len(instr.Slots) != 0 || len(instr.Names) != 0 || len(instr.Imports) != 0 ||
		len(instr.Call) != 0 || len(instr.Items) != 0 || len(instr.Map) != 0 ||
		len(instr.Defaults) != 0 || len(instr.KwDefaults) != 0 || len(instr.Annotations) != 0 ||
		len(instr.Ints) != 0 || instr.Async || instr.NoChain {
		return false
	}
	switch instr.Op {
	case ir.OpNop:
		return len(instr.Args) == 0 && len(instr.Results) == 0 && len(instr.Blocks) == 0 && instr.Slot == nil
	case ir.OpConst:
		return len(instr.Args) == 0 && len(instr.Results) == 1 && len(instr.Blocks) == 0 && instr.Slot == nil
	case ir.OpLoadLocal:
		return len(instr.Args) == 0 && len(instr.Results) == 1 && len(instr.Blocks) == 0 &&
			instr.Slot != nil && instr.Slot.Kind == ir.LocalSlot
	case ir.OpStoreLocal:
		return len(instr.Args) == 1 && len(instr.Results) == 0 && len(instr.Blocks) == 0 &&
			instr.Slot != nil && instr.Slot.Kind == ir.LocalSlot
	case ir.OpCompare:
		return (ir.CompareOp(instr.Int) == ir.CompareIs || ir.CompareOp(instr.Int) == ir.CompareIsNot) &&
			len(instr.Args) == 2 && len(instr.Results) == 1 && len(instr.Blocks) == 0 && instr.Slot == nil
	case ir.OpTruth:
		if len(instr.Args) != 1 || instr.Args[0] == nil || len(instr.Results) != 1 || len(instr.Blocks) != 0 || instr.Slot != nil {
			return false
		}
		switch instr.Args[0].Type {
		case ir.NoneType, ir.BoolType, ir.IntType, ir.FloatType, ir.ComplexType,
			ir.StrType, ir.BytesType, ir.TupleType, ir.EllipsisType:
			return true
		default:
			return false
		}
	case ir.OpJump:
		return len(instr.Args) == 0 && len(instr.Results) == 0 && len(instr.Blocks) == 1 && instr.Slot == nil
	case ir.OpBranch:
		return len(instr.Args) == 1 && instr.Args[0] != nil && instr.Args[0].Type == ir.BoolType &&
			len(instr.Results) == 0 && len(instr.Blocks) == 2 && instr.Slot == nil
	case ir.OpReturn:
		return len(instr.Args) <= 1 && len(instr.Results) == 0 && len(instr.Blocks) == 0 && instr.Slot == nil
	default:
		return false
	}
}

// inlineLocalsBound checks that every LOAD_LOCAL in the reachable callee body
// reads a slot definitely bound on every path from entry. Entry parameters are
// bound by the inlining wrapper; local slots start unbound.
func inlineLocalsBound(callee *ir.Function, reachable []*ir.Block) bool {
	slotIndex := make(map[*ir.Slot]int, len(callee.Slots))
	for i, slot := range callee.Slots {
		slotIndex[slot] = i
	}
	liveCount := len(callee.Slots)
	inState := make(map[*ir.Block][]bool, len(reachable))
	reachableSet := make(map[*ir.Block]bool, len(reachable))
	for _, block := range reachable {
		reachableSet[block] = true
		state := make([]bool, liveCount)
		if block == callee.Entry {
			for _, param := range callee.Params {
				if i, ok := slotIndex[param]; ok {
					state[i] = true
				}
			}
		} else {
			for i := range state {
				state[i] = true
			}
		}
		inState[block] = state
	}
	predecessors := make(map[*ir.Block][]*ir.Block, len(reachable))
	for _, block := range reachable {
		for _, next := range successors(block) {
			if next != nil && reachableSet[next] {
				predecessors[next] = append(predecessors[next], block)
			}
		}
	}
	maxIterations := (len(reachable)+1)*(liveCount+2) + 1
	for iteration := 0; iteration <= maxIterations; iteration++ {
		changed := false
		for _, block := range reachable {
			if block == callee.Entry {
				continue
			}
			preds := predecessors[block]
			if len(preds) == 0 {
				continue
			}
			next := make([]bool, liveCount)
			for i := range next {
				next[i] = true
			}
			for _, pred := range preds {
				out := applyInlineBindingTransfer(pred, inState[pred], slotIndex)
				for i := range next {
					next[i] = next[i] && out[i]
				}
			}
			if !sameSlotSet(inState[block], next) {
				inState[block] = next
				changed = true
			}
		}
		if !changed {
			for _, block := range reachable {
				state := append([]bool(nil), inState[block]...)
				for _, instr := range block.Instructions {
					switch instr.Op {
					case ir.OpLoadLocal:
						i, ok := slotIndex[instr.Slot]
						if !ok || !state[i] {
							return false
						}
					case ir.OpStoreLocal:
						if i, ok := slotIndex[instr.Slot]; ok {
							state[i] = true
						}
					}
				}
			}
			return true
		}
	}
	return false
}

// applyInlineBindingTransfer returns the definite-binding state after block,
// given its incoming state.
func applyInlineBindingTransfer(block *ir.Block, in []bool, slotIndex map[*ir.Slot]int) []bool {
	out := append([]bool(nil), in...)
	for _, instr := range block.Instructions {
		if instr.Op == ir.OpStoreLocal {
			if i, ok := slotIndex[instr.Slot]; ok {
				out[i] = true
			}
		}
	}
	return out
}

func countFunctionInstructions(fn *ir.Function) int {
	count := 0
	for _, block := range fn.Blocks {
		if block != nil {
			count += len(block.Instructions)
		}
	}
	return count
}

// applyInline rewrites the call at block.Instructions[instrIndex] into the
// cloned callee CFG.
func applyInline(fn *ir.Function, block *ir.Block, instrIndex int, call *ir.Instruction, plan *inlinePlan) error {
	callee := plan.callee
	nextValue, nextBlock, nextSlot := nextInlineIDs(fn)

	slotMap := make(map[*ir.Slot]*ir.Slot, len(callee.Slots))
	for _, oldSlot := range callee.Slots {
		cloned := new(ir.Slot)
		*cloned = *oldSlot
		cloned.ID = nextSlot
		cloned.Kind = ir.LocalSlot
		cloned.Param = ir.NoParam
		cloned.Hidden = false
		nextSlot++
		fn.Slots = append(fn.Slots, cloned)
		slotMap[oldSlot] = cloned
	}
	retSlot := &ir.Slot{
		ID:   nextSlot,
		Name: ".inline.ret",
		Kind: ir.LocalSlot,
		Type: call.Results[0].Type,
		Span: call.Span,
	}
	nextSlot++
	fn.Slots = append(fn.Slots, retSlot)

	valueMap := make(map[*ir.Value]*ir.Value)
	for _, calleeBlock := range plan.reachable {
		for _, instr := range calleeBlock.Instructions {
			for _, result := range instr.Results {
				if result == nil {
					return fmt.Errorf("optimizer: inline %s: nil callee result", callee.Qualname)
				}
				valueMap[result] = &ir.Value{ID: nextValue, Type: result.Type}
				nextValue++
			}
		}
	}

	regions := append([]*ir.ExceptionRegion(nil), block.ExceptionRegions...)
	wrapper := &ir.Block{
		ID:               nextBlock,
		Name:             "inline.entry",
		Function:         fn,
		ExceptionRegions: append([]*ir.ExceptionRegion(nil), regions...),
		Span:             call.Span,
	}
	nextBlock++
	blockMap := make(map[*ir.Block]*ir.Block, len(plan.reachable))
	clonedBlocks := make([]*ir.Block, 0, len(plan.reachable))
	for _, oldBlock := range plan.reachable {
		cloned := &ir.Block{
			ID:               nextBlock,
			Name:             oldBlock.Name,
			Function:         fn,
			ExceptionRegions: append([]*ir.ExceptionRegion(nil), regions...),
			Span:             oldBlock.Span,
		}
		nextBlock++
		blockMap[oldBlock] = cloned
		clonedBlocks = append(clonedBlocks, cloned)
	}
	continuation := &ir.Block{
		ID:               nextBlock,
		Name:             "inline.continue",
		Function:         fn,
		ExceptionRegions: append([]*ir.ExceptionRegion(nil), regions...),
		Span:             block.Span,
	}
	nextBlock++

	for i, param := range callee.Params {
		wrapper.Instructions = append(wrapper.Instructions, &ir.Instruction{
			Op:   ir.OpStoreLocal,
			Span: call.Span,
			Slot: slotMap[param],
			Args: []*ir.Value{call.Call[i].Value},
		})
	}
	entryTarget, ok := blockMap[callee.Entry]
	if !ok {
		return fmt.Errorf("optimizer: inline %s: entry block missing", callee.Qualname)
	}
	wrapper.Instructions = append(wrapper.Instructions, &ir.Instruction{
		Op:     ir.OpJump,
		Span:   call.Span,
		Blocks: []*ir.Block{entryTarget},
	})

	for _, oldBlock := range plan.reachable {
		clonedBlock := blockMap[oldBlock]
		for _, oldInstr := range oldBlock.Instructions {
			if oldInstr.Op == ir.OpReturn {
				var retValue *ir.Value
				if len(oldInstr.Args) == 1 {
					mapped, ok := valueMap[oldInstr.Args[0]]
					if !ok {
						return fmt.Errorf("optimizer: inline %s: return operand not mapped", callee.Qualname)
					}
					retValue = mapped
				} else {
					noneInstr := &ir.Instruction{
						Op:      ir.OpConst,
						Span:    oldInstr.Span,
						Literal: ir.Literal{Type: ir.NoneType},
					}
					noneValue := &ir.Value{ID: nextValue, Type: ir.NoneType, Def: noneInstr}
					nextValue++
					noneInstr.Results = []*ir.Value{noneValue}
					clonedBlock.Instructions = append(clonedBlock.Instructions, noneInstr)
					retValue = noneValue
				}
				clonedBlock.Instructions = append(clonedBlock.Instructions,
					&ir.Instruction{
						Op:   ir.OpStoreLocal,
						Span: oldInstr.Span,
						Slot: retSlot,
						Args: []*ir.Value{retValue},
					},
					&ir.Instruction{
						Op:     ir.OpJump,
						Span:   oldInstr.Span,
						Blocks: []*ir.Block{continuation},
					},
				)
				continue
			}
			cloned, err := cloneInlineInstruction(oldInstr, valueMap, blockMap, slotMap)
			if err != nil {
				return fmt.Errorf("optimizer: inline %s: %w", callee.Qualname, err)
			}
			clonedBlock.Instructions = append(clonedBlock.Instructions, cloned)
		}
	}

	loadInstr := &ir.Instruction{
		Op:   ir.OpLoadLocal,
		Span: call.Span,
		Slot: retSlot,
	}
	loadValue := &ir.Value{ID: nextValue, Type: call.Results[0].Type, Def: loadInstr}
	nextValue++
	loadInstr.Results = []*ir.Value{loadValue}
	continuation.Instructions = append(continuation.Instructions, loadInstr)
	continuation.Instructions = append(continuation.Instructions, block.Instructions[instrIndex+1:]...)

	prefix := make([]*ir.Instruction, 0, instrIndex+1)
	prefix = append(prefix, block.Instructions[:instrIndex]...)
	prefix = append(prefix, &ir.Instruction{
		Op:     ir.OpJump,
		Span:   call.Span,
		Blocks: []*ir.Block{wrapper},
	})
	block.Instructions = prefix

	fn.Blocks = append(fn.Blocks, wrapper)
	fn.Blocks = append(fn.Blocks, clonedBlocks...)
	fn.Blocks = append(fn.Blocks, continuation)

	oldResult := call.Results[0]
	replaceLocalValueUses(fn, map[*ir.Value]*ir.Value{oldResult: loadValue})
	return nil
}

func nextInlineIDs(fn *ir.Function) (nextValue, nextBlock, nextSlot int) {
	nextValue, nextBlock, nextSlot = 1, 1, 1
	for _, block := range fn.Blocks {
		if block == nil {
			continue
		}
		if block.ID >= nextBlock {
			nextBlock = block.ID + 1
		}
		for _, instr := range block.Instructions {
			if instr == nil {
				continue
			}
			for _, result := range instr.Results {
				if result != nil && result.ID >= nextValue {
					nextValue = result.ID + 1
				}
			}
		}
	}
	for _, slot := range fn.Slots {
		if slot != nil && slot.ID >= nextSlot {
			nextSlot = slot.ID + 1
		}
	}
	return nextValue, nextBlock, nextSlot
}

func cloneInlineInstruction(
	old *ir.Instruction,
	valueMap map[*ir.Value]*ir.Value,
	blockMap map[*ir.Block]*ir.Block,
	slotMap map[*ir.Slot]*ir.Slot,
) (*ir.Instruction, error) {
	cloned := &ir.Instruction{
		Op:      old.Op,
		Span:    old.Span,
		Int:     old.Int,
		Literal: cloneInlineLiteral(old.Literal),
	}
	mapValue := func(value *ir.Value) (*ir.Value, error) {
		if value == nil {
			return nil, nil
		}
		mapped, ok := valueMap[value]
		if !ok {
			return nil, fmt.Errorf("operand value v%d is not defined by the callee", value.ID)
		}
		return mapped, nil
	}
	for _, oldResult := range old.Results {
		mapped, ok := valueMap[oldResult]
		if !ok {
			return nil, fmt.Errorf("result value v%d is not mapped", oldResult.ID)
		}
		mapped.Def = cloned
		cloned.Results = append(cloned.Results, mapped)
	}
	for _, oldArg := range old.Args {
		mapped, err := mapValue(oldArg)
		if err != nil {
			return nil, err
		}
		cloned.Args = append(cloned.Args, mapped)
	}
	for _, oldTarget := range old.Blocks {
		mapped, ok := blockMap[oldTarget]
		if !ok {
			return nil, fmt.Errorf("block target b%d is not mapped", oldTarget.ID)
		}
		cloned.Blocks = append(cloned.Blocks, mapped)
	}
	if old.Slot != nil {
		mapped, ok := slotMap[old.Slot]
		if !ok {
			return nil, fmt.Errorf("slot %q is not mapped", old.Slot.Name)
		}
		cloned.Slot = mapped
	}
	return cloned, nil
}

func cloneInlineLiteral(lit ir.Literal) ir.Literal {
	out := lit
	if lit.Int != nil {
		out.Int = new(big.Int).Set(lit.Int)
	}
	if lit.Bytes != nil {
		out.Bytes = append([]byte(nil), lit.Bytes...)
	}
	return out
}
