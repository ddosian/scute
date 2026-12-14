package optimizer

import (
	"math"
	"math/big"

	"github.com/ddosian/scute/internal/ir"
)

// foldFloatBinary folds operations whose operands are already floats.
//
// The boundary is deliberately conservative and matches the native runtime:
// operands and results must be finite; true division and floor division/modulo
// refuse a zero divisor; floor division/modulo also refuse non-finite operands
// and a subnormal divisor, because the runtime raises explicit errors for
// those instead of returning a Python value. Power uses the same exact
// rational path as the runtime for bounded integer exponents; larger exponents
// use a different fallback in the runtime and are left dynamic.
func foldFloatBinary(op ir.BinaryOp, left, right float64) (ir.Literal, bool) {
	if !finiteFloat(left) || !finiteFloat(right) {
		return ir.Literal{}, false
	}
	if op == ir.BinaryPow {
		return foldFloatPowFloatExponent(left, right)
	}
	var result float64
	switch op {
	case ir.BinaryAdd:
		result = left + right
	case ir.BinarySub:
		result = left - right
	case ir.BinaryMult:
		result = left * right
	case ir.BinaryDiv:
		if right == 0 {
			return ir.Literal{}, false
		}
		result = left / right
	case ir.BinaryMod:
		if right == 0 {
			return ir.Literal{}, false
		}
		mod, _, ok := floatDivMod(left, right)
		if !ok || !finiteFloat(mod) {
			return ir.Literal{}, false
		}
		return floatLiteral(mod), true
	case ir.BinaryFloorDiv:
		if right == 0 {
			return ir.Literal{}, false
		}
		_, div, ok := floatDivMod(left, right)
		if !ok || !finiteFloat(div) {
			return ir.Literal{}, false
		}
		return floatLiteral(div), true
	default:
		// Matrix multiplication and unknown operators stay dynamic.
		return ir.Literal{}, false
	}
	if !finiteFloat(result) {
		return ir.Literal{}, false
	}
	return floatLiteral(result), true
}

// foldMixedBinary folds arithmetic with one float and one int/bool operand.
// The runtime promotes the integer operand to double (raising OverflowError
// when an integer is too large to convert), then uses the same float helpers.
func foldMixedBinary(op ir.BinaryOp, left, right ir.Literal) (ir.Literal, bool) {
	if op == ir.BinaryPow {
		return foldMixedPow(left, right)
	}
	switch op {
	case ir.BinaryAdd, ir.BinarySub, ir.BinaryMult,
		ir.BinaryDiv, ir.BinaryMod, ir.BinaryFloorDiv:
	default:
		return ir.Literal{}, false
	}
	leftFloat, ok := floatOperand(left)
	if !ok {
		return ir.Literal{}, false
	}
	rightFloat, ok := floatOperand(right)
	if !ok {
		return ir.Literal{}, false
	}
	return foldFloatBinary(op, leftFloat, rightFloat)
}

// floatOperand promotes an Int/Bool/Float literal to a float the same way the
// runtime's scute_float_from_value does. A conversion that overflows raises
// OverflowError in the runtime, so folding is refused instead of producing an
// infinity.
func floatOperand(lit ir.Literal) (float64, bool) {
	if lit.Type == ir.FloatType {
		return lit.Float, true
	}
	n, ok := intOperand(lit)
	if !ok {
		return 0, false
	}
	return intToFloat(n)
}

// intToFloat converts an arbitrary-precision integer to its nearest-even
// float64, matching the runtime's small-int sitofp and big-int conversion.
// Overflowing conversions return ok=false because the runtime raises.
func intToFloat(n *big.Int) (float64, bool) {
	if n == nil {
		return 0, false
	}
	if n.IsInt64() {
		return float64(n.Int64()), true
	}
	value, _ := new(big.Float).SetInt(n).Float64()
	if math.IsInf(value, 0) || math.IsNaN(value) {
		return 0, false
	}
	return value, true
}

// compareIntFloat compares an exact integer with a float and returns the sign
// of (n - f), or nan=true when f is NaN. It uses exact rational comparison so
// values above 2**53 that a float conversion would round away are ordered
// correctly, matching the runtime's scute_bigint_float_cmp.
func compareIntFloat(n *big.Int, f float64) (cmp int, nan bool) {
	if math.IsNaN(f) {
		return 0, true
	}
	if math.IsInf(f, 1) {
		return -1, false
	}
	if math.IsInf(f, -1) {
		return 1, false
	}
	rat := new(big.Rat).SetFloat64(f)
	if rat == nil {
		return 0, true
	}
	return new(big.Rat).SetInt(n).Cmp(rat), false
}

// floatDivMod mirrors the runtime's float floor-division and modulo helpers.
// Both operands must be finite and the divisor must be a normal, non-zero
// double; otherwise the runtime raises instead of producing a value.
func floatDivMod(left, right float64) (mod, div float64, ok bool) {
	if !finiteFloat(left) || !finiteFloat(right) || right == 0 {
		return 0, 0, false
	}
	rightBits := math.Float64bits(math.Abs(right))
	if (rightBits>>52)&0x7ff == 0 {
		// The runtime rejects a subnormal divisor explicitly.
		return 0, 0, false
	}
	remainder := math.Mod(left, right)
	if remainder == 0 {
		mod = math.Copysign(0, right)
	} else if math.Signbit(remainder) != math.Signbit(right) {
		mod = remainder + right
	} else {
		mod = remainder
	}

	diff := left - remainder
	quotient := diff / right
	if remainder != 0 && math.Signbit(remainder) != math.Signbit(right) {
		quotient -= 1
	}
	if quotient == 0 {
		if math.Signbit(left) != math.Signbit(right) {
			div = math.Copysign(0, -1)
		} else {
			div = 0
		}
		return mod, div, true
	}
	floored := math.Floor(quotient)
	fraction := quotient - floored
	if fraction > 0.5 {
		floored++
	}
	return mod, floored, true
}

// foldFloatPowFloatExponent handles float ** float, where Python requires the
// exponent to be integral (non-integral exponents are an explicit unsupported
// TypeError in the runtime). It only folds the bounded exact-rational case.
func foldFloatPowFloatExponent(base, exponent float64) (ir.Literal, bool) {
	if !finiteFloat(base) || !finiteFloat(exponent) {
		return ir.Literal{}, false
	}
	if math.Trunc(exponent) != exponent {
		return ir.Literal{}, false
	}
	if exponent < -1024 || exponent > 1024 {
		return ir.Literal{}, false
	}
	return foldFloatPowInt(base, int64(exponent))
}

// foldMixedPow handles float/int and int/float power. The runtime's rule
// depends on which operand is the float: a float base with an int exponent
// passes the integer directly to scute_float_pow_int; an int base or integral
// float exponent takes the float-exponent path after promoting the base.
func foldMixedPow(left, right ir.Literal) (ir.Literal, bool) {
	if left.Type == ir.FloatType {
		n, ok := intOperand(right)
		if !ok || !n.IsInt64() {
			return ir.Literal{}, false
		}
		exp := n.Int64()
		if exp < -1024 || exp > 1024 {
			return ir.Literal{}, false
		}
		return foldFloatPowInt(left.Float, exp)
	}
	n, ok := intOperand(left)
	if !ok {
		return ir.Literal{}, false
	}
	base, ok := intToFloat(n)
	if !ok {
		return ir.Literal{}, false
	}
	return foldFloatPowFloatExponent(base, right.Float)
}

// foldFloatPowInt computes float ** int for |exp| <= 1024 with the exact
// rational value of the double, rounded once to the nearest double. This is
// the same path as the runtime's scute_float_pow_int; overflow raises
// OverflowError at runtime, so no folded value is produced when the exact
// result is infinite.
func foldFloatPowInt(base float64, exp int64) (ir.Literal, bool) {
	if !finiteFloat(base) || exp < -1024 || exp > 1024 {
		return ir.Literal{}, false
	}
	if exp == 0 {
		// Python and the runtime return 1.0 for any finite base ** 0.
		return floatLiteral(1.0), true
	}
	if base == 0 {
		if exp < 0 {
			// ZeroDivisionError at runtime.
			return ir.Literal{}, false
		}
		if math.Signbit(base) && exp%2 != 0 {
			return floatLiteral(math.Copysign(0, -1)), true
		}
		return floatLiteral(0), true
	}
	if math.Abs(base) == 1 {
		if math.Signbit(base) && exp%2 != 0 {
			return floatLiteral(-1.0), true
		}
		return floatLiteral(1.0), true
	}

	baseRat := new(big.Rat).SetFloat64(base)
	if baseRat == nil {
		return ir.Literal{}, false
	}
	num := new(big.Int).Set(baseRat.Num())
	den := new(big.Int).Set(baseRat.Denom())
	if exp < 0 {
		num, den = den, num
		exp = -exp
	}
	numerator := new(big.Int).Exp(num, big.NewInt(exp), nil)
	denominator := new(big.Int).Exp(den, big.NewInt(exp), nil)
	value, _ := new(big.Rat).SetFrac(numerator, denominator).Float64()
	if math.IsInf(value, 0) || math.IsNaN(value) {
		return ir.Literal{}, false
	}
	return floatLiteral(value), true
}

func finiteFloat(v float64) bool {
	return !math.IsInf(v, 0) && !math.IsNaN(v)
}
