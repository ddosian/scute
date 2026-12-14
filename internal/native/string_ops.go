package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// Lowering for strings, f-strings and the conversion builtins.
//
// Every string value the backend produces is tagged tag 4 and points at a
// NUL-terminated UTF-8 buffer, so BUILD_STRING is a chain of concatenations and
// FORMATTED_VALUE renders one field into a freshly allocated string. Rendered
// text comes from the shared representation writer, which is the single source
// of truth for how ints, floats, bools, None, strings and containers print.
//
// nativeBuiltin, the set of names lowered statically instead of loaded from a
// module global, lives here because these conversions extended it.

// nativeBuiltin reports whether name is a builtin the backend lowers
// statically. Everything else is loaded as a module global, so a program that
// assigns to one of these names shadows it for the whole compilation unit.
func nativeBuiltin(name string) bool {
	if nativeException(name) {
		return true
	}
	switch name {
	case "print", "len", "range", "dict", "set",
		"str", "repr", "bool", "int", "float", "type",
		"list", "tuple", "sorted", "sum", "min", "max",
		"enumerate", "zip", "reversed", "abs", "all", "any", "next":
		return true
	default:
		return false
	}
}

// F-string conversions as stored by the frontend: -1 means no conversion.
const (
	conversionNone  = -1
	conversionStr   = 's'
	conversionRepr  = 'r'
	conversionAscii = 'a'
)

// emptyString emits a tagged pointer to the module's interned empty string.
// Concatenating with it would work too, but returning the literal directly
// keeps f"" and str() allocation-free.
func (e *emitter) emptyString() string {
	pointer := e.temp()
	e.line("  %s = ptrtoint ptr %s to i64", pointer, e.str(""))
	return fmt.Sprintf("or i64 %s, %d", pointer, tagStr)
}

// buildString concatenates the parts of an f-string in order. Parts are
// already strings (literals or FORMATTED_VALUE results), so nesting is handled
// by the inner instruction before the outer concatenation runs.
func (e *emitter) buildString(instr *ir.Instruction) error {
	if len(instr.Results) == 0 || instr.Results[0] == nil {
		return fmt.Errorf("native: BUILD_STRING has no result")
	}
	if len(instr.Args) == 0 {
		e.assign(instr, e.emptyString())
		return nil
	}
	current, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	for i := 1; i < len(instr.Args); i++ {
		next, err := e.arg(instr, i)
		if err != nil {
			return err
		}
		joined := e.temp()
		e.line("  %s = call i64 @scute_str_concat(i64 %s, i64 %s)", joined, current, next)
		current = joined
	}
	e.assign(instr, "i64 "+current)
	return nil
}

// formattedValue renders one replacement field. The format spec, when present,
// is checked at run time: this backend supports only the empty spec and says so
// instead of ignoring a non-empty one and printing the unconverted value.
func (e *emitter) formattedValue(instr *ir.Instruction) error {
	if len(instr.Args) < 1 || instr.Args[0] == nil {
		return fmt.Errorf("native: FORMATTED_VALUE has no value")
	}
	if len(instr.Args) > 2 {
		return fmt.Errorf("native: FORMATTED_VALUE with %d arguments is not supported yet", len(instr.Args))
	}
	value, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	if len(instr.Args) == 2 {
		if instr.Args[1] == nil {
			return fmt.Errorf("native: FORMATTED_VALUE has no format spec")
		}
		spec, err := e.value(instr.Args[1])
		if err != nil {
			return err
		}
		e.line("  call void @scute_format_check(i64 %s)", spec)
	}
	switch instr.Int {
	case conversionNone, conversionStr:
		e.assign(instr, fmt.Sprintf("call i64 @scute_str_value(i64 %s, i64 0)", value))
	case conversionRepr:
		e.assign(instr, fmt.Sprintf("call i64 @scute_str_value(i64 %s, i64 1)", value))
	case conversionAscii:
		e.assign(instr, fmt.Sprintf("call i64 @scute_ascii_value(i64 %s)", value))
	default:
		return fmt.Errorf("native: f-string conversion %d is not supported yet", instr.Int)
	}
	return nil
}

// emitStr lowers str(): no argument is the empty string, one argument converts
// through str semantics (strings unchanged, containers and scalars as printed).
func (e *emitter) emitStrBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("str", instr); err != nil {
		return err
	}
	switch len(instr.Call) {
	case 0:
		e.assign(instr, e.emptyString())
		return nil
	case 1:
		value, err := e.value(instr.Call[0].Value)
		if err != nil {
			return err
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_str_value(i64 %s, i64 0)", value))
		return nil
	default:
		return fmt.Errorf("native: str() with %d arguments is not supported yet", len(instr.Call))
	}
}

// emitRepr lowers repr(): strings are quoted and escaped, containers recurse.
func (e *emitter) emitReprBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("repr", instr); err != nil {
		return err
	}
	if len(instr.Call) != 1 {
		return fmt.Errorf("native: repr() with %d arguments is not supported yet", len(instr.Call))
	}
	value, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_str_value(i64 %s, i64 1)", value))
	return nil
}

// emitBool lowers bool(): no argument is False, one argument uses the existing
// container-aware truthiness.
func (e *emitter) emitBoolBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("bool", instr); err != nil {
		return err
	}
	switch len(instr.Call) {
	case 0:
		e.assign(instr, fmt.Sprintf("i64 %d", tagBool))
		return nil
	case 1:
		value, err := e.value(instr.Call[0].Value)
		if err != nil {
			return err
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_truth_tagged(i64 %s)", value))
		return nil
	default:
		return fmt.Errorf("native: bool() with %d arguments is not supported yet", len(instr.Call))
	}
}

// emitInt lowers int(): no argument is 0, one argument converts numbers and
// decimal strings, and anything else raises an explicit TypeError.
func (e *emitter) emitIntBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("int", instr); err != nil {
		return err
	}
	switch len(instr.Call) {
	case 0:
		e.assign(instr, fmt.Sprintf("i64 %d", tagInt))
		return nil
	case 1:
		value, err := e.value(instr.Call[0].Value)
		if err != nil {
			return err
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_int_from_value(i64 %s)", value))
		return nil
	default:
		return fmt.Errorf("native: int() with %d arguments is not supported yet", len(instr.Call))
	}
}

// emitFloat lowers float(): no argument is 0.0, one argument promotes numbers
// or parses a decimal string, and anything else raises an explicit TypeError.
func (e *emitter) emitFloatBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("float", instr); err != nil {
		return err
	}
	switch len(instr.Call) {
	case 0:
		e.assign(instr, "call i64 @scute_float_make(double 0.0)")
		return nil
	case 1:
		value, err := e.value(instr.Call[0].Value)
		if err != nil {
			return err
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_float_from_value(i64 %s)", value))
		return nil
	default:
		return fmt.Errorf("native: float() with %d arguments is not supported yet", len(instr.Call))
	}
}
