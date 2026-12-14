package native

import "fmt"

// First-class function values and closures emitted as target-independent LLVM
// IR.
//
// A function value is a boxed object (tag 0, kind 14) laid out as
//
//	[kind = 14][code pointer][arity][simple][cell count][required]
//	[default0]...[defaultN][cell0]...
//
// The `code pointer` is the address of the function's generated binder
// (`scute_bind_N`), which accepts positional arguments plus a keyword dict and
// builds the callee's argument layout. `arity`, `required` and the defaults are
// retained for the direct-call fast path and closure bookkeeping. The remaining
// words are the captured cell pointers.
//
// Direct calls continue to use the compile-time callee and the full parameter
// binding in call_binding.go. Indirect calls go through scute_call_value and the
// binder, so they support positional arguments, positional defaults, keywords,
// keyword-only parameters, positional-only parameters and **kwargs. *args /
// **kwargs call-site expansion is rejected in the emitter until P7.03c.

func (e *emitter) emitFunctionSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_function_new(i64 %%code, i64 %%arity, i64 %%simple, i64 %%cellcount, i64 %%required) {
entry:
  %%defaults = sub i64 %%arity, %%required
  %%extra = add i64 %%defaults, %%cellcount
  %%words = add i64 %%extra, 6
  %%ptr = call ptr @scute_alloc_words(i64 %%words)
  store i64 %d, ptr %%ptr
  %%codep = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%code, ptr %%codep
  %%arityp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%arity, ptr %%arityp
  %%simplep = getelementptr i64, ptr %%ptr, i64 3
  store i64 %%simple, ptr %%simplep
  %%countp = getelementptr i64, ptr %%ptr, i64 4
  store i64 %%cellcount, ptr %%countp
  %%requiredp = getelementptr i64, ptr %%ptr, i64 5
  store i64 %%required, ptr %%requiredp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

define internal i64 @scute_cell_new() {
entry:
  %%ptr = call ptr @scute_alloc_words(i64 1)
  store i64 -1, ptr %%ptr
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

define internal ptr @scute_closure_cells(i64 %%closure) {
entry:
  %%missing = icmp eq i64 %%closure, 0
  br i1 %%missing, label %%fail, label %%ok
fail:
  call void @scute_rt_error(ptr %s)
  unreachable
ok:
  %%addr = and i64 %%closure, -8
  %%ptr = inttoptr i64 %%addr to ptr
  ret ptr %%ptr
}

define internal i64 @scute_list_len_raw(i64 %%list) {
entry:
  %%live = call i64 @scute_list_resolve(i64 %%list)
  %%addr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%len = load i64, ptr %%ptr
  ret i64 %%len
}

define internal i64 @scute_list_get_raw(i64 %%list, i64 %%index) {
entry:
  %%live = call i64 @scute_list_resolve(i64 %%list)
  %%addr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%offset = add i64 %%index, 2
  %%element = getelementptr i64, ptr %%ptr, i64 %%offset
  %%value = load i64, ptr %%element
  ret i64 %%value
}

define internal i64 @scute_dict_len_raw(i64 %%dict) {
entry:
  %%isnull = icmp eq i64 %%dict, 0
  br i1 %%isnull, label %%zero, label %%real
real:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%dict)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  %%len = load i64, ptr %%lenp
  ret i64 %%len
zero:
  ret i64 0
}

define internal { i64, i64 } @scute_kw_take(i64 %%dict, i64 %%key) {
entry:
  %%isnull = icmp eq i64 %%dict, 0
  br i1 %%isnull, label %%miss, label %%check
check:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%dict)
  %%index = call i64 @scute_dict_find_index(i64 %%resolved, i64 %%key)
  %%missing = icmp slt i64 %%index, 0
  br i1 %%missing, label %%miss, label %%found
found:
  %%value = call i64 @scute_dict_get(i64 %%resolved, i64 %%key)
  call void @scute_dict_delete(i64 %%resolved, i64 %%key)
  %%p0 = insertvalue { i64, i64 } undef, i64 1, 0
  %%p1 = insertvalue { i64, i64 } %%p0, i64 %%value, 1
  ret { i64, i64 } %%p1
miss:
  %%m0 = insertvalue { i64, i64 } undef, i64 0, 0
  %%m1 = insertvalue { i64, i64 } %%m0, i64 3, 1
  ret { i64, i64 } %%m1
}

; scute_bind_pos binds one positional parameter. A keyword for a parameter that
; was already supplied positionally is a duplicate; a missing required
; parameter is an error; otherwise the keyword, positional value or default is
; written to out.
define internal void @scute_bind_pos(i64 %%dict, i64 %%name, i64 %%haspos, ptr %%argv, i64 %%index, i64 %%default, i64 %%hasdefault, ptr %%out) {
entry:
  %%packed = call { i64, i64 } @scute_kw_take(i64 %%dict, i64 %%name)
  %%found = extractvalue { i64, i64 } %%packed, 0
  %%kwval = extractvalue { i64, i64 } %%packed, 1
  %%present = icmp ne i64 %%found, 0
  %%hasposb = icmp ne i64 %%haspos, 0
  %%dup = and i1 %%present, %%hasposb
  br i1 %%dup, label %%dup_err, label %%check_present
dup_err:
  call void @scute_rt_error(ptr %s)
  unreachable
check_present:
  br i1 %%present, label %%use_kw, label %%check_pos
use_kw:
  store i64 %%kwval, ptr %%out
  ret void
check_pos:
  br i1 %%hasposb, label %%use_pos, label %%check_default
use_pos:
  %%p = getelementptr i64, ptr %%argv, i64 %%index
  %%value = load i64, ptr %%p
  store i64 %%value, ptr %%out
  ret void
check_default:
  %%hasdefb = icmp ne i64 %%hasdefault, 0
  br i1 %%hasdefb, label %%use_default, label %%missing
use_default:
  store i64 %%default, ptr %%out
  ret void
missing:
  store i64 -1, ptr %%out
  ret void
}

define internal void @scute_bind_pos_only(i64 %%dict, i64 %%name, ptr %%msg, i64 %%haspos, ptr %%argv, i64 %%index, i64 %%default, i64 %%hasdefault, ptr %%out) {
entry:
  %%isnull = icmp eq i64 %%dict, 0
  br i1 %%isnull, label %%check_pos, label %%check_kw
check_kw:
  %%has = call i64 @scute_dict_contains(i64 %%dict, i64 %%name)
  %%present = icmp ne i64 %%has, 0
  br i1 %%present, label %%kw_err, label %%check_pos
kw_err:
  call void @scute_rt_error(ptr %%msg)
  unreachable
check_pos:
  %%hasposb = icmp ne i64 %%haspos, 0
  br i1 %%hasposb, label %%use_pos, label %%check_default
use_pos:
  %%p = getelementptr i64, ptr %%argv, i64 %%index
  %%value = load i64, ptr %%p
  store i64 %%value, ptr %%out
  ret void
check_default:
  %%hasdefb = icmp ne i64 %%hasdefault, 0
  br i1 %%hasdefb, label %%use_default, label %%missing
use_default:
  store i64 %%default, ptr %%out
  ret void
missing:
  store i64 -1, ptr %%out
  ret void
}

define internal void @scute_bind_kwonly(i64 %%dict, i64 %%name, i64 %%default, i64 %%hasdefault, ptr %%out) {
entry:
  %%packed = call { i64, i64 } @scute_kw_take(i64 %%dict, i64 %%name)
  %%found = extractvalue { i64, i64 } %%packed, 0
  %%kwval = extractvalue { i64, i64 } %%packed, 1
  %%present = icmp ne i64 %%found, 0
  br i1 %%present, label %%use_kw, label %%check_default
use_kw:
  store i64 %%kwval, ptr %%out
  ret void
check_default:
  %%hasdefb = icmp ne i64 %%hasdefault, 0
  br i1 %%hasdefb, label %%use_default, label %%missing
use_default:
  store i64 %%default, ptr %%out
  ret void
missing:
  store i64 -1, ptr %%out
  ret void
}

define internal void @scute_kw_check_dup(i64 %%dict, i64 %%name) {
entry:
  %%isnull = icmp eq i64 %%dict, 0
  br i1 %%isnull, label %%ok, label %%check
check:
  %%has = call i64 @scute_dict_contains(i64 %%dict, i64 %%name)
  %%dup = icmp ne i64 %%has, 0
  br i1 %%dup, label %%bad, label %%ok
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
ok:
  ret void
}

define internal i64 @scute_kwargs_or_empty(i64 %%dict) {
entry:
  %%isnull = icmp eq i64 %%dict, 0
  br i1 %%isnull, label %%empty, label %%ok
empty:
  %%dict0 = call i64 @scute_dict_new(i64 0)
  ret i64 %%dict0
ok:
  ret i64 %%dict
}

define internal i64 @scute_call_value(i64 %%callee, i32 %%argc, ptr %%argv, i64 %%kwdict) {
entry:
  %%tag = and i64 %%callee, 7
  %%is_obj = icmp eq i64 %%tag, 0
  br i1 %%is_obj, label %%check_kind, label %%not_callable
check_kind:
  %%addr = and i64 %%callee, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%is_func = icmp eq i64 %%kind, %d
  br i1 %%is_func, label %%invoke, label %%check_class
check_class:
  %%is_class = icmp eq i64 %%kind, %d
  br i1 %%is_class, label %%class_call, label %%check_exception
check_exception:
  %%is_exception = icmp eq i64 %%kind, %d
  br i1 %%is_exception, label %%exception_branch, label %%check_bound
exception_branch:
  %%exc_rolep = getelementptr i64, ptr %%ptr, i64 1
  %%exc_role = load i64, ptr %%exc_rolep
  %%exc_is_class = icmp eq i64 %%exc_role, 0
  br i1 %%exc_is_class, label %%exception_call, label %%not_callable
exception_call:
  %%exception_result = call i64 @scute_exception_call(i64 %%callee, i32 %%argc, ptr %%argv, i64 %%kwdict)
  ret i64 %%exception_result
check_bound:
  %%is_bound = icmp eq i64 %%kind, %d
  br i1 %%is_bound, label %%bound_call, label %%not_callable
class_call:
  %%class_result = call i64 @scute_class_call(i64 %%callee, i32 %%argc, ptr %%argv, i64 %%kwdict)
  ret i64 %%class_result
bound_call:
  %%bound_result = call i64 @scute_bound_method_call(i64 %%callee, i32 %%argc, ptr %%argv, i64 %%kwdict)
  ret i64 %%bound_result
invoke:
  %%codep = getelementptr i64, ptr %%ptr, i64 1
  %%code = load i64, ptr %%codep
  %%codeptr = inttoptr i64 %%code to ptr
  %%result = call i64 %%codeptr(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%callee)
  ret i64 %%result
not_callable:
  call void @scute_rt_error(ptr %s)
  unreachable
}

`, containerKindFunc, m.closureMissing, m.dupKeyword, m.dupKeyword,
		containerKindFunc, containerKindType, containerKindException, containerKindBoundMethod, m.notCallable)
}
