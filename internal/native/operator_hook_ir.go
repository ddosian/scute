package native

import "fmt"

// Conversion, truth, length, hash and membership hooks for own-class instances
// (P7.10). Each helper looks its hook up in the type namespace, invokes it with
// the instance, and validates the result type exactly as CPython does.
//
// scute_instance_eq lives with the operator core because container equality
// routes through it; the helpers here are the ones the conversion builtins,
// truthiness, len(), dict/set hashing and membership call.

func (e *emitter) emitOperatorHooks(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_instance_truth implements bool(instance): __bool__ must return a bool,
; otherwise __len__ decides, otherwise the object is true.
define internal i64 @scute_instance_truth(i64 %%value) {
entry:
  %%baddr = ptrtoint ptr %s to i64
  %%bname = or i64 %%baddr, %d
  %%bpair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%bname)
  %%bfound = extractvalue { i64, i64 } %%bpair, 0
  %%bhas = icmp ne i64 %%bfound, 0
  br i1 %%bhas, label %%bool_hook, label %%try_len
bool_hook:
  %%bfunc = extractvalue { i64, i64 } %%bpair, 1
  %%bresult = call i64 @scute_dunder_call0(i64 %%bfunc, i64 %%value)
  %%btag = and i64 %%bresult, 7
  %%isbool = icmp eq i64 %%btag, 2
  br i1 %%isbool, label %%bool_ok, label %%bool_bad
bool_ok:
  %%braw = ashr i64 %%bresult, 3
  ret i64 %%braw
bool_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
try_len:
  %%laddr = ptrtoint ptr %s to i64
  %%lname = or i64 %%laddr, %d
  %%lpair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%lname)
  %%lfound = extractvalue { i64, i64 } %%lpair, 0
  %%lhas = icmp ne i64 %%lfound, 0
  br i1 %%lhas, label %%len_hook, label %%truthy
len_hook:
  %%lfunc = extractvalue { i64, i64 } %%lpair, 1
  %%lresult = call i64 @scute_dunder_call0(i64 %%lfunc, i64 %%value)
  %%ltag = and i64 %%lresult, 7
  %%isint = icmp eq i64 %%ltag, 1
  %%isbool2 = icmp eq i64 %%ltag, 2
  %%isnumber = or i1 %%isint, %%isbool2
  br i1 %%isnumber, label %%len_ok, label %%len_bad
len_ok:
  %%lraw = ashr i64 %%lresult, 3
  %%negative = icmp slt i64 %%lraw, 0
  br i1 %%negative, label %%len_negative, label %%len_convert
len_convert:
  %%nonzero = icmp ne i64 %%lraw, 0
  %%truth = zext i1 %%nonzero to i64
  ret i64 %%truth
len_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
len_negative:
  call void @scute_rt_error(ptr %s)
  unreachable
truthy:
  ret i64 1
}

; scute_instance_len implements len(instance) through __len__.
define internal i64 @scute_instance_len(i64 %%value) {
entry:
  %%laddr = ptrtoint ptr %s to i64
  %%lname = or i64 %%laddr, %d
  %%pair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%lname)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%hook, label %%missing
hook:
  %%func = extractvalue { i64, i64 } %%pair, 1
  %%result = call i64 @scute_dunder_call0(i64 %%func, i64 %%value)
  %%tag = and i64 %%result, 7
  %%isint = icmp eq i64 %%tag, 1
  %%isbool = icmp eq i64 %%tag, 2
  %%isnumber = or i1 %%isint, %%isbool
  br i1 %%isnumber, label %%number, label %%bad
number:
  %%raw = ashr i64 %%result, 3
  %%negative = icmp slt i64 %%raw, 0
  br i1 %%negative, label %%negative_error, label %%tagged
tagged:
  %%packed = call i64 @scute_tag_int(i64 %%raw)
  ret i64 %%packed
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
negative_error:
  call void @scute_rt_error(ptr %s)
  unreachable
missing:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_instance_int implements int(instance) through __int__, then __index__.
define internal i64 @scute_instance_int(i64 %%value) {
entry:
  %%iaddr = ptrtoint ptr %s to i64
  %%iname = or i64 %%iaddr, %d
  %%ipair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%iname)
  %%ifound = extractvalue { i64, i64 } %%ipair, 0
  %%ihas = icmp ne i64 %%ifound, 0
  br i1 %%ihas, label %%int_hook, label %%try_index
int_hook:
  %%ifunc = extractvalue { i64, i64 } %%ipair, 1
  %%iresult = call i64 @scute_dunder_call0(i64 %%ifunc, i64 %%value)
  br label %%require_int
try_index:
  %%xaddr = ptrtoint ptr %s to i64
  %%xname = or i64 %%xaddr, %d
  %%xpair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%xname)
  %%xfound = extractvalue { i64, i64 } %%xpair, 0
  %%xhas = icmp ne i64 %%xfound, 0
  br i1 %%xhas, label %%index_hook, label %%missing
index_hook:
  %%xfunc = extractvalue { i64, i64 } %%xpair, 1
  %%xresult = call i64 @scute_dunder_call0(i64 %%xfunc, i64 %%value)
  br label %%require_int
require_int:
  %%result = phi i64 [ %%iresult, %%int_hook ], [ %%xresult, %%index_hook ]
  %%tag = and i64 %%result, 7
  %%isint = icmp eq i64 %%tag, 1
  %%isbool = icmp eq i64 %%tag, 2
  %%isnumber = or i1 %%isint, %%isbool
  br i1 %%isnumber, label %%pack, label %%bad
pack:
  %%raw = ashr i64 %%result, 3
  %%shifted = shl i64 %%raw, 3
  %%packed = or i64 %%shifted, 1
  ret i64 %%packed
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
missing:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_instance_float implements float(instance) through __float__, then
; __index__ (int results are promoted exactly).
define internal i64 @scute_instance_float(i64 %%value) {
entry:
  %%faddr = ptrtoint ptr %s to i64
  %%fname = or i64 %%faddr, %d
  %%fpair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%fname)
  %%ffound = extractvalue { i64, i64 } %%fpair, 0
  %%fhas = icmp ne i64 %%ffound, 0
  br i1 %%fhas, label %%float_hook, label %%try_index
float_hook:
  %%ffunc = extractvalue { i64, i64 } %%fpair, 1
  %%fresult = call i64 @scute_dunder_call0(i64 %%ffunc, i64 %%value)
  %%ftag = and i64 %%fresult, 7
  %%isfloat = icmp eq i64 %%ftag, 5
  br i1 %%isfloat, label %%done, label %%float_bad
done:
  ret i64 %%fresult
float_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
try_index:
  %%xaddr = ptrtoint ptr %s to i64
  %%xname = or i64 %%xaddr, %d
  %%xpair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%xname)
  %%xfound = extractvalue { i64, i64 } %%xpair, 0
  %%xhas = icmp ne i64 %%xfound, 0
  br i1 %%xhas, label %%index_hook, label %%missing
index_hook:
  %%xfunc = extractvalue { i64, i64 } %%xpair, 1
  %%xresult = call i64 @scute_dunder_call0(i64 %%xfunc, i64 %%value)
  %%xtag = and i64 %%xresult, 7
  %%xisint = icmp eq i64 %%xtag, 1
  %%xisbool = icmp eq i64 %%xtag, 2
  %%xisnumber = or i1 %%xisint, %%xisbool
  br i1 %%xisnumber, label %%promote, label %%index_bad
promote:
  %%xraw = ashr i64 %%xresult, 3
  %%asdouble = sitofp i64 %%xraw to double
  %%tagged = call i64 @scute_float_make(double %%asdouble)
  ret i64 %%tagged
index_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
missing:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_check_instance_hashable validates the hash protocol: __hash__ = None
; makes the object unhashable, and a __hash__ hook must return an integer.
; Dictionary and set lookup is linear equality, so the hash value itself is not
; consumed, but the protocol and its failure modes are preserved.
define internal void @scute_check_instance_hashable(i64 %%value) {
entry:
  %%haddr = ptrtoint ptr %s to i64
  %%hname = or i64 %%haddr, %d
  %%pair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%hname)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%hook, label %%done
hook:
  %%func = extractvalue { i64, i64 } %%pair, 1
  %%notnone = icmp ne i64 %%func, %d
  br i1 %%notnone, label %%call_hook, label %%unhashable
call_hook:
  %%result = call i64 @scute_dunder_call0(i64 %%func, i64 %%value)
  %%rtag = and i64 %%result, 7
  %%isint = icmp eq i64 %%rtag, 1
  %%isbool = icmp eq i64 %%rtag, 2
  %%isnumber = or i1 %%isint, %%isbool
  br i1 %%isnumber, label %%done, label %%bad
done:
  ret void
unhashable:
  call void @scute_rt_error(ptr %s)
  unreachable
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_instance_contains implements membership through __contains__.
define internal i64 @scute_instance_contains(i64 %%hay, i64 %%needle) {
entry:
  %%caddr = ptrtoint ptr %s to i64
  %%cname = or i64 %%caddr, %d
  %%pair = call { i64, i64 } @scute_dunder_lookup(i64 %%hay, i64 %%cname)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%hook, label %%missing
hook:
  %%func = extractvalue { i64, i64 } %%pair, 1
  %%result = call i64 @scute_dunder_call1(i64 %%func, i64 %%hay, i64 %%needle)
  %%truth = call i64 @scute_truth_value(i64 %%result)
  ret i64 %%truth
missing:
  call void @scute_rt_error(ptr %s)
  unreachable
}

`, e.str("__bool__"), tagStr, m.dunderBool,
		e.str("__len__"), tagStr, m.dunderLen, m.dunderLenNegative,
		e.str("__len__"), tagStr, m.dunderLen, m.dunderLenNegative, m.instanceLen,
		e.str("__int__"), tagStr, e.str("__index__"), tagStr, m.dunderInt, m.intArgument,
		e.str("__float__"), tagStr, m.dunderFloat, e.str("__index__"), tagStr,
		m.dunderInt, m.floatArgument,
		e.str("__hash__"), tagStr, tagNone, m.unhashableInstance, m.dunderHash,
		e.str("__contains__"), tagStr, m.membership,
	)
}
