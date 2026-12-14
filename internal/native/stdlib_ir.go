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
// P7.30 exposes a small, documented subset as native modules: sys, math, os and
// an importable builtins. Module objects use the same kind-21 layout as local
// modules. Constants are materialised into the module dictionary; functions are
// not first-class values yet, so LOAD_ATTR marks the result as a direct call and
// the emitter lowers it to a helper. This mirrors the existing built-in method
// rule: use stdlib functions directly, do not store them as values.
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
	// math functions are real function values in the module dictionary, so
	// they can be called directly, aliased, stored and passed.
	return e.loadObjectAttr(instr)
}

// ensureBuiltinModule emits the lazy construction of a built-in module object
// and returns its tagged value. The object is cached in a mutable global slot so
// repeated imports in different functions observe the same object.
func (e *emitter) ensureBuiltinModule(mod *stdlib.Module) (string, error) {
	slot := e.global(".builtin_module." + mod.Name)
	build := e.label("bmod_build")
	done := e.label("bmod_done")
	cached := e.temp()
	e.line("  %s = load i64, ptr %s", cached, slot)
	missing := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", missing, cached, tagNone)
	e.line("  br i1 %s, label %%%s, label %%%s", missing, build, done)
	e.line("%s:", build)
	dict, err := e.buildBuiltinModuleDict(mod)
	if err != nil {
		return "", err
	}
	name := e.taggedString(mod.Name)
	object := e.temp()
	e.line("  %s = call i64 @scute_module_new(i64 %s, i64 %s)", object, name, dict)
	e.line("  store i64 %s, ptr %s", object, slot)
	e.line("  br label %%%s", done)
	e.line("%s:", done)
	result := e.temp()
	e.line("  %s = load i64, ptr %s", result, slot)
	return result, nil
}

// buildBuiltinModuleDict materialises the module's constant entries. Function
// entries are deliberately absent: they are direct-call bindings, not values.
func (e *emitter) buildBuiltinModuleDict(mod *stdlib.Module) (string, error) {
	dict := e.temp()
	e.line("  %s = call i64 @scute_dict_new(i64 0)", dict)
	current := dict
	for _, entry := range mod.Entries {
		var value string
		switch {
		case entry.Kind == stdlib.Constant:
			constant, err := e.stdlibConstant(mod.Name, entry.Name)
			if err != nil {
				return "", err
			}
			value = constant
		case (mod.Name == "math" || mod.Name == "time") && entry.Kind == stdlib.Function:
			value = e.stdlibFunctionValue(mod.Name, entry.Name)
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
	if module == "time" {
		return 0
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
		return e.taggedString(hostPlatform()), nil
	case "sys.maxsize":
		return e.bigIntValue(big.NewInt(math.MaxInt64)), nil
	case "sys.byteorder":
		return e.taggedString("little"), nil
	case "sys.float_repr_style":
		return e.taggedString("short"), nil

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
		if runtime.GOOS == "windows" {
			return e.taggedString("nt"), nil
		}
		return e.taggedString("posix"), nil
	case "os.sep":
		if runtime.GOOS == "windows" {
			return e.taggedString(`\`), nil
		}
		return e.taggedString("/"), nil
	case "os.linesep":
		if runtime.GOOS == "windows" {
			return e.taggedString("\r\n"), nil
		}
		return e.taggedString("\n"), nil
	case "os.pathsep":
		if runtime.GOOS == "windows" {
			return e.taggedString(";"), nil
		}
		return e.taggedString(":"), nil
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
	switch runtime.GOOS {
	case "darwin":
		return "darwin"
	case "linux":
		return "linux"
	case "windows":
		return "win32"
	default:
		return runtime.GOOS
	}
}

// emitStdlibSupport emits the native math helpers. sqrt uses the LLVM
// intrinsic (an inline instruction on every supported target) and floor/ceil/
// trunc reuse the hand-written float helpers, so no libm symbol is required.
func (e *emitter) emitStdlibSupport(m containerMessages) {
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
  br i1 %%is_float, label %%floating, label %%bad
floating:
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%number2 = load double, ptr %%ptr
  ret double %%number2
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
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
  call void @scute_rt_error(ptr %s)
  unreachable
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
  call void @scute_rt_error(ptr %s)
  unreachable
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
		e.line("  call void @scute_rt_error(ptr %s)", arityError)
		e.line("  unreachable")
		e.line("}")
		e.line("")
	}
	e.emitTimeSupport()
}

func (e *emitter) emitTimeSupport() {
	arityError := e.str("TypeError: time function called with the wrong arguments")
	e.line("declare i64 @scute_rt_time_us()")
	for _, name := range []string{"time", "perf_counter", "monotonic"} {
		e.line("define internal i64 @scute_bind_time_%s(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {", name)
		e.line("entry:")
		e.line("  %%haskw = icmp ne i64 %%kwdict, 0")
		e.line("  %%badargc = icmp ne i32 %%argc, 0")
		e.line("  %%bad = or i1 %%haskw, %%badargc")
		e.line("  br i1 %%bad, label %%err, label %%ok")
		e.line("ok:")
		e.line("  %%us = call i64 @scute_rt_time_us()")
		e.line("  %%usf = sitofp i64 %%us to double")
		e.line("  %%secs = fdiv double %%usf, 1000000.0")
		e.line("  %%tagged = call i64 @scute_float_make(double %%secs)")
		e.line("  ret i64 %%tagged")
		e.line("err:")
		e.line("  call void @scute_rt_error(ptr %s)", arityError)
		e.line("  unreachable")
		e.line("}")
		e.line("")
	}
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
