package native

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/stdlib"
)

// Local module and package imports.
//
// Every imported module is compiled into the same artifact as its own module
// unit. Each module keeps a private init state (0 unseen, 1 running, 2 done) and
// a cached module object, so its top-level body runs at most once and repeated
// imports return the same object. A package builds its module object before its
// body runs, so submodules imported from __init__.py can attach themselves to
// it; re-entering a running module returns that partial object, which is what
// CPython does. Static import cycles are rejected by the frontend before
// codegen, so a running module here is always an ancestor package.
//
// Module objects are boxed kind 21: [kind][name][dict]. Packages add __path__,
// a one-element list holding the package directory. Importing a submodule
// attaches it to its parent package's dictionary, so `pkg.mod` attribute reads
// work whether the submodule was imported directly or through the package.
// The dictionary is built from the module's static global slots after its body
// finishes, and module attribute reads dispatch through scute_attr_get.
func (e *emitter) importValue(block *ir.Block, instr *ir.Instruction) error {
	if len(instr.Imports) != 1 {
		return fmt.Errorf("native: import with %d specs is not supported", len(instr.Imports))
	}
	spec := instr.Imports[0]
	if spec.Level > 0 {
		return fmt.Errorf("native: relative import of %q was not resolved by the frontend", spec.Module)
	}
	if spec.Name == "" {
		module, err := e.ensureModule(spec.Module)
		if err != nil {
			return err
		}
		e.pendingCheck(block)
		// `import pkg.mod` binds the top-level package; `import pkg.mod as m`
		// binds the leaf module.
		if dot := strings.IndexByte(spec.Module, '.'); dot >= 0 && spec.AsName == "" {
			module, err = e.ensureModule(spec.Module[:dot])
			if err != nil {
				return err
			}
			e.pendingCheck(block)
		}
		e.assign(instr, "i64 "+module)
		return nil
	}
	if spec.Module == "" {
		return fmt.Errorf("native: from-import without a module was not resolved by the frontend")
	}
	if spec.Module == "os" && spec.Name == "path" {
		value, err := e.ensureModule("os.path")
		if err != nil {
			return err
		}
		e.assign(instr, "i64 "+value)
		return nil
	}
	parent, err := e.ensureModule(spec.Module)
	if err != nil {
		return err
	}
	e.pendingCheck(block)
	if e.modules[spec.Module] == nil {
		if mod, ok := stdlib.Lookup(spec.Module); ok {
			if entry, ok := mod.Entry(spec.Name); ok && entry.Kind == stdlib.Function && mod.Name == "builtins" && spec.Name != "__import__" {
				return fmt.Errorf("native: from builtins import %s is not supported yet; use import builtins and call builtins.%s(...)", spec.Name, spec.Name)
			}
		}
	} else if e.modules[spec.Module+"."+spec.Name] != nil {
		// The name may be a package attribute or a submodule. Python tries the
		// attribute first and imports the submodule only when it is missing.
		value, err := e.importAttrOrSubmodule(block, parent, spec.Module, spec.Name)
		if err != nil {
			return err
		}
		e.assign(instr, "i64 "+value)
		return nil
	}
	key := e.taggedString(spec.Name)
	e.assign(instr, fmt.Sprintf("call i64 @scute_attr_get(i64 %s, i64 %s)", parent, key))
	return nil
}

// importAttrOrSubmodule reads name from a package dictionary, importing
// package submodule name and attaching it when the attribute is absent. This is
// the CPython order for `from package import name`.
func (e *emitter) importAttrOrSubmodule(block *ir.Block, parent, base, name string) (string, error) {
	key := e.taggedString(name)
	pair := e.temp()
	e.line("  %s = call { i64, i64 } @scute_module_get_optional(i64 %s, i64 %s)", pair, parent, key)
	found := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 0", found, pair)
	missing := e.temp()
	e.line("  %s = icmp eq i64 %s, 0", missing, found)
	submodule := e.label("import_submodule")
	attribute := e.label("import_attribute")
	join := e.label("import_join")
	e.line("  br i1 %s, label %%%s, label %%%s", missing, submodule, attribute)

	e.line("%s:", attribute)
	value := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 1", value, pair)
	e.line("  br label %%%s", join)

	e.line("%s:", submodule)
	loaded, err := e.ensureModule(base + "." + name)
	if err != nil {
		return "", err
	}
	e.pendingCheck(block)
	// ensureModule leaves the insertion point in its own done block, which has
	// no terminator yet. Jump into a dedicated block so the join sees exactly
	// one predecessor for the submodule path.
	subLoaded := e.label("import_submodule_loaded")
	e.line("  br label %%%s", subLoaded)
	e.line("%s:", subLoaded)
	e.line("  br label %%%s", join)

	e.line("%s:", join)
	result := e.temp()
	e.line("  %s = phi i64 [ %s, %%%s ], [ %s, %%%s ]", result, value, attribute, loaded, subLoaded)
	return result, nil
}

// isSubmoduleImport reports whether a from-import names a submodule of a
// package rather than a package attribute. The frontend loads the submodule
// only when the package does not define the name itself.
func (e *emitter) isSubmoduleImport(spec ir.ImportSpec) bool {
	if spec.Name == "" {
		return false
	}
	if e.modules[spec.Module+"."+spec.Name] == nil {
		return false
	}
	return !e.moduleHasExport(spec.Module, spec.Name)
}

func (e *emitter) moduleHasExport(module, name string) bool {
	info := e.modules[module]
	if info == nil {
		return false
	}
	for _, exported := range info.Exports {
		if exported == name {
			return true
		}
	}
	return false
}

func (e *emitter) importStar(block *ir.Block, fn *ir.Function, instr *ir.Instruction) error {
	if instr.Int > 0 {
		return fmt.Errorf("native: relative star import of %q was not resolved by the frontend", instr.Name)
	}
	if e.modules[instr.Name] == nil && stdlib.IsBuiltin(instr.Name) {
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
	e.pendingCheck(block)
	current := e.moduleNameOf(fn)
	var names []string
	if info.HasAll {
		names = info.All
	} else {
		for _, name := range info.Exports {
			if name == "" || name[0] == '_' {
				continue
			}
			names = append(names, name)
		}
	}
	for _, name := range names {
		if name == "" {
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
// tagged module object. Dotted names ensure their parent packages first and
// attach the imported submodule to its parent's dictionary.
func (e *emitter) ensureModule(name string) (string, error) {
	info := e.modules[name]
	if info == nil {
		if mod, ok := stdlib.Lookup(name); ok {
			return e.ensureBuiltinModule(mod)
		}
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
	stateCheck := e.label("import_state_check")
	overrideHit := e.label("import_override")
	loadCached := e.label("import_cached")
	init := e.label("import_init")
	done := e.label("import_done")

	parent := ""
	leaf := ""
	parentFailed := ""
	if dot := strings.LastIndexByte(name, '.'); dot >= 0 {
		parentName := name[:dot]
		leaf = name[dot+1:]
		parentObject, err := e.ensureModule(parentName)
		if err != nil {
			return "", err
		}
		parent = parentObject
		// A failed parent package import (for example a module that raises
		// ImportError) must abort this import before running the child body or
		// attaching anything to the non-module result.
		pending := e.temp()
		e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
		raised := e.temp()
		e.line("  %s = icmp ne i64 %s, 0", raised, pending)
		parentFailed = e.label("import_parent_failed")
		parentOK := e.label("import_parent_ok")
		e.line("  br i1 %s, label %%%s, label %%%s", raised, parentFailed, parentOK)
		e.line("%s:", parentFailed)
		e.line("  br label %%%s", done)
		e.line("%s:", parentOK)
	}

	state := e.temp()
	e.line("  %s = load i64, ptr @.mstate%d", state, index)
	running := e.temp()
	e.line("  %s = icmp eq i64 %s, 1", running, state)
	e.line("  br i1 %s, label %%%s, label %%%s", running, loadCached, check)
	// A user sys.modules override is returned for unseen or finished modules,
	// but never while the module is mid-initialization (state 1 above);
	// circular imports must observe the partial object already cached.
	e.line("%s:", check)
	override := e.temp()
	e.line("  %s = call i64 @scute_sys_modules_lookup(i64 %s)", override, e.taggedString(info.Name))
	hasOverride := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", hasOverride, override)
	e.line("  br i1 %s, label %%%s, label %%%s", hasOverride, overrideHit, stateCheck)
	e.line("%s:", overrideHit)
	e.line("  br label %%%s", done)

	e.line("%s:", stateCheck)
	finished := e.temp()
	e.line("  %s = icmp eq i64 %s, 2", finished, state)
	e.line("  br i1 %s, label %%%s, label %%%s", finished, loadCached, init)

	e.line("%s:", init)
	e.line("  store i64 1, ptr @.mstate%d", index)
	e.line("  store i64 %s, ptr %s", e.taggedString(info.Name), e.global(ir.ModuleGlobalName(info.Name, "__name__")))
	object := e.newModuleObject(info)
	e.line("  store i64 %s, ptr @.mobj%d", object, index)
	// Register before running the body so imports from the body observe the
	// same module object and sys.modules always maps the module name.
	e.line("  call void @scute_sys_modules_put(i64 %s, i64 %s)", e.taggedString(info.Name), object)
	e.line("  call i64 @scute_fn_%d(i32 0, ptr null, i64 0)", e.functionIndex(info.Function))
	exitPending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", exitPending)
	bodyFailed := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", bodyFailed, exitPending)
	bodyOK := e.label("import_body_ok")
	bodyFailedLabel := e.label("import_body_failed")
	e.line("  br i1 %s, label %%%s, label %%%s", bodyFailed, bodyFailedLabel, bodyOK)
	e.line("%s:", bodyOK)
	e.finalizeModuleObject(info, object)
	e.line("  store i64 2, ptr @.mstate%d", index)
	e.line("  br label %%%s", done)
	e.line("%s:", bodyFailedLabel)
	// A module whose body raised ImportError (for example an explicitly
	// unsupported pygame module) must not be cached as initialized: remove the
	// partial sys.modules entry and reset its state so a later import retries
	// and raises the same explicit error instead of returning a partial module.
	e.line("  call void @scute_sys_modules_delete(i64 %s)", e.taggedString(info.Name))
	e.line("  store i64 0, ptr @.mstate%d", index)
	e.line("  store i64 0, ptr @.mobj%d", index)
	e.line("  br label %%%s", done)

	e.line("%s:", loadCached)
	cachedObject := e.temp()
	e.line("  %s = load i64, ptr @.mobj%d", cachedObject, index)
	e.line("  br label %%%s", done)

	e.line("%s:", done)
	module := e.temp()
	if parentFailed != "" {
		e.line("  %s = phi i64 [ %s, %%%s ], [ %s, %%%s ], [ %s, %%%s ], [ %d, %%%s ], [ %d, %%%s ]",
			module, override, overrideHit, object, bodyOK, cachedObject, loadCached, tagNone, bodyFailedLabel, tagNone, parentFailed)
	} else {
		e.line("  %s = phi i64 [ %s, %%%s ], [ %s, %%%s ], [ %s, %%%s ], [ %d, %%%s ]",
			module, override, overrideHit, object, bodyOK, cachedObject, loadCached, tagNone, bodyFailedLabel)
	}

	if parent != "" {
		// Attach the child only when the import succeeded. When the parent
		// failed (or the child body raised and was rolled back), skip the
		// module_set_attr call and let the pending exception propagate.
		pending := e.temp()
		e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
		raised := e.temp()
		e.line("  %s = icmp ne i64 %s, 0", raised, pending)
		attach := e.label("import_attach")
		skip := e.label("import_skip_attach")
		e.line("  br i1 %s, label %%%s, label %%%s", raised, skip, attach)
		e.line("%s:", attach)
		e.line("  call void @scute_module_set_attr(i64 %s, i64 %s, i64 %s)",
			parent, e.taggedString(leaf), module)
		e.line("  br label %%%s", skip)
		e.line("%s:", skip)
	}
	return module, nil
}

// newModuleObject builds an empty module object: [kind=21][name][dict] with
// __name__ and, for packages, __path__. finalizeModuleObject adds the module's
// globals once its body has run.
func (e *emitter) newModuleObject(info *ir.ModuleInfo) string {
	dict := e.temp()
	e.line("  %s = call i64 @scute_dict_new(i64 0)", dict)
	current := e.putModuleAttr(dict, "__name__", e.taggedString(info.Name))
	if info.IsPackage {
		current = e.putModuleAttr(current, "__path__", e.packagePathValue(info))
	}
	object := e.temp()
	e.line("  %s = call i64 @scute_module_new(i64 %s, i64 %s)", object, e.taggedString(info.Name), current)
	return object
}

func (e *emitter) putModuleAttr(dict, name, value string) string {
	next := e.temp()
	e.line("  %s = call i64 @scute_dict_put(i64 %s, i64 %s, i64 %s)", next, dict, e.taggedString(name), value)
	return next
}

// packagePathValue builds the __path__ list for a package. Regular packages
// have one entry; multi-portion PEP 420 namespace packages expose every
// portion in search-path order.
func (e *emitter) packagePathValue(info *ir.ModuleInfo) string {
	paths := info.PackagePaths
	if len(paths) == 0 && info.PackagePath != "" {
		paths = []string{info.PackagePath}
	}
	list := e.temp()
	e.line("  %s = call i64 @scute_list_new(i64 %d)", list, len(paths))
	for index, dir := range paths {
		e.line("  call void @scute_list_init(i64 %s, i64 %d, i64 %s)", list, index, e.taggedString(dir))
	}
	return list
}

// finalizeModuleObject copies the module's static globals into its dictionary.
// It uses scute_module_set_attr so submodules attached during the body survive.
func (e *emitter) finalizeModuleObject(info *ir.ModuleInfo, object string) {
	for _, name := range info.Exports {
		value := e.temp()
		e.line("  %s = load i64, ptr %s", value, e.global(ir.ModuleGlobalName(info.Name, name)))
		e.line("  call void @scute_module_set_attr(i64 %s, i64 %s, i64 %s)",
			object, e.taggedString(name), value)
	}
}
