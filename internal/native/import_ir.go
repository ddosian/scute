package native

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/stdlib"
)

// Local module imports.
//
// Every imported module is compiled into the same artifact as its own module
// unit. Each module keeps a private init state (0 unseen, 1 running, 2 done) and
// a cached module object, so its top-level body runs at most once and repeated
// imports return the same object. Re-entering a module that is still running is
// reported as an explicit circular-import error.
//
// Module objects are boxed kind 21: [kind][name][dict]. The dictionary is built
// from the module's static global slots after its body finishes, and module
// attribute reads dispatch through scute_attr_get.
func (e *emitter) importValue(instr *ir.Instruction) error {
	if len(instr.Imports) != 1 {
		return fmt.Errorf("native: import with %d specs is not supported", len(instr.Imports))
	}
	spec := instr.Imports[0]
	if spec.Level > 0 || strings.Contains(spec.Module, ".") {
		return fmt.Errorf("native: submodule and relative imports are not supported yet (P7.29)")
	}
	module, err := e.ensureModule(spec.Module)
	if err != nil {
		return err
	}
	if spec.Name == "" {
		e.assign(instr, "i64 "+module)
		return nil
	}
	if mod, ok := stdlib.Lookup(spec.Module); ok {
		if entry, ok := mod.Entry(spec.Name); ok && entry.Kind == stdlib.Function && mod.Name == "builtins" {
			return fmt.Errorf("native: from builtins import %s is not supported yet; use import builtins and call builtins.%s(...)", spec.Name, spec.Name)
		}
	}
	key := e.taggedString(spec.Name)
	e.assign(instr, fmt.Sprintf("call i64 @scute_attr_get(i64 %s, i64 %s)", module, key))
	return nil
}

func (e *emitter) importStar(fn *ir.Function, instr *ir.Instruction) error {
	if instr.Int > 0 || strings.Contains(instr.Name, ".") {
		return fmt.Errorf("native: submodule and relative imports are not supported yet (P7.29)")
	}
	if stdlib.IsBuiltin(instr.Name) {
		return fmt.Errorf("native: star import from built-in module %q is not supported yet", instr.Name)
	}
	info := e.modules[instr.Name]
	if info == nil {
		return fmt.Errorf("native: local module %q was not compiled into this artifact", instr.Name)
	}
	module, err := e.ensureModule(instr.Name)
	if err != nil {
		return err
	}
	current := e.moduleNameOf(fn)
	for _, name := range info.Exports {
		if name == "" || name[0] == '_' {
			continue
		}
		key := e.taggedString(name)
		value := e.temp()
		e.line("  %s = call i64 @scute_attr_get(i64 %s, i64 %s)", value, module, key)
		e.line("  store i64 %s, ptr %s", value, e.global(ir.ModuleGlobalName(current, name)))
	}
	return nil
}

// ensureModule emits the once-only import sequence for name and returns the
// tagged module object.
func (e *emitter) ensureModule(name string) (string, error) {
	if mod, ok := stdlib.Lookup(name); ok {
		return e.ensureBuiltinModule(mod)
	}
	info := e.modules[name]
	if info == nil {
		return "", fmt.Errorf("native: local module %q was not compiled into this artifact", name)
	}
	index := -1
	for i := range e.program.Modules {
		if &e.program.Modules[i] == info {
			index = i
			break
		}
	}
	if index < 0 || info.Function == nil {
		return "", fmt.Errorf("native: module %q has no init function", name)
	}

	check := e.label("import_check")
	cached := e.label("import_cached")
	init := e.label("import_init")
	done := e.label("import_done")
	circular := e.label("import_circular")

	state := e.temp()
	e.line("  %s = load i64, ptr @.mstate%d", state, index)
	running := e.temp()
	e.line("  %s = icmp eq i64 %s, 1", running, state)
	e.line("  br i1 %s, label %%%s, label %%%s", running, circular, check)
	e.line("%s:", check)
	finished := e.temp()
	e.line("  %s = icmp eq i64 %s, 2", finished, state)
	e.line("  br i1 %s, label %%%s, label %%%s", finished, cached, init)

	e.line("%s:", init)
	e.line("  store i64 1, ptr @.mstate%d", index)
	moduleName := e.taggedString(info.Name)
	e.line("  store i64 %s, ptr %s", moduleName, e.global(ir.ModuleGlobalName(info.Name, "__name__")))
	e.line("  call i64 @scute_fn_%d(i32 0, ptr null, i64 0)", e.functionIndex(info.Function))
	object := e.buildModuleObject(info)
	e.line("  store i64 %s, ptr @.mobj%d", object, index)
	e.line("  store i64 2, ptr @.mstate%d", index)
	e.line("  br label %%%s", done)

	e.line("%s:", cached)
	cachedObject := e.temp()
	e.line("  %s = load i64, ptr @.mobj%d", cachedObject, index)
	e.line("  br label %%%s", done)

	e.line("%s:", circular)
	e.line("  call void @scute_rt_error(ptr %s)", e.str("ImportError: circular import of module '"+info.Name+"'"))
	e.line("  unreachable")

	e.line("%s:", done)
	module := e.temp()
	e.line("  %s = phi i64 [ %s, %%%s ], [ %s, %%%s ]", module, object, init, cachedObject, cached)
	return module, nil
}

// buildModuleObject builds [kind=21][name][dict] from the module's global
// slots. The dictionary includes every statically known module name plus
// __name__.
func (e *emitter) buildModuleObject(info *ir.ModuleInfo) string {
	dict := e.temp()
	e.line("  %s = call i64 @scute_dict_new(i64 0)", dict)
	current := dict
	for _, name := range info.Exports {
		key := e.taggedString(name)
		value := e.temp()
		e.line("  %s = load i64, ptr %s", value, e.global(ir.ModuleGlobalName(info.Name, name)))
		next := e.temp()
		e.line("  %s = call i64 @scute_dict_put(i64 %s, i64 %s, i64 %s)", next, current, key, value)
		current = next
	}
	dname := e.taggedString("__name__")
	nameValue := e.taggedString(info.Name)
	next := e.temp()
	e.line("  %s = call i64 @scute_dict_put(i64 %s, i64 %s, i64 %s)", next, current, dname, nameValue)
	current = next
	moduleName := e.taggedString(info.Name)
	object := e.temp()
	e.line("  %s = call i64 @scute_module_new(i64 %s, i64 %s)", object, moduleName, current)
	return object
}
