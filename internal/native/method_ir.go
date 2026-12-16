package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/stdlib"
)

// Built-in method calls on lists, dicts, sets and strings.
//
// Built-in methods are not first-class values in the native backend. At emit
// time LOAD_ATTR selects the built-in path from the method name and CALL emits a
// call to a method-specific helper with the receiver as the first argument. A
// built-in method value used anywhere other than directly as a callee (stored,
// printed, passed as an argument) is rejected, so the placeholder can never leak
// into a value.
//
// A class body may define a name that is also a built-in method name (for
// example `add` or `count`). For those names the receiver is inspected at run
// time: instances and types use the object attribute protocol, so the class's
// function binds as a method, while built-in containers keep the helper path.
// Methods defined by classes are ordinary function values and are first-class
// bound methods; see bound_method_ir.go.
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

// valueUse counts how a value is consumed. A built-in method value is only
// valid when every use is the callee operand of a CALL; a name that a class
// body defines can also be resolved to a bound method (see loadAttr).
type valueUse struct {
	callee int
	other  int
}

// methodSpec describes one recognised method name.
type methodSpec struct {
	name      string
	min       int
	max       int
	list      bool
	str       bool
	bytes     bool
	bytearray bool
	dict      bool
	set       bool
	file      bool
	generator bool
}

// methodSpecList is the fixed emission order for every method helper and
// dispatcher. Iterating this slice, never a map, keeps generated IR
// deterministic.
var methodSpecList = []methodSpec{
	{name: "append", min: 1, max: 1, list: true, bytearray: true},
	{name: "extend", min: 1, max: 1, list: true, bytearray: true},
	{name: "insert", min: 2, max: 2, list: true, bytearray: true},
	{name: "pop", min: 0, max: 2, list: true, dict: true, bytearray: true},
	{name: "remove", min: 1, max: 1, list: true, set: true, bytearray: true},
	{name: "index", min: 1, max: 1, list: true, bytes: true, bytearray: true},
	{name: "count", min: 1, max: 1, list: true, str: true, bytes: true, bytearray: true},
	{name: "reverse", min: 0, max: 0, list: true, bytearray: true},
	{name: "sort", min: 0, max: 0, list: true},
	{name: "clear", min: 0, max: 0, list: true, dict: true, set: true, bytearray: true},
	{name: "copy", min: 0, max: 0, list: true, dict: true, set: true, bytearray: true},
	{name: "upper", min: 0, max: 0, str: true, bytes: true, bytearray: true},
	{name: "lower", min: 0, max: 0, str: true, bytes: true, bytearray: true},
	{name: "strip", min: 0, max: 0, str: true, bytes: true, bytearray: true},
	{name: "split", min: 0, max: 1, str: true, bytes: true, bytearray: true},
	{name: "join", min: 1, max: 1, str: true, bytes: true, bytearray: true},
	{name: "startswith", min: 1, max: 1, str: true, bytes: true, bytearray: true},
	{name: "endswith", min: 1, max: 1, str: true, bytes: true, bytearray: true},
	{name: "replace", min: 2, max: 2, str: true, bytes: true, bytearray: true},
	{name: "find", min: 1, max: 1, str: true, bytes: true, bytearray: true},
	{name: "decode", min: 0, max: 2, bytes: true, bytearray: true},
	{name: "encode", min: 0, max: 2, str: true},
	{name: "hex", min: 0, max: 0, bytes: true, bytearray: true},
	{name: "get", min: 1, max: 2, dict: true},
	{name: "keys", min: 0, max: 0, dict: true},
	{name: "values", min: 0, max: 0, dict: true},
	{name: "items", min: 0, max: 0, dict: true},
	{name: "update", min: 1, max: 1, dict: true},
	{name: "add", min: 1, max: 1, set: true},
	{name: "discard", min: 1, max: 1, set: true},
	{name: "send", min: 1, max: 1, generator: true},
	{name: "throw", min: 1, max: 3, generator: true},
	{name: "close", min: 0, max: 0, generator: true, file: true},
	{name: "read", min: 0, max: 1, file: true},
	{name: "readline", min: 0, max: 0, file: true},
	{name: "readlines", min: 0, max: 0, file: true},
	{name: "write", min: 1, max: 1, file: true},
	{name: "writelines", min: 1, max: 1, file: true},
	{name: "flush", min: 0, max: 0, file: true},
	{name: "seek", min: 1, max: 2, file: true},
	{name: "tell", min: 0, max: 0, file: true},
	{name: "truncate", min: 0, max: 1, file: true},
	{name: "__enter__", min: 0, max: 0, file: true},
	{name: "__exit__", min: 3, max: 3, file: true},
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
// diagnostics, except for names that a class body defines: those may be
// user-defined methods and are resolved at run time.
func (e *emitter) loadAttr(instr *ir.Instruction) error {
	if len(instr.Args) != 1 || instr.Args[0] == nil {
		return fmt.Errorf("native: LOAD_ATTR needs a receiver")
	}
	if len(instr.Results) != 1 || instr.Results[0] == nil {
		return fmt.Errorf("native: LOAD_ATTR has no result")
	}
	name := instr.Name
	// A super proxy answers every attribute through the object protocol, even
	// when the name is also a built-in method name such as append or add.
	if e.superValues[instr.Args[0].ID] {
		return e.loadObjectAttr(instr)
	}
	if moduleName, isModule := e.moduleValues[instr.Args[0].ID]; isModule {
		if e.modules[moduleName] == nil {
			if mod, ok := stdlib.Lookup(moduleName); ok {
				return e.loadStdlibAttr(mod, instr)
			}
		}
		// Local module and package attributes always come from the module
		// dictionary, even when the name is also a recognised built-in method.
		return e.loadObjectAttr(instr)
	}
	if !nativeMethod(name) {
		return e.loadObjectAttr(instr)
	}
	result := instr.Results[0]
	if use := e.uses[result.ID]; use == nil || use.callee == 0 || use.other > 0 {
		if !e.classAttrs[name] {
			return fmt.Errorf("native: method %q as a value is not supported; call it directly", name)
		}
		receiver, err := e.value(instr.Args[0])
		if err != nil {
			return err
		}
		key := e.taggedString(name)
		message := e.str(fmt.Sprintf(
			"TypeError: built-in method '%s' as a value is not supported; call it directly", name))
		e.assign(instr, fmt.Sprintf("call i64 @scute_method_value(i64 %s, i64 %s, ptr %s)",
			receiver, key, message))
		return nil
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
	if cacheableAttrName(instr.Name) && !e.superValues[instr.Args[0].ID] {
		e.emitCachedAttrLoad(instr, receiver, key)
		return nil
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_attr_get(i64 %s, i64 %s)", receiver, key))
	return nil
}

// methodCall emits a call whose callee was recorded by loadAttr. When no class
// body defines the method name, the callee can only be a built-in method, so the
// call keeps the original positional-only path and its compile-time diagnostics.
// When a class body does define the name, the receiver decides at run time: user
// objects use attribute lookup and the full indirect-call binder, while
// built-in containers keep the built-in helper.
func (e *emitter) methodCall(instr *ir.Instruction, binding methodBinding) error {
	spec, ok := methodSpecByName[binding.name]
	if !ok {
		return fmt.Errorf("native: method %q is not supported yet", binding.name)
	}
	if spec.generator {
		return e.generatorMethodCall(instr, binding, spec)
	}
	if !e.classAttrs[binding.name] {
		return e.builtinMethodCall(instr, binding, spec)
	}
	return e.dispatchedMethodCall(instr, binding, spec)
}

// builtinMethodCall emits a call to a built-in method helper. All arguments must
// be positional; keyword and star arguments are refused explicitly.
func (e *emitter) builtinMethodCall(instr *ir.Instruction, binding methodBinding, spec methodSpec) error {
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
		if i < len(args) {
			args[i] = value
		}
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_method_%s(i64 %s, i64 %s, i64 %s, i64 %d)",
		spec.name, binding.receiver, args[0], args[1], count))
	return nil
}

// generatorMethodCall lowers send/throw/close. When a class body defines the
// same name, the receiver decides at run time: generators use the generator
// helpers, every other object goes through the ordinary attribute protocol.
// Without such a class the call is statically a generator method.
func (e *emitter) generatorMethodCall(instr *ir.Instruction, binding methodBinding, spec methodSpec) error {
	// The receiver decides at run time. A generator uses the control helpers;
	// every other object keeps the ordinary attribute protocol, so a class that
	// defines send/throw/close still binds its own method and a plain value
	// reports a normal missing-attribute failure.
	return e.dispatchedGeneratorMethodCall(instr, binding, spec)
}

func (e *emitter) dispatchedGeneratorMethodCall(instr *ir.Instruction, binding methodBinding, spec methodSpec) error {
	argv, argc, err := e.positionalArgs(instr.Call)
	if err != nil {
		return err
	}
	kwdict, err := e.keywordArgs(instr.Call)
	if err != nil {
		return err
	}
	key := e.taggedString(binding.name)
	hasKeyword := false
	for _, arg := range instr.Call {
		if arg.Kind == ir.KeywordArg || arg.Kind == ir.DoubleStarArg {
			hasKeyword = true
			break
		}
	}
	tag := e.temp()
	e.line("  %s = and i64 %s, 7", tag, binding.receiver)
	isObject := e.temp()
	e.line("  %s = icmp eq i64 %s, 0", isObject, tag)
	kindCheck := e.label("genmethod_kind")
	user := e.label("genmethod_user")
	generator := e.label("genmethod_generator")
	done := e.label("genmethod_done")
	e.line("  br i1 %s, label %%%s, label %%%s", isObject, kindCheck, user)
	e.line("%s:", kindCheck)
	resolved := e.temp()
	e.line("  %s = call i64 @scute_resolve_boxed(i64 %s)", resolved, binding.receiver)
	address := e.temp()
	e.line("  %s = and i64 %s, -8", address, resolved)
	pointer := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", pointer, address)
	kind := e.temp()
	e.line("  %s = load i64, ptr %s", kind, pointer)
	isGenerator := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", isGenerator, kind, containerKindGenerator)
	isFile := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", isFile, kind, containerKindFile)
	fileLabel := e.label("genmethod_file")
	checkGen := e.label("genmethod_checkgen")
	e.line("  br i1 %s, label %%%s, label %%%s", isFile, fileLabel, checkGen)
	e.line("%s:", fileLabel)
	fileResult := e.temp()
	e.line("  %s = call i64 @scute_m_file_close(i64 %s, i64 3, i64 3, i64 0)",
		fileResult, binding.receiver)
	e.line("  br label %%%s", done)
	e.line("%s:", checkGen)
	e.line("  br i1 %s, label %%%s, label %%%s", isGenerator, generator, user)

	e.line("%s:", user)
	bound, userResultBlock := e.loadCachedAttrValue(binding.receiver, key)
	userResult := e.temp()
	e.line("  %s = call i64 @scute_call_value(i64 %s, i32 %s, ptr %s, i64 %s)",
		userResult, bound, argc, argv, kwdict)
	e.line("  br label %%%s", done)

	e.line("%s:", generator)
	if hasKeyword {
		message := e.str(fmt.Sprintf("TypeError: %s() takes no keyword arguments", spec.name))
		e.line("  call void @scute_rt_error(ptr %s)", message)
		e.line("  unreachable")
	}
	count := e.temp()
	e.line("  %s = sext i32 %s to i64", count, argc)
	tooFew := e.temp()
	e.line("  %s = icmp slt i64 %s, %d", tooFew, count, spec.min)
	tooMany := e.temp()
	e.line("  %s = icmp sgt i64 %s, %d", tooMany, count, spec.max)
	bad := e.temp()
	e.line("  %s = or i1 %s, %s", bad, tooFew, tooMany)
	badArity := e.label("genmethod_arity")
	arityOK := e.label("genmethod_arity_ok")
	e.line("  br i1 %s, label %%%s, label %%%s", bad, badArity, arityOK)
	e.line("%s:", badArity)
	message := e.str(fmt.Sprintf("TypeError: %s() takes %d to %d arguments", spec.name, spec.min, spec.max))
	e.line("  call void @scute_rt_error(ptr %s)", message)
	e.line("  unreachable")
	e.line("%s:", arityOK)
	arg0 := e.temp()
	e.line("  %s = call i64 @scute_method_arg(ptr %s, i32 %s, i32 0)", arg0, argv, argc)
	builtinResult := e.temp()
	switch spec.name {
	case "send":
		e.line("  %s = call i64 @scute_generator_send(i64 %s, i64 %s)", builtinResult, binding.receiver, arg0)
	case "close":
		e.line("  %s = call i64 @scute_generator_close(i64 %s)", builtinResult, binding.receiver)
	case "throw":
		e.line("  %s = call i64 @scute_generator_throw(i64 %s, i32 %s, ptr %s)",
			builtinResult, binding.receiver, argc, argv)
	default:
		return fmt.Errorf("native: generator method %q is not supported yet", spec.name)
	}
	e.line("  br label %%%s", done)
	e.line("%s:", done)
	e.assign(instr, fmt.Sprintf("phi i64 [ %s, %%%s ], [ %s, %%%s ], [ %s, %%%s ]",
		userResult, userResultBlock, builtinResult, arityOK, fileResult, fileLabel))
	return nil
}

// dispatchedMethodCall emits a method call whose name is also defined by a
// class body. The receiver is inspected at run time: instances and types use
// the object attribute protocol (so a class-defined method binds), while
// built-in containers fall through to the built-in helper. Arguments use the
// indirect-call paths, so keyword, *args and **kwargs forms reach user-defined
// methods; a built-in receiver rejects keyword arguments at run time.
func (e *emitter) dispatchedMethodCall(instr *ir.Instruction, binding methodBinding, spec methodSpec) error {
	argv, argc, err := e.positionalArgs(instr.Call)
	if err != nil {
		return err
	}
	kwdict, err := e.keywordArgs(instr.Call)
	if err != nil {
		return err
	}
	key := e.taggedString(binding.name)
	hasKeyword := false
	for _, arg := range instr.Call {
		if arg.Kind == ir.KeywordArg || arg.Kind == ir.DoubleStarArg {
			hasKeyword = true
			break
		}
	}

	tag := e.temp()
	e.line("  %s = and i64 %s, 7", tag, binding.receiver)
	isObject := e.temp()
	e.line("  %s = icmp eq i64 %s, 0", isObject, tag)
	kindCheck := e.label("method_kind")
	builtin := e.label("method_builtin")
	user := e.label("method_user")
	done := e.label("method_done")
	e.line("  br i1 %s, label %%%s, label %%%s", isObject, kindCheck, builtin)
	e.line("%s:", kindCheck)
	resolved := e.temp()
	e.line("  %s = call i64 @scute_resolve_boxed(i64 %s)", resolved, binding.receiver)
	address := e.temp()
	e.line("  %s = and i64 %s, -8", address, resolved)
	pointer := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", pointer, address)
	kind := e.temp()
	e.line("  %s = load i64, ptr %s", kind, pointer)
	isType := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", isType, kind, containerKindType)
	isInstance := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", isInstance, kind, containerKindInstance)
	isUser := e.temp()
	e.line("  %s = or i1 %s, %s", isUser, isType, isInstance)
	e.line("  br i1 %s, label %%%s, label %%%s", isUser, user, builtin)

	e.line("%s:", user)
	bound, userResultBlock := e.loadCachedAttrValue(binding.receiver, key)
	var userResult string
	if len(instr.Results) > 0 && instr.Results[0] != nil {
		userResult = e.temp()
	}
	call := fmt.Sprintf("call i64 @scute_call_value(i64 %s, i32 %s, ptr %s, i64 %s)",
		bound, argc, argv, kwdict)
	if userResult == "" {
		e.line("  %s", call)
	} else {
		e.line("  %s = %s", userResult, call)
	}
	e.line("  br label %%%s", done)

	e.line("%s:", builtin)
	message := e.str(fmt.Sprintf("TypeError: method '%s' is not supported for this type", spec.name))
	builtinTail := builtin
	var builtinResult string
	if hasKeyword {
		e.line("  call void @scute_rt_error(ptr %s)", message)
		e.line("  unreachable")
	} else {
		a0 := e.temp()
		e.line("  %s = call i64 @scute_method_arg(ptr %s, i32 %s, i32 0)",
			a0, argv, argc)
		a1 := e.temp()
		e.line("  %s = call i64 @scute_method_arg(ptr %s, i32 %s, i32 1)",
			a1, argv, argc)
		argc64 := e.temp()
		e.line("  %s = sext i32 %s to i64", argc64, argc)
		tooFew := e.temp()
		e.line("  %s = icmp slt i64 %s, %d", tooFew, argc64, spec.min)
		tooMany := e.temp()
		e.line("  %s = icmp sgt i64 %s, %d", tooMany, argc64, spec.max)
		badArity := e.temp()
		e.line("  %s = or i1 %s, %s", badArity, tooFew, tooMany)
		arityBad := e.label("method_arity_bad")
		arityOK := e.label("method_arity_ok")
		e.line("  br i1 %s, label %%%s, label %%%s", badArity, arityBad, arityOK)
		e.line("%s:", arityBad)
		e.line("  call void @scute_rt_error(ptr %s)", message)
		e.line("  unreachable")
		e.line("%s:", arityOK)
		builtinTail = arityOK
		if len(instr.Results) > 0 && instr.Results[0] != nil {
			builtinResult = e.temp()
		}
		call := fmt.Sprintf("call i64 @scute_method_%s(i64 %s, i64 %s, i64 %s, i64 %s)",
			spec.name, binding.receiver, a0, a1, argc64)
		if builtinResult == "" {
			e.line("  %s", call)
		} else {
			e.line("  %s = %s", builtinResult, call)
		}
		e.line("  br label %%%s", done)
	}

	e.line("%s:", done)
	switch {
	case userResult == "":
		e.assign(instr, "i64 0")
	case builtinResult == "":
		// The built-in arm is unreachable (keyword arguments are rejected), so
		// the user value dominates every path that reaches the merge point.
		e.assign(instr, fmt.Sprintf("add i64 0, %s", userResult))
	default:
		e.assign(instr, fmt.Sprintf("phi i64 [ %s, %%%s ], [ %s, %%%s ]",
			userResult, userResultBlock, builtinResult, builtinTail))
	}
	return nil
}

// emitMethodSupport emits every method helper in a fixed order. Each distinct
// family has its own helper; a dispatcher picks the family from the receiver's
// runtime tag (and boxed kind for dicts and sets).
func (e *emitter) emitMethodSupport() {
	e.emitListMethodSupport()
	e.emitStrMethodSupport()
	e.emitBytesMethodSupport()
	e.emitDictMethodSupport()
	e.emitSetMethodSupport()
	for _, spec := range methodSpecList {
		if spec.generator {
			continue
		}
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
	hasObject := spec.dict || spec.set || spec.bytes || spec.bytearray || spec.file
	if spec.list {
		next := "check_str"
		switch {
		case spec.str:
			next = "check_str"
		case hasObject:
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
		if hasObject {
			next = "check_obj"
		}
		e.line("check_str:")
		e.line("  %%is_str = icmp eq i64 %%tag, 4")
		e.line("  br i1 %%is_str, label %%do_str, label %%%s", next)
	}
	if hasObject {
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
		type objectCheck struct {
			name   string
			kind   int
			target string
		}
		var checks []objectCheck
		if spec.dict {
			checks = append(checks, objectCheck{"dict", containerKindDict, "do_dict"})
		}
		if spec.set {
			checks = append(checks, objectCheck{"set", containerKindSet, "do_set"})
		}
		if spec.bytes {
			checks = append(checks, objectCheck{"bytes", containerKindBytes, "do_bytes"})
		}
		if spec.bytearray {
			checks = append(checks, objectCheck{"bytearray", containerKindByteArray, "do_bytes"})
		}
		if spec.file {
			checks = append(checks, objectCheck{"file", containerKindFile, "do_file"})
		}
		for index, check := range checks {
			if index > 0 {
				e.line("check_%s:", check.name)
			}
			e.line("  %%is_%s = icmp eq i64 %%kind, %d", check.name, check.kind)
			next := "bad"
			if index+1 < len(checks) {
				next = "check_" + checks[index+1].name
			}
			e.line("  br i1 %%is_%s, label %%%s, label %%%s", check.name, check.target, next)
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
	if spec.bytes || spec.bytearray {
		e.line("do_bytes:")
		e.line("  %%bytes_result = call i64 @scute_m_bytes_%s(i64 %%resolved, i64 %%a0, i64 %%a1, i64 %%argc)", spec.name)
		e.line("  ret i64 %%bytes_result")
	}
	if spec.file {
		e.line("do_file:")
		e.line("  %%file_result = call i64 @scute_m_file_%s(i64 %%resolved, i64 %%a0, i64 %%a1, i64 %%argc)", spec.name)
		e.line("  ret i64 %%file_result")
	}
	e.line("}")
	e.line("")
}
