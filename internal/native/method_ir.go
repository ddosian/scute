package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// Built-in method calls on lists, dicts, sets and strings.
//
// Methods are not first-class values in the native backend. LOAD_ATTR records
// the receiver and the method name, assigns the same placeholder it always did,
// and CALL recognises the metadata and emits a call to a method-specific
// helper with the receiver as the first argument. A method value used anywhere
// other than directly as a callee (stored, printed, passed as an argument) is
// rejected at emit time, so the placeholder can never leak into a value.
//
// Every method helper has the uniform signature
//
//	scute_method_<name>(i64 %recv, i64 %a0, i64 %a1, i64 %argc)
//
// where absent optional arguments are None (tag 3). That keeps the dispatcher
// independent of the receiver's runtime type, which is what allows shared
// names such as pop, remove, count, index, clear and copy to resolve their
// family at run time. Argument counts are checked at compile time against the
// union of every family's signature; a family that accepts fewer arguments
// raises an explicit runtime TypeError for the extra ones.

// methodBinding records the statically bound receiver of a method value.
type methodBinding struct {
	receiver string
	name     string
}

// valueUse counts how a value is consumed. A method value is only valid when
// every use is the callee operand of a CALL.
type valueUse struct {
	callee int
	other  int
}

// methodSpec describes one recognised method name.
type methodSpec struct {
	name string
	min  int
	max  int
	list bool
	str  bool
	dict bool
	set  bool
}

// methodSpecList is the fixed emission order for every method helper and
// dispatcher. Iterating this slice, never a map, keeps generated IR
// deterministic.
var methodSpecList = []methodSpec{
	{name: "append", min: 1, max: 1, list: true},
	{name: "extend", min: 1, max: 1, list: true},
	{name: "insert", min: 2, max: 2, list: true},
	{name: "pop", min: 0, max: 2, list: true, dict: true},
	{name: "remove", min: 1, max: 1, list: true, set: true},
	{name: "index", min: 1, max: 1, list: true},
	{name: "count", min: 1, max: 1, list: true, str: true},
	{name: "reverse", min: 0, max: 0, list: true},
	{name: "sort", min: 0, max: 0, list: true},
	{name: "clear", min: 0, max: 0, list: true, dict: true, set: true},
	{name: "copy", min: 0, max: 0, list: true, dict: true, set: true},
	{name: "upper", min: 0, max: 0, str: true},
	{name: "lower", min: 0, max: 0, str: true},
	{name: "strip", min: 0, max: 0, str: true},
	{name: "split", min: 0, max: 1, str: true},
	{name: "join", min: 1, max: 1, str: true},
	{name: "startswith", min: 1, max: 1, str: true},
	{name: "endswith", min: 1, max: 1, str: true},
	{name: "replace", min: 2, max: 2, str: true},
	{name: "find", min: 1, max: 1, str: true},
	{name: "get", min: 1, max: 2, dict: true},
	{name: "keys", min: 0, max: 0, dict: true},
	{name: "values", min: 0, max: 0, dict: true},
	{name: "items", min: 0, max: 0, dict: true},
	{name: "update", min: 1, max: 1, dict: true},
	{name: "add", min: 1, max: 1, set: true},
	{name: "discard", min: 1, max: 1, set: true},
}

// methodSpecByName indexes methodSpecList for lookup during emission.
var methodSpecByName = func() map[string]methodSpec {
	specs := make(map[string]methodSpec, len(methodSpecList))
	for _, spec := range methodSpecList {
		specs[spec.name] = spec
	}
	return specs
}()

// nativeMethod reports whether name is a statically bound built-in method.
func nativeMethod(name string) bool {
	_, ok := methodSpecByName[name]
	return ok
}

// scanUses records how every SSA value is consumed. Method binding only needs
// the distinction between "callee operand of a CALL" and "anything else", so a
// method value that escapes a direct call is rejected before any IR is emitted.
func (e *emitter) scanUses() {
	markOther := func(value *ir.Value) {
		if value == nil {
			return
		}
		use := e.uses[value.ID]
		if use == nil {
			use = &valueUse{}
			e.uses[value.ID] = use
		}
		use.other++
	}
	for _, fn := range e.program.Functions {
		for _, block := range fn.Blocks {
			for _, instr := range block.Instructions {
				for index, arg := range instr.Args {
					if arg == nil {
						continue
					}
					use := e.uses[arg.ID]
					if use == nil {
						use = &valueUse{}
						e.uses[arg.ID] = use
					}
					if instr.Op == ir.OpCall && index == 0 {
						use.callee++
					} else {
						use.other++
					}
				}
				for _, arg := range instr.Call {
					markOther(arg.Value)
				}
				for _, item := range instr.Items {
					markOther(item.Value)
				}
				for _, entry := range instr.Map {
					markOther(entry.Key)
					markOther(entry.Value)
				}
				for _, value := range instr.Defaults {
					markOther(value)
				}
				for _, value := range instr.KwDefaults {
					markOther(value)
				}
				for _, value := range instr.Annotations {
					markOther(value)
				}
			}
		}
	}
}

// loadAttr binds a recognised method name to its receiver. Unsupported
// attribute names and method values that escape a direct call are explicit
// diagnostics.
func (e *emitter) loadAttr(instr *ir.Instruction) error {
	if len(instr.Args) != 1 || instr.Args[0] == nil {
		return fmt.Errorf("native: LOAD_ATTR needs a receiver")
	}
	if len(instr.Results) != 1 || instr.Results[0] == nil {
		return fmt.Errorf("native: LOAD_ATTR has no result")
	}
	name := instr.Name
	if !nativeMethod(name) {
		return e.loadObjectAttr(instr)
	}
	result := instr.Results[0]
	if use := e.uses[result.ID]; use == nil || use.callee == 0 || use.other > 0 {
		return fmt.Errorf("native: method %q as a value is not supported; call it directly", name)
	}
	receiver, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	e.methods[result.ID] = methodBinding{receiver: receiver, name: name}
	e.assign(instr, "i64 0")
	return nil
}

// loadObjectAttr lowers an attribute read that is not one of the recognised
// built-in methods. The runtime helper dispatches on the receiver kind, so the
// same instruction works for user-defined classes and instances and reports an
// explicit AttributeError for values that do not support attributes.
func (e *emitter) loadObjectAttr(instr *ir.Instruction) error {
	receiver, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	key := e.taggedString(instr.Name)
	e.assign(instr, fmt.Sprintf("call i64 @scute_attr_get(i64 %s, i64 %s)", receiver, key))
	return nil
}

// methodCall emits a statically bound method call. All arguments must be
// positional; keyword and star arguments are refused explicitly.
func (e *emitter) methodCall(instr *ir.Instruction, binding methodBinding) error {
	spec, ok := methodSpecByName[binding.name]
	if !ok {
		return fmt.Errorf("native: method %q is not supported yet", binding.name)
	}
	if err := e.checkPositional(binding.name, instr); err != nil {
		return err
	}
	count := len(instr.Call)
	if count < spec.min || count > spec.max {
		return fmt.Errorf("native: %s() with %d arguments is not supported yet", binding.name, count)
	}
	args := [2]string{fmt.Sprintf("%d", tagNone), fmt.Sprintf("%d", tagNone)}
	for i, arg := range instr.Call {
		if arg.Value == nil {
			return fmt.Errorf("native: %s() has an argument without a value", binding.name)
		}
		value, err := e.value(arg.Value)
		if err != nil {
			return err
		}
		args[i] = value
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_method_%s(i64 %s, i64 %s, i64 %s, i64 %d)",
		spec.name, binding.receiver, args[0], args[1], count))
	return nil
}

// emitMethodSupport emits every method helper in a fixed order. Each distinct
// family has its own helper; a dispatcher picks the family from the receiver's
// runtime tag (and boxed kind for dicts and sets).
func (e *emitter) emitMethodSupport() {
	e.emitListMethodSupport()
	e.emitStrMethodSupport()
	e.emitDictMethodSupport()
	e.emitSetMethodSupport()
	for _, spec := range methodSpecList {
		e.emitMethodDispatcher(spec)
	}
}

// emitMethodDispatcher emits scute_method_<name>. It dispatches on the
// receiver tag and, for boxed objects, on the kind word, and reports an
// explicit error for any other receiver type.
func (e *emitter) emitMethodDispatcher(spec methodSpec) {
	message := e.str(fmt.Sprintf("TypeError: method '%s' is not supported for this type", spec.name))
	e.line("define internal i64 @scute_method_%s(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {", spec.name)
	e.line("entry:")
	e.line("  %%tag = and i64 %%recv, 7")
	if spec.list {
		next := "check_str"
		switch {
		case spec.str:
			next = "check_str"
		case spec.dict || spec.set:
			next = "check_obj"
		default:
			next = "bad"
		}
		e.line("  br label %%check_list")
		e.line("check_list:")
		e.line("  %%is_list = icmp eq i64 %%tag, 6")
		e.line("  br i1 %%is_list, label %%do_list, label %%%s", next)
	}
	if spec.str {
		if !spec.list {
			e.line("  br label %%check_str")
		}
		next := "bad"
		if spec.dict || spec.set {
			next = "check_obj"
		}
		e.line("check_str:")
		e.line("  %%is_str = icmp eq i64 %%tag, 4")
		e.line("  br i1 %%is_str, label %%do_str, label %%%s", next)
	}
	if spec.dict || spec.set {
		if !spec.list && !spec.str {
			e.line("  br label %%check_obj")
		}
		e.line("check_obj:")
		e.line("  %%is_obj = icmp eq i64 %%tag, 0")
		e.line("  br i1 %%is_obj, label %%object, label %%bad")
		e.line("object:")
		e.line("  %%resolved = call i64 @scute_resolve_boxed(i64 %%recv)")
		e.line("  %%oaddr = and i64 %%resolved, -8")
		e.line("  %%optr = inttoptr i64 %%oaddr to ptr")
		e.line("  %%kind = load i64, ptr %%optr")
		if spec.dict {
			next := "bad"
			if spec.set {
				next = "check_set"
			}
			e.line("  %%is_dict = icmp eq i64 %%kind, %d", containerKindDict)
			e.line("  br i1 %%is_dict, label %%do_dict, label %%%s", next)
		}
		if spec.set {
			if spec.dict {
				e.line("check_set:")
			}
			e.line("  %%is_set = icmp eq i64 %%kind, %d", containerKindSet)
			e.line("  br i1 %%is_set, label %%do_set, label %%bad")
		}
	}
	e.line("bad:")
	e.line("  call void @scute_rt_error(ptr %s)", message)
	e.line("  unreachable")
	if spec.list {
		e.line("do_list:")
		e.line("  %%list_result = call i64 @scute_m_list_%s(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc)", spec.name)
		e.line("  ret i64 %%list_result")
	}
	if spec.str {
		e.line("do_str:")
		e.line("  %%str_result = call i64 @scute_m_str_%s(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc)", spec.name)
		e.line("  ret i64 %%str_result")
	}
	if spec.dict {
		e.line("do_dict:")
		e.line("  %%dict_result = call i64 @scute_m_dict_%s(i64 %%resolved, i64 %%a0, i64 %%a1, i64 %%argc)", spec.name)
		e.line("  ret i64 %%dict_result")
	}
	if spec.set {
		e.line("do_set:")
		e.line("  %%set_result = call i64 @scute_m_set_%s(i64 %%resolved, i64 %%a0, i64 %%a1, i64 %%argc)", spec.name)
		e.line("  ret i64 %%set_result")
	}
	e.line("}")
	e.line("")
}
