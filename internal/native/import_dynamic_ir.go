package native

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/stdlib"
)

// Dynamic imports, sys.modules and the runtime __import__ builtin.
//
// Scute artifacts are statically linked, so runtime __import__(name, ...) and
// importlib.import_module(name) dispatch over the modules compiled into the
// artifact plus the native built-in modules. The compiler discovers literal
// __import__ / importlib.import_module calls and loads their targets; a dynamic
// name that matches nothing raises a catchable ModuleNotFoundError.
//
// sys.modules is one lazy shared dictionary used by every import path:
// ensureModule and ensureBuiltinModule register their module object before its
// body runs, and consult the dictionary before creating a new object so a user
// override (sys.modules[name] = other) is returned by later imports. A module
// whose state is "running" ignores the dictionary and returns its partial
// object, which keeps circular package initialization deterministic.
//
// The __import__ builtin is a real function value prebound into the shared
// module-global slot in main. Calling it goes through the ordinary indirect
// call binder, which accepts positional and keyword arguments. Its binder
// parses the CPython signature __import__(name, globals=None, locals=None,
// fromlist=(), level=0), rejects non-zero levels with a catchable ImportError,
// and asks the dispatcher to return the leaf module when fromlist is non-empty
// and the top-level package otherwise.

// importCandidate is one module in the runtime dynamic-import dispatch chain.
type importCandidate struct {
	name        string
	resolver    string
	topResolver string
}

func (e *emitter) rawIR(text string) {
	e.out.WriteString(text)
	e.out.WriteByte('\n')
}

func (e *emitter) emitDynamicImportSupport() {
	e.emitImportRuntimeHelpers()
	candidates := e.emitImportResolvers()
	e.emitImportDispatcher(candidates)
	e.emitImportBinder()
}

// emitImportRuntimeHelpers emits the sys.modules dictionary helpers, the
// fromlist predicate and the ModuleNotFoundError builder.
func (e *emitter) emitImportRuntimeHelpers() {
	prefix := e.str("No module named '")
	suffix := e.str("'")
	fmt.Fprintf(&e.out, `@.scute_sys_modules = internal global i64 3
@.scute_main_module = internal global i64 0

define internal i64 @scute_sys_modules_dict() {
entry:
  %%current = load i64, ptr @.scute_sys_modules
  %%missing = icmp eq i64 %%current, 3
  br i1 %%missing, label %%create, label %%done
create:
  %%dict = call i64 @scute_dict_new(i64 0)
  store i64 %%dict, ptr @.scute_sys_modules
  br label %%done
done:
  %%result = load i64, ptr @.scute_sys_modules
  ret i64 %%result
}

define internal void @scute_sys_modules_put(i64 %%name, i64 %%module) {
entry:
  %%dict = call i64 @scute_sys_modules_dict()
  %%next = call i64 @scute_dict_put(i64 %%dict, i64 %%name, i64 %%module)
  store i64 %%next, ptr @.scute_sys_modules
  ret void
}

define internal void @scute_sys_modules_delete(i64 %%name) {
entry:
  %%dict = call i64 @scute_sys_modules_dict()
  %%live = call i64 @scute_resolve_boxed(i64 %%dict)
  %%index = call i64 @scute_dict_find_index(i64 %%live, i64 %%name)
  %%missing = icmp slt i64 %%index, 0
  br i1 %%missing, label %%done, label %%remove
remove:
  call void @scute_dict_delete(i64 %%live, i64 %%name)
  store i64 %%live, ptr @.scute_sys_modules
  br label %%done
done:
  ret void
}

define internal i64 @scute_sys_modules_lookup(i64 %%name) {
entry:
  %%dict = call i64 @scute_sys_modules_dict()
  %%live = call i64 @scute_resolve_boxed(i64 %%dict)
  %%index = call i64 @scute_dict_find_index(i64 %%live, i64 %%name)
  %%missing = icmp slt i64 %%index, 0
  br i1 %%missing, label %%absent, label %%found
absent:
  ret i64 0
found:
  %%value = call i64 @scute_dict_value_at(i64 %%live, i64 %%index)
  ret i64 %%value
}

define internal i64 @scute_import_want_leaf(i64 %%fromlist) {
entry:
  %%tag = and i64 %%fromlist, 7
  %%isnone = icmp eq i64 %%tag, 3
  br i1 %%isnone, label %%no, label %%check_seq
check_seq:
  %%islist = icmp eq i64 %%tag, 6
  %%istuple = icmp eq i64 %%tag, 7
  %%isseq = or i1 %%islist, %%istuple
  br i1 %%isseq, label %%seq, label %%other
seq:
  %%live = call i64 @scute_list_resolve(i64 %%fromlist)
  %%addr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%length = load i64, ptr %%ptr
  %%nonempty = icmp ne i64 %%length, 0
  %%raw = zext i1 %%nonempty to i64
  ret i64 %%raw
other:
  %%truth = call i64 @scute_truth_value(i64 %%fromlist)
  ret i64 %%truth
no:
  ret i64 0
}

define internal void @scute_import_missing(i64 %%name) {
entry:
  %%prefixptr = ptrtoint ptr %s to i64
  %%prefix = or i64 %%prefixptr, 4
  %%suffixptr = ptrtoint ptr %s to i64
  %%suffix = or i64 %%suffixptr, 4
  %%part = call i64 @scute_str_concat(i64 %%prefix, i64 %%name)
  %%message = call i64 @scute_str_concat(i64 %%part, i64 %%suffix)
  %%args = call i64 @scute_tuple_new(i64 1)
  call void @scute_tuple_init(i64 %%args, i64 0, i64 %%message)
  %%class = call i64 @scute_exception_type_ModuleNotFoundError()
  %%exc = call i64 @scute_exception_new(i64 %%class, i64 %%args, i64 3)
  call void @scute_frame_capture(i64 %%exc)
  store i64 %%exc, ptr @.scute_pending_exception
  ret void
}

`, prefix, suffix)
}

// emitImportResolvers emits one zero-argument resolver per compiled module and
// per native built-in module. The resolver runs the ordinary static module
// initialization sequence and returns the resulting module object.
func (e *emitter) emitImportResolvers() []importCandidate {
	var candidates []importCandidate
	seen := make(map[string]bool)
	for index := range e.program.Modules {
		info := &e.program.Modules[index]
		if info.Name == "" || info.Name == "__main__" {
			continue
		}
		resolver := fmt.Sprintf("scute_import_resolve_m%d", index)
		e.line("define internal i64 @%s() {", resolver)
		e.line("entry:")
		object, err := e.ensureModule(info.Name)
		if err != nil {
			e.line("  call void @scute_raise(ptr %s)", e.str("ImportError: module resolver failed for "+info.Name))
			e.line("  ret i64 %d", tagNone)
		} else {
			e.line("  ret i64 %s", object)
		}
		e.line("}")
		e.line("")
		seen[info.Name] = true
		candidates = append(candidates, importCandidate{name: info.Name, resolver: resolver})
	}
	suppress := e.suppressPlatform
	e.suppressPlatform = true
	for index, mod := range stdlib.Modules() {
		if mod.PurePython || seen[mod.Name] {
			continue
		}
		// The math resolver builds function values whose binders may call
		// libm. Skip it when the program cannot reach math so simple builds
		// stay libm-free; the compiler marks NativeModules for static,
		// literal dynamic and non-literal dynamic math imports.
		if mod.Name == "math" && !e.usesMath {
			continue
		}
		resolver := fmt.Sprintf("scute_import_resolve_b%d", index)
		e.line("define internal i64 @%s() {", resolver)
		e.line("entry:")
		object, err := e.ensureBuiltinModule(mod)
		if err != nil {
			e.line("  call void @scute_raise(ptr %s)", e.str("ImportError: module resolver failed for "+mod.Name))
			e.line("  ret i64 %d", tagNone)
		} else {
			e.line("  ret i64 %s", object)
		}
		e.line("}")
		e.line("")
		seen[mod.Name] = true
		candidates = append(candidates, importCandidate{name: mod.Name, resolver: resolver})
	}
	e.suppressPlatform = suppress
	byName := make(map[string]string, len(candidates))
	for _, candidate := range candidates {
		byName[candidate.name] = candidate.resolver
	}
	for i := range candidates {
		if dot := strings.IndexByte(candidates[i].name, '.'); dot >= 0 {
			if top, ok := byName[candidates[i].name[:dot]]; ok {
				candidates[i].topResolver = top
			}
		}
	}
	return candidates
}

// emitImportDispatcher emits @scute_import_dispatch(name, fromlist, level).
// It validates the arguments, honors sys.modules overrides first, and then
// dispatches on the runtime module name over every compiled or native built-in
// module.
func (e *emitter) emitImportDispatcher(candidates []importCandidate) {
	e.rawIR("define internal i64 @scute_import_dispatch(i64 %name, i64 %fromlist, i64 %level) {")
	e.rawIR("entry:")
	tag := e.temp()
	e.line("  %s = and i64 %%name, 7", tag)
	isStr := e.temp()
	e.line("  %s = icmp eq i64 %s, 4", isStr, tag)
	levelCheck := e.label("import_level_check")
	badName := e.label("import_bad_name")
	e.line("  br i1 %s, label %%%s, label %%%s", isStr, levelCheck, badName)
	e.line("%s:", badName)
	e.line("  call void @scute_raise(ptr %s)", e.str("TypeError: import name must be str"))
	e.line("  ret i64 %d", tagNone)

	e.line("%s:", levelCheck)
	levelTag := e.temp()
	e.line("  %s = and i64 %%level, 7", levelTag)
	isInt := e.temp()
	e.line("  %s = icmp eq i64 %s, 1", isInt, levelTag)
	levelRawCheck := e.label("import_level_raw")
	badLevelType := e.label("import_bad_level_type")
	e.line("  br i1 %s, label %%%s, label %%%s", isInt, levelRawCheck, badLevelType)
	e.line("%s:", badLevelType)
	e.line("  call void @scute_raise(ptr %s)", e.str("TypeError: __import__() level must be an integer"))
	e.line("  ret i64 %d", tagNone)

	e.line("%s:", levelRawCheck)
	levelRaw := e.temp()
	e.line("  %s = ashr i64 %%level, 3", levelRaw)
	isZero := e.temp()
	e.line("  %s = icmp eq i64 %s, 0", isZero, levelRaw)
	wantLeafCheck := e.label("import_want_leaf")
	badLevel := e.label("import_bad_level")
	e.line("  br i1 %s, label %%%s, label %%%s", isZero, wantLeafCheck, badLevel)
	e.line("%s:", badLevel)
	e.line("  call void @scute_raise(ptr %s)", e.str("ImportError: non-zero relative import level is not supported yet"))
	e.line("  ret i64 %d", tagNone)

	e.line("%s:", wantLeafCheck)
	wantLeaf := e.temp()
	e.line("  %s = call i64 @scute_import_want_leaf(i64 %%fromlist)", wantLeaf)
	override := e.temp()
	e.line("  %s = call i64 @scute_sys_modules_lookup(i64 %%name)", override)
	hasOverride := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", hasOverride, override)
	overrideHit := e.label("import_override")
	chain := e.label("import_chain")
	e.line("  br i1 %s, label %%%s, label %%%s", hasOverride, overrideHit, chain)
	e.line("%s:", overrideHit)
	e.line("  ret i64 %s", override)

	e.line("%s:", chain)
	missing := e.label("import_missing")
	for index, candidate := range candidates {
		next := missing
		if index+1 < len(candidates) {
			next = e.label("import_cmp")
		}
		hit := e.label("import_hit")
		equal := e.temp()
		e.line("  %s = call i64 @scute_equal_value(i64 %%name, i64 %s)",
			equal, e.taggedString(candidate.name))
		matched := e.temp()
		e.line("  %s = icmp ne i64 %s, 0", matched, equal)
		e.line("  br i1 %s, label %%%s, label %%%s", matched, hit, next)
		e.line("%s:", hit)
		full := e.temp()
		e.line("  %s = call i64 @%s()", full, candidate.resolver)
		if candidate.topResolver != "" {
			top := e.temp()
			e.line("  %s = call i64 @%s()", top, candidate.topResolver)
			leaf := e.temp()
			e.line("  %s = icmp ne i64 %s, 0", leaf, wantLeaf)
			result := e.temp()
			e.line("  %s = select i1 %s, i64 %s, i64 %s", result, leaf, full, top)
			e.line("  ret i64 %s", result)
		} else {
			e.line("  ret i64 %s", full)
		}
		if index+1 < len(candidates) {
			e.line("%s:", next)
		}
	}
	e.line("%s:", missing)
	e.line("  call void @scute_import_missing(i64 %%name)")
	e.line("  ret i64 %d", tagNone)
	e.line("}")
	e.line("")
}

// emitImportBinder emits the function value binder for the __import__ builtin.
// It binds the five CPython parameters from positional argv slots and keyword
// arguments, then calls the dispatcher.
func (e *emitter) emitImportBinder() {
	var b strings.Builder
	line := func(format string, args ...any) {
		fmt.Fprintf(&b, format, args...)
		b.WriteByte('\n')
	}
	line("define internal i64 @scute_bind_import_builtin(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {")
	line("entry:")
	for index := 0; index < 5; index++ {
		line("  %%s%d = alloca i64", index)
		line("  %%f%d = alloca i64", index)
	}
	line("  %%empty_fromlist = call i64 @scute_tuple_new(i64 0)")
	line("  store i64 -1, ptr %%s0")
	line("  store i64 0, ptr %%f0")
	line("  store i64 %d, ptr %%s1", tagNone)
	line("  store i64 0, ptr %%f1")
	line("  store i64 %d, ptr %%s2", tagNone)
	line("  store i64 0, ptr %%f2")
	line("  store i64 %%empty_fromlist, ptr %%s3")
	line("  store i64 0, ptr %%f3")
	line("  store i64 %d, ptr %%s4", (0<<3)|tagInt)
	line("  store i64 0, ptr %%f4")
	line("  %%toomany = icmp sgt i32 %%argc, 5")
	line("  br i1 %%toomany, label %%err_argc, label %%check0")
	line("err_argc:")
	line("  call void @scute_raise(ptr %s)", e.str("TypeError: __import__() takes at most 5 arguments"))
	line("  ret i64 %d", tagNone)
	for index := 0; index < 5; index++ {
		line("check%d:", index)
		line("  %%has%d = icmp sgt i32 %%argc, %d", index, index)
		next := "after_pos"
		if index < 4 {
			next = fmt.Sprintf("check%d", index+1)
		}
		line("  br i1 %%has%d, label %%pos%d, label %%%s", index, index, next)
		line("pos%d:", index)
		line("  %%ap%d = getelementptr i64, ptr %%argv, i64 %d", index, index)
		line("  %%av%d = load i64, ptr %%ap%d", index, index)
		line("  store i64 %%av%d, ptr %%s%d", index, index)
		line("  store i64 1, ptr %%f%d", index)
		if index < 4 {
			line("  br label %%check%d", index+1)
		} else {
			line("  br label %%after_pos")
		}
	}
	line("after_pos:")
	line("  %%hasdict = icmp ne i64 %%kwdict, 0")
	line("  br i1 %%hasdict, label %%kw0, label %%validate")

	params := []string{"name", "globals", "locals", "fromlist", "level"}
	for index, param := range params {
		line("kw%d:", index)
		key := e.str(param)
		line("  %%kp%d = ptrtoint ptr %s to i64", index, key)
		line("  %%kk%d = or i64 %%kp%d, 4", index, index)
		line("  %%pair%d = call { i64, i64 } @scute_kw_take(i64 %%kwdict, i64 %%kk%d)", index, index)
		line("  %%found%d = extractvalue { i64, i64 } %%pair%d, 0", index, index)
		line("  %%kval%d = extractvalue { i64, i64 } %%pair%d, 1", index, index)
		line("  %%present%d = icmp ne i64 %%found%d, 0", index, index)
		next := "validate"
		if index == 4 {
			next = "kw_unknown"
		} else {
			next = fmt.Sprintf("kw%d", index+1)
		}
		line("  br i1 %%present%d, label %%kwset%d, label %%%s", index, index, next)
		line("kwset%d:", index)
		line("  %%used%d = load i64, ptr %%f%d", index, index)
		line("  %%dup%d = icmp ne i64 %%used%d, 0", index, index)
		line("  br i1 %%dup%d, label %%err_dup, label %%kwstore%d", index, index)
		line("kwstore%d:", index)
		line("  store i64 %%kval%d, ptr %%s%d", index, index)
		line("  store i64 1, ptr %%f%d", index)
		line("  br label %%%s", next)
	}
	line("err_dup:")
	line("  call void @scute_raise(ptr %s)", e.str("TypeError: __import__() got multiple values for an argument"))
	line("  ret i64 %d", tagNone)
	line("kw_unknown:")
	line("  %%remaining = call i64 @scute_dict_len_raw(i64 %%kwdict)")
	line("  %%hasremaining = icmp ne i64 %%remaining, 0")
	line("  br i1 %%hasremaining, label %%err_unexpected, label %%validate")
	line("err_unexpected:")
	line("  call void @scute_raise(ptr %s)", e.str("TypeError: __import__() got an unexpected keyword argument"))
	line("  ret i64 %d", tagNone)
	line("validate:")
	line("  %%nameval = load i64, ptr %%s0")
	line("  %%missingname = icmp eq i64 %%nameval, -1")
	line("  br i1 %%missingname, label %%err_name, label %%dispatch")
	line("err_name:")
	line("  call void @scute_raise(ptr %s)", e.str("TypeError: __import__() missing required argument 'name' (pos 1)"))
	line("  ret i64 %d", tagNone)
	line("dispatch:")
	line("  %%fromval = load i64, ptr %%s3")
	line("  %%levelval = load i64, ptr %%s4")
	line("  %%result = call i64 @scute_import_dispatch(i64 %%nameval, i64 %%fromval, i64 %%levelval)")
	line("  ret i64 %%result")
	line("}")
	line("")
	e.out.WriteString(b.String())
}

// emitImportPrelude prebinds the __import__ builtin and creates/registers the
// __main__ module object. It is emitted at the start of main before the entry
// module body runs.
func (e *emitter) emitImportPrelude() {
	e.rawIR("  ; Prebind __import__ and register __main__ before module code runs.")
	code := e.temp()
	e.line("  %s = ptrtoint ptr @scute_bind_import_builtin to i64", code)
	function := e.temp()
	e.line("  %s = call i64 @scute_function_new(i64 %s, i64 5, i64 1, i64 0, i64 1)", function, code)
	e.line("  store i64 %s, ptr %s", function, e.global("__import__"))
	mainName := e.taggedString("__main__")
	if info := e.modules["__main__"]; info != nil {
		object := e.newModuleObject(info)
		e.line("  store i64 %s, ptr @.scute_main_module", object)
		e.line("  call void @scute_sys_modules_put(i64 %s, i64 %s)", mainName, object)
	} else {
		dict := e.temp()
		e.line("  %s = call i64 @scute_dict_new(i64 0)", dict)
		dict = e.putModuleAttr(dict, "__name__", mainName)
		object := e.temp()
		e.line("  %s = call i64 @scute_module_new(i64 %s, i64 %s)", object, mainName, dict)
		e.line("  store i64 %s, ptr @.scute_main_module", object)
		e.line("  call void @scute_sys_modules_put(i64 %s, i64 %s)", mainName, object)
	}
}

// emitImportEpilogue copies the entry module's final globals into the
// __main__ module object registered in sys.modules.
func (e *emitter) emitImportEpilogue() {
	info := e.modules["__main__"]
	if info == nil {
		return
	}
	object := e.temp()
	e.line("  %s = load i64, ptr @.scute_main_module", object)
	e.finalizeModuleObject(info, object)
}
