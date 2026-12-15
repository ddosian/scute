package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// Inline fast paths for small-integer arithmetic, comparisons and truthiness.
//
// The container helpers implement the full dynamic protocol: operator hooks,
// big-integer promotion, strings, sequences, bytes and floats. Calling them for
// every scalar operation dominates tight integer loops. These helpers emit a
// guarded fast path in the instruction's own block: when both operands are
// tagged small ints or bools, the operation is performed directly and only the
// slow path calls the generic helper. The fallback preserves every Python
// rule, including bool arithmetic producing int, big-integer promotion and
// operator overloads on user instances.
//
// Tags 1 and 2 are int and bool; bool payloads are 0/1, so the same arithmetic
// and ordering applies. An operation whose result leaves the signed 61-bit
// payload range ([-(1<<60), (1<<60)-1]) falls back to the exact integer layer.

// smallIntBounds returns the decimal constants used by the emitted range
// checks, matching the container helper's bounds.
func smallIntBounds() (min, max string) {
	return "-1152921504606846976", "1152921504606846975"
}

// emitSmallIntGuard emits tag extraction and a condition that is true when
// both operands are int or bool. It returns the shared condition and the two
// payload values.
func (e *emitter) emitSmallIntGuard(left, right string) (both, leftRaw, rightRaw string) {
	leftTag := e.temp()
	e.line("  %s = and i64 %s, 7", leftTag, left)
	rightTag := e.temp()
	e.line("  %s = and i64 %s, 7", rightTag, right)
	leftAdjusted := e.temp()
	e.line("  %s = sub i64 %s, 1", leftAdjusted, leftTag)
	rightAdjusted := e.temp()
	e.line("  %s = sub i64 %s, 1", rightAdjusted, rightTag)
	leftOK := e.temp()
	e.line("  %s = icmp ult i64 %s, 2", leftOK, leftAdjusted)
	rightOK := e.temp()
	e.line("  %s = icmp ult i64 %s, 2", rightOK, rightAdjusted)
	both = e.temp()
	e.line("  %s = and i1 %s, %s", both, leftOK, rightOK)
	leftRaw = e.temp()
	e.line("  %s = ashr i64 %s, 3", leftRaw, left)
	rightRaw = e.temp()
	e.line("  %s = ashr i64 %s, 3", rightRaw, right)
	return both, leftRaw, rightRaw
}

// assignGuarded emits a fast/slow split and defines instr's result as a phi of
// the two arms. The slow arm evaluates the generic helper expression.
func (e *emitter) assignGuarded(instr *ir.Instruction, cond, fallback string, fast func() string) {
	slowLabel := e.label("smallint_slow")
	fastLabel := e.label("smallint_fast")
	doneLabel := e.label("smallint_done")
	e.line("  br i1 %s, label %%%s, label %%%s", cond, fastLabel, slowLabel)
	e.line("%s:", slowLabel)
	slowValue := e.temp()
	e.line("  %s = %s", slowValue, fallback)
	e.line("  br label %%%s", doneLabel)
	e.line("%s:", fastLabel)
	fastValue := fast()
	e.line("  br label %%%s", doneLabel)
	e.line("%s:", doneLabel)
	e.defineResult(instr.Results[0].ID, fmt.Sprintf(
		"phi i64 [ %s, %%%s ], [ %s, %%%s ]",
		slowValue, slowLabel, fastValue, fastLabel))
}

// packSmallInt tags a raw payload SSA value as a small int.
func (e *emitter) packSmallInt(raw string) string {
	shifted := e.temp()
	e.line("  %s = shl i64 %s, 3", shifted, raw)
	tagged := e.temp()
	e.line("  %s = or i64 %s, %d", tagged, shifted, tagInt)
	return tagged
}

// packBool tags a raw i1 SSA value as a bool.
func (e *emitter) packBool(raw string) string {
	wide := e.temp()
	e.line("  %s = zext i1 %s to i64", wide, raw)
	shifted := e.temp()
	e.line("  %s = shl i64 %s, 3", shifted, wide)
	tagged := e.temp()
	e.line("  %s = or i64 %s, %d", tagged, shifted, tagBool)
	return tagged
}

// assignFastBinary emits an inline path for int/bool add, subtract and
// multiply. It returns false and emits nothing for unsupported operators or
// instructions without a result.
func (e *emitter) assignFastBinary(instr *ir.Instruction, op ir.BinaryOp, left, right, fallback string) bool {
	if len(instr.Results) == 0 || instr.Results[0] == nil {
		return false
	}
	switch op {
	case ir.BinaryAdd, ir.BinarySub, ir.BinaryMult:
	default:
		return false
	}
	both, leftRaw, rightRaw := e.emitSmallIntGuard(left, right)
	minValue, maxValue := smallIntBounds()
	switch op {
	case ir.BinaryAdd, ir.BinarySub:
		resultRaw := e.temp()
		if op == ir.BinaryAdd {
			e.line("  %s = add i64 %s, %s", resultRaw, leftRaw, rightRaw)
		} else {
			e.line("  %s = sub i64 %s, %s", resultRaw, leftRaw, rightRaw)
		}
		hi := e.temp()
		e.line("  %s = icmp sgt i64 %s, %s", hi, resultRaw, maxValue)
		lo := e.temp()
		e.line("  %s = icmp slt i64 %s, %s", lo, resultRaw, minValue)
		bad := e.temp()
		e.line("  %s = or i1 %s, %s", bad, hi, lo)
		inRange := e.temp()
		e.line("  %s = xor i1 %s, true", inRange, bad)
		cond := e.temp()
		e.line("  %s = and i1 %s, %s", cond, both, inRange)
		e.assignGuarded(instr, cond, fallback, func() string {
			return e.packSmallInt(resultRaw)
		})
		return true
	case ir.BinaryMult:
		leftWide := e.temp()
		e.line("  %s = sext i64 %s to i128", leftWide, leftRaw)
		rightWide := e.temp()
		e.line("  %s = sext i64 %s to i128", rightWide, rightRaw)
		wide := e.temp()
		e.line("  %s = mul i128 %s, %s", wide, leftWide, rightWide)
		hi := e.temp()
		e.line("  %s = icmp sgt i128 %s, %s", hi, wide, maxValue)
		lo := e.temp()
		e.line("  %s = icmp slt i128 %s, %s", lo, wide, minValue)
		bad := e.temp()
		e.line("  %s = or i1 %s, %s", bad, hi, lo)
		inRange := e.temp()
		e.line("  %s = xor i1 %s, true", inRange, bad)
		cond := e.temp()
		e.line("  %s = and i1 %s, %s", cond, both, inRange)
		e.assignGuarded(instr, cond, fallback, func() string {
			raw := e.temp()
			e.line("  %s = trunc i128 %s to i64", raw, wide)
			return e.packSmallInt(raw)
		})
		return true
	}
	return false
}

// assignFastCompare emits direct small-int/bool ordering and equality
// comparisons. Identity, membership and container comparisons stay on the
// generic path.
func (e *emitter) assignFastCompare(instr *ir.Instruction, op ir.CompareOp, left, right, fallback string) bool {
	if len(instr.Results) == 0 || instr.Results[0] == nil {
		return false
	}
	var predicate string
	switch op {
	case ir.CompareEq:
		predicate = "eq"
	case ir.CompareNotEq:
		predicate = "ne"
	case ir.CompareLt:
		predicate = "slt"
	case ir.CompareLtE:
		predicate = "sle"
	case ir.CompareGt:
		predicate = "sgt"
	case ir.CompareGtE:
		predicate = "sge"
	default:
		return false
	}
	both, leftRaw, rightRaw := e.emitSmallIntGuard(left, right)
	e.assignGuarded(instr, both, fallback, func() string {
		cmp := e.temp()
		e.line("  %s = icmp %s i64 %s, %s", cmp, predicate, leftRaw, rightRaw)
		return e.packBool(cmp)
	})
	return true
}

// assignFastTruth emits direct truthiness for int, bool and None values.
// Strings, floats, containers and instances still use the generic helper.
func (e *emitter) assignFastTruth(instr *ir.Instruction, value, fallback string) bool {
	if len(instr.Results) == 0 || instr.Results[0] == nil {
		return false
	}
	tag := e.temp()
	e.line("  %s = and i64 %s, 7", tag, value)
	nonzero := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", nonzero, tag)
	atMostNone := e.temp()
	e.line("  %s = icmp sle i64 %s, %d", atMostNone, tag, tagNone)
	cond := e.temp()
	e.line("  %s = and i1 %s, %s", cond, nonzero, atMostNone)
	e.assignGuarded(instr, cond, fallback, func() string {
		isInt := e.temp()
		e.line("  %s = icmp eq i64 %s, %d", isInt, tag, tagInt)
		intNonzero := e.temp()
		e.line("  %s = icmp ne i64 %s, %d", intNonzero, value, tagInt)
		boolTrue := e.temp()
		e.line("  %s = icmp eq i64 %s, %d", boolTrue, value, (1<<3)|tagBool)
		truth := e.temp()
		e.line("  %s = select i1 %s, i1 %s, i1 %s", truth, isInt, intNonzero, boolTrue)
		return e.packBool(truth)
	})
	return true
}
