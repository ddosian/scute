package native

import (
	"fmt"
	"strconv"

	"github.com/ddosian/scute/internal/ir"
)

// Parameter binding for direct calls.
//
// The native calling convention is
//
//	define i64 @scute_fn_N(i32 %argc, ptr %argv)
//
// with the argv slots laid out as
//
//	[fixed positional parameters][vararg extras][keyword-only parameters][kwargs dict]
//
// argc is the total number of slots. A callee without *args, keyword-only
// parameters and **kwargs therefore sees exactly the positional layout it saw
// before keyword support landed.
//
// Defaults are evaluated where the function object is created and stored in
// one global slot per (IR function, parameter index). Call sites load missing
// defaults from those slots, so a mutable default keeps its object identity
// across calls. A function defined again at run time overwrites the slots; the
// globals are per IR function, so two independent def statements have separate
// slots, while repeated execution of the same def statement updates one slot
// and calls always observe the latest definition. Deeply re-entrant
// redefinition (a function redefined while an earlier call is still using its
// defaults) is therefore not modelled.

// functionDefaults records, per IR function, which parameters carry defaults.
// It is collected while scanning MAKE_FUNCTION instructions because defaults
// live on the definition instruction rather than on the function unit.
type functionDefaults struct {
	positional  int    // trailing positional parameters with defaults
	keywordOnly []bool // parallel to the function's keyword-only parameters
}

func (e *emitter) recordDefaults(instr *ir.Instruction) {
	info := e.defaults[instr.Func]
	if info == nil {
		info = &functionDefaults{}
		e.defaults[instr.Func] = info
	}
	if n := len(instr.Defaults); n > info.positional {
		info.positional = n
	}
	if n := len(instr.KwDefaults); n > len(info.keywordOnly) {
		info.keywordOnly = append(info.keywordOnly, make([]bool, n-len(info.keywordOnly))...)
	}
	for i, value := range instr.KwDefaults {
		if value != nil {
			info.keywordOnly[i] = true
		}
	}
}

// paramLayout groups an IR function's parameters by calling-convention role.
type paramLayout struct {
	positional     []*ir.Slot
	positionalOnly int
	varArg         *ir.Slot
	keywordOnly    []*ir.Slot
	kwArg          *ir.Slot
}

func (l paramLayout) varArgFlag() int {
	if l.varArg != nil {
		return 1
	}
	return 0
}

func (l paramLayout) kwArgFlag() int {
	if l.kwArg != nil {
		return 1
	}
	return 0
}

// layoutOf validates the parameter order and splits it into binding groups.
func (e *emitter) layoutOf(fn *ir.Function) (paramLayout, error) {
	var layout paramLayout
	index := 0
	seenPositional := false
	for index < len(fn.Params) {
		param := fn.Params[index]
		switch param.Param {
		case ir.PositionalOnlyParam:
			if seenPositional {
				return layout, fmt.Errorf("native: positional-only parameter %q follows a positional parameter", param.Name)
			}
			layout.positionalOnly++
		case ir.PositionalParam:
			seenPositional = true
		default:
			goto rest
		}
		layout.positional = append(layout.positional, param)
		index++
	}
rest:
	if index < len(fn.Params) && fn.Params[index].Param == ir.VarArgParam {
		layout.varArg = fn.Params[index]
		index++
	}
	for index < len(fn.Params) && fn.Params[index].Param == ir.KeywordOnlyParam {
		layout.keywordOnly = append(layout.keywordOnly, fn.Params[index])
		index++
	}
	if index < len(fn.Params) && fn.Params[index].Param == ir.KwArgParam {
		layout.kwArg = fn.Params[index]
		index++
	}
	if index != len(fn.Params) {
		return layout, fmt.Errorf("native: unsupported parameter order in %q", fn.Name)
	}
	return layout, nil
}

// bindParameters emits the prologue that unpacks argv into the parameter slots.
func (e *emitter) bindParameters(fn *ir.Function) error {
	layout, err := e.layoutOf(fn)
	if err != nil {
		return err
	}
	argc := ""
	needArgc := func() string {
		if argc == "" {
			argc = e.temp()
			e.line("  %s = sext i32 %%argc to i64", argc)
		}
		return argc
	}
	for index, param := range layout.positional {
		_, ok := slotIndex(fn, param)
		if !ok {
			return fmt.Errorf("native: parameter %q has no slot", param.Name)
		}
		address := e.temp()
		e.line("  %s = getelementptr i64, ptr %%argv, i32 %d", address, index)
		value := e.temp()
		e.line("  %s = load i64, ptr %s", value, address)
		if err := e.storeSlotValue(fn, param, value); err != nil {
			return err
		}
	}
	if layout.varArg != nil {
		_, ok := slotIndex(fn, layout.varArg)
		if !ok {
			return fmt.Errorf("native: parameter %q has no slot", layout.varArg.Name)
		}
		fixed := len(layout.positional) + len(layout.keywordOnly) + layout.kwArgFlag()
		count := e.temp()
		e.line("  %s = sub i64 %s, %d", count, needArgc(), fixed)
		tuple := e.temp()
		e.line("  %s = call i64 @scute_tuple_new(i64 %s)", tuple, count)
		loop := e.label("vargs")
		body := e.label("vargbody")
		done := e.label("vargdone")
		next := e.temp()
		e.line("  br label %%%s", loop)
		e.line("%s:", loop)
		indexValue := e.temp()
		e.line("  %s = phi i64 [ 0, %%entry ], [ %s, %%%s ]", indexValue, next, body)
		finished := e.temp()
		e.line("  %s = icmp sge i64 %s, %s", finished, indexValue, count)
		e.line("  br i1 %s, label %%%s, label %%%s", finished, done, body)
		e.line("%s:", body)
		sourceIndex := e.temp()
		e.line("  %s = add i64 %d, %s", sourceIndex, len(layout.positional), indexValue)
		sourceAddress := e.temp()
		e.line("  %s = getelementptr i64, ptr %%argv, i64 %s", sourceAddress, sourceIndex)
		sourceValue := e.temp()
		e.line("  %s = load i64, ptr %s", sourceValue, sourceAddress)
		e.line("  call void @scute_tuple_init(i64 %s, i64 %s, i64 %s)", tuple, indexValue, sourceValue)
		e.line("  %s = add i64 %s, 1", next, indexValue)
		e.line("  br label %%%s", loop)
		e.line("%s:", done)
		if err := e.storeSlotValue(fn, layout.varArg, tuple); err != nil {
			return err
		}
	}
	if len(layout.keywordOnly) > 0 {
		base := e.temp()
		e.line("  %s = sub i64 %s, %d", base, needArgc(), len(layout.keywordOnly)+layout.kwArgFlag())
		for index, param := range layout.keywordOnly {
			_, ok := slotIndex(fn, param)
			if !ok {
				return fmt.Errorf("native: parameter %q has no slot", param.Name)
			}
			at := e.temp()
			e.line("  %s = add i64 %s, %d", at, base, index)
			address := e.temp()
			e.line("  %s = getelementptr i64, ptr %%argv, i64 %s", address, at)
			value := e.temp()
			e.line("  %s = load i64, ptr %s", value, address)
			if err := e.storeSlotValue(fn, param, value); err != nil {
				return err
			}
		}
	}
	if layout.kwArg != nil {
		_, ok := slotIndex(fn, layout.kwArg)
		if !ok {
			return fmt.Errorf("native: parameter %q has no slot", layout.kwArg.Name)
		}
		at := e.temp()
		e.line("  %s = sub i64 %s, 1", at, needArgc())
		address := e.temp()
		e.line("  %s = getelementptr i64, ptr %%argv, i64 %s", address, at)
		value := e.temp()
		e.line("  %s = load i64, ptr %s", value, address)
		if err := e.storeSlotValue(fn, layout.kwArg, value); err != nil {
			return err
		}
	}
	return nil
}

// storeFunctionDefaults saves the defaults evaluated at definition time into
// their per-function globals.
func (e *emitter) storeFunctionDefaults(instr *ir.Instruction) error {
	fn := instr.Func
	layout, err := e.layoutOf(fn)
	if err != nil {
		return err
	}
	positional := len(layout.positional)
	if len(instr.Defaults) > positional {
		return fmt.Errorf("native: %q has more positional defaults than parameters", fn.Name)
	}
	start := positional - len(instr.Defaults)
	for index, value := range instr.Defaults {
		if value == nil {
			return fmt.Errorf("native: %q has a nil positional default", fn.Name)
		}
		expression, err := e.value(value)
		if err != nil {
			return err
		}
		e.line("  store i64 %s, ptr %s", expression, e.defaultGlobal(fn, start+index))
	}
	if len(instr.KwDefaults) > len(layout.keywordOnly) {
		return fmt.Errorf("native: %q has more keyword defaults than keyword-only parameters", fn.Name)
	}
	keywordStart := positional + layout.varArgFlag()
	for index, value := range instr.KwDefaults {
		if value == nil {
			continue
		}
		expression, err := e.value(value)
		if err != nil {
			return err
		}
		e.line("  store i64 %s, ptr %s", expression, e.defaultGlobal(fn, keywordStart+index))
	}
	return nil
}

// defaultGlobal names the global slot holding one parameter's default. The
// slot is keyed by the IR function index and the parameter's index in
// fn.Params so definition and call sites agree without extra metadata.
func (e *emitter) defaultGlobal(fn *ir.Function, param int) string {
	name := ".__default." + strconv.Itoa(e.functionIndex(fn)) + "." + strconv.Itoa(param)
	return e.global(name)
}

type callSlotKind uint8

const (
	callSlotValue callSlotKind = iota
	callSlotDefault
	callSlotDict
)

type callKeyword struct {
	name  string
	value *ir.Value
}

type callSlotPlan struct {
	kind     callSlotKind
	value    *ir.Value
	param    int
	keywords []callKeyword
}

// directCall lowers a statically resolved function call, building argv in the
// callee's parameter layout.
func (e *emitter) directCall(instr *ir.Instruction, fn *ir.Function) error {
	layout, err := e.layoutOf(fn)
	if err != nil {
		return err
	}
	plans, failure, err := e.planCall(fn, layout, instr.Call)
	if err != nil {
		return err
	}
	if failure != "" {
		e.emitCallFailure(failure)
		e.assign(instr, "i64 0")
		return nil
	}
	closure, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	if len(plans) == 0 {
		e.assign(instr, fmt.Sprintf("call i64 @scute_fn_%d(i32 0, ptr null, i64 %s)", e.functionIndex(fn), closure))
		return nil
	}
	array := e.temp()
	e.line("  %s = alloca i64, i32 %d", array, len(plans))
	for index, plan := range plans {
		value := ""
		switch plan.kind {
		case callSlotValue:
			value, err = e.value(plan.value)
			if err != nil {
				return err
			}
		case callSlotDefault:
			value = e.temp()
			e.line("  %s = load i64, ptr %s", value, e.defaultGlobal(fn, plan.param))
		case callSlotDict:
			value, err = e.keywordDict(plan.keywords)
			if err != nil {
				return err
			}
		}
		slot := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i32 %d", slot, array, index)
		e.line("  store i64 %s, ptr %s", value, slot)
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_fn_%d(i32 %d, ptr %s, i64 %s)", e.functionIndex(fn), len(plans), array, closure))
	return nil
}

// planCall matches the call's arguments against the callee's parameters. It
// returns a runtime TypeError message instead of an error when the call is
// statically known to be invalid but must still compile and fail at run time.
func (e *emitter) planCall(fn *ir.Function, layout paramLayout, args []ir.CallArg) ([]callSlotPlan, string, error) {
	positional := len(layout.positional)
	keywordOnly := len(layout.keywordOnly)
	info := e.defaults[fn]
	defaulted := 0
	var keywordDefaulted []bool
	if info != nil {
		defaulted = info.positional
		keywordDefaulted = info.keywordOnly
	}
	if defaulted > positional {
		defaulted = positional
	}
	defaultStart := positional - defaulted

	posValues := make([]*ir.Value, positional)
	posSupplied := make([]bool, positional)
	kwValues := make([]*ir.Value, keywordOnly)
	kwSupplied := make([]bool, keywordOnly)
	var extras []*ir.Value
	var keywords []callKeyword
	failure := ""

	recordFailure := func(message string) {
		if failure == "" {
			failure = message
		}
	}

	posCount := 0
	for _, arg := range args {
		switch arg.Kind {
		case ir.StarArg, ir.DoubleStarArg:
			return nil, "", fmt.Errorf("native: star-expanded call arguments are not supported yet")
		case ir.PositionalArg:
			if posCount < positional {
				posValues[posCount] = arg.Value
				posSupplied[posCount] = true
			} else if layout.varArg != nil {
				extras = append(extras, arg.Value)
			} else {
				word := "arguments"
				if positional == 1 {
					word = "argument"
				}
				recordFailure(fmt.Sprintf("TypeError: %s() takes %d positional %s but %d were given",
					functionLabel(fn), positional, word, posCount+1))
			}
			posCount++
		case ir.KeywordArg:
			name := arg.Name
			if index := slotIndexByName(layout.positional, name); index >= 0 {
				if index < layout.positionalOnly {
					if layout.kwArg != nil {
						keywords = append(keywords, callKeyword{name: name, value: arg.Value})
					} else {
						recordFailure(fmt.Sprintf("TypeError: %s() got some positional-only arguments passed as keyword arguments: '%s'",
							functionLabel(fn), name))
					}
					continue
				}
				if posSupplied[index] {
					recordFailure(fmt.Sprintf("TypeError: %s() got multiple values for argument '%s'",
						functionLabel(fn), name))
					continue
				}
				posValues[index] = arg.Value
				posSupplied[index] = true
				continue
			}
			if index := slotIndexByName(layout.keywordOnly, name); index >= 0 {
				if kwSupplied[index] {
					recordFailure(fmt.Sprintf("TypeError: %s() got multiple values for argument '%s'",
						functionLabel(fn), name))
					continue
				}
				kwValues[index] = arg.Value
				kwSupplied[index] = true
				continue
			}
			if layout.kwArg != nil {
				keywords = append(keywords, callKeyword{name: name, value: arg.Value})
				continue
			}
			recordFailure(fmt.Sprintf("TypeError: %s() got an unexpected keyword argument '%s'",
				functionLabel(fn), name))
		}
	}
	if failure != "" {
		return nil, failure, nil
	}

	for index := 0; index < positional; index++ {
		if posSupplied[index] {
			continue
		}
		if index < defaultStart {
			recordFailure(fmt.Sprintf("TypeError: %s() missing 1 required positional argument: '%s'",
				functionLabel(fn), layout.positional[index].Name))
			continue
		}
	}
	for index := 0; index < keywordOnly; index++ {
		if kwSupplied[index] {
			continue
		}
		if index >= len(keywordDefaulted) || !keywordDefaulted[index] {
			recordFailure(fmt.Sprintf("TypeError: %s() missing 1 required keyword-only argument: '%s'",
				functionLabel(fn), layout.keywordOnly[index].Name))
		}
	}
	if failure != "" {
		return nil, failure, nil
	}

	plans := make([]callSlotPlan, 0, positional+len(extras)+keywordOnly+layout.kwArgFlag())
	for index := 0; index < positional; index++ {
		if posSupplied[index] {
			plans = append(plans, callSlotPlan{kind: callSlotValue, value: posValues[index]})
			continue
		}
		plans = append(plans, callSlotPlan{kind: callSlotDefault, param: index})
	}
	for _, value := range extras {
		plans = append(plans, callSlotPlan{kind: callSlotValue, value: value})
	}
	keywordStart := positional + layout.varArgFlag()
	for index := 0; index < keywordOnly; index++ {
		if kwSupplied[index] {
			plans = append(plans, callSlotPlan{kind: callSlotValue, value: kwValues[index]})
			continue
		}
		plans = append(plans, callSlotPlan{kind: callSlotDefault, param: keywordStart + index})
	}
	if layout.kwArg != nil {
		plans = append(plans, callSlotPlan{kind: callSlotDict, keywords: keywords})
	}
	return plans, "", nil
}

// keywordDict builds the **kwargs mapping for a call. It is always created,
// even when empty, because the callee always binds a dict.
func (e *emitter) keywordDict(keywords []callKeyword) (string, error) {
	current := e.temp()
	e.line("  %s = call i64 @scute_dict_new(i64 %d)", current, len(keywords))
	for _, keyword := range keywords {
		pointer := e.temp()
		e.line("  %s = ptrtoint ptr %s to i64", pointer, e.str(keyword.name))
		key := e.temp()
		e.line("  %s = or i64 %s, %d", key, pointer, tagStr)
		value, err := e.value(keyword.value)
		if err != nil {
			return "", err
		}
		next := e.temp()
		e.line("  %s = call i64 @scute_dict_put(i64 %s, i64 %s, i64 %s)", next, current, key, value)
		current = next
	}
	return current, nil
}

// emitCallFailure records a binding TypeError on the cooperative channel and
// rejoins the normal path, where the post-CALL pending check unwinds to the
// caller's handler or function boundary.
func (e *emitter) emitCallFailure(message string) {
	errorLabel := e.label("callerr")
	okLabel := e.label("callok")
	e.line("  br i1 false, label %%%s, label %%%s", okLabel, errorLabel)
	e.line("%s:", errorLabel)
	e.line("  call void @scute_raise(ptr %s)", e.str(message))
	e.line("  br label %%%s", okLabel)
	e.line("%s:", okLabel)
}

func (e *emitter) label(prefix string) string {
	name := prefix + strconv.Itoa(e.nextLabel)
	e.nextLabel++
	return name
}

func slotIndexByName(slots []*ir.Slot, name string) int {
	for index, slot := range slots {
		if slot.Name == name {
			return index
		}
	}
	return -1
}

func functionLabel(fn *ir.Function) string {
	if fn.Qualname != "" {
		return fn.Qualname
	}
	if fn.Name != "" {
		return fn.Name
	}
	return "<function>"
}
