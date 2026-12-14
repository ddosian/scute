package native

import "strings"

// Big-integer numeric integration emitted as target-independent LLVM IR.
//
// The representation and its invariants are documented in bigint_ir.go. This
// file owns the operation set that P7.26 adds on top of literals and
// add/subtract/multiply and assembles it from the helper files:
//
//   - bigint_bitwise_ir.go:  &, |, ^, ~;
//   - bigint_shift_ir.go:    << and arithmetic >>;
//   - bigint_division_ir.go: floor division and modulo;
//   - bigint_convert_ir.go:  int(str) and float(bigint);
//   - bigint_pow_ir.go:      power by repeated squaring;
//   - bigint_numeric_ir.go:  scute_numeric_binary, which routes every integer
//     binary operator through the exact integer layer, promoting to a big
//     integer whenever the tagged payload cannot represent the result.
//
// All operations allocate fresh objects, demote results that fit the 61-bit
// tagged payload, and raise explicit runtime errors for zero divisors,
// negative shift counts and results beyond the documented size limit. Nothing
// here silently wraps or truncates. Mixed big-integer/float arithmetic is
// promoted through scute_binary_value, and exact comparisons plus integer true
// division live in exact_numeric_ir.go.

func (e *emitter) emitBigIntOpsSupport(_ containerMessages) {
	e.emitBigIntText(bigIntBitwiseIR)
	e.emitBigIntText(bigIntShiftIR)
	e.emitBigIntText(bigIntDivisionIR)
	e.emitBigIntText(bigIntConvertIR)
	e.emitBigIntText(bigIntPowIR)
	e.emitBigIntText(bigIntNumericIR)
}

// emitBigIntText substitutes the interned diagnostics and appends one helper
// group to the module.
func (e *emitter) emitBigIntText(text string) {
	text = strings.ReplaceAll(text, "@@OPERAND@@", e.msgs.bigOperand)
	text = strings.ReplaceAll(text, "@@DIVZERO@@", e.msgs.bigDivZero)
	text = strings.ReplaceAll(text, "@@SHIFTNEG@@", e.msgs.bigShiftNegative)
	text = strings.ReplaceAll(text, "@@SHIFTHUGE@@", e.msgs.bigShiftTooLarge)
	text = strings.ReplaceAll(text, "@@POWNEG@@", e.msgs.bigPowNegative)
	text = strings.ReplaceAll(text, "@@POWHUGE@@", e.msgs.bigPowTooLarge)
	text = strings.ReplaceAll(text, "@@FLOATTOOBIG@@", e.msgs.bigFloatTooLarge)
	text = strings.ReplaceAll(text, "@@INTLITERAL@@", e.msgs.intLiteral)
	e.out.WriteString(text)
}
