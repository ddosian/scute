package native

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

// Scalar builtins: abs(), all() and any().
//
// abs() accepts integers (bool included, producing an int) and floats. The
// integer path re-tags through the checked tag helper, so the most negative
// representable integer raises OverflowError rather than wrapping. The float
// path clears the IEEE sign bit, which also turns -0.0 into 0.0 as CPython
// does.
//
// all() and any() consume the iterable through the shared iterator protocol and
// the shared truthiness helper, so every supported container participates.

func (e *emitter) emitBuiltinScalarSupport(m containerMessages) {
	text := `define internal i64 @scute_abs_value(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %is_int = icmp eq i64 %tag, 1
  %is_bool = icmp eq i64 %tag, 2
  %is_integer = or i1 %is_int, %is_bool
  %is_float = icmp eq i64 %tag, 5
  br i1 %is_integer, label %integer, label %check_float
check_float:
  br i1 %is_float, label %floating, label %bad
integer:
  %raw = ashr i64 %value, 3
  %negative = icmp slt i64 %raw, 0
  %flipped = sub i64 0, %raw
  %magnitude = select i1 %negative, i64 %flipped, i64 %raw
  %tagged = call i64 @scute_tag_int(i64 %magnitude)
  ret i64 %tagged
floating:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %number = load double, ptr %ptr
  %bits = bitcast double %number to i64
  %masked = and i64 %bits, 9223372036854775807
  %absolute = bitcast i64 %masked to double
  %ftagged = call i64 @scute_float_make(double %absolute)
  ret i64 %ftagged
bad:
  call void @scute_rt_error(ptr @@ABS_TYPE@@)
  unreachable
}

define internal i64 @scute_all_any(i64 %value, i64 %want_all) {
entry:
  %iter = call i64 @scute_get_iter(i64 %value)
  br label %loop
loop:
  %pair = call { i64, i64 } @scute_iter_next(i64 %iter)
  %elem = extractvalue { i64, i64 } %pair, 0
  %done = extractvalue { i64, i64 } %pair, 1
  %finished = icmp ne i64 %done, 0
  br i1 %finished, label %exhausted, label %body
body:
  %truth = call i64 @scute_truth_value(i64 %elem)
  %is_true = icmp ne i64 %truth, 0
  %is_all = icmp ne i64 %want_all, 0
  br i1 %is_all, label %all_body, label %any_body
all_body:
  br i1 %is_true, label %loop, label %false
any_body:
  br i1 %is_true, label %true, label %loop
exhausted:
  %shifted = shl i64 %want_all, 3
  %result = or i64 %shifted, 2
  ret i64 %result
false:
  ret i64 2
true:
  ret i64 10
}

`
	text = strings.ReplaceAll(text, "@@ABS_TYPE@@", m.absType)
	e.out.WriteString(text)
}

// emitAbsBuiltin lowers abs(x).
func (e *emitter) emitAbsBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("abs", instr); err != nil {
		return err
	}
	if len(instr.Call) != 1 {
		return fmt.Errorf("native: abs() with %d arguments is not supported yet", len(instr.Call))
	}
	value, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_abs_value(i64 %s)", value))
	return nil
}

// emitAllAnyBuiltin lowers all() and any(). wantAll is 1 for all() and 0 for
// any().
func (e *emitter) emitAllAnyBuiltin(instr *ir.Instruction, name string, wantAll int) error {
	if err := e.checkPositional(name, instr); err != nil {
		return err
	}
	if len(instr.Call) != 1 {
		return fmt.Errorf("native: %s() with %d arguments is not supported yet", name, len(instr.Call))
	}
	value, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_all_any(i64 %s, i64 %d)", value, wantAll))
	return nil
}
