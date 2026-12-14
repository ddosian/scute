package native

import (
	"fmt"
	"math/big"
	"strings"
)

// Big-integer literals.
//
// A decimal (or other Python numeric) literal that does not fit the tagged
// integer payload is materialised at compile time as a constant limb array and
// passed to scute_bigint_from_const. The literal itself stays exact: no decimal
// string parsing happens in the generated program, which keeps literal
// construction independent of the runtime conversion helpers that P7.26 owns.
//
// Limbs are little-endian 32-bit values stored one per i64 word, matching the
// runtime layout documented in bigint_ir.go.

// bigIntConst is one emitted magnitude limb array. The sign travels as a
// constructor argument, so the same array serves both signs.
type bigIntConst struct {
	limbs []uint64
}

// parseIntegerLiteral parses an integer literal as written in the source or in
// an IR literal. Underscores are separators and may appear between digits.
func parseIntegerLiteral(text string) (*big.Int, bool) {
	clean := strings.ReplaceAll(text, "_", "")
	if clean == "" {
		return nil, false
	}
	if value, ok := new(big.Int).SetString(clean, 0); ok {
		return value, true
	}
	if value, ok := new(big.Int).SetString(clean, 10); ok {
		return value, true
	}
	return nil, false
}

// bigIntLimbs returns the little-endian 32-bit magnitude limbs of value.
func bigIntLimbs(value *big.Int) []uint64 {
	magnitude := new(big.Int).Abs(value)
	mask := big.NewInt(0xffffffff)
	limbs := make([]uint64, 0, 4)
	for magnitude.Sign() > 0 {
		limb := new(big.Int).And(magnitude, mask)
		limbs = append(limbs, limb.Uint64())
		magnitude.Rsh(magnitude, 32)
	}
	return limbs
}

// bigIntValue emits the construction of a boxed big integer for value and
// returns the LLVM expression that produces the tagged value.
func (e *emitter) bigIntValue(value *big.Int) string {
	sign := int64(0)
	if value.Sign() < 0 {
		sign = 1
	}
	limbs := bigIntLimbs(value)
	label := e.bigint(limbs)
	return fmt.Sprintf("call i64 @scute_bigint_from_const(ptr %s, i64 %d, i64 %d)", label, len(limbs), sign)
}

// bigint interns a magnitude limb array and returns its LLVM global label.
func (e *emitter) bigint(limbs []uint64) string {
	key := fmt.Sprint(limbs)
	if label, ok := e.bigints[key]; ok {
		return label
	}
	label := fmt.Sprintf("@.big%d", len(e.bigintList))
	e.bigints[key] = label
	e.bigintList = append(e.bigintList, bigIntConst{limbs: limbs})
	return label
}
