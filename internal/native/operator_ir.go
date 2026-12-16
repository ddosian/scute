package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// Operator overloading for own-class instances (P7.10).
//
// Every Python operator has a pair of type-level hooks. `a + b` tries
// `type(a).__add__(a, b)` and then `type(b).__radd__(b, a)`; `a < b` tries
// `type(a).__lt__(a, b)` and then `type(b).__gt__(b, a)`. A hook that returns
// the NotImplemented singleton (kind 25) declines the operation, so the next
// candidate is tried. Subclass priority is not implemented yet because
// inheritance is P7.08; with no subclasses, the left operand's hook always goes
// first, which is the CPython order for unrelated types.
//
// Augmented assignment has its own opcode (OpInPlaceBinary) so `a += b` can try
// `type(a).__iadd__(a, b)` before falling back to `a + b`. The assignment itself
// is unchanged: the target is rebound to the hook's result, as in Python, so a
// hook that mutates and returns the receiver keeps its identity.
//
// The hooks are looked up in the type namespace only (the instance dictionary
// must not shadow operators) and are invoked through scute_call_value, so a
// plain function, a method defined in the class body, or a callable value all
// work. Equality also routes through __eq__ inside containers, which is what
// makes membership, dict keys and set elements observe user-defined equality.
//
// Unsupported combinations stay explicit: an operand with no matching hook
// falls through to the existing primitive path, which raises a TypeError for a
// user object instead of silently using an unrelated primitive operation.

// binaryDunder describes the forward and reflected hook names for one operator.
type binaryDunder struct {
	forward   string
	reflected string
	inPlace   string
}

// binaryDunders is a fixed table: emission never iterates it, only looks up the
// operator code, so map order cannot affect generated IR.
var binaryDunders = map[ir.BinaryOp]binaryDunder{
	ir.BinaryAdd:      {forward: "__add__", reflected: "__radd__", inPlace: "__iadd__"},
	ir.BinarySub:      {forward: "__sub__", reflected: "__rsub__", inPlace: "__isub__"},
	ir.BinaryMult:     {forward: "__mul__", reflected: "__rmul__", inPlace: "__imul__"},
	ir.BinaryMatMult:  {forward: "__matmul__", reflected: "__rmatmul__", inPlace: "__imatmul__"},
	ir.BinaryDiv:      {forward: "__truediv__", reflected: "__rtruediv__", inPlace: "__itruediv__"},
	ir.BinaryMod:      {forward: "__mod__", reflected: "__rmod__", inPlace: "__imod__"},
	ir.BinaryPow:      {forward: "__pow__", reflected: "__rpow__", inPlace: "__ipow__"},
	ir.BinaryLShift:   {forward: "__lshift__", reflected: "__rlshift__", inPlace: "__ilshift__"},
	ir.BinaryRShift:   {forward: "__rshift__", reflected: "__rrshift__", inPlace: "__irshift__"},
	ir.BinaryBitOr:    {forward: "__or__", reflected: "__ror__", inPlace: "__ior__"},
	ir.BinaryBitXor:   {forward: "__xor__", reflected: "__rxor__", inPlace: "__ixor__"},
	ir.BinaryBitAnd:   {forward: "__and__", reflected: "__rand__", inPlace: "__iand__"},
	ir.BinaryFloorDiv: {forward: "__floordiv__", reflected: "__rfloordiv__", inPlace: "__ifloordiv__"},
}

// orderDunders maps an ordering comparison to the hook pair Python tries:
// the left operand's comparison and the right operand's mirror.
var orderDunders = map[ir.CompareOp]binaryDunder{
	ir.CompareLt:  {forward: "__lt__", reflected: "__gt__"},
	ir.CompareLtE: {forward: "__le__", reflected: "__ge__"},
	ir.CompareGt:  {forward: "__gt__", reflected: "__lt__"},
	ir.CompareGtE: {forward: "__ge__", reflected: "__le__"},
}

// emitOperatorSupport emits the runtime helpers used to call operator hooks.
// They are target-independent LLVM IR like the rest of the container helpers.
func (e *emitter) emitOperatorSupport(m containerMessages) {
	e.emitOperatorCore()
	e.emitOperatorHooks(m)
	e.emitInstanceProtocolSupport(m)
}

// emitOperatorCore emits the hook lookup, invocation and dispatch helpers.
func (e *emitter) emitOperatorCore() {
	fmt.Fprintf(&e.out, `define internal i64 @scute_notimplemented_value() {
entry:
  %%addr = ptrtoint ptr @.scute_notimplemented to i64
  ret i64 %%addr
}

define internal i64 @scute_is_instance(i64 %%value) {
entry:
  %%null = icmp eq i64 %%value, 0
  br i1 %%null, label %%no, label %%check
check:
  %%tag = and i64 %%value, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%object, label %%no
object:
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isinst = icmp eq i64 %%kind, %d
  %%raw = zext i1 %%isinst to i64
  ret i64 %%raw
no:
  ret i64 0
}

define internal i64 @scute_is_notimplemented(i64 %%value) {
entry:
  %%null = icmp eq i64 %%value, 0
  br i1 %%null, label %%no, label %%check
check:
  %%tag = and i64 %%value, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%object, label %%no
object:
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isni = icmp eq i64 %%kind, %d
  %%raw = zext i1 %%isni to i64
  ret i64 %%raw
no:
  ret i64 0
}

; scute_dunder_lookup finds a hook in the receiver's type namespace. Instance
; attributes are deliberately not consulted. The first result word is 1 when
; found; the second is the stored value (None when absent).
define internal { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%key) {
entry:
  %%null = icmp eq i64 %%value, 0
  br i1 %%null, label %%absent, label %%check
check:
  %%tag = and i64 %%value, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%object, label %%absent
object:
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isinst = icmp eq i64 %%kind, %d
  br i1 %%isinst, label %%lookup, label %%absent
lookup:
  %%typep = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%typep
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%key)
  ret { i64, i64 } %%pair
absent:
  %%a0 = insertvalue { i64, i64 } undef, i64 0, 0
  %%a1 = insertvalue { i64, i64 } %%a0, i64 %d, 1
  ret { i64, i64 } %%a1
}

define internal i64 @scute_dunder_call0(i64 %%func, i64 %%self) {
entry:
  %%argv = alloca i64, i64 1
  store i64 %%self, ptr %%argv
  %%result = call i64 @scute_call_value(i64 %%func, i32 1, ptr %%argv, i64 0)
  ret i64 %%result
}

define internal i64 @scute_dunder_call1(i64 %%func, i64 %%self, i64 %%arg) {
entry:
  %%argv = alloca i64, i64 2
  store i64 %%self, ptr %%argv
  %%argp = getelementptr i64, ptr %%argv, i64 1
  store i64 %%arg, ptr %%argp
  %%result = call i64 @scute_call_value(i64 %%func, i32 2, ptr %%argv, i64 0)
  ret i64 %%result
}

define internal i64 @scute_dunder_call2(i64 %%func, i64 %%self, i64 %%arg1, i64 %%arg2) {
entry:
  %%argv = alloca i64, i64 3
  store i64 %%self, ptr %%argv
  %%arg1p = getelementptr i64, ptr %%argv, i64 1
  store i64 %%arg1, ptr %%arg1p
  %%arg2p = getelementptr i64, ptr %%argv, i64 2
  store i64 %%arg2, ptr %%arg2p
  %%result = call i64 @scute_call_value(i64 %%func, i32 3, ptr %%argv, i64 0)
  ret i64 %%result
}

; scute_try_dunder calls receiver.key(receiver, arg) when the hook exists and
; does not return NotImplemented. {1, value} means the hook handled the
; operation; {0, None} means the caller should try the next candidate.
define internal { i64, i64 } @scute_try_dunder(i64 %%receiver, i64 %%arg, i64 %%key) {
entry:
  %%pair = call { i64, i64 } @scute_dunder_lookup(i64 %%receiver, i64 %%key)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%func = extractvalue { i64, i64 } %%pair, 1
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%call, label %%missing
call:
  %%result = call i64 @scute_dunder_call1(i64 %%func, i64 %%receiver, i64 %%arg)
  %%niraw = call i64 @scute_is_notimplemented(i64 %%result)
  %%ni = icmp ne i64 %%niraw, 0
  br i1 %%ni, label %%missing, label %%handled
handled:
  %%h0 = insertvalue { i64, i64 } undef, i64 1, 0
  %%h1 = insertvalue { i64, i64 } %%h0, i64 %%result, 1
  ret { i64, i64 } %%h1
missing:
  %%m0 = insertvalue { i64, i64 } undef, i64 0, 0
  %%m1 = insertvalue { i64, i64 } %%m0, i64 %d, 1
  ret { i64, i64 } %%m1
}

define internal { i64, i64 } @scute_try_binary(i64 %%a, i64 %%b, i64 %%lname, i64 %%rname) {
entry:
  %%left = call { i64, i64 } @scute_try_dunder(i64 %%a, i64 %%b, i64 %%lname)
  %%lfound = extractvalue { i64, i64 } %%left, 0
  %%lhas = icmp ne i64 %%lfound, 0
  br i1 %%lhas, label %%left_done, label %%right
left_done:
  ret { i64, i64 } %%left
right:
  %%rf = call { i64, i64 } @scute_try_dunder(i64 %%b, i64 %%a, i64 %%rname)
  ret { i64, i64 } %%rf
}

define internal i64 @scute_bool_of(i64 %%value) {
entry:
  %%raw = call i64 @scute_truth_value(i64 %%value)
  %%shifted = shl i64 %%raw, 3
  %%tagged = or i64 %%shifted, 2
  ret i64 %%tagged
}

define internal i64 @scute_not_bool_of(i64 %%value) {
entry:
  %%raw = call i64 @scute_truth_value(i64 %%value)
  %%inverted = xor i64 %%raw, 1
  %%shifted = shl i64 %%inverted, 3
  %%tagged = or i64 %%shifted, 2
  ret i64 %%tagged
}

; scute_binary_op applies the forward and reflected hooks for one operator and
; otherwise runs the value's built-in binary operation unchanged.
define internal i64 @scute_binary_op(i64 %%op, i64 %%a, i64 %%b, ptr %%lnamep, ptr %%rnamep) {
entry:
  %%laddr = ptrtoint ptr %%lnamep to i64
  %%lname = or i64 %%laddr, %d
  %%raddr = ptrtoint ptr %%rnamep to i64
  %%rname = or i64 %%raddr, %d
  %%pair = call { i64, i64 } @scute_try_binary(i64 %%a, i64 %%b, i64 %%lname, i64 %%rname)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%handled = icmp ne i64 %%found, 0
  br i1 %%handled, label %%hook, label %%fallback
hook:
  %%value = extractvalue { i64, i64 } %%pair, 1
  ret i64 %%value
fallback:
  %%result = call i64 @scute_binary_value(i64 %%op, i64 %%a, i64 %%b)
  ret i64 %%result
}

; scute_inplace_binary tries only the left operand's in-place hook, then the
; ordinary binary protocol (which itself tries the reflected hook).
define internal i64 @scute_inplace_binary(i64 %%op, i64 %%a, i64 %%b, ptr %%inamep, ptr %%lnamep, ptr %%rnamep) {
entry:
  %%ov = call { i64, i64 } @scute_inplace_override(i64 %%op, i64 %%a, i64 %%b)
  %%ovfound = extractvalue { i64, i64 } %%ov, 0
  %%ovhandled = icmp ne i64 %%ovfound, 0
  br i1 %%ovhandled, label %%ov_done, label %%dunder
ov_done:
  %%ovvalue = extractvalue { i64, i64 } %%ov, 1
  ret i64 %%ovvalue
dunder:
  %%iaddr = ptrtoint ptr %%inamep to i64
  %%iname = or i64 %%iaddr, %d
  %%pair = call { i64, i64 } @scute_try_dunder(i64 %%a, i64 %%b, i64 %%iname)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%handled = icmp ne i64 %%found, 0
  br i1 %%handled, label %%hook, label %%fallback
hook:
  %%value = extractvalue { i64, i64 } %%pair, 1
  ret i64 %%value
fallback:
  %%result = call i64 @scute_binary_op(i64 %%op, i64 %%a, i64 %%b, ptr %%lnamep, ptr %%rnamep)
  ret i64 %%result
}

; scute_eq_op calls __eq__ on each side (left first, then reflected through the
; right operand), coercing a truthy hook result to a bool. When neither side
; defines __eq__ the built-in comparison decides, which yields identity
; equality for user objects.
define internal i64 @scute_eq_op(i64 %%a, i64 %%b) {
entry:
  %%naddr = ptrtoint ptr %s to i64
  %%name = or i64 %%naddr, %d
  %%pair = call { i64, i64 } @scute_try_dunder(i64 %%a, i64 %%b, i64 %%name)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%left, label %%right
left:
  %%lv = extractvalue { i64, i64 } %%pair, 1
  %%lb = call i64 @scute_bool_of(i64 %%lv)
  ret i64 %%lb
right:
  %%rp = call { i64, i64 } @scute_try_dunder(i64 %%b, i64 %%a, i64 %%name)
  %%rfound = extractvalue { i64, i64 } %%rp, 0
  %%rhas = icmp ne i64 %%rfound, 0
  br i1 %%rhas, label %%reflected, label %%fallback
reflected:
  %%rv = extractvalue { i64, i64 } %%rp, 1
  %%rb = call i64 @scute_bool_of(i64 %%rv)
  ret i64 %%rb
fallback:
  %%result = call i64 @scute_compare_value(i64 0, i64 %%a, i64 %%b)
  ret i64 %%result
}

; scute_ne_op follows Python's __ne__ protocol: an explicit __ne__ wins; a
; missing __ne__ negates __eq__; each side is tried before giving up.
define internal i64 @scute_ne_op(i64 %%a, i64 %%b) {
entry:
  %%neaddr = ptrtoint ptr %s to i64
  %%nename = or i64 %%neaddr, %d
  %%eqaddr = ptrtoint ptr %s to i64
  %%eqname = or i64 %%eqaddr, %d
  %%lnpair = call { i64, i64 } @scute_dunder_lookup(i64 %%a, i64 %%nename)
  %%lnfound = extractvalue { i64, i64 } %%lnpair, 0
  %%lnhas = icmp ne i64 %%lnfound, 0
  br i1 %%lnhas, label %%left_ne, label %%left_eq
left_ne:
  %%lnfunc = extractvalue { i64, i64 } %%lnpair, 1
  %%lnev = call i64 @scute_dunder_call1(i64 %%lnfunc, i64 %%a, i64 %%b)
  %%lniraw = call i64 @scute_is_notimplemented(i64 %%lnev)
  %%lni = icmp ne i64 %%lniraw, 0
  br i1 %%lni, label %%right_ne, label %%left_ne_value
left_ne_value:
  %%lneb = call i64 @scute_bool_of(i64 %%lnev)
  ret i64 %%lneb
left_eq:
  %%lefteq = call { i64, i64 } @scute_try_dunder(i64 %%a, i64 %%b, i64 %%eqname)
  %%lefound = extractvalue { i64, i64 } %%lefteq, 0
  %%lehas = icmp ne i64 %%lefound, 0
  br i1 %%lehas, label %%left_eq_value, label %%right_ne
left_eq_value:
  %%leev = extractvalue { i64, i64 } %%lefteq, 1
  %%leeb = call i64 @scute_not_bool_of(i64 %%leev)
  ret i64 %%leeb
right_ne:
  %%rnpair = call { i64, i64 } @scute_dunder_lookup(i64 %%b, i64 %%nename)
  %%rnfound = extractvalue { i64, i64 } %%rnpair, 0
  %%rnhas = icmp ne i64 %%rnfound, 0
  br i1 %%rnhas, label %%right_ne_hook, label %%right_eq
right_ne_hook:
  %%rnfunc = extractvalue { i64, i64 } %%rnpair, 1
  %%rnev = call i64 @scute_dunder_call1(i64 %%rnfunc, i64 %%b, i64 %%a)
  %%rniraw = call i64 @scute_is_notimplemented(i64 %%rnev)
  %%rni = icmp ne i64 %%rniraw, 0
  br i1 %%rni, label %%right_eq, label %%right_ne_value
right_ne_value:
  %%rneb = call i64 @scute_bool_of(i64 %%rnev)
  ret i64 %%rneb
right_eq:
  %%righteq = call { i64, i64 } @scute_try_dunder(i64 %%b, i64 %%a, i64 %%eqname)
  %%refound = extractvalue { i64, i64 } %%righteq, 0
  %%rehas = icmp ne i64 %%refound, 0
  br i1 %%rehas, label %%right_eq_value, label %%fallback
right_eq_value:
  %%reev = extractvalue { i64, i64 } %%righteq, 1
  %%reeb = call i64 @scute_not_bool_of(i64 %%reev)
  ret i64 %%reeb
fallback:
  %%result = call i64 @scute_compare_value(i64 1, i64 %%a, i64 %%b)
  ret i64 %%result
}

; scute_order_op applies the ordering hooks: left.forward(right), then
; right.reflected(left). A comparison hook's result is coerced through
; truthiness because the IR comparison result is statically Bool.
define internal i64 @scute_order_op(i64 %%op, i64 %%a, i64 %%b, ptr %%lnamep, ptr %%rnamep) {
entry:
  %%laddr = ptrtoint ptr %%lnamep to i64
  %%lname = or i64 %%laddr, %d
  %%raddr = ptrtoint ptr %%rnamep to i64
  %%rname = or i64 %%raddr, %d
  %%pair = call { i64, i64 } @scute_try_dunder(i64 %%a, i64 %%b, i64 %%lname)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%left, label %%right
left:
  %%lv = extractvalue { i64, i64 } %%pair, 1
  %%lb = call i64 @scute_bool_of(i64 %%lv)
  ret i64 %%lb
right:
  %%rp = call { i64, i64 } @scute_try_dunder(i64 %%b, i64 %%a, i64 %%rname)
  %%rfound = extractvalue { i64, i64 } %%rp, 0
  %%rhas = icmp ne i64 %%rfound, 0
  br i1 %%rhas, label %%reflected, label %%fallback
reflected:
  %%rv = extractvalue { i64, i64 } %%rp, 1
  %%rb = call i64 @scute_bool_of(i64 %%rv)
  ret i64 %%rb
fallback:
  %%result = call i64 @scute_compare_value(i64 %%op, i64 %%a, i64 %%b)
  ret i64 %%result
}

; scute_instance_eq is the __eq__ path used inside containers (membership,
; dict keys, set elements). It returns a raw 0/1 and never recurses through
; scute_equal_value.
define internal i64 @scute_instance_eq(i64 %%a, i64 %%b) {
entry:
  %%naddr = ptrtoint ptr %s to i64
  %%name = or i64 %%naddr, %d
  %%pair = call { i64, i64 } @scute_try_dunder(i64 %%a, i64 %%b, i64 %%name)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%left, label %%right
left:
  %%lv = extractvalue { i64, i64 } %%pair, 1
  %%lb = call i64 @scute_truth_value(i64 %%lv)
  ret i64 %%lb
right:
  %%rp = call { i64, i64 } @scute_try_dunder(i64 %%b, i64 %%a, i64 %%name)
  %%rfound = extractvalue { i64, i64 } %%rp, 0
  %%rhas = icmp ne i64 %%rfound, 0
  br i1 %%rhas, label %%reflected, label %%fallback
reflected:
  %%rv = extractvalue { i64, i64 } %%rp, 1
  %%rb = call i64 @scute_truth_value(i64 %%rv)
  ret i64 %%rb
fallback:
  ret i64 0
}

`, containerKindInstance, containerKindNotImplemented, containerKindInstance, tagNone, tagNone,
		tagStr, tagStr, tagStr,
		e.str("__eq__"), tagStr,
		e.str("__ne__"), tagStr, e.str("__eq__"), tagStr,
		tagStr, tagStr,
		e.str("__eq__"), tagStr,
	)
}

// containerInPlaceBinary lowers augmented assignment through the in-place
// hooks, falling back to the ordinary binary protocol.
func (e *emitter) containerInPlaceBinary(instr *ir.Instruction) error {
	left, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	right, err := e.arg(instr, 1)
	if err != nil {
		return err
	}
	op := ir.BinaryOp(instr.Int)
	var fallback string
	if dunder, ok := binaryDunders[op]; !ok {
		fallback = fmt.Sprintf("call i64 @scute_binary_value(i64 %d, i64 %s, i64 %s)", instr.Int, left, right)
	} else {
		fallback = fmt.Sprintf(
			"call i64 @scute_inplace_binary(i64 %d, i64 %s, i64 %s, ptr %s, ptr %s, ptr %s)",
			instr.Int, left, right, e.str(dunder.inPlace), e.str(dunder.forward), e.str(dunder.reflected))
	}
	if e.assignFastBinary(instr, op, left, right, fallback) {
		return nil
	}
	e.assign(instr, fallback)
	return nil
}

// binaryDunderCall returns the emitted call for a plain binary operation.
func (e *emitter) binaryDunderCall(op ir.BinaryOp, left, right string) string {
	dunder, ok := binaryDunders[op]
	if !ok {
		return fmt.Sprintf("call i64 @scute_binary_value(i64 %d, i64 %s, i64 %s)", int(op), left, right)
	}
	return fmt.Sprintf("call i64 @scute_binary_op(i64 %d, i64 %s, i64 %s, ptr %s, ptr %s)",
		int(op), left, right, e.str(dunder.forward), e.str(dunder.reflected))
}

// comparisonDunderCall returns the emitted call for a comparison. Identity and
// membership keep the built-in comparison path; only the rich comparisons have
// user hooks.
func (e *emitter) comparisonDunderCall(op ir.CompareOp, left, right string) string {
	switch op {
	case ir.CompareEq:
		return fmt.Sprintf("call i64 @scute_eq_op(i64 %s, i64 %s)", left, right)
	case ir.CompareNotEq:
		return fmt.Sprintf("call i64 @scute_ne_op(i64 %s, i64 %s)", left, right)
	case ir.CompareLt, ir.CompareLtE, ir.CompareGt, ir.CompareGtE:
		dunder := orderDunders[op]
		return fmt.Sprintf("call i64 @scute_order_op(i64 %d, i64 %s, i64 %s, ptr %s, ptr %s)",
			int(op), left, right, e.str(dunder.forward), e.str(dunder.reflected))
	default:
		return fmt.Sprintf("call i64 @scute_compare_value(i64 %d, i64 %s, i64 %s)", int(op), left, right)
	}
}

// notImplementedValue emits a load of the NotImplemented singleton.
func (e *emitter) notImplementedValue() string {
	value := e.temp()
	e.line("  %s = call i64 @scute_notimplemented_value()", value)
	return value
}
