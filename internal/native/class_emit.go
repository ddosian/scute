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

func (e *emitter) loadGlobal(fn *ir.Function, instr *ir.Instruction) error {
	if target, ok := e.globalFunc[instr.Name]; ok {
		if len(instr.Results) > 0 && instr.Results[0] != nil {
			e.valueFunc[instr.Results[0].ID] = target
		}
		e.assign(instr, fmt.Sprintf("load i64, ptr %s", e.global(instr.Name)))
		return nil
	}
	if nativeBuiltin(instr.Name) && !e.builtinShadowed(fn, instr.Name) {
		if instr.Name == "super" && e.otherUse(instr) {
			return fmt.Errorf("native: super as a value is not supported; call super() directly")
		}
		if nativeUnsupportedBuiltin(instr.Name) && e.otherUse(instr) {
			return fmt.Errorf("native: %s is not supported yet (P7.11 introspection)", instr.Name)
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
			e.assign(instr, "i64 0")
		}
		return nil
	}
	e.assign(instr, fmt.Sprintf("load i64, ptr %s", e.global(instr.Name)))
	return nil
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

func (e *emitter) classLoadName(fn *ir.Function, instr *ir.Instruction) error {
	if instr.Name == "" {
		return fmt.Errorf("native: LOAD_NAME has no name")
	}
	namespace := e.classNamespace()
	key := e.taggedString(instr.Name)
	index := e.temp()
	e.line("  %s = call i64 @scute_dict_find_index(i64 %s, i64 %s)", index, namespace, key)
	missing := e.temp()
	e.line("  %s = icmp slt i64 %s, 0", missing, index)
	local := e.label("name_local")
	global := e.label("name_global")
	done := e.label("name_done")
	e.line("  br i1 %s, label %%%s, label %%%s", missing, global, local)
	e.line("%s:", local)
	localValue := e.temp()
	e.line("  %s = call i64 @scute_dict_get(i64 %s, i64 %s)", localValue, namespace, key)
	e.line("  br label %%%s", done)
	e.line("%s:", global)
	globalValue := e.loadGlobalFallback(fn, instr)
	e.line("  br label %%%s", done)
	e.line("%s:", done)
	e.assign(instr, fmt.Sprintf("phi i64 [ %s, %%%s ], [ %s, %%%s ]", localValue, local, globalValue, global))
	return nil
}

// loadGlobalFallback emits the global/builtin arm of a class-body LOAD_NAME and
// records callee metadata on the instruction result.
func (e *emitter) loadGlobalFallback(fn *ir.Function, instr *ir.Instruction) string {
	name := ir.ModuleGlobalName(e.moduleNameOf(fn), instr.Name)
	if target, ok := e.globalFunc[name]; ok {
		if len(instr.Results) > 0 && instr.Results[0] != nil {
			e.valueFunc[instr.Results[0].ID] = target
		}
		value := e.temp()
		e.line("  %s = load i64, ptr %s", value, e.global(name))
		return value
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
		return "0"
	}
	value := e.temp()
	e.line("  %s = load i64, ptr %s", value, e.global(name))
	return value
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

// buildClass executes the class body with a fresh namespace and creates the
// type object. P7.08 accepts bases, computes the runtime C3 MRO and fills the
// implicit __class__ cell used by zero-argument super(); class keywords stay
// P7.09.
func (e *emitter) buildClass(fn *ir.Function, instr *ir.Instruction) error {
	if instr.Func == nil {
		return fmt.Errorf("native: BUILD_CLASS has no class body")
	}
	if instr.Func.Kind != ir.ClassBodyUnit {
		return fmt.Errorf("native: BUILD_CLASS body is not a class body")
	}
	if len(instr.Call) > 0 {
		return fmt.Errorf("native: class keywords are not supported yet (P7.09)")
	}
	for _, block := range instr.Func.Blocks {
		for _, body := range block.Instructions {
			if body.Op == ir.OpStoreName && body.Name == "__getattribute__" {
				return fmt.Errorf("native: __getattribute__ is not supported yet (P7.11)")
			}
		}
	}

	for _, arg := range instr.Args {
		if arg == nil || arg.Def == nil {
			continue
		}
		def := arg.Def
		if (def.Op != ir.OpLoadGlobal && def.Op != ir.OpLoadName) || !nativeException(def.Name) {
			continue
		}
		if def.Op == ir.OpLoadGlobal && e.builtinShadowed(fn, def.Name) {
			continue
		}
		return fmt.Errorf("native: inheriting from built-in exception classes is not supported yet")
	}
	bases := e.temp()
	e.line("  %s = call i64 @scute_list_new(i64 %d)", bases, len(instr.Args))
	for index, arg := range instr.Args {
		base, err := e.value(arg)
		if err != nil {
			return err
		}
		e.line("  call void @scute_list_init(i64 %s, i64 %d, i64 %s)", bases, index, base)
	}

	name := e.taggedString(instr.Name)
	namespace := e.temp()
	e.line("  %s = call i64 @scute_dict_new(i64 0)", namespace)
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

	// The implicit __class__ cell is created before the body runs and passed as
	// argv[1]; methods created by the body capture the same cell. Filling it
	// after type creation therefore updates every closure that captured it.
	classCell := e.temp()
	e.line("  %s = call i64 @scute_cell_new()", classCell)
	argv := e.temp()
	e.line("  %s = alloca i64, i64 2", argv)
	e.line("  store i64 %s, ptr %s", namespace, argv)
	cellAddress := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 1", cellAddress, argv)
	e.line("  store i64 %s, ptr %s", classCell, cellAddress)
	e.line("  call i64 @scute_fn_%d(i32 2, ptr %s, i64 %s)",
		e.functionIndex(instr.Func), argv, closure)

	created := e.temp()
	e.line("  %s = call i64 @scute_type_build(i64 %s, i64 %s, i64 %s)", created, name, bases, namespace)
	cellAddr := e.temp()
	e.line("  %s = and i64 %s, -8", cellAddr, classCell)
	cellPtr := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", cellPtr, cellAddr)
	e.line("  store i64 %s, ptr %s", created, cellPtr)
	e.line("  call i64 @scute_type_apply_slots(i64 %s)", created)
	e.line("  call void @scute_type_set_names(i64 %s)", created)
	e.assign(instr, fmt.Sprintf("add i64 0, %s", created))
	return nil
}
