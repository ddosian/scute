package native

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

// This file wires container and iteration IR operations to the emitted
// container helpers. All runtime semantics live in the helper IR; the methods
// here only evaluate operands in order and call the right helper.

// prepareAppendCells finds every LIST_APPEND, SET_ADD and MAP_SET accumulator
// in fn and gives it a dedicated stack cell. The accumulator is a private
// container owned by a comprehension unit, so growing it through the cell keeps
// the SSA value authoritative even when the container object is reallocated.
func (e *emitter) prepareAppendCells(fn *ir.Function) {
	e.appendCells = make(map[int]string)
	for _, block := range fn.Blocks {
		for _, instr := range block.Instructions {
			switch instr.Op {
			case ir.OpListAppend, ir.OpSetAdd, ir.OpMapSet:
			default:
				continue
			}
			if len(instr.Args) == 0 || instr.Args[0] == nil {
				continue
			}
			id := instr.Args[0].ID
			if _, ok := e.appendCells[id]; ok {
				continue
			}
			name := fmt.Sprintf("%%acccell%d", id)
			e.appendCells[id] = name
			e.line("  %s = alloca i64", name)
			e.line("  store i64 %d, ptr %s", tagNone, name)
		}
	}
}

func (e *emitter) buildList(instr *ir.Instruction) error {
	count := len(instr.Items)
	if err := e.checkItems(instr); err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_list_new(i64 %d)", count))
	if len(instr.Results) == 0 || instr.Results[0] == nil {
		return fmt.Errorf("native: BUILD_LIST has no result")
	}
	list := fmt.Sprintf("%%v%d", instr.Results[0].ID)
	for i, item := range instr.Items {
		value, err := e.value(item.Value)
		if err != nil {
			return err
		}
		e.line("  call void @scute_list_init(i64 %s, i64 %d, i64 %s)", list, i, value)
	}
	if cell, ok := e.appendCells[instr.Results[0].ID]; ok {
		e.line("  store i64 %s, ptr %s", list, cell)
	}
	return nil
}

func (e *emitter) buildTuple(instr *ir.Instruction) error {
	count := len(instr.Items)
	if err := e.checkItems(instr); err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_tuple_new(i64 %d)", count))
	if len(instr.Results) == 0 || instr.Results[0] == nil {
		return fmt.Errorf("native: BUILD_TUPLE has no result")
	}
	tuple := fmt.Sprintf("%%v%d", instr.Results[0].ID)
	for i, item := range instr.Items {
		value, err := e.value(item.Value)
		if err != nil {
			return err
		}
		e.line("  call void @scute_tuple_init(i64 %s, i64 %d, i64 %s)", tuple, i, value)
	}
	return nil
}

// buildSet lowers a set display or a set-comprehension accumulator. Items are
// inserted in source order; duplicates collapse, so the display capacity is
// only an upper bound. The accumulator cell, when present, receives the final
// live pointer.
func (e *emitter) buildSet(instr *ir.Instruction) error {
	if err := e.checkItems(instr); err != nil {
		return err
	}
	if len(instr.Results) == 0 || instr.Results[0] == nil {
		return fmt.Errorf("native: BUILD_SET has no result")
	}
	current := e.temp()
	e.line("  %s = call i64 @scute_set_new(i64 %d)", current, len(instr.Items))
	for _, item := range instr.Items {
		value, err := e.value(item.Value)
		if err != nil {
			return err
		}
		next := e.temp()
		e.line("  %s = call i64 @scute_set_put(i64 %s, i64 %s)", next, current, value)
		current = next
	}
	e.assign(instr, "i64 "+current)
	if cell, ok := e.appendCells[instr.Results[0].ID]; ok {
		e.line("  store i64 %%v%d, ptr %s", instr.Results[0].ID, cell)
	}
	return nil
}

// buildMap lowers a dict display or a dict-comprehension accumulator. Entries
// are inserted in source order; a duplicate key keeps its first position and
// original key value while the value is replaced. Marker unpacking (`**`) has
// no representation in the native subset and is refused by name.
func (e *emitter) buildMap(instr *ir.Instruction) error {
	for _, entry := range instr.Map {
		if entry.Unpack {
			return fmt.Errorf("native: dictionary unpacking in displays is not supported yet")
		}
		if entry.Key == nil || entry.Value == nil {
			return fmt.Errorf("native: BUILD_MAP entry has no key or value")
		}
	}
	if len(instr.Results) == 0 || instr.Results[0] == nil {
		return fmt.Errorf("native: BUILD_MAP has no result")
	}
	current := e.temp()
	e.line("  %s = call i64 @scute_dict_new(i64 %d)", current, len(instr.Map))
	for _, entry := range instr.Map {
		key, err := e.value(entry.Key)
		if err != nil {
			return err
		}
		value, err := e.value(entry.Value)
		if err != nil {
			return err
		}
		next := e.temp()
		e.line("  %s = call i64 @scute_dict_put(i64 %s, i64 %s, i64 %s)", next, current, key, value)
		current = next
	}
	e.assign(instr, "i64 "+current)
	if cell, ok := e.appendCells[instr.Results[0].ID]; ok {
		e.line("  store i64 %%v%d, ptr %s", instr.Results[0].ID, cell)
	}
	return nil
}

func (e *emitter) checkItems(instr *ir.Instruction) error {
	for _, item := range instr.Items {
		if item.Starred {
			return fmt.Errorf("native: starred displays (%s) are not supported yet", instr.Op)
		}
		if item.Value == nil {
			return fmt.Errorf("native: %s item has no value", instr.Op)
		}
	}
	return nil
}

func (e *emitter) listAppend(instr *ir.Instruction) error {
	if len(instr.Args) != 2 || instr.Args[0] == nil || instr.Args[1] == nil {
		return fmt.Errorf("native: LIST_APPEND needs an accumulator and a value")
	}
	acc := instr.Args[0]
	if acc.Def == nil || acc.Def.Op != ir.OpBuildList {
		// Growing a list requires updating the accumulator binding. The
		// compiler only appends to the private comprehension accumulator, so
		// anything else is refused instead of silently dropping new elements.
		return fmt.Errorf("native: LIST_APPEND on an aliased list is not supported yet")
	}
	cell, ok := e.appendCells[acc.ID]
	if !ok {
		return fmt.Errorf("native: LIST_APPEND accumulator has no stack cell")
	}
	value, err := e.value(instr.Args[1])
	if err != nil {
		return err
	}
	e.line("  call void @scute_list_append(ptr %s, i64 %s)", cell, value)
	return nil
}

func (e *emitter) setAdd(instr *ir.Instruction) error {
	if len(instr.Args) != 2 || instr.Args[0] == nil || instr.Args[1] == nil {
		return fmt.Errorf("native: SET_ADD needs an accumulator and a value")
	}
	acc := instr.Args[0]
	if acc.Def == nil || acc.Def.Op != ir.OpBuildSet {
		return fmt.Errorf("native: SET_ADD on an aliased set is not supported yet")
	}
	cell, ok := e.appendCells[acc.ID]
	if !ok {
		return fmt.Errorf("native: SET_ADD accumulator has no stack cell")
	}
	value, err := e.value(instr.Args[1])
	if err != nil {
		return err
	}
	e.line("  call void @scute_set_add(ptr %s, i64 %s)", cell, value)
	return nil
}

func (e *emitter) mapSet(instr *ir.Instruction) error {
	if len(instr.Args) != 3 || instr.Args[0] == nil || instr.Args[1] == nil || instr.Args[2] == nil {
		return fmt.Errorf("native: MAP_SET needs an accumulator, a key and a value")
	}
	acc := instr.Args[0]
	if acc.Def == nil || acc.Def.Op != ir.OpBuildMap {
		return fmt.Errorf("native: MAP_SET on an aliased dict is not supported yet")
	}
	cell, ok := e.appendCells[acc.ID]
	if !ok {
		return fmt.Errorf("native: MAP_SET accumulator has no stack cell")
	}
	key, err := e.value(instr.Args[1])
	if err != nil {
		return err
	}
	value, err := e.value(instr.Args[2])
	if err != nil {
		return err
	}
	e.line("  call void @scute_dict_set(ptr %s, i64 %s, i64 %s)", cell, key, value)
	return nil
}

func (e *emitter) loadItem(instr *ir.Instruction) error {
	if len(instr.Args) != 2 {
		return fmt.Errorf("native: LOAD_ITEM needs a container and an index")
	}
	container, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	index, err := e.value(instr.Args[1])
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_item_get(i64 %s, i64 %s)", container, index))
	return nil
}

// buildSlice boxes a slice operation. Omitted bounds arrive as nil operands
// and are stored as None, which the slice helpers treat as "use the default".
func (e *emitter) buildSlice(instr *ir.Instruction) error {
	if len(instr.Args) != 3 {
		return fmt.Errorf("native: BUILD_SLICE needs lower, upper and step")
	}
	bounds := make([]string, 3)
	for i, arg := range instr.Args {
		if arg == nil {
			bounds[i] = fmt.Sprintf("%d", tagNone)
			continue
		}
		value, err := e.value(arg)
		if err != nil {
			return err
		}
		bounds[i] = value
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_slice_new(i64 %s, i64 %s, i64 %s)", bounds[0], bounds[1], bounds[2]))
	return nil
}

// unpack lowers UNPACK to its specialised helper. Ints holds before, after and
// the star flag; Results holds the bound values in source order.
func (e *emitter) unpack(instr *ir.Instruction) error {
	if len(instr.Args) != 1 || instr.Args[0] == nil {
		return fmt.Errorf("native: UNPACK needs one sequence")
	}
	if len(instr.Ints) != 3 {
		return fmt.Errorf("native: UNPACK needs before, after and the star flag")
	}
	before, after, star := instr.Ints[0], instr.Ints[1], instr.Ints[2]
	if before < 0 || after < 0 || (star != 0 && star != 1) {
		return fmt.Errorf("native: UNPACK has an invalid shape")
	}
	want := before + after + star
	if len(instr.Results) != want {
		return fmt.Errorf("native: UNPACK has %d results, want %d", len(instr.Results), want)
	}
	value, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	name := e.unpackShapeName(before, after, star)
	structType := unpackStruct(want)
	if want == 0 {
		e.line("  call %s @%s(i64 %s)", structType, name, value)
		return nil
	}
	packed := e.temp()
	e.line("  %s = call %s @%s(i64 %s)", packed, structType, name, value)
	for i, result := range instr.Results {
		if result == nil {
			return fmt.Errorf("native: UNPACK result %d is nil", i)
		}
		e.defineResult(result.ID, fmt.Sprintf("extractvalue %s %s, %d", structType, packed, i))
	}
	return nil
}

func (e *emitter) storeItem(instr *ir.Instruction) error {
	if len(instr.Args) != 3 {
		return fmt.Errorf("native: STORE_ITEM needs a container, index and value")
	}
	container, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	index, err := e.value(instr.Args[1])
	if err != nil {
		return err
	}
	value, err := e.value(instr.Args[2])
	if err != nil {
		return err
	}
	e.line("  call void @scute_item_set(i64 %s, i64 %s, i64 %s)", container, index, value)
	return nil
}

// deleteItem lowers DELETE_ITEM through the dispatching helper, which owns the
// list shift and dict lookup semantics.
func (e *emitter) deleteItem(instr *ir.Instruction) error {
	if len(instr.Args) != 2 || instr.Args[0] == nil || instr.Args[1] == nil {
		return fmt.Errorf("native: DELETE_ITEM needs a container and a key")
	}
	container, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	index, err := e.value(instr.Args[1])
	if err != nil {
		return err
	}
	e.line("  call void @scute_item_delete(i64 %s, i64 %s)", container, index)
	return nil
}

func (e *emitter) getIter(instr *ir.Instruction) error {
	value, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_get_iter(i64 %s)", value))
	return nil
}

func (e *emitter) iterNext(instr *ir.Instruction) error {
	iterator, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	if len(instr.Results) != 2 || instr.Results[0] == nil || instr.Results[1] == nil {
		return fmt.Errorf("native: ITER_NEXT needs two results")
	}
	pair := e.temp()
	e.line("  %s = call { i64, i64 } @scute_iter_next(i64 %s)", pair, iterator)
	e.defineResult(instr.Results[0].ID, fmt.Sprintf("extractvalue { i64, i64 } %s, 0", pair))
	done := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 1", done, pair)
	shifted := e.temp()
	e.line("  %s = shl i64 %s, 3", shifted, done)
	e.defineResult(instr.Results[1].ID, fmt.Sprintf("or i64 %s, %d", shifted, tagBool))
	return nil
}

func (e *emitter) containerTruth(instr *ir.Instruction) error {
	value, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_truth_tagged(i64 %s)", value))
	return nil
}

func (e *emitter) containerCompare(instr *ir.Instruction) error {
	left, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	right, err := e.arg(instr, 1)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_compare_value(i64 %d, i64 %s, i64 %s)", instr.Int, left, right))
	return nil
}

func (e *emitter) containerBinary(instr *ir.Instruction) error {
	left, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	right, err := e.arg(instr, 1)
	if err != nil {
		return err
	}
	if err := e.rejectConstantBigPow(instr); err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_binary_value(i64 %d, i64 %s, i64 %s)", instr.Int, left, right))
	return nil
}

// rejectConstantBigPow refuses a power whose operands are literal constants and
// whose exact result needs arbitrary precision. The native subset has no big
// integers, so this is a compile-time unsupported diagnostic instead of a
// runtime overflow after the program has already produced output.
func (e *emitter) rejectConstantBigPow(instr *ir.Instruction) error {
	if instr.Int != int(ir.BinaryPow) || len(instr.Args) != 2 {
		return nil
	}
	base, ok := intConstant(instr.Args[0])
	if !ok {
		return nil
	}
	exponent, ok := intConstant(instr.Args[1])
	if !ok || exponent.Sign() < 0 {
		return nil
	}
	magnitude := new(big.Int).Abs(base)
	if magnitude.Cmp(big.NewInt(1)) <= 0 {
		return nil
	}
	if exponent.BitLen() > 12 {
		return fmt.Errorf("native: big integers are not supported yet")
	}
	result := new(big.Int).Exp(base, exponent, nil)
	if result.Cmp(big.NewInt(containerMinIntValue)) < 0 || result.Cmp(big.NewInt(containerMaxIntValue)) > 0 {
		return fmt.Errorf("native: big integers are not supported yet")
	}
	return nil
}

// intConstant returns the exact value of a CONST integer operand.
func intConstant(value *ir.Value) (*big.Int, bool) {
	if value == nil || value.Def == nil || value.Def.Op != ir.OpConst {
		return nil, false
	}
	lit := value.Def.Literal
	if lit.Type != ir.IntType {
		return nil, false
	}
	if lit.Int != nil {
		return new(big.Int).Set(lit.Int), true
	}
	text := strings.ReplaceAll(lit.Raw, "_", "")
	if text == "" {
		return nil, false
	}
	n, ok := new(big.Int).SetString(text, 0)
	return n, ok
}

func (e *emitter) containerNot(instr *ir.Instruction) error {
	value, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	raw := e.temp()
	e.line("  %s = call i64 @scute_truth_value(i64 %s)", raw, value)
	inverted := e.temp()
	e.line("  %s = xor i64 %s, 1", inverted, raw)
	shifted := e.temp()
	e.line("  %s = shl i64 %s, 3", shifted, inverted)
	e.assign(instr, fmt.Sprintf("or i64 %s, %d", shifted, tagBool))
	return nil
}

// checkPositional rejects every argument form the container builtins cannot
// implement, so unsupported calls fail explicitly instead of dropping data.
func (e *emitter) checkPositional(name string, instr *ir.Instruction) error {
	for _, arg := range instr.Call {
		if arg.Kind != ir.PositionalArg {
			return fmt.Errorf("native: %s with non-positional arguments is not supported yet", name)
		}
		if arg.Value == nil {
			return fmt.Errorf("native: %s has an argument without a value", name)
		}
	}
	return nil
}

func (e *emitter) emitPrint(instr *ir.Instruction) error {
	if err := e.checkPositional("print", instr); err != nil {
		return err
	}
	for i, arg := range instr.Call {
		if i > 0 {
			space := e.str(" ")
			e.line("  call void @scute_rt_write_raw(ptr %s)", space)
		}
		value, err := e.value(arg.Value)
		if err != nil {
			return err
		}
		e.line("  call void @scute_print_value(i64 %s)", value)
	}
	newline := e.str("\n")
	e.line("  call void @scute_rt_write_raw(ptr %s)", newline)
	e.assign(instr, fmt.Sprintf("i64 %d", tagNone))
	return nil
}

func (e *emitter) emitLen(instr *ir.Instruction) error {
	if err := e.checkPositional("len", instr); err != nil {
		return err
	}
	if len(instr.Call) != 1 {
		return fmt.Errorf("native: len with %d arguments is not supported yet", len(instr.Call))
	}
	value, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_len_value(i64 %s)", value))
	return nil
}

// emitDict lowers the recognised dict() builtin. Only the zero-argument form
// is implemented; a positional iterable or any keyword/star argument is
// refused explicitly rather than silently ignored.
func (e *emitter) emitDict(instr *ir.Instruction) error {
	if err := e.checkPositional("dict", instr); err != nil {
		return err
	}
	if len(instr.Call) != 0 {
		return fmt.Errorf("native: dict() with arguments is not supported yet")
	}
	e.assign(instr, "call i64 @scute_dict_new(i64 0)")
	return nil
}

// emitSet lowers the recognised set() builtin: no argument creates an empty
// set, one positional argument collects an iterable. Keyword and star
// arguments are refused explicitly.
func (e *emitter) emitSet(instr *ir.Instruction) error {
	if err := e.checkPositional("set", instr); err != nil {
		return err
	}
	switch len(instr.Call) {
	case 0:
		e.assign(instr, "call i64 @scute_set_new(i64 0)")
		return nil
	case 1:
		value, err := e.value(instr.Call[0].Value)
		if err != nil {
			return err
		}
		e.assign(instr, "call i64 @scute_set_from_iterable(i64 "+value+")")
		return nil
	default:
		return fmt.Errorf("native: set() with %d arguments is not supported yet", len(instr.Call))
	}
}

func (e *emitter) emitRange(instr *ir.Instruction) error {
	if err := e.checkPositional("range", instr); err != nil {
		return err
	}
	if len(instr.Call) < 1 || len(instr.Call) > 3 {
		return fmt.Errorf("native: range with %d arguments is not supported yet", len(instr.Call))
	}
	raw := make([]string, len(instr.Call))
	for i, arg := range instr.Call {
		value, err := e.value(arg.Value)
		if err != nil {
			return err
		}
		converted := e.temp()
		e.line("  %s = call i64 @scute_range_int(i64 %s)", converted, value)
		raw[i] = converted
	}
	start := "0"
	stop := raw[0]
	step := "1"
	if len(raw) >= 2 {
		start = raw[0]
		stop = raw[1]
	}
	if len(raw) == 3 {
		step = raw[2]
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_range_new(i64 %s, i64 %s, i64 %s)", start, stop, step))
	return nil
}
