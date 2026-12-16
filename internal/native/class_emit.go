package native

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

// Globals and class-body names.
//
// Module and function scopes use LOAD_GLOBAL/STORE_GLOBAL. Class bodies keep
// their namespace in a dictionary passed as argv[0]: STORE_NAME and
// DELETE_NAME operate on it, and LOAD_NAME falls back to the module globals
// (and then to a builtin) when the namespace does not contain the name.

func (e *emitter) loadGlobal(block *ir.Block, fn *ir.Function, instr *ir.Instruction) error {
	if target, ok := e.globalFunc[instr.Name]; ok {
		if len(instr.Results) > 0 && instr.Results[0] != nil {
			e.valueFunc[instr.Results[0].ID] = target
		}
		e.assign(instr, "i64 "+e.loadGlobalValue(block, e.global(instr.Name), instr.Name))
		return nil
	}
	if nativeBuiltin(instr.Name) && !e.builtinShadowed(fn, instr.Name) {
		if instr.Name == "super" && e.otherUse(instr) {
			return fmt.Errorf("native: super as a value is not supported; call super() directly")
		}
		if instr.Name == "open" && e.otherUse(instr) {
			return fmt.Errorf("native: open as a value is not supported; call open() directly")
		}
		if len(instr.Results) > 0 && instr.Results[0] != nil {
			e.builtin[instr.Results[0].ID] = instr.Name
		}
		switch {
		case nativeException(instr.Name):
			e.assign(instr, "i64 "+e.exceptionClassValue(instr.Name))
		case instr.Name == "NotImplemented":
			e.assign(instr, "call i64 @scute_notimplemented_value()")
		case instr.Name == "object":
			e.assign(instr, "call i64 @scute_object_type()")
		default:
			if accessor, ok := builtinTypeAccessor(instr.Name); ok {
				e.assign(instr, fmt.Sprintf("call i64 @%s()", accessor))
			} else {
				e.assign(instr, "i64 0")
			}
		}
		return nil
	}
	e.assign(instr, "i64 "+e.loadGlobalValue(block, e.global(instr.Name), instr.Name))
	return nil
}

// loadGlobalValue loads a module global and raises NameError when the slot
// holds the deleted sentinel, which is how `del name` and the implicit
// `except ... as name` cleanup leave the binding. The bound path costs one
// compare and one branch.
func (e *emitter) loadGlobalValue(block *ir.Block, label, name string) string {
	value := e.temp()
	e.line("  %s = load i64, ptr %s", value, label)
	unbound := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", unbound, value, localUnbound)
	fail := e.label("global_unbound")
	bound := e.label("global_bound")
	e.line("  br i1 %s, label %%%s, label %%%s", unbound, fail, bound)
	e.line("%s:", fail)
	e.line("  call void @scute_raise(ptr %s)", e.str(nameErrorMessage(name)))
	e.line("  br label %%%s", e.pendingTarget(block))
	e.line("%s:", bound)
	return value
}

// unsupportedBuiltins maps a builtin Python defines to the feature Scute would
// need to implement it. A name load that reaches the builtin fallback raises
// this feature-gap error instead of the generic NameError, which would read as
// a typo in the user's program. These names stay out of nativeBuiltin: they
// never produce a value, so a call can never silently reach ordinary lowering.
var unsupportedBuiltins = map[string]string{
	"open": "file I/O",
}

// nameErrorMessage renders the failure text for a possibly module-qualified
// global key: an explicit unsupported-feature message for a curated builtin,
// otherwise CPython's NameError text.
func nameErrorMessage(name string) string {
	if index := strings.LastIndex(name, "."); index >= 0 {
		name = name[index+1:]
	}
	if feature, ok := unsupportedBuiltins[name]; ok {
		return fmt.Sprintf("NotImplementedError: %s() is not supported yet; %s is not part of the documented standard-library subset", name, feature)
	}
	return fmt.Sprintf("NameError: name '%s' is not defined", name)
}

// builtinShadowed reports whether the current module binds name as a global.
// Builtins are per-module: a shadow in one module must not disable them in
// another.
func (e *emitter) builtinShadowed(fn *ir.Function, name string) bool {
	return e.shadowed[ir.ModuleGlobalName(e.moduleNameOf(fn), name)]
}

// otherUse reports whether an instruction result is consumed by anything
// besides a direct call, which is how super is kept a callable-only builtin.
func (e *emitter) otherUse(instr *ir.Instruction) bool {
	if len(instr.Results) == 0 || instr.Results[0] == nil {
		return false
	}
	use := e.uses[instr.Results[0].ID]
	return use != nil && use.other > 0
}

func (e *emitter) storeGlobal(fn *ir.Function, instr *ir.Instruction) error {
	value, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	e.line("  store i64 %s, ptr %s", value, e.global(instr.Name))
	e.syncModuleGlobal(fn, instr.Name, value)
	return nil
}

// deleteGlobal unbinds a module global: the slot holds the deleted sentinel, so
// a later LOAD_GLOBAL raises NameError exactly as CPython does.
func (e *emitter) deleteGlobal(instr *ir.Instruction) error {
	e.line("  store i64 %d, ptr %s", localUnbound, e.global(instr.Name))
	return nil
}

// syncModuleGlobal mirrors a module global store into the module object, so an
// import of that module while its body is still running observes the names
// assigned so far. CPython exposes the module dictionary from the moment the
// module starts executing; Scute builds it as the body runs and finalizes it
// once the body ends.
func (e *emitter) syncModuleGlobal(fn *ir.Function, name, value string) {
	module := e.moduleNameOf(fn)
	if module == "" || module == "__main__" {
		return
	}
	prefix := module + "."
	if !strings.HasPrefix(name, prefix) {
		return
	}
	info := e.modules[module]
	if info == nil || info.Function == nil {
		return
	}
	index, ok := e.moduleIndex[info.Function]
	if !ok {
		return
	}
	object := e.temp()
	e.line("  %s = load i64, ptr @.mobj%d", object, index)
	e.line("  call void @scute_module_set_attr(i64 %s, i64 %s, i64 %s)",
		object, e.taggedString(strings.TrimPrefix(name, prefix)), value)
}

// classNamespace reloads the class namespace from argv[0]. The tagged pointer
// may be a superseded alias after a dictionary growth, which every dictionary
// helper resolves.
func (e *emitter) classNamespace() string {
	address := e.temp()
	e.line("  %s = getelementptr i64, ptr %%argv, i64 0", address)
	namespace := e.temp()
	e.line("  %s = load i64, ptr %s", namespace, address)
	return namespace
}

func (e *emitter) classLoadName(block *ir.Block, fn *ir.Function, instr *ir.Instruction) error {
	if instr.Name == "" {
		return fmt.Errorf("native: LOAD_NAME has no name")
	}
	namespace := e.classNamespace()
	key := e.taggedString(instr.Name)
	index := e.temp()
	e.line("  %s = call i64 @scute_dict_find_index(i64 %s, i64 %s)", index, namespace, key)
	missing := e.temp()
	e.line("  %s = icmp slt i64 %s, 0", missing, index)
	// The two arms meet through a stack slot: the fallback arm may emit its own
	// unbound-global check blocks, so the merge cannot name a single predecessor
	// for a phi node.
	merged := e.temp()
	e.line("  %s = alloca i64", merged)
	local := e.label("name_local")
	global := e.label("name_global")
	done := e.label("name_done")
	e.line("  br i1 %s, label %%%s, label %%%s", missing, global, local)
	e.line("%s:", local)
	localValue := e.temp()
	e.line("  %s = call i64 @scute_dict_get(i64 %s, i64 %s)", localValue, namespace, key)
	e.line("  store i64 %s, ptr %s", localValue, merged)
	e.line("  br label %%%s", done)
	e.line("%s:", global)
	globalValue := e.normalizeValue(e.loadGlobalFallback(block, fn, instr))
	e.line("  store i64 %s, ptr %s", globalValue, merged)
	e.line("  br label %%%s", done)
	e.line("%s:", done)
	value := e.temp()
	e.line("  %s = load i64, ptr %s", value, merged)
	e.assign(instr, "i64 "+value)
	return nil
}

// loadGlobalFallback emits the global/builtin arm of a class-body LOAD_NAME and
// records callee metadata on the instruction result.
func (e *emitter) loadGlobalFallback(block *ir.Block, fn *ir.Function, instr *ir.Instruction) string {
	name := ir.ModuleGlobalName(e.moduleNameOf(fn), instr.Name)
	if target, ok := e.globalFunc[name]; ok {
		if len(instr.Results) > 0 && instr.Results[0] != nil {
			e.valueFunc[instr.Results[0].ID] = target
		}
		return e.loadGlobalValue(block, e.global(name), name)
	}
	if nativeBuiltin(instr.Name) && !e.builtinShadowed(fn, instr.Name) {
		if len(instr.Results) > 0 && instr.Results[0] != nil {
			e.builtin[instr.Results[0].ID] = instr.Name
		}
		if nativeException(instr.Name) {
			return e.exceptionClassValue(instr.Name)
		}
		if instr.Name == "NotImplemented" {
			return e.notImplementedValue()
		}
		if instr.Name == "object" {
			value := e.temp()
			e.line("  %s = call i64 @scute_object_type()", value)
			return value
		}
		if accessor, ok := builtinTypeAccessor(instr.Name); ok {
			return fmt.Sprintf("call i64 @%s()", accessor)
		}
		return "0"
	}
	return e.loadGlobalValue(block, e.global(name), name)
}

func (e *emitter) classStoreName(instr *ir.Instruction) error {
	value, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	namespace := e.classNamespace()
	key := e.taggedString(instr.Name)
	live := e.temp()
	e.line("  %s = call i64 @scute_dict_put(i64 %s, i64 %s, i64 %s)", live, namespace, key, value)
	return nil
}

func (e *emitter) classDeleteName(instr *ir.Instruction) error {
	namespace := e.classNamespace()
	key := e.taggedString(instr.Name)
	e.line("  call void @scute_dict_delete(i64 %s, i64 %s)", namespace, key)
	return nil
}

func (e *emitter) storeAttr(instr *ir.Instruction) error {
	receiver, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	value, err := e.arg(instr, 1)
	if err != nil {
		return err
	}
	key := e.taggedString(instr.Name)
	e.line("  call void @scute_attr_set(i64 %s, i64 %s, i64 %s)", receiver, key, value)
	return nil
}

func (e *emitter) deleteAttr(instr *ir.Instruction) error {
	receiver, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	key := e.taggedString(instr.Name)
	e.line("  call void @scute_attr_delete(i64 %s, i64 %s)", receiver, key)
	return nil
}

// buildClass executes the class body in the namespace prepared by the
// metaclass and creates the type through the metaclass protocol. P7.08 accepts
// bases, computes the runtime C3 MRO and fills the implicit __class__ cell used
// by zero-argument super(); P7.09 adds metaclass selection, __prepare__, the
// metaclass __new__/__init__ call, class keywords and __init_subclass__.
func (e *emitter) buildClass(fn *ir.Function, instr *ir.Instruction) error {
	if instr.Func == nil {
		return fmt.Errorf("native: BUILD_CLASS has no class body")
	}
	if instr.Func.Kind != ir.ClassBodyUnit {
		return fmt.Errorf("native: BUILD_CLASS body is not a class body")
	}
	var explicit *ir.Value
	var forwarded []ir.CallArg
	for _, arg := range instr.Call {
		switch arg.Kind {
		case ir.KeywordArg:
			if arg.Name == "metaclass" {
				if explicit != nil {
					return fmt.Errorf("native: class has multiple metaclass keywords")
				}
				explicit = arg.Value
				continue
			}
			forwarded = append(forwarded, arg)
		default:
			return fmt.Errorf("native: class-header *args/**kwargs are not supported yet")
		}
	}
	bases := e.temp()
	e.line("  %s = call i64 @scute_list_new(i64 0)", bases)
	baseCell := e.temp()
	e.line("  %s = alloca i64", baseCell)
	e.line("  store i64 %s, ptr %s", bases, baseCell)
	if len(instr.Ints) != 0 && len(instr.Ints) != len(instr.Args) {
		return fmt.Errorf("native: BUILD_CLASS has %d base flags for %d bases", len(instr.Ints), len(instr.Args))
	}
	for index, arg := range instr.Args {
		base, err := e.value(arg)
		if err != nil {
			return err
		}
		starred := len(instr.Ints) == len(instr.Args) && instr.Ints[index] != 0
		if !starred {
			e.line("  call void @scute_list_append(ptr %s, i64 %s)", baseCell, base)
			continue
		}
		// A starred base expands like a call argument: the value must be
		// iterable and each element is appended to the runtime base list.
		live := e.temp()
		e.line("  %s = call i64 @scute_materialize_list(i64 %s)", live, base)
		length := e.temp()
		e.line("  %s = call i64 @scute_list_len_raw(i64 %s)", length, live)
		pre := e.label("base_pre")
		loop := e.label("base_loop")
		body := e.label("base_body")
		done := e.label("base_done")
		e.line("  br label %%%s", pre)
		e.line("%s:", pre)
		e.line("  br label %%%s", loop)
		e.line("%s:", loop)
		next := e.temp()
		cursor := e.temp()
		e.line("  %s = phi i64 [ 0, %%%s ], [ %s, %%%s ]", cursor, pre, next, body)
		finished := e.temp()
		e.line("  %s = icmp sge i64 %s, %s", finished, cursor, length)
		e.line("  br i1 %s, label %%%s, label %%%s", finished, done, body)
		e.line("%s:", body)
		item := e.temp()
		e.line("  %s = call i64 @scute_list_get_raw(i64 %s, i64 %s)", item, live, cursor)
		e.line("  call void @scute_list_append(ptr %s, i64 %s)", baseCell, item)
		e.line("  %s = add i64 %s, 1", next, cursor)
		e.line("  br label %%%s", loop)
		e.line("%s:", done)
	}
	bases = e.temp()
	e.line("  %s = load i64, ptr %s", bases, baseCell)

	explicitValue := "0"
	hasExplicit := "0"
	if explicit != nil {
		value, err := e.value(explicit)
		if err != nil {
			return err
		}
		explicitValue = value
		hasExplicit = "1"
	}
	// A class statement abandons creation as soon as a metaclass hook raises.
	// The helpers set the pending slot instead of branching, so BUILD_CLASS
	// checks it between the prepare/new phases and skips the remaining work.
	done := e.label("class_done")
	abort := e.label("class_abort")
	// The implicit __class__ cell is created before any hook can fail so the
	// abort path never references a value from a skipped block.
	classCell := e.temp()
	e.line("  %s = call i64 @scute_cell_new()", classCell)
	meta := e.temp()
	e.line("  %s = call i64 @scute_metaclass_select(i64 %s, i64 %s, i64 %s)",
		meta, bases, explicitValue, hasExplicit)
	_ = e.pendingTo(abort)
	basesTuple := e.temp()
	e.line("  %s = call i64 @scute_type_bases_tuple(i64 %s)", basesTuple, bases)

	kwdict, err := e.keywordArgs(forwarded)
	if err != nil {
		return err
	}

	name := e.taggedString(instr.Name)
	namespace := e.temp()
	e.line("  %s = call i64 @scute_class_namespace(i64 %s, i64 %s, i64 %s, i64 %s)",
		namespace, meta, name, basesTuple, kwdict)
	_ = e.pendingTo(abort)

	moduleName := e.moduleNameOf(fn)
	if moduleName == "" {
		moduleName = "__main__"
	}
	module := e.taggedString(moduleName)
	for _, entry := range []struct {
		key   string
		value string
	}{
		{"__name__", name},
		{"__qualname__", name},
		{"__module__", module},
	} {
		key := e.taggedString(entry.key)
		live := e.temp()
		e.line("  %s = call i64 @scute_dict_put(i64 %s, i64 %s, i64 %s)", live, namespace, key, entry.value)
		namespace = live
	}

	closure := "0"
	if len(instr.Cells) > 0 {
		code := e.temp()
		e.line("  %s = ptrtoint ptr @scute_fn_%d to i64", code, e.functionIndex(instr.Func))
		function := e.temp()
		e.line("  %s = call i64 @scute_function_new(i64 %s, i64 0, i64 1, i64 %d, i64 0)",
			function, code, len(instr.Cells))
		address := e.temp()
		e.line("  %s = and i64 %s, -8", address, function)
		pointer := e.temp()
		e.line("  %s = inttoptr i64 %s to ptr", pointer, address)
		for capture, cell := range instr.Cells {
			slot, ok := slotIndex(fn, cell.Slot)
			if !ok {
				return fmt.Errorf("native: class body closure slot %q has no cell", cell.Name)
			}
			cellValue := e.temp()
			e.line("  %s = load i64, ptr %%cell%d", cellValue, slot)
			target := e.temp()
			e.line("  %s = getelementptr i64, ptr %s, i64 %d", target, pointer, 6+capture)
			e.line("  store i64 %s, ptr %s", cellValue, target)
		}
		closure = function
	}

	// The implicit __class__ cell is passed as argv[1]; methods created by the
	// body capture the same cell. Filling it after class creation therefore
	// updates every closure that captured it.
	argv := e.temp()
	e.line("  %s = alloca i64, i64 2", argv)
	e.line("  store i64 %s, ptr %s", namespace, argv)
	cellAddress := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 1", cellAddress, argv)
	e.line("  store i64 %s, ptr %s", classCell, cellAddress)
	e.line("  call i64 @scute_fn_%d(i32 2, ptr %s, i64 %s)",
		e.functionIndex(instr.Func), argv, closure)
	bodyDone := e.pendingTo(abort)
	created := e.temp()
	e.line("  %s = call i64 @scute_type_create(i64 %s, i64 %s, i64 %s, i64 %s, i64 %s)",
		created, meta, name, basesTuple, namespace, kwdict)
	e.line("  br label %%%s", done)
	e.line("%s:", abort)
	e.line("  br label %%%s", done)
	e.line("%s:", done)
	cellValue := e.temp()
	e.line("  %s = phi i64 [ %s, %%%s ], [ %d, %%%s ]", cellValue, created, bodyDone, tagNone, abort)
	cellAddr := e.temp()
	e.line("  %s = and i64 %s, -8", cellAddr, classCell)
	cellPtr := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", cellPtr, cellAddr)
	e.line("  store i64 %s, ptr %s", cellValue, cellPtr)
	e.assign(instr, "add i64 0, "+cellValue)
	return nil
}

// pendingTo branches to target when an exception is pending and continues in a
// fresh block otherwise. The returned label names the continuation block, which
// callers use as a phi predecessor when the skipped work defines a result.
func (e *emitter) pendingTo(target string) string {
	pending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
	set := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", set, pending)
	cont := e.label("class_cont")
	e.line("  br i1 %s, label %%%s, label %%%s", set, target, cont)
	e.line("%s:", cont)
	return cont
}
