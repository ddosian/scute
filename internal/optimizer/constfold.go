package optimizer

import (
	"bytes"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/literal"
)

const (
	// maxNativeInt bounds the tagged integer payload the native backends use for
	// small integers. Big integers are supported too, but the runtime rejects
	// boxed shift counts that lie outside this range.
	maxNativeInt = (1 << 60) - 1

	// maxFoldedBigIntBits bounds compile-time big-integer work and matches the
	// native runtime's documented 2048-limb (65536-bit) result cap. Operations
	// whose result exceeds it are left to the runtime so the optimiser never
	// turns a runtime OverflowError into a compile-time constant or stalls on a
	// pathological exponent.
	maxFoldedBigIntBits = 2048 * 32

	// maxFoldedStringBytes bounds compile-time work so a pathological string
	// concatenation cannot make compilation hang or allocate unbounded memory.
	maxFoldedStringBytes = 1 << 20
)

var (
	bigZero   = big.NewInt(0)
	bigOne    = big.NewInt(1)
	bigNegOne = big.NewInt(-1)
	maxInt    = big.NewInt(maxNativeInt)
)

// foldConstants runs the folding pass with a fresh analysis cache.
func foldConstants(p *ir.Program) (int, error) {
	return foldConstantsWith(p, newProgramAnalysis())
}

// foldConstantsWith replaces pure operations over known constants with a CONST
// instruction carrying the exact Python result. It walks functions in program
// order and blocks/instructions in layout order, so the output is deterministic.
func foldConstantsWith(p *ir.Program, analysis *programAnalysis) (int, error) {
	if p == nil {
		return 0, errNilProgram
	}
	changes := 0
	for _, fn := range p.Functions {
		defs := analysis.definitions(fn)
		unsafe := analysis.narrowingTable(fn)
		fnChanges := 0
		for _, block := range fn.Blocks {
			for _, instr := range block.Instructions {
				lit, ok := foldInstruction(instr, defs)
				if !ok {
					continue
				}
				if !narrowingIsSafe(unsafe, instr.Results[0], lit.Type) {
					continue
				}
				replaceWithConst(instr, lit)
				fnChanges++
			}
		}
		if fnChanges > 0 {
			analysis.invalidate(fn)
		}
		changes += fnChanges
	}
	return changes, nil
}

func foldInstruction(instr *ir.Instruction, defs map[*ir.Value]*ir.Instruction) (ir.Literal, bool) {
	if len(instr.Results) != 1 {
		return ir.Literal{}, false
	}
	switch instr.Op {
	case ir.OpUnary:
		if len(instr.Args) != 1 {
			return ir.Literal{}, false
		}
		operand, ok := constantValue(instr.Args[0], defs)
		if !ok {
			return ir.Literal{}, false
		}
		return foldUnary(ir.UnaryOp(instr.Int), operand)
	case ir.OpBinary:
		if len(instr.Args) != 2 {
			return ir.Literal{}, false
		}
		left, ok := constantValue(instr.Args[0], defs)
		if !ok {
			return ir.Literal{}, false
		}
		right, ok := constantValue(instr.Args[1], defs)
		if !ok {
			return ir.Literal{}, false
		}
		return foldBinary(ir.BinaryOp(instr.Int), left, right)
	case ir.OpCompare:
		if len(instr.Args) != 2 {
			return ir.Literal{}, false
		}
		left, ok := constantValue(instr.Args[0], defs)
		if !ok {
			return ir.Literal{}, false
		}
		right, ok := constantValue(instr.Args[1], defs)
		if !ok {
			return ir.Literal{}, false
		}
		return foldCompare(ir.CompareOp(instr.Int), left, right)
	case ir.OpTruth:
		if len(instr.Args) != 1 {
			return ir.Literal{}, false
		}
		operand, ok := constantValue(instr.Args[0], defs)
		if !ok {
			return ir.Literal{}, false
		}
		value, ok := truthiness(operand)
		if !ok {
			return ir.Literal{}, false
		}
		return boolLiteral(value), true
	case ir.OpBuildString:
		var b strings.Builder
		for _, arg := range instr.Args {
			part, ok := constantValue(arg, defs)
			if !ok || part.Type != ir.StrType {
				return ir.Literal{}, false
			}
			if b.Len()+len(part.Str) > maxFoldedStringBytes {
				return ir.Literal{}, false
			}
			b.WriteString(part.Str)
		}
		return strLiteral(b.String()), true
	default:
		return ir.Literal{}, false
	}
}

// constantValue returns the canonical value of a value defined by a CONST
// instruction. Raw source spellings are decoded with the shared literal
// decoder, which produces the same value the native backend materialises.
func constantValue(value *ir.Value, defs map[*ir.Value]*ir.Instruction) (ir.Literal, bool) {
	if value == nil {
		return ir.Literal{}, false
	}
	def := defs[value]
	if def == nil || def.Op != ir.OpConst || len(def.Results) != 1 || def.Results[0] != value {
		return ir.Literal{}, false
	}
	return literalValue(def.Literal)
}

func literalValue(lit ir.Literal) (ir.Literal, bool) {
	switch lit.Type {
	case ir.NoneType:
		return noneLiteral(), true
	case ir.BoolType:
		return boolLiteral(lit.Bool), true
	case ir.EllipsisType:
		return ir.Literal{Type: ir.EllipsisType}, true
	case ir.IntType:
		if lit.Int != nil {
			return intLiteral(lit.Int), true
		}
		if lit.Raw == "" {
			return ir.Literal{}, false
		}
		text := strings.ReplaceAll(lit.Raw, "_", "")
		n, ok := new(big.Int).SetString(text, 0)
		if !ok {
			n, ok = new(big.Int).SetString(text, 10)
		}
		if !ok {
			return ir.Literal{}, false
		}
		return intLiteral(n), true
	case ir.FloatType:
		if lit.Raw == "" {
			return floatLiteral(lit.Float), true
		}
		text := strings.ReplaceAll(lit.Raw, "_", "")
		value, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return ir.Literal{}, false
		}
		return floatLiteral(value), true
	case ir.StrType:
		if lit.Raw == "" {
			return strLiteral(lit.Str), true
		}
		return strLiteral(literal.DecodeString(lit.Raw)), true
	case ir.BytesType:
		if lit.Raw != "" {
			// Bytes literals keep their source spelling; there is no decoded
			// bytes payload to reason about yet.
			return ir.Literal{}, false
		}
		return ir.Literal{Type: ir.BytesType, Bytes: append([]byte(nil), lit.Bytes...)}, true
	default:
		return ir.Literal{}, false
	}
}

func noneLiteral() ir.Literal { return ir.Literal{Type: ir.NoneType} }
func boolLiteral(v bool) ir.Literal {
	return ir.Literal{Type: ir.BoolType, Bool: v}
}
func intLiteral(n *big.Int) ir.Literal {
	return ir.Literal{Type: ir.IntType, Int: new(big.Int).Set(n)}
}
func floatLiteral(v float64) ir.Literal {
	return ir.Literal{Type: ir.FloatType, Float: v}
}
func strLiteral(v string) ir.Literal {
	return ir.Literal{Type: ir.StrType, Str: v}
}

// intOperand returns the integer value of an Int or Bool constant.
func intOperand(lit ir.Literal) (*big.Int, bool) {
	switch lit.Type {
	case ir.IntType:
		if lit.Int == nil {
			return nil, false
		}
		return new(big.Int).Set(lit.Int), true
	case ir.BoolType:
		if lit.Bool {
			return new(big.Int).Set(bigOne), true
		}
		return new(big.Int).Set(bigZero), true
	default:
		return nil, false
	}
}

// intFoldable reports whether n fits the bounded arbitrary-precision range the
// optimiser is willing to materialise for compile-time work. The native
// backends and IR verifier accept arbitrary big.Int literals; this cap is a
// determinism and compile-time resource bound that also matches the runtime's
// documented big-integer result limit.
func intFoldable(n *big.Int) bool {
	return n != nil && n.BitLen() <= maxFoldedBigIntBits
}

func truthiness(lit ir.Literal) (bool, bool) {
	switch lit.Type {
	case ir.NoneType:
		return false, true
	case ir.BoolType:
		return lit.Bool, true
	case ir.IntType:
		if lit.Int == nil {
			return false, false
		}
		return lit.Int.Sign() != 0, true
	case ir.FloatType:
		return lit.Float != 0, true
	case ir.StrType:
		return lit.Str != "", true
	case ir.BytesType:
		return len(lit.Bytes) != 0, true
	case ir.EllipsisType:
		return true, true
	default:
		return false, false
	}
}

func foldUnary(op ir.UnaryOp, operand ir.Literal) (ir.Literal, bool) {
	switch op {
	case ir.UnaryNot:
		value, ok := truthiness(operand)
		if !ok {
			return ir.Literal{}, false
		}
		return boolLiteral(!value), true
	case ir.UnaryInvert:
		n, ok := intOperand(operand)
		if !ok || !intFoldable(n) {
			return ir.Literal{}, false
		}
		result := new(big.Int).Not(n)
		if !intFoldable(result) {
			return ir.Literal{}, false
		}
		return intLiteral(result), true
	case ir.UnaryUAdd:
		if operand.Type == ir.FloatType {
			return floatLiteral(operand.Float), true
		}
		n, ok := intOperand(operand)
		if !ok || !intFoldable(n) {
			return ir.Literal{}, false
		}
		return intLiteral(n), true
	case ir.UnaryUSub:
		if operand.Type == ir.FloatType {
			return floatLiteral(-operand.Float), true
		}
		n, ok := intOperand(operand)
		if !ok || !intFoldable(n) {
			return ir.Literal{}, false
		}
		result := new(big.Int).Neg(n)
		if !intFoldable(result) {
			return ir.Literal{}, false
		}
		return intLiteral(result), true
	default:
		return ir.Literal{}, false
	}
}

func foldBinary(op ir.BinaryOp, left, right ir.Literal) (ir.Literal, bool) {
	if left.Type == ir.StrType && right.Type == ir.StrType {
		if op != ir.BinaryAdd {
			return ir.Literal{}, false
		}
		if len(left.Str)+len(right.Str) > maxFoldedStringBytes {
			return ir.Literal{}, false
		}
		return strLiteral(left.Str + right.Str), true
	}
	leftInt, leftIsInt := intOperand(left)
	rightInt, rightIsInt := intOperand(right)
	leftIsFloat := left.Type == ir.FloatType
	rightIsFloat := right.Type == ir.FloatType
	switch {
	case leftIsFloat && rightIsFloat:
		return foldFloatBinary(op, left.Float, right.Float)
	case leftIsInt && rightIsInt:
		if op == ir.BinaryDiv {
			return foldIntTrueDivide(leftInt, rightInt)
		}
		return foldIntBinary(op, leftInt, rightInt)
	case (leftIsFloat && rightIsInt) || (leftIsInt && rightIsFloat):
		return foldMixedBinary(op, left, right)
	default:
		return ir.Literal{}, false
	}
}

func foldIntBinary(op ir.BinaryOp, a, b *big.Int) (ir.Literal, bool) {
	switch op {
	case ir.BinaryPow:
		return foldIntPow(a, b)
	case ir.BinaryLShift:
		return foldIntLShift(a, b)
	case ir.BinaryRShift:
		return foldIntRShift(a, b)
	}
	if !intFoldable(a) || !intFoldable(b) {
		return ir.Literal{}, false
	}
	var result *big.Int
	switch op {
	case ir.BinaryAdd:
		result = new(big.Int).Add(a, b)
	case ir.BinarySub:
		result = new(big.Int).Sub(a, b)
	case ir.BinaryMult:
		result = new(big.Int).Mul(a, b)
	case ir.BinaryFloorDiv, ir.BinaryMod:
		if b.Sign() == 0 {
			return ir.Literal{}, false
		}
		q, r := floorDivMod(a, b)
		if op == ir.BinaryFloorDiv {
			result = q
		} else {
			result = r
		}
	case ir.BinaryBitOr:
		result = new(big.Int).Or(a, b)
	case ir.BinaryBitXor:
		result = new(big.Int).Xor(a, b)
	case ir.BinaryBitAnd:
		result = new(big.Int).And(a, b)
	default:
		// True division is handled separately because it returns a float;
		// matrix multiplication and unknown operators stay dynamic.
		return ir.Literal{}, false
	}
	if !intFoldable(result) {
		return ir.Literal{}, false
	}
	return intLiteral(result), true
}

// foldIntPow folds Python's integer ** integer semantics. Non-negative
// exponents stay exact integers; bounded negative exponents follow the runtime
// path of converting the base to a float and using the exact float power.
func foldIntPow(a, b *big.Int) (ir.Literal, bool) {
	if b.Sign() == 0 {
		// Python evaluates any integer base ** 0 as 1, including 0 ** 0.
		return intLiteral(bigOne), true
	}
	if b.Sign() > 0 {
		switch {
		case a.Sign() == 0:
			return intLiteral(bigZero), true
		case a.Cmp(bigOne) == 0:
			return intLiteral(bigOne), true
		case a.Cmp(bigNegOne) == 0:
			if b.Bit(0) == 1 {
				return intLiteral(bigNegOne), true
			}
			return intLiteral(bigOne), true
		}
		// General base: |base| >= 2. The runtime rejects exponent > 65536
		// and results beyond 2048 limbs; stay within those bounds.
		if !b.IsInt64() || b.Int64() > maxFoldedBigIntBits {
			return ir.Literal{}, false
		}
		if !intFoldable(a) {
			return ir.Literal{}, false
		}
		result := new(big.Int).Exp(a, b, nil)
		if !intFoldable(result) {
			return ir.Literal{}, false
		}
		return intLiteral(result), true
	}
	// Negative exponent: Python returns a float. Zero raises, and the runtime
	// only takes the exact rational path for small negative exponents.
	if a.Sign() == 0 || !b.IsInt64() {
		return ir.Literal{}, false
	}
	exp := b.Int64()
	if exp < -1024 || exp > -1 {
		return ir.Literal{}, false
	}
	if !intFoldable(a) {
		return ir.Literal{}, false
	}
	base, ok := intToFloat(a)
	if !ok || base == 0 {
		return ir.Literal{}, false
	}
	return foldFloatPowInt(base, exp)
}

func foldIntLShift(a, b *big.Int) (ir.Literal, bool) {
	if b.Sign() < 0 {
		return ir.Literal{}, false
	}
	if b.Cmp(maxInt) > 0 {
		// A boxed big-integer shift count is rejected by the runtime.
		return ir.Literal{}, false
	}
	if a.Sign() == 0 {
		return intLiteral(bigZero), true
	}
	count := b.Int64()
	if count > 65536 {
		return ir.Literal{}, false
	}
	if !intFoldable(a) {
		return ir.Literal{}, false
	}
	// Mirror the runtime's pre-allocation cap: len(a) + count/32 + 1 <= 2048.
	lenA := int64((a.BitLen() + 31) / 32)
	if lenA+count/32+1 > 2048 {
		return ir.Literal{}, false
	}
	result := new(big.Int).Lsh(a, uint(count))
	if !intFoldable(result) {
		return ir.Literal{}, false
	}
	return intLiteral(result), true
}

func foldIntRShift(a, b *big.Int) (ir.Literal, bool) {
	if b.Sign() < 0 {
		return ir.Literal{}, false
	}
	if b.Cmp(maxInt) > 0 {
		return ir.Literal{}, false
	}
	if !intFoldable(a) {
		return ir.Literal{}, false
	}
	count := b.Int64()
	if count >= int64(a.BitLen()) {
		if a.Sign() < 0 {
			return intLiteral(bigNegOne), true
		}
		return intLiteral(bigZero), true
	}
	return intLiteral(new(big.Int).Rsh(a, uint(count))), true
}

// foldIntTrueDivide computes Python's correctly rounded float for int / int.
// It refuses zero divisors and results that overflow to infinity, because the
// runtime raises in both cases.
func foldIntTrueDivide(a, b *big.Int) (ir.Literal, bool) {
	if b.Sign() == 0 {
		return ir.Literal{}, false
	}
	if a.Sign() == 0 {
		if b.Sign() < 0 {
			return floatLiteral(math.Copysign(0, -1)), true
		}
		return floatLiteral(0), true
	}
	value, _ := new(big.Rat).SetFrac(a, b).Float64()
	if math.IsInf(value, 0) || math.IsNaN(value) {
		return ir.Literal{}, false
	}
	return floatLiteral(value), true
}

// floorDivMod implements Python's floor division and remainder for integers.
func floorDivMod(a, b *big.Int) (*big.Int, *big.Int) {
	q := new(big.Int)
	r := new(big.Int)
	q.QuoRem(a, b, r)
	if r.Sign() != 0 && r.Sign() != b.Sign() {
		q.Sub(q, bigOne)
		r.Add(r, b)
	}
	return q, r
}

func foldCompare(op ir.CompareOp, left, right ir.Literal) (ir.Literal, bool) {
	switch op {
	case ir.CompareIs, ir.CompareIsNot:
		equal, ok := singletonIdentity(left, right)
		if !ok {
			return ir.Literal{}, false
		}
		if op == ir.CompareIsNot {
			equal = !equal
		}
		return boolLiteral(equal), true
	case ir.CompareIn, ir.CompareNotIn:
		return ir.Literal{}, false
	}

	if a, ok := intOperand(left); ok {
		if b, ok := intOperand(right); ok {
			return boolLiteral(compareOrder(op, a.Cmp(b))), true
		}
		if right.Type == ir.FloatType {
			cmp, nan := compareIntFloat(a, right.Float)
			return foldMixedCompareOrder(op, cmp, nan)
		}
		return ir.Literal{}, false
	}
	if left.Type == ir.FloatType {
		if right.Type == ir.FloatType {
			a, b := left.Float, right.Float
			switch op {
			case ir.CompareEq:
				return boolLiteral(a == b), true
			case ir.CompareNotEq:
				return boolLiteral(a != b), true
			case ir.CompareLt:
				return boolLiteral(a < b), true
			case ir.CompareLtE:
				return boolLiteral(a <= b), true
			case ir.CompareGt:
				return boolLiteral(a > b), true
			case ir.CompareGtE:
				return boolLiteral(a >= b), true
			}
			return ir.Literal{}, false
		}
		if b, ok := intOperand(right); ok {
			cmp, nan := compareIntFloat(b, left.Float)
			// compareIntFloat reports int vs float; reverse for float vs int.
			return foldMixedCompareOrder(op, -cmp, nan)
		}
		return ir.Literal{}, false
	}
	if left.Type == ir.StrType && right.Type == ir.StrType {
		return boolLiteral(compareOrder(op, strings.Compare(left.Str, right.Str))), true
	}
	if left.Type == ir.NoneType || right.Type == ir.NoneType {
		// Equality against None is defined for built-in values; ordering is a
		// TypeError and is left to the runtime.
		if op != ir.CompareEq && op != ir.CompareNotEq {
			return ir.Literal{}, false
		}
		equal := left.Type == ir.NoneType && right.Type == ir.NoneType
		if op == ir.CompareNotEq {
			equal = !equal
		}
		return boolLiteral(equal), true
	}
	return ir.Literal{}, false
}

func foldMixedCompareOrder(op ir.CompareOp, cmp int, nan bool) (ir.Literal, bool) {
	switch op {
	case ir.CompareEq, ir.CompareNotEq, ir.CompareLt, ir.CompareLtE, ir.CompareGt, ir.CompareGtE:
	default:
		return ir.Literal{}, false
	}
	if nan {
		return boolLiteral(op == ir.CompareNotEq), true
	}
	return boolLiteral(compareOrder(op, cmp)), true
}

func compareOrder(op ir.CompareOp, cmp int) bool {
	switch op {
	case ir.CompareEq:
		return cmp == 0
	case ir.CompareNotEq:
		return cmp != 0
	case ir.CompareLt:
		return cmp < 0
	case ir.CompareLtE:
		return cmp <= 0
	case ir.CompareGt:
		return cmp > 0
	case ir.CompareGtE:
		return cmp >= 0
	default:
		return false
	}
}

// singletonIdentity compares values whose identity is guaranteed by the
// language: None, True, False and Ellipsis are singletons.
func singletonIdentity(left, right ir.Literal) (bool, bool) {
	singleton := func(t ir.Type) bool {
		return t == ir.NoneType || t == ir.BoolType || t == ir.EllipsisType
	}
	if !singleton(left.Type) || !singleton(right.Type) {
		return false, false
	}
	if left.Type != right.Type {
		return false, true
	}
	if left.Type == ir.BoolType {
		return left.Bool == right.Bool, true
	}
	return true, true
}

// sameLiteral reports structural equality of two canonical literals.
func sameLiteral(a, b ir.Literal) bool {
	if a.Type != b.Type {
		return false
	}
	switch a.Type {
	case ir.NoneType, ir.EllipsisType, ir.UnboundType:
		return true
	case ir.BoolType:
		return a.Bool == b.Bool
	case ir.IntType:
		if a.Int == nil || b.Int == nil {
			return a.Int == nil && b.Int == nil
		}
		return a.Int.Cmp(b.Int) == 0
	case ir.FloatType:
		return math.Float64bits(a.Float) == math.Float64bits(b.Float)
	case ir.StrType:
		return a.Str == b.Str
	case ir.BytesType:
		return bytes.Equal(a.Bytes, b.Bytes)
	default:
		return false
	}
}
