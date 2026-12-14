package optimizer

import (
	"fmt"
	"math"
	"math/big"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

type foldCase struct {
	name  string
	build func(*testBuilder, *ir.Block) *ir.Instruction
	want  ir.Literal
}

func foldOnce(t *testing.T, build func(*testBuilder, *ir.Block) *ir.Instruction) (*testBuilder, *ir.Instruction, int) {
	t.Helper()
	b := newTestModule()
	instr := build(b, b.entry)
	b.ret(b.entry, instr.Results[0])
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("test program is invalid: %v\n%s", err, ir.Sprint(b.program))
	}
	changes, err := foldConstants(b.program)
	if err != nil {
		t.Fatalf("foldConstants: %v", err)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("folded program is invalid: %v", err)
	}
	return b, instr, changes
}

func TestFoldConstants(t *testing.T) {
	t.Parallel()

	intLit := func(n int64) ir.Literal { return ir.Literal{Type: ir.IntType, Int: big.NewInt(n)} }
	bigLit := func(n *big.Int) ir.Literal {
		return ir.Literal{Type: ir.IntType, Int: new(big.Int).Set(n)}
	}
	boolLit := func(v bool) ir.Literal { return ir.Literal{Type: ir.BoolType, Bool: v} }
	floatLit := func(v float64) ir.Literal { return ir.Literal{Type: ir.FloatType, Float: v} }
	strLit := func(v string) ir.Literal { return ir.Literal{Type: ir.StrType, Str: v} }
	pow2 := func(n uint) *big.Int { return new(big.Int).Lsh(big.NewInt(1), n) }

	tests := []foldCase{
		{
			"int_add",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constInt(block, 2), b.constInt(block, 3))
			},
			intLit(5),
		},
		{
			"int_sub_negative_result",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinarySub, b.constInt(block, 2), b.constInt(block, 5))
			},
			intLit(-3),
		},
		{
			"int_mult",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMult, b.constInt(block, 6), b.constInt(block, 7))
			},
			intLit(42),
		},
		{
			"int_floor_div_negative_dividend",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryFloorDiv, b.constInt(block, -7), b.constInt(block, 2))
			},
			intLit(-4),
		},
		{
			"int_floor_div_negative_divisor",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryFloorDiv, b.constInt(block, 7), b.constInt(block, -2))
			},
			intLit(-4),
		},
		{
			"int_mod_negative_dividend",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMod, b.constInt(block, -7), b.constInt(block, 2))
			},
			intLit(1),
		},
		{
			"int_mod_negative_divisor",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMod, b.constInt(block, 7), b.constInt(block, -2))
			},
			intLit(-1),
		},
		{
			"int_pow",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constInt(block, 2), b.constInt(block, 10))
			},
			intLit(1024),
		},
		{
			"int_lshift",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryLShift, b.constInt(block, 1), b.constInt(block, 5))
			},
			intLit(32),
		},
		{
			"int_rshift_negative",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryRShift, b.constInt(block, -8), b.constInt(block, 1))
			},
			intLit(-4),
		},
		{
			"int_bitor",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryBitOr, b.constInt(block, 6), b.constInt(block, 3))
			},
			intLit(7),
		},
		{
			"int_bitxor",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryBitXor, b.constInt(block, 6), b.constInt(block, 3))
			},
			intLit(5),
		},
		{
			"int_bitand",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryBitAnd, b.constInt(block, 6), b.constInt(block, 3))
			},
			intLit(2),
		},
		{
			"raw_hex_int",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constRaw(block, ir.IntType, "0x10"), b.constInt(block, 1))
			},
			intLit(17),
		},
		{
			"unary_invert",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.unary(block, ir.UnaryInvert, b.constInt(block, 5))
			},
			intLit(-6),
		},
		{
			"unary_usub",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.unary(block, ir.UnaryUSub, b.constInt(block, 5))
			},
			intLit(-5),
		},
		{
			"unary_usub_bool",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.unary(block, ir.UnaryUSub, b.constBool(block, true))
			},
			intLit(-1),
		},
		{
			"unary_not_zero",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.unary(block, ir.UnaryNot, b.constInt(block, 0))
			},
			boolLit(true),
		},
		{
			"bool_add",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constBool(block, true), b.constBool(block, true))
			},
			intLit(2),
		},
		{
			"compare_ints_less",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareLt, b.constInt(block, 2), b.constInt(block, 3))
			},
			boolLit(true),
		},
		{
			"compare_ints_greater",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareGt, b.constInt(block, 2), b.constInt(block, 3))
			},
			boolLit(false),
		},
		{
			"compare_bool_and_int_equal",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareEq, b.constBool(block, true), b.constInt(block, 1))
			},
			boolLit(true),
		},
		{
			"compare_strings",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareLt, b.constRaw(block, ir.StrType, "'a'"), b.constRaw(block, ir.StrType, "'b'"))
			},
			boolLit(true),
		},
		{
			"compare_nan_equal_is_false",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareEq, b.constFloat(block, math.NaN()), b.constFloat(block, math.NaN()))
			},
			boolLit(false),
		},
		{
			"compare_nan_not_equal_is_true",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareNotEq, b.constFloat(block, math.NaN()), b.constFloat(block, 1))
			},
			boolLit(true),
		},
		{
			"compare_none_equal",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareEq, b.constNone(block), b.constNone(block))
			},
			boolLit(true),
		},
		{
			"compare_none_and_int",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareEq, b.constNone(block), b.constInt(block, 1))
			},
			boolLit(false),
		},
		{
			"identity_none",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareIs, b.constNone(block), b.constNone(block))
			},
			boolLit(true),
		},
		{
			"identity_bool",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareIsNot, b.constBool(block, true), b.constBool(block, false))
			},
			boolLit(true),
		},
		{
			"truth_empty_string",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.truth(block, b.constRaw(block, ir.StrType, "''"))
			},
			boolLit(false),
		},
		{
			"truth_string",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.truth(block, b.constRaw(block, ir.StrType, "'x'"))
			},
			boolLit(true),
		},
		{
			"truth_none",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.truth(block, b.constNone(block))
			},
			boolLit(false),
		},
		{
			"truth_zero_float",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.truth(block, b.constFloat(block, 0))
			},
			boolLit(false),
		},
		{
			"truth_ellipsis",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.truth(block, b.constLiteral(block, ir.Literal{Type: ir.EllipsisType}))
			},
			boolLit(true),
		},
		{
			"float_add",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constFloat(block, 1.5), b.constFloat(block, 2.25))
			},
			floatLit(3.75),
		},
		{
			"float_add_raw",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constRaw(block, ir.FloatType, "1.5"), b.constRaw(block, ir.FloatType, "2.25"))
			},
			floatLit(3.75),
		},
		{
			"string_add_raw",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constRaw(block, ir.StrType, "'foo'"), b.constRaw(block, ir.StrType, "'bar'"))
			},
			strLit("foobar"),
		},
		{
			"string_add_typed",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constStr(block, "a"), b.constStr(block, "b"))
			},
			strLit("ab"),
		},
		{
			"build_string",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.buildString(block, b.constStr(block, "a"), b.constStr(block, "b"), b.constStr(block, "c"))
			},
			strLit("abc"),
		},

		// Big integers beyond the 61-bit tagged payload.
		{
			"bigint_add_promotes",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constInt(block, maxNativeInt), b.constInt(block, 1))
			},
			bigLit(pow2(60)),
		},
		{
			"bigint_mult",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMult, b.constLiteral(block, bigLit(pow2(40))), b.constLiteral(block, bigLit(pow2(40))))
			},
			bigLit(pow2(80)),
		},
		{
			"bigint_pow",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constInt(block, 2), b.constInt(block, 100))
			},
			bigLit(pow2(100)),
		},
		{
			"bigint_pow_negative_exponent_is_float",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constInt(block, 2), b.constInt(block, -1))
			},
			floatLit(0.5),
		},
		{
			"bigint_pow_negative_base_negative_exponent",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constInt(block, -2), b.constInt(block, -1))
			},
			floatLit(-0.5),
		},
		{
			"bigint_pow_zero",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constInt(block, 0), b.constInt(block, 0))
			},
			intLit(1),
		},
		{
			"bigint_pow_unit_large_exponent",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constInt(block, -1), b.constInt(block, 100001))
			},
			intLit(-1),
		},
		{
			"bigint_lshift",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryLShift, b.constInt(block, 1), b.constInt(block, 60))
			},
			bigLit(pow2(60)),
		},
		{
			"bigint_rshift_negative_saturates",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryRShift, b.constInt(block, -1), b.constInt(block, 100))
			},
			intLit(-1),
		},
		{
			"bigint_floor_div",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryFloorDiv, b.constLiteral(block, bigLit(pow2(100))), b.constInt(block, 3))
			},
			bigLit(mustBigInt("422550200076076467165567735125")),
		},
		{
			"bigint_mod_negative_dividend",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				negative := new(big.Int).Neg(pow2(100))
				return b.binary(block, ir.BinaryMod, b.constLiteral(block, bigLit(negative)), b.constInt(block, 3))
			},
			intLit(2),
		},
		{
			"bigint_unary_invert",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.unary(block, ir.UnaryInvert, b.constLiteral(block, bigLit(pow2(60))))
			},
			bigLit(mustBigInt("-1152921504606846977")),
		},
		{
			"raw_bigint_literal",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constRaw(block, ir.IntType, "1152921504606846976"), b.constInt(block, 1))
			},
			bigLit(new(big.Int).Add(pow2(60), big.NewInt(1))),
		},

		// Complete string literal decoding through the shared decoder.
		{
			"string_add_raw_escape",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constRaw(block, ir.StrType, `'a\n'`), b.constRaw(block, ir.StrType, `'b'`))
			},
			strLit("a\nb"),
		},
		{
			"string_add_triple_quoted",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constRaw(block, ir.StrType, "'''a'''"), b.constRaw(block, ir.StrType, `'b'`))
			},
			strLit("ab"),
		},
		{
			"string_add_adjacent_literals",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constRaw(block, ir.StrType, "'a''b'"), b.constRaw(block, ir.StrType, `'c'`))
			},
			strLit("abc"),
		},
		{
			"string_add_raw_prefix",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constRaw(block, ir.StrType, `r"\n"`), b.constRaw(block, ir.StrType, `u"café"`))
			},
			strLit(`\ncafé`),
		},
		{
			"string_add_line_continuation",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constRaw(block, ir.StrType, "\"a\\\nb\""), b.constRaw(block, ir.StrType, `"\x41\t"`))
			},
			strLit("abA\t"),
		},
		{
			"build_string_decoded_chunks",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.buildString(block,
					b.constRaw(block, ir.StrType, `"""line1
line2 """`),
					b.constRaw(block, ir.StrType, `'x\x41'`))
			},
			strLit("line1\nline2 xA"),
		},

		// Float division, floor division, modulo and mixed int/float arithmetic.
		{
			"float_div",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryDiv, b.constFloat(block, 7.0), b.constFloat(block, 2.0))
			},
			floatLit(3.5),
		},
		{
			"int_true_div",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryDiv, b.constInt(block, 7), b.constInt(block, 2))
			},
			floatLit(3.5),
		},
		{
			"int_true_div_negative_zero",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryDiv, b.constInt(block, 0), b.constInt(block, -5))
			},
			floatLit(math.Copysign(0, -1)),
		},
		{
			"bigint_true_div_rounding",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				num := new(big.Int).Add(pow2(53), big.NewInt(1))
				return b.binary(block, ir.BinaryDiv, b.constLiteral(block, bigLit(num)), b.constInt(block, 3))
			},
			floatLit(3002399751580331.0),
		},
		{
			"mixed_int_float_add",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constInt(block, 1), b.constFloat(block, 1.5))
			},
			floatLit(2.5),
		},
		{
			"mixed_float_int_sub",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinarySub, b.constFloat(block, 1.5), b.constInt(block, 5))
			},
			floatLit(-3.5),
		},
		{
			"mixed_bool_float_mult",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMult, b.constBool(block, true), b.constFloat(block, 1.5))
			},
			floatLit(1.5),
		},
		{
			"mixed_int_float_div",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryDiv, b.constInt(block, 7), b.constFloat(block, 2.0))
			},
			floatLit(3.5),
		},
		{
			"float_floor_div",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryFloorDiv, b.constFloat(block, 7.5), b.constFloat(block, 2.0))
			},
			floatLit(3.0),
		},
		{
			"float_floor_div_negative_divisor",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryFloorDiv, b.constFloat(block, 7.5), b.constFloat(block, -2.0))
			},
			floatLit(-4.0),
		},
		{
			"float_mod_negative_divisor",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMod, b.constFloat(block, 7.5), b.constFloat(block, -2.0))
			},
			floatLit(-0.5),
		},
		{
			"float_mod_zero_sign",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMod, b.constFloat(block, 0.0), b.constFloat(block, -1.0))
			},
			floatLit(math.Copysign(0, -1)),
		},
		{
			"mixed_float_floor_div",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryFloorDiv, b.constFloat(block, 7.5), b.constInt(block, 2))
			},
			floatLit(3.0),
		},
		{
			"float_floor_div_negative_dividend",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryFloorDiv, b.constFloat(block, -1.0), b.constFloat(block, 3.0))
			},
			floatLit(-1.0),
		},
		{
			"float_floor_div_both_negative",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryFloorDiv, b.constFloat(block, -1.0), b.constFloat(block, -3.0))
			},
			floatLit(0.0),
		},
		{
			"mixed_int_mod_float",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMod, b.constInt(block, 7), b.constFloat(block, 2.0))
			},
			floatLit(1.0),
		},
		{
			"float_pow_int_exponent",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constFloat(block, 2.0), b.constInt(block, 10))
			},
			floatLit(1024.0),
		},
		{
			"float_pow_negative_exponent",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constFloat(block, -2.0), b.constInt(block, -3))
			},
			floatLit(-0.125),
		},
		{
			"float_pow_float_exponent",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constFloat(block, 1.5), b.constFloat(block, 3.0))
			},
			floatLit(3.375),
		},
		{
			"float_pow_zero_exponent",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constFloat(block, 0.0), b.constFloat(block, 0.0))
			},
			floatLit(1.0),
		},
		{
			"float_pow_rounds_exact",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constFloat(block, 0.1), b.constInt(block, 100))
			},
			floatLit(1.0000000000000056e-100),
		},
		{
			"float_pow_subnormal",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constFloat(block, 2.0), b.constInt(block, -1024))
			},
			floatLit(math.Ldexp(1, -1024)),
		},

		// Mixed exact comparisons.
		{
			"compare_mixed_int_float_equal",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareEq, b.constInt(block, 1), b.constFloat(block, 1.0))
			},
			boolLit(true),
		},
		{
			"compare_mixed_float_int_less",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareLt, b.constFloat(block, 1.5), b.constInt(block, 2))
			},
			boolLit(true),
		},
		{
			"compare_bigint_float_exact_tie",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				n := new(big.Int).Add(pow2(53), big.NewInt(1))
				return b.compare(block, ir.CompareGt, b.constLiteral(block, bigLit(n)), b.constFloat(block, math.Ldexp(1, 53)))
			},
			boolLit(true),
		},
		{
			"compare_bigint_nan_not_equal",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareNotEq, b.constLiteral(block, bigLit(pow2(100))), b.constFloat(block, math.NaN()))
			},
			boolLit(true),
		},
		{
			"compare_bool_float",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareEq, b.constBool(block, true), b.constFloat(block, 1.0))
			},
			boolLit(true),
		},
		{
			"truth_bigint_nonzero",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.truth(block, b.constLiteral(block, bigLit(pow2(100))))
			},
			boolLit(true),
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, instr, changes := foldOnce(t, tt.build)
			if changes != 1 {
				t.Fatalf("changes = %d, want 1", changes)
			}
			if instr.Op != ir.OpConst {
				t.Fatalf("op = %s, want CONST", instr.Op)
			}
			if !sameLiteral(instr.Literal, tt.want) {
				t.Fatalf("literal = %s, want %s", literalDebug(instr.Literal), literalDebug(tt.want))
			}
			if got := instr.Results[0].Type; got != tt.want.Type {
				t.Fatalf("result type = %s, want %s", got, tt.want.Type)
			}
		})
	}
}

func TestFoldConstantsDoesNotFire(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func(*testBuilder, *ir.Block) *ir.Instruction
	}{
		{
			"incompatible_typed_store",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				slot := b.newSlot("s", ir.LocalSlot, ir.StrType)
				expr := b.binary(block, ir.BinaryAdd, b.constInt(block, 1), b.constInt(block, 2))
				b.storeLocal(block, slot, expr.Results[0])
				return expr
			},
		},
		{
			"division_by_zero",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryFloorDiv, b.constInt(block, 1), b.constInt(block, 0))
			},
		},
		{
			"modulo_by_zero",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMod, b.constInt(block, 1), b.constInt(block, 0))
			},
		},
		{
			"negative_shift",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryLShift, b.constInt(block, 1), b.constInt(block, -1))
			},
		},
		{
			"int_true_division_by_zero",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryDiv, b.constInt(block, 1), b.constInt(block, 0))
			},
		},
		{
			"zero_negative_power",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constInt(block, 0), b.constInt(block, -1))
			},
		},
		{
			"negative_power_outside_exact_range",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constInt(block, 2), b.constInt(block, -2000))
			},
		},
		{
			"huge_integer_power",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constInt(block, 2), b.constInt(block, 100000))
			},
		},
		{
			"huge_integer_result",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				huge := new(big.Int).Lsh(big.NewInt(1), maxFoldedBigIntBits)
				return b.binary(block, ir.BinaryAdd, b.constLiteral(block, ir.Literal{Type: ir.IntType, Int: huge}), b.constInt(block, 1))
			},
		},
		{
			"shift_count_too_large",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryLShift, b.constInt(block, 1), b.constInt(block, 100000))
			},
		},
		{
			"boxed_shift_count",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				count := new(big.Int).Lsh(big.NewInt(1), 60)
				return b.binary(block, ir.BinaryLShift, b.constInt(block, 1), b.constLiteral(block, ir.Literal{Type: ir.IntType, Int: count}))
			},
		},
		{
			"mixed_int_float_conversion_overflow",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				huge := new(big.Int).Lsh(big.NewInt(1), 1024)
				return b.binary(block, ir.BinaryAdd, b.constLiteral(block, ir.Literal{Type: ir.IntType, Int: huge}), b.constFloat(block, 1.0))
			},
		},
		{
			"dynamic_operand",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.loadGlobal(block, "x"), b.constInt(block, 1))
			},
		},
		{
			"float_overflow",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMult, b.constFloat(block, 1e308), b.constFloat(block, 10))
			},
		},
		{
			"nonfinite_float_operand",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constFloat(block, math.Inf(1)), b.constFloat(block, 1.0))
			},
		},
		{
			"float_division_by_zero",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryDiv, b.constFloat(block, 1.0), b.constFloat(block, 0.0))
			},
		},
		{
			"float_division_overflow",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryDiv, b.constFloat(block, 1e308), b.constFloat(block, 1e-308))
			},
		},
		{
			"float_modulo_by_zero",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMod, b.constFloat(block, 1.0), b.constFloat(block, 0.0))
			},
		},
		{
			"float_modulo_subnormal_divisor",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMod, b.constFloat(block, 1.0), b.constFloat(block, math.SmallestNonzeroFloat64))
			},
		},
		{
			"float_floor_div_subnormal_divisor",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryFloorDiv, b.constFloat(block, 1.0), b.constFloat(block, math.SmallestNonzeroFloat64))
			},
		},
		{
			"float_power_non_integral_exponent",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constFloat(block, 2.0), b.constFloat(block, 0.5))
			},
		},
		{
			"float_power_overflow",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constFloat(block, 2.0), b.constInt(block, 1024))
			},
		},
		{
			"float_power_large_exponent",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constFloat(block, 2.0), b.constInt(block, -2000))
			},
		},
		{
			"float_power_zero_negative_exponent",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryPow, b.constFloat(block, 0.0), b.constInt(block, -1))
			},
		},
		{
			"membership",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.compare(block, ir.CompareIn, b.constInt(block, 1), b.constInt(block, 2))
			},
		},
		{
			"string_multiply",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMult, b.constStr(block, "ab"), b.constInt(block, 2))
			},
		},
		{
			"string_modulo",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryMod, b.constStr(block, "a"), b.constInt(block, 1))
			},
		},
		{
			"raw_bytes_literal",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constRaw(block, ir.BytesType, `b"ab"`), b.constRaw(block, ir.BytesType, `b"cd"`))
			},
		},
		{
			"complex_literal",
			func(b *testBuilder, block *ir.Block) *ir.Instruction {
				return b.binary(block, ir.BinaryAdd, b.constRaw(block, ir.ComplexType, "1j"), b.constRaw(block, ir.ComplexType, "2j"))
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, instr, changes := foldOnce(t, tt.build)
			if changes != 0 {
				t.Fatalf("changes = %d, want 0", changes)
			}
			if instr.Op == ir.OpConst {
				t.Fatalf("instruction was folded to %s", literalDebug(instr.Literal))
			}
		})
	}
}

func TestFoldConstantsDoesNotNarrowBranchCondition(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	thenBlock := b.newBlock("then")
	elseBlock := b.newBlock("else")
	expr := b.binary(b.entry, ir.BinaryAdd, b.constInt(b.entry, 1), b.constInt(b.entry, 2))
	b.branch(b.entry, expr.Results[0], thenBlock, elseBlock)
	b.ret(thenBlock, nil)
	b.ret(elseBlock, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	changes, err := foldConstants(b.program)
	if err != nil {
		t.Fatalf("foldConstants: %v", err)
	}
	if changes != 0 {
		t.Fatalf("changes = %d, want 0", changes)
	}
	if expr.Op != ir.OpBinary {
		t.Fatalf("expression was folded to %s despite being a branch condition", expr.Op)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("program became invalid: %v", err)
	}
}

func TestFoldConstantsPreservesSpan(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	expr := b.binary(b.entry, ir.BinaryAdd, b.constInt(b.entry, 1), b.constInt(b.entry, 2))
	b.span(expr, 11, 22)
	b.ret(b.entry, expr.Results[0])
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if _, err := foldConstants(b.program); err != nil {
		t.Fatalf("foldConstants: %v", err)
	}
	if expr.Span.Start != 11 || expr.Span.End != 22 {
		t.Fatalf("span = %+v, want 11:22", expr.Span)
	}
}

// literalDebug formats a literal for test failures without depending on the
// unexported dumper helper in package ir.
func literalDebug(lit ir.Literal) string {
	return fmt.Sprintf("%s raw=%q int=%v float=%v str=%q bool=%v",
		lit.Type, lit.Raw, lit.Int, lit.Float, lit.Str, lit.Bool)
}

func mustBigInt(text string) *big.Int {
	value, ok := new(big.Int).SetString(text, 10)
	if !ok {
		panic("invalid big integer test constant: " + text)
	}
	return value
}
