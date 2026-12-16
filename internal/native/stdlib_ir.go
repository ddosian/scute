package native

import (
	"fmt"
	"math"
	"math/big"
	"runtime"
	"strings"

	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/stdlib"
)

// Built-in standard-library modules.
//
// P7.30/P11 expose a documented subset as native modules: sys, math, os, time,
// builtins and the _sdl2 FFI binding. Module objects use the same kind-21 layout
// as local modules. Constants are materialised into the module dictionary;
// math/time/os/FFI functions are first-class function values backed by generated
// binders, while builtins functions are lowered as direct-call bindings.
//
// The registry lives in internal/stdlib so the compiler can resolve imports and
// validate from-import names without depending on the native emitter.

func stdlibCallName(module, name string) string {
	if module == "builtins" {
		return name
	}
	return module + "." + name
}

// loadStdlibAttr handles LOAD_ATTR on a statically known built-in module.
func (e *emitter) loadStdlibAttr(mod *stdlib.Module, instr *ir.Instruction) error {
	if mod.Name == "os" && instr.Name == "path" {
		value, err := e.ensureModule("os.path")
		if err != nil {
			return err
		}
		e.assign(instr, "i64 "+value)
		return nil
	}
	if mod.Name == "builtins" && instr.Name == "__import__" {
		// __import__ is prebound as a real function value, so builtins.__import__
		// supports both direct calls and aliasing.
		return e.loadObjectAttr(instr)
	}
	entry, ok := mod.Entry(instr.Name)
	if !ok {
		// A module always exposes its namespace as __dict__, even when the
		// documented subset does not list it as a constant entry.
		if instr.Name == "__dict__" {
			return e.loadObjectAttr(instr)
		}
		return fmt.Errorf("native: %s.%s is not supported yet; it is not in the documented standard-library subset", mod.Name, instr.Name)
	}
	if entry.Kind == stdlib.Constant {
		return e.loadObjectAttr(instr)
	}
	if mod.Name == "builtins" {
		result := instr.Results[0]
		if use := e.uses[result.ID]; use == nil || use.callee == 0 || use.other > 0 {
			return fmt.Errorf("native: builtins.%s as a value is not supported; call it directly", instr.Name)
		}
		e.builtin[result.ID] = stdlibCallName(mod.Name, instr.Name)
		e.assign(instr, "i64 0")
		return nil
	}
	if mod.Name == "os" {
		e.markPlatform()
	}
	if mod.RequiresFFI {
		e.markFFI()
	}
	// math, time, os and FFI binding functions are real function values in the
	// module dictionary, so they can be called directly, aliased, stored and
	// passed.
	return e.loadObjectAttr(instr)
}

// ensureBuiltinModule emits the lazy construction of a built-in module object
// and returns its tagged value. The object is cached in a mutable global slot so
// repeated imports in different functions observe the same object.
func (e *emitter) ensureBuiltinModule(mod *stdlib.Module) (string, error) {
	if mod.Name == "os" {
		e.markPlatform()
	}
	if mod.RequiresFFI {
		e.markFFI()
	}
	slot := e.global(".builtin_module." + mod.Name)
	check := e.label("bmod_check")
	build := e.label("bmod_build")
	loaded := e.label("bmod_loaded")
	overrideHit := e.label("bmod_override")
	done := e.label("bmod_done")
	name := e.taggedString(mod.Name)

	// Honor a sys.modules override before the built-in cache. sys.modules
	// itself is created without calling ensureBuiltinModule, so building sys
	// never recurses into this path.
	override := e.temp()
	e.line("  %s = call i64 @scute_sys_modules_lookup(i64 %s)", override, name)
	hasOverride := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", hasOverride, override)
	e.line("  br i1 %s, label %%%s, label %%%s", hasOverride, overrideHit, check)
	e.line("%s:", overrideHit)
	e.line("  br label %%%s", done)

	e.line("%s:", check)
	cached := e.temp()
	e.line("  %s = load i64, ptr %s", cached, slot)
	missing := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", missing, cached, tagNone)
	e.line("  br i1 %s, label %%%s, label %%%s", missing, build, loaded)
	e.line("%s:", loaded)
	e.line("  br label %%%s", done)

	e.line("%s:", build)
	dict, err := e.buildBuiltinModuleDict(mod)
	if err != nil {
		return "", err
	}
	object := ""
	failed := ""
	built := build
	if mod.RequiresFFI {
		// Eager library/symbol resolution runs inside buildBuiltinModuleDict.
		// If it raised a catchable ImportError, abort module construction
		// without caching a partial/synthetic module object.
		pending := e.temp()
		e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
		raised := e.temp()
		e.line("  %s = icmp ne i64 %s, 0", raised, pending)
		okLabel := e.label("bmod_ffi_ok")
		failed = e.label("bmod_ffi_failed")
		e.line("  br i1 %s, label %%%s, label %%%s", raised, failed, okLabel)
		e.line("%s:", okLabel)
		built = okLabel
	}
	object = e.temp()
	e.line("  %s = call i64 @scute_module_new(i64 %s, i64 %s)", object, name, dict)
	e.line("  call void @scute_sys_modules_put(i64 %s, i64 %s)", name, object)
	e.line("  store i64 %s, ptr %s", object, slot)
	e.line("  br label %%%s", done)
	if mod.RequiresFFI {
		e.line("%s:", failed)
		e.line("  br label %%%s", done)
	}

	e.line("%s:", done)
	result := e.temp()
	if mod.RequiresFFI {
		e.line("  %s = phi i64 [ %s, %%%s ], [ %s, %%%s ], [ %s, %%%s ], [ %d, %%%s ]",
			result, override, overrideHit, cached, loaded, object, built, tagNone, failed)
	} else {
		e.line("  %s = phi i64 [ %s, %%%s ], [ %s, %%%s ], [ %s, %%%s ]",
			result, override, overrideHit, cached, loaded, object, built)
	}
	return result, nil
}

// buildBuiltinModuleDict materialises the module's constant entries. Function
// entries are deliberately absent: they are direct-call bindings, not values.
func (e *emitter) buildBuiltinModuleDict(mod *stdlib.Module) (string, error) {
	if mod.RequiresFFI {
		// Resolve the binding's library and symbols eagerly before populating
		// the module. Failure sets the cooperative ImportError channel; the
		// caller detects it and aborts module creation.
		e.emitFFIInitCall(mod.Name)
	}
	dict := e.temp()
	e.line("  %s = call i64 @scute_dict_new(i64 0)", dict)
	current := dict
	for _, entry := range mod.Entries {
		if mod.Name == "os" && entry.Name == "path" {
			// os.path is the embedded posixpath module; LOAD_ATTR and
			// from os import path emit it directly rather than as a constant.
			continue
		}
		var value string
		switch {
		case entry.Kind == stdlib.Constant:
			constant, err := e.stdlibConstant(mod.Name, entry.Name)
			if err != nil {
				return "", err
			}
			value = constant
		case mod.RequiresFFI && entry.Kind == stdlib.Function:
			if !e.usesFFI {
				// The loader stub raised ImportError; the dictionary contents
				// are never observed. Skip binder references so non-FFI builds
				// do not need the wrappers linked.
				continue
			}
			value = e.stdlibFunctionValue(mod.Name, entry.Name)
		case (mod.Name == "math" || mod.Name == "time" || mod.Name == "os") && entry.Kind == stdlib.Function:
			value = e.stdlibFunctionValue(mod.Name, entry.Name)
		case mod.Name == "builtins" && entry.Name == "__import__":
			value = e.temp()
			e.line("  %s = load i64, ptr %s", value, e.global("__import__"))
		default:
			// builtins functions are direct-call bindings, not values; os has
			// no functions. They are handled by LOAD_ATTR.
			continue
		}
		value = e.normalizeValue(value)
		key := e.taggedString(entry.Name)
		next := e.temp()
		e.line("  %s = call i64 @scute_dict_put(i64 %s, i64 %s, i64 %s)", next, current, key, value)
		current = next
	}
	return current, nil
}

// normalizeValue turns a constant expression into an SSA temporary so callers
// can use it where LLVM requires a value token.
func (e *emitter) normalizeValue(expression string) string {
	if strings.HasPrefix(expression, "i64 ") {
		value := e.temp()
		e.line("  %s = add i64 0, %s", value, strings.TrimPrefix(expression, "i64 "))
		return value
	}
	if strings.HasPrefix(expression, "call ") {
		value := e.temp()
		e.line("  %s = %s", value, expression)
		return value
	}
	return expression
}

// stdlibFunctionValue builds a first-class function value for a math function.
// The value points at a small generated binder, so storing, aliasing and
// passing the function works like any other function value.
func (e *emitter) stdlibFunctionValue(module, name string) string {
	arity := stdlibArity(module, name)
	code := e.temp()
	e.line("  %s = ptrtoint ptr @scute_bind_%s_%s to i64", code, module, name)
	value := e.temp()
	e.line("  %s = call i64 @scute_function_new(i64 %s, i64 %d, i64 1, i64 0, i64 %d)",
		value, code, arity, arity)
	return value
}

func stdlibArity(module, name string) int {
	if module == "_sdl2" {
		if arity, ok := ffiPythonArity(module, name); ok {
			return arity
		}
		return sdlHelperArity(name)
	}
	if module == "time" {
		if name == "sleep" {
			return 1
		}
		return 0
	}
	if module == "os" {
		return osArity(name)
	}
	if module == "math" {
		return mathFunctionArity(name)
	}
	if name == "copysign" {
		return 2
	}
	return 1
}

// stdlibConstant returns the tagged value of one documented module constant.
func (e *emitter) stdlibConstant(module, name string) (string, error) {
	switch module + "." + name {
	case "sys.__name__":
		return e.taggedString("sys"), nil
	case "sys.__doc__":
		return e.taggedString("Scute native sys subset"), nil
	case "sys.version":
		return e.taggedString("3.12.0 (Scute native)"), nil
	case "sys.version_info":
		return e.versionInfoTuple(), nil
	case "sys.platform":
		return e.taggedString(hostPlatformFor(e.target)), nil
	case "sys.maxsize":
		return e.bigIntValue(big.NewInt(math.MaxInt64)), nil
	case "sys.byteorder":
		return e.taggedString("little"), nil
	case "sys.float_repr_style":
		return e.taggedString("short"), nil
	case "sys.path":
		return e.sysPathList(), nil
	case "sys.modules":
		return "call i64 @scute_sys_modules_dict()", nil
	case "sys.argv":
		return "call i64 @scute_build_argv()", nil
	case "sys.stdin":
		e.markPlatform()
		return "call i64 @scute_sys_stream(i64 0)", nil
	case "sys.stdout":
		e.markPlatform()
		return "call i64 @scute_sys_stream(i64 1)", nil
	case "sys.stderr":
		e.markPlatform()
		return "call i64 @scute_sys_stream(i64 2)", nil

	case "math.__name__":
		return e.taggedString("math"), nil
	case "math.__doc__":
		return e.taggedString("Scute native math subset"), nil
	case "math.pi":
		return e.floatBitsValue(math.Float64bits(math.Pi)), nil
	case "math.e":
		return e.floatBitsValue(math.Float64bits(math.E)), nil
	case "math.tau":
		return e.floatBitsValue(math.Float64bits(2 * math.Pi)), nil
	case "math.inf":
		return e.floatBitsValue(math.Float64bits(math.Inf(1))), nil
	case "math.nan":
		return e.floatBitsValue(math.Float64bits(math.NaN())), nil

	case "os.__name__":
		return e.taggedString("os"), nil
	case "os.__doc__":
		return e.taggedString("Scute native os subset"), nil
	case "os.name":
		if targetOS(e.target) == "windows" {
			return e.taggedString("nt"), nil
		}
		return e.taggedString("posix"), nil
	case "os.sep":
		if targetOS(e.target) == "windows" {
			return e.taggedString(`\`), nil
		}
		return e.taggedString("/"), nil
	case "os.linesep":
		if targetOS(e.target) == "windows" {
			return e.taggedString("\r\n"), nil
		}
		return e.taggedString("\n"), nil
	case "os.pathsep":
		if targetOS(e.target) == "windows" {
			return e.taggedString(";"), nil
		}
		return e.taggedString(":"), nil
	case "os.environ":
		e.markPlatform()
		return "call i64 @scute_os_environ_object()", nil
	case "os.curdir":
		return e.taggedString("."), nil
	case "os.pardir":
		return e.taggedString(".."), nil

	case "time.__name__":
		return e.taggedString("time"), nil
	case "time.__doc__":
		return e.taggedString("Scute native time subset"), nil

	case "builtins.__name__":
		return e.taggedString("builtins"), nil
	case "builtins.__doc__":
		return e.taggedString("Scute native builtins subset"), nil

	case "_sdl2.__name__":
		return e.taggedString("_sdl2"), nil
	case "_sdl2.__doc__":
		return e.taggedString("Scute native SDL2 FFI binding subset"), nil
	case "_sdl2.SDL_PIXELFORMAT_RGBA32":
		return fmt.Sprintf("i64 %d", (int64(0x16762004)<<3)|tagInt), nil
	}
	return "", fmt.Errorf("native: no value for standard-library constant %s.%s", module, name)
}

func (e *emitter) floatBitsValue(bits uint64) string {
	return fmt.Sprintf("call i64 @scute_rt_float_from_bits(i64 %d)", int64(bits))
}

func (e *emitter) versionInfoTuple() string {
	tuple := e.temp()
	e.line("  %s = call i64 @scute_tuple_new(i64 5)", tuple)
	values := []string{
		fmt.Sprintf("%d", (3<<3)|tagInt),
		fmt.Sprintf("%d", (12<<3)|tagInt),
		fmt.Sprintf("%d", (0<<3)|tagInt),
		e.taggedString("final"),
		fmt.Sprintf("%d", (0<<3)|tagInt),
	}
	for index, value := range values {
		e.line("  call void @scute_tuple_init(i64 %s, i64 %d, i64 %s)", tuple, index, value)
	}
	return tuple
}

func hostPlatform() string {
	return hostPlatformFor(Target{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH})
}

func targetOS(target Target) string {
	if target.GOOS == "" {
		return runtime.GOOS
	}
	return target.GOOS
}

func hostPlatformFor(target Target) string {
	switch targetOS(target) {
	case "darwin":
		return "darwin"
	case "linux":
		return "linux"
	case "windows":
		return "win32"
	default:
		return targetOS(target)
	}
}

// sysPathList materialises the compiled program's effective search path as a
// mutable Python list. Mutating this runtime list does not change compile-time
// module resolution: imports were already resolved to modules compiled into
// the artifact.
func (e *emitter) sysPathList() string {
	paths := e.program.SearchPaths
	if paths == nil {
		paths = []string{}
	}
	list := e.temp()
	e.line("  %s = call i64 @scute_list_new(i64 %d)", list, len(paths))
	for index, dir := range paths {
		e.line("  call void @scute_list_init(i64 %s, i64 %d, i64 %s)", list, index, e.taggedString(dir))
	}
	return list
}

// emitStdlibSupport emits the native math helpers. sqrt uses the LLVM
// intrinsic (an inline instruction on every supported target) and floor/ceil/
// trunc reuse the hand-written float helpers, so no libm symbol is required.
func (e *emitter) emitStdlibSupport(m containerMessages) {
	e.emitDynamicImportSupport()
	badType := e.str("TypeError: must be real number")
	domainError := e.str("ValueError: math domain error")

	fmt.Fprintf(&e.out, `declare double @llvm.sqrt.f64(double)

define internal double @scute_math_arg(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%is_int = icmp eq i64 %%tag, 1
  %%is_bool = icmp eq i64 %%tag, 2
  %%is_integer = or i1 %%is_int, %%is_bool
  br i1 %%is_integer, label %%integer, label %%check_float
integer:
  %%raw = ashr i64 %%value, 3
  %%number = sitofp i64 %%raw to double
  ret double %%number
check_float:
  %%is_float = icmp eq i64 %%tag, 5
  br i1 %%is_float, label %%floating, label %%check_big
floating:
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%number2 = load double, ptr %%ptr
  ret double %%number2
check_big:
  %%is_obj = icmp eq i64 %%tag, 0
  br i1 %%is_obj, label %%big_check, label %%bad
big_check:
  %%big_raw = call i64 @scute_is_bigint(i64 %%value)
  %%is_big = icmp ne i64 %%big_raw, 0
  br i1 %%is_big, label %%big, label %%bad
big:
  %%tagged_big = call i64 @scute_bigint_to_float(i64 %%value)
  %%baddr = and i64 %%tagged_big, -8
  %%bptr = inttoptr i64 %%baddr to ptr
  %%bnumber = load double, ptr %%bptr
  ret double %%bnumber
bad:
  call void @scute_raise(ptr %s)
  ret double 0.0
}

define internal i64 @scute_math_float(double %%value) {
entry:
  %%tagged = call i64 @scute_float_make(double %%value)
  ret i64 %%tagged
}

define internal i64 @scute_math_sqrt(i64 %%value) {
entry:
  %%number = call double @scute_math_arg(i64 %%value)
  %%negative = fcmp olt double %%number, 0.0
  br i1 %%negative, label %%domain, label %%ok
ok:
  %%result = call double @llvm.sqrt.f64(double %%number)
  %%tagged = call i64 @scute_math_float(double %%result)
  ret i64 %%tagged
domain:
  call void @scute_raise(ptr %s)
  ret i64 3
}

define internal i64 @scute_math_fabs(i64 %%value) {
entry:
  %%number = call double @scute_math_arg(i64 %%value)
  %%bits = bitcast double %%number to i64
  %%masked = and i64 %%bits, 9223372036854775807
  %%absolute = bitcast i64 %%masked to double
  %%tagged = call i64 @scute_math_float(double %%absolute)
  ret i64 %%tagged
}

define internal i64 @scute_math_int_result(double %%value) {
entry:
  %%nan = fcmp uno double %%value, %%value
  %%high = fcmp oge double %%value, 1152921504606846976.0
  %%low = fcmp olt double %%value, -1152921504606846976.0
  %%bad0 = or i1 %%nan, %%high
  %%bad_value = or i1 %%bad0, %%low
  br i1 %%bad_value, label %%bad, label %%convert
convert:
  %%integer = fptosi double %%value to i64
  %%tagged = call i64 @scute_tag_int(i64 %%integer)
  ret i64 %%tagged
bad:
  call void @scute_raise(ptr %s)
  ret i64 3
}

define internal i64 @scute_math_floor(i64 %%value) {
entry:
  %%number = call double @scute_math_arg(i64 %%value)
  %%rounded = call double @scute_float_floor(double %%number)
  %%tagged = call i64 @scute_math_int_result(double %%rounded)
  ret i64 %%tagged
}

define internal i64 @scute_math_ceil(i64 %%value) {
entry:
  %%number = call double @scute_math_arg(i64 %%value)
  %%rounded = call double @scute_float_ceil(double %%number)
  %%tagged = call i64 @scute_math_int_result(double %%rounded)
  ret i64 %%tagged
}

define internal i64 @scute_math_trunc(i64 %%value) {
entry:
  %%number = call double @scute_math_arg(i64 %%value)
  %%rounded = call double @scute_float_trunc(double %%number)
  %%tagged = call i64 @scute_math_int_result(double %%rounded)
  ret i64 %%tagged
}

define internal i64 @scute_math_isnan(i64 %%value) {
entry:
  %%number = call double @scute_math_arg(i64 %%value)
  %%unordered = fcmp uno double %%number, %%number
  %%raw = zext i1 %%unordered to i64
  %%shifted = shl i64 %%raw, 3
  %%tagged = or i64 %%shifted, 2
  ret i64 %%tagged
}

define internal i64 @scute_math_isinf(i64 %%value) {
entry:
  %%number = call double @scute_math_arg(i64 %%value)
  %%bits = bitcast double %%number to i64
  %%magnitude = and i64 %%bits, 9223372036854775807
  %%infinite = icmp eq i64 %%magnitude, 9218868437227405312
  %%raw = zext i1 %%infinite to i64
  %%shifted = shl i64 %%raw, 3
  %%tagged = or i64 %%shifted, 2
  ret i64 %%tagged
}

define internal i64 @scute_math_copysign(i64 %%left, i64 %%right) {
entry:
  %%left_number = call double @scute_math_arg(i64 %%left)
  %%right_number = call double @scute_math_arg(i64 %%right)
  %%left_bits = bitcast double %%left_number to i64
  %%right_bits = bitcast double %%right_number to i64
  %%left_magnitude = and i64 %%left_bits, 9223372036854775807
  %%right_sign = and i64 %%right_bits, -9223372036854775808
  %%combined = or i64 %%left_magnitude, %%right_sign
  %%result = bitcast i64 %%combined to double
  %%tagged = call i64 @scute_math_float(double %%result)
  ret i64 %%tagged
}
`, badType, domainError, e.str("OverflowError: math result is not a finite integer"))

	arityError := e.str("TypeError: math function called with the wrong arguments")
	for _, spec := range mathFunctions {
		e.line("define internal i64 @scute_bind_math_%s(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {", spec.name)
		e.line("entry:")
		e.line("  %%haskw = icmp ne i64 %%kwdict, 0")
		e.line("  %%badargc = icmp ne i32 %%argc, %d", spec.arity)
		e.line("  %%bad = or i1 %%haskw, %%badargc")
		e.line("  br i1 %%bad, label %%err, label %%ok")
		e.line("ok:")
		e.line("  %%a0 = load i64, ptr %%argv")
		if spec.arity == 2 {
			e.line("  %%a1p = getelementptr i64, ptr %%argv, i64 1")
			e.line("  %%a1 = load i64, ptr %%a1p")
			e.line("  %%result = call i64 @scute_math_%s(i64 %%a0, i64 %%a1)", spec.name)
		} else {
			e.line("  %%result = call i64 @scute_math_%s(i64 %%a0)", spec.name)
		}
		e.line("  ret i64 %%result")
		e.line("err:")
		e.line("  call void @scute_raise(ptr %s)", arityError)
		e.line("  ret i64 3")
		e.line("}")
		e.line("")
	}
	if e.usesMath {
		e.emitMathExtendedSupport()
	}
	e.emitTimeSupport()
	e.emitOSSupport()
	e.emitFFISupport()
}

func (e *emitter) emitTimeSupport() {
	arityError := e.str("TypeError: time function called with the wrong arguments")
	sleepArity := e.str("TypeError: time.sleep() takes exactly one argument")
	e.bytesIR(`declare i64 @scute_rt_time_us()
declare i64 @scute_rt_time_ns()
declare i64 @scute_rt_monotonic_ns()
declare void @scute_rt_sleep_ns(i64)

define internal i64 @scute_time_tag_ns(i64 %value) {
entry:
  %high = icmp sgt i64 %value, 1152921504606846975
  %low = icmp slt i64 %value, -1152921504606846976
  %big = or i1 %high, %low
  br i1 %big, label %promote, label %small
small:
  %tagged = call i64 @scute_tag_int(i64 %value)
  ret i64 %tagged
promote:
  %bigvalue = call i64 @scute_bigint_from_raw(i64 %value)
  ret i64 %bigvalue
}

define internal i64 @scute_bind_time_time(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %haskw = icmp ne i64 %kwdict, 0
  %badargc = icmp ne i32 %argc, 0
  %bad = or i1 %haskw, %badargc
  br i1 %bad, label %err, label %ok
ok:
  %us = call i64 @scute_rt_time_us()
  %usf = sitofp i64 %us to double
  %secs = fdiv double %usf, 1000000.0
  %tagged = call i64 @scute_float_make(double %secs)
  ret i64 %tagged
err:
  call void @scute_rt_error(ptr @@ARITY@@)
  unreachable
}

define internal i64 @scute_bind_time_perf_counter(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %haskw = icmp ne i64 %kwdict, 0
  %badargc = icmp ne i32 %argc, 0
  %bad = or i1 %haskw, %badargc
  br i1 %bad, label %err, label %ok
ok:
  %ns = call i64 @scute_rt_monotonic_ns()
  %nsf = sitofp i64 %ns to double
  %secs = fdiv double %nsf, 1000000000.0
  %tagged = call i64 @scute_float_make(double %secs)
  ret i64 %tagged
err:
  call void @scute_rt_error(ptr @@ARITY@@)
  unreachable
}

define internal i64 @scute_bind_time_monotonic(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %haskw = icmp ne i64 %kwdict, 0
  %badargc = icmp ne i32 %argc, 0
  %bad = or i1 %haskw, %badargc
  br i1 %bad, label %err, label %ok
ok:
  %ns = call i64 @scute_rt_monotonic_ns()
  %nsf = sitofp i64 %ns to double
  %secs = fdiv double %nsf, 1000000000.0
  %tagged = call i64 @scute_float_make(double %secs)
  ret i64 %tagged
err:
  call void @scute_rt_error(ptr @@ARITY@@)
  unreachable
}

define internal i64 @scute_bind_time_sleep(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %haskw = icmp ne i64 %kwdict, 0
  %badargc = icmp ne i32 %argc, 1
  %bad = or i1 %haskw, %badargc
  br i1 %bad, label %err, label %ok
ok:
  %a0p = getelementptr i64, ptr %argv, i64 0
  %a0 = load i64, ptr %a0p
  %seconds = call double @scute_math_arg(i64 %a0)
  %negative = fcmp olt double %seconds, 0.0
  %clamped0 = select i1 %negative, double 0.0, double %seconds
  %huge = fcmp ogt double %clamped0, 1.0e9
  %clamped = select i1 %huge, double 1.0e9, double %clamped0
  %nanos_d = fmul double %clamped, 1.0e9
  %nanos = fptosi double %nanos_d to i64
  call void @scute_rt_sleep_ns(i64 %nanos)
  ret i64 3
err:
  call void @scute_rt_error(ptr @@SLEEPARITY@@)
  unreachable
}

define internal i64 @scute_bind_time_time_ns(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %haskw = icmp ne i64 %kwdict, 0
  %badargc = icmp ne i32 %argc, 0
  %bad = or i1 %haskw, %badargc
  br i1 %bad, label %err, label %ok
ok:
  %ns = call i64 @scute_rt_time_ns()
  %tagged = call i64 @scute_time_tag_ns(i64 %ns)
  ret i64 %tagged
err:
  call void @scute_rt_error(ptr @@ARITY@@)
  unreachable
}

define internal i64 @scute_bind_time_perf_counter_ns(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %haskw = icmp ne i64 %kwdict, 0
  %badargc = icmp ne i32 %argc, 0
  %bad = or i1 %haskw, %badargc
  br i1 %bad, label %err, label %ok
ok:
  %ns = call i64 @scute_rt_monotonic_ns()
  %tagged = call i64 @scute_time_tag_ns(i64 %ns)
  ret i64 %tagged
err:
  call void @scute_rt_error(ptr @@ARITY@@)
  unreachable
}

define internal i64 @scute_bind_time_monotonic_ns(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %haskw = icmp ne i64 %kwdict, 0
  %badargc = icmp ne i32 %argc, 0
  %bad = or i1 %haskw, %badargc
  br i1 %bad, label %err, label %ok
ok:
  %ns = call i64 @scute_rt_monotonic_ns()
  %tagged = call i64 @scute_time_tag_ns(i64 %ns)
  ret i64 %tagged
err:
  call void @scute_rt_error(ptr @@ARITY@@)
  unreachable
}
`, "@@ARITY@@", arityError, "@@SLEEPARITY@@", sleepArity)
}

// mathFunctions is the fixed binder order for math function values.
var mathFunctions = []struct {
	name  string
	arity int
}{
	{"sqrt", 1},
	{"fabs", 1},
	{"floor", 1},
	{"ceil", 1},
	{"trunc", 1},
	{"isnan", 1},
	{"isinf", 1},
	{"copysign", 2},
}
