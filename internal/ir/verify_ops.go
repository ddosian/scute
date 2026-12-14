package ir

import "fmt"

func verifyInstruction(fn *Function, program *Program, functions map[*Function]bool, blocks map[*Block]bool, slots map[*Slot]bool, values map[*Value]*Instruction, regions map[*ExceptionRegion]bool, block *Block, instr *Instruction) error {
	bad := func(format string, args ...any) error {
		return fail(fn, block, instr, "%s", fmt.Sprintf(format, args...))
	}
	requireArgs := func(n int) error {
		if len(instr.Args) != n {
			return bad("expected %d operands, got %d", n, len(instr.Args))
		}
		return nil
	}
	requireResults := func(n int) error {
		if len(instr.Results) != n {
			return bad("expected %d results, got %d", n, len(instr.Results))
		}
		return nil
	}
	requireSlot := func(kind SlotKind) error {
		if instr.Slot == nil || !slots[instr.Slot] {
			return bad("slot is not declared")
		}
		if instr.Slot.Kind != kind {
			return bad("slot %s is %s, not %s", slotName(instr.Slot), instr.Slot.Kind, kind)
		}
		return nil
	}
	for _, value := range instr.Args {
		if value == nil {
			// Some instructions use a nil operand as an omitted placeholder
			// (for example BUILD_SLICE bounds). Operations that require a real
			// operand check for nil themselves before dereferencing.
			continue
		}
		if _, ok := values[value]; !ok {
			return bad("operand %s is not defined", valueName(value))
		}
	}
	for _, value := range instr.Defaults {
		if value == nil {
			return bad("nil default value")
		}
		if _, ok := values[value]; !ok {
			return bad("default operand is not defined")
		}
	}
	for _, value := range instr.KwDefaults {
		if value == nil {
			// KwDefaults is parallel to the keyword-only parameters, so a nil
			// entry is the placeholder for a parameter without a default.
			continue
		}
		if _, ok := values[value]; !ok {
			return bad("keyword default operand is not defined")
		}
	}
	for _, value := range instr.Annotations {
		if value == nil {
			continue
		}
		if _, ok := values[value]; !ok {
			return bad("annotation operand is not defined")
		}
	}
	for _, arg := range instr.Call {
		if arg.Value == nil {
			return bad("nil call argument")
		}
		if _, ok := values[arg.Value]; !ok {
			return bad("call argument is not defined")
		}
	}
	for _, item := range instr.Items {
		if item.Value == nil {
			return bad("nil display item")
		}
		if _, ok := values[item.Value]; !ok {
			return bad("display item is not defined")
		}
	}
	for _, item := range instr.Map {
		if item.Value == nil {
			return bad("nil map value")
		}
		if _, ok := values[item.Value]; !ok {
			return bad("map value is not defined")
		}
		if !item.Unpack {
			if item.Key == nil {
				return bad("map entry has no key")
			}
			if _, ok := values[item.Key]; !ok {
				return bad("map key is not defined")
			}
		}
	}
	if instr.Pattern != nil {
		if err := verifyPattern(fn, slots, values, instr.Pattern); err != nil {
			return err
		}
	}
	for i, target := range instr.Blocks {
		if target == nil || !blocks[target] {
			return bad("block target %d is not a function block", i)
		}
	}
	if instr.Func != nil {
		if !functions[instr.Func] {
			return bad("function reference is not in the program")
		}
		if instr.Func.Parent != fn {
			return bad("function reference is not a child of this function")
		}
	}
	for _, cell := range instr.Cells {
		if cell.Slot == nil || !slots[cell.Slot] {
			return bad("closure cell %q does not refer to a declared slot", cell.Name)
		}
		if cell.Slot.Kind != CellSlot && cell.Slot.Kind != FreeSlot {
			return bad("closure cell %q refers to a %s slot", cell.Name, cell.Slot.Kind)
		}
	}

	switch instr.Op {
	case OpNop:
		return nil
	case OpConst:
		if err := requireResults(1); err != nil {
			return err
		}
		if instr.Results[0].Type != instr.Literal.Type {
			return bad("constant result type %s does not match literal %s", instr.Results[0].Type, instr.Literal.Type)
		}
		if !validLiteral(instr.Literal) {
			return bad("invalid literal payload %s", literalString(instr.Literal))
		}
	case OpLoadLocal:
		if err := requireResults(1); err != nil {
			return err
		}
		if err := requireSlot(LocalSlot); err != nil {
			return err
		}
		if instr.Results[0].Type != instr.Slot.Type {
			return bad("result type does not match slot type")
		}
	case OpLoadCell:
		if err := requireResults(1); err != nil {
			return err
		}
		if err := requireSlot(CellSlot); err != nil {
			return err
		}
		if instr.Results[0].Type != instr.Slot.Type {
			return bad("result type does not match slot type")
		}
	case OpLoadFree:
		if err := requireResults(1); err != nil {
			return err
		}
		if err := requireSlot(FreeSlot); err != nil {
			return err
		}
		if instr.Results[0].Type != instr.Slot.Type {
			return bad("result type does not match slot type")
		}
	case OpStoreLocal:
		if err := requireArgs(1); err != nil {
			return err
		}
		if err := requireSlot(LocalSlot); err != nil {
			return err
		}
		if instr.Args[0] == nil {
			return bad("value operand is nil")
		}
		if !instr.Args[0].Type.AssignableTo(instr.Slot.Type) {
			return bad("value type %s is not assignable to %s", instr.Args[0].Type, instr.Slot.Type)
		}
	case OpStoreCell:
		if err := requireArgs(1); err != nil {
			return err
		}
		if err := requireSlot(CellSlot); err != nil {
			return err
		}
		if instr.Args[0] == nil {
			return bad("value operand is nil")
		}
		if !instr.Args[0].Type.AssignableTo(instr.Slot.Type) {
			return bad("value type is not assignable to cell slot")
		}
	case OpStoreFree:
		if err := requireArgs(1); err != nil {
			return err
		}
		if err := requireSlot(FreeSlot); err != nil {
			return err
		}
		if instr.Args[0] == nil {
			return bad("value operand is nil")
		}
		if !instr.Args[0].Type.AssignableTo(instr.Slot.Type) {
			return bad("value type is not assignable to free slot")
		}
	case OpDeleteLocal:
		if err := requireSlot(LocalSlot); err != nil {
			return err
		}
	case OpDeleteCell:
		if err := requireSlot(CellSlot); err != nil {
			return err
		}
	case OpDeleteFree:
		if err := requireSlot(FreeSlot); err != nil {
			return err
		}
	case OpLoadGlobal, OpLoadName:
		if err := requireResults(1); err != nil {
			return err
		}
		if instr.Name == "" {
			return bad("name is empty")
		}
	case OpStoreGlobal, OpStoreName:
		if err := requireArgs(1); err != nil {
			return err
		}
		if instr.Name == "" {
			return bad("name is empty")
		}
	case OpDeleteGlobal, OpDeleteName:
		if instr.Name == "" {
			return bad("name is empty")
		}
	case OpLoadAttr:
		if err := requireArgs(1); err != nil {
			return err
		}
		if err := requireResults(1); err != nil {
			return err
		}
		if instr.Name == "" {
			return bad("attribute name is empty")
		}
	case OpStoreAttr:
		if err := requireArgs(2); err != nil {
			return err
		}
		if instr.Name == "" {
			return bad("attribute name is empty")
		}
	case OpDeleteAttr:
		if err := requireArgs(1); err != nil {
			return err
		}
		if instr.Name == "" {
			return bad("attribute name is empty")
		}
	case OpLoadItem:
		if err := requireArgs(2); err != nil {
			return err
		}
		if err := requireResults(1); err != nil {
			return err
		}
	case OpStoreItem, OpDeleteItem:
		if instr.Op == OpStoreItem {
			if err := requireArgs(3); err != nil {
				return err
			}
		} else if err := requireArgs(2); err != nil {
			return err
		}
	case OpBuildSlice:
		if err := requireArgs(3); err != nil {
			return err
		}
		if err := requireResults(1); err != nil {
			return err
		}
	case OpBuildList, OpBuildTuple, OpBuildSet, OpBuildMap, OpBuildString:
		if err := requireResults(1); err != nil {
			return err
		}
		if instr.Op == OpBuildString && instr.Results[0].Type != StrType {
			return bad("build-string result must be Str")
		}
	case OpListAppend, OpSetAdd:
		if err := requireArgs(2); err != nil {
			return err
		}
	case OpMapSet:
		if err := requireArgs(3); err != nil {
			return err
		}
	case OpUnary:
		if err := requireArgs(1); err != nil {
			return err
		}
		if err := requireResults(1); err != nil {
			return err
		}
		if instr.Int < 0 || instr.Int > int(UnaryUSub) {
			return bad("invalid unary operator %d", instr.Int)
		}
	case OpBinary:
		if err := requireArgs(2); err != nil {
			return err
		}
		if err := requireResults(1); err != nil {
			return err
		}
		if instr.Int < 0 || instr.Int > int(BinaryFloorDiv) {
			return bad("invalid binary operator %d", instr.Int)
		}
	case OpInPlaceBinary:
		if err := requireArgs(2); err != nil {
			return err
		}
		if err := requireResults(1); err != nil {
			return err
		}
		if instr.Int < 0 || instr.Int > int(BinaryFloorDiv) {
			return bad("invalid binary operator %d", instr.Int)
		}
	case OpCompare:
		if err := requireArgs(2); err != nil {
			return err
		}
		if err := requireResults(1); err != nil {
			return err
		}
		if instr.Results[0].Type != BoolType {
			return bad("comparison result must be Bool")
		}
		if instr.Int < 0 || instr.Int > int(CompareNotIn) {
			return bad("invalid comparison operator %d", instr.Int)
		}
	case OpTruth:
		if err := requireArgs(1); err != nil {
			return err
		}
		if err := requireResults(1); err != nil {
			return err
		}
		if instr.Results[0].Type != BoolType {
			return bad("truth result must be Bool")
		}
	case OpCall:
		if err := requireArgs(1); err != nil {
			return err
		}
		if err := requireResults(1); err != nil {
			return err
		}
	case OpFormattedValue:
		if len(instr.Args) < 1 || len(instr.Args) > 2 {
			return bad("formatted value needs value and optional format spec")
		}
		if err := requireResults(1); err != nil {
			return err
		}
		if instr.Results[0].Type != StrType {
			return bad("formatted value result must be Str")
		}
	case OpMakeFunction, OpMakeTypeAlias, OpBuildClass:
		if instr.Func == nil {
			return bad("missing function reference")
		}
		if err := requireResults(1); err != nil {
			return err
		}
		if instr.Op == OpBuildClass && instr.Func.Kind != ClassBodyUnit {
			return bad("class body unit has the wrong kind")
		}
		if instr.Op == OpBuildClass && len(instr.Ints) != 0 {
			if len(instr.Ints) != len(instr.Args) {
				return bad("class base flags do not match the base list")
			}
			for _, flag := range instr.Ints {
				if flag != 0 && flag != 1 {
					return bad("class base star flag must be 0 or 1")
				}
			}
		}
		if instr.Op == OpMakeTypeAlias && instr.Func.Kind != TypeAliasUnit {
			return bad("type alias unit has the wrong kind")
		}
	case OpStoreAnnotation:
		if err := requireArgs(1); err != nil {
			return err
		}
		if instr.Name == "" {
			return bad("annotation name is empty")
		}
	case OpGetIter:
		if err := requireArgs(1); err != nil {
			return err
		}
		if err := requireResults(1); err != nil {
			return err
		}
		if instr.Async && !fn.IsAsync {
			return bad("async iteration in a non-async unit")
		}
	case OpIterNext:
		if err := requireArgs(1); err != nil {
			return err
		}
		if err := requireResults(2); err != nil {
			return err
		}
		if instr.Results[1].Type != BoolType {
			return bad("iterator done result must be Bool")
		}
		if instr.Async && !fn.IsAsync {
			return bad("async iteration in a non-async unit")
		}
	case OpUnpack:
		if err := requireArgs(1); err != nil {
			return err
		}
		if len(instr.Ints) != 3 {
			return bad("unpack needs before, after and star flags")
		}
		want := instr.Ints[0] + instr.Ints[1] + instr.Ints[2]
		if err := requireResults(want); err != nil {
			return err
		}
	case OpYield:
		if len(instr.Args) > 1 {
			return bad("yield takes at most one operand")
		}
		if err := requireResults(1); err != nil {
			return err
		}
		if !fn.IsGenerator {
			return bad("yield outside a generator unit")
		}
	case OpYieldFrom:
		if err := requireArgs(1); err != nil {
			return err
		}
		if err := requireResults(1); err != nil {
			return err
		}
		if !fn.IsGenerator {
			return bad("yield from outside a generator unit")
		}
		if fn.IsAsync {
			return bad("yield from in an async unit")
		}
	case OpAwait:
		if err := requireArgs(1); err != nil {
			return err
		}
		if err := requireResults(1); err != nil {
			return err
		}
		if !fn.IsAsync {
			return bad("await outside an async unit")
		}
	case OpImport:
		if len(instr.Imports) == 0 {
			return bad("import has no specs")
		}
		if err := requireResults(1); err != nil {
			return err
		}
	case OpImportStar:
		if instr.Name == "" && instr.Int == 0 {
			return bad("import * has no module")
		}
	case OpRaise:
		if len(instr.Args) < 1 || len(instr.Args) > 2 {
			return bad("raise needs an exception and optional cause")
		}
	case OpReraise:
		if len(instr.Args) > 1 {
			return bad("reraise takes at most one exception")
		}
	case OpCatch:
		if err := requireResults(1); err != nil {
			return err
		}
	case OpPushExcept:
		if err := requireArgs(1); err != nil {
			return err
		}
	case OpPopExcept:
		if len(instr.Args) != 0 || len(instr.Results) != 0 {
			return bad("pop-except takes no operands or results")
		}
	case OpSplitExceptionGroup:
		if err := requireArgs(3); err != nil {
			return err
		}
		if err := requireResults(2); err != nil {
			return err
		}
	case OpMergeExceptionGroup:
		if len(instr.Args) < 2 {
			return bad("merge-exception-group needs the caught exception and at least one clause result")
		}
		if err := requireResults(1); err != nil {
			return err
		}
	case OpMatchException:
		if err := requireArgs(2); err != nil {
			return err
		}
		if len(instr.Blocks) != 2 {
			return bad("match-exception needs match and no-match blocks")
		}
	case OpMatchPattern:
		if err := requireArgs(1); err != nil {
			return err
		}
		if len(instr.Blocks) != 2 {
			return bad("match-pattern needs success and failure blocks")
		}
		if instr.Pattern == nil {
			return bad("match-pattern has no pattern")
		}
	case OpWithEnter:
		if err := requireArgs(1); err != nil {
			return err
		}
		if err := requireResults(3); err != nil {
			return err
		}
		if instr.Async && !fn.IsAsync {
			return bad("async with in a non-async unit")
		}
	case OpWithExit:
		if err := requireArgs(3); err != nil {
			return err
		}
		if err := requireResults(1); err != nil {
			return err
		}
		if instr.Results[0].Type != BoolType {
			return bad("with-exit result must be Bool")
		}
		if instr.Async && !fn.IsAsync {
			return bad("async with in a non-async unit")
		}
	case OpJump:
		if len(instr.Blocks) != 1 {
			return bad("jump needs one target")
		}
	case OpBranch:
		if err := requireArgs(1); err != nil {
			return err
		}
		if len(instr.Blocks) != 2 {
			return bad("branch needs two targets")
		}
		if instr.Args[0] == nil {
			return bad("branch condition is nil")
		}
		if instr.Args[0].Type != DynType && instr.Args[0].Type != BoolType {
			return bad("branch condition must be Dyn or Bool")
		}
	case OpReturn:
		if len(instr.Args) > 1 {
			return bad("return takes at most one value")
		}
	case OpUnreachable:
	default:
		return bad("unknown opcode %d", instr.Op)
	}
	return nil
}
