package native

import "fmt"

// Bound method values emitted as target-independent LLVM IR.
//
// A bound method is a boxed object (tag 0, kind 17) laid out as
//
//	[kind = 17][function value][self]
//
// It is produced when LOAD_ATTR reads a function-valued class attribute through
// an instance. The function is kept as a value rather than a raw code pointer so
// that closures keep working: the binder restores the captured cells from the
// function object. Function values stored in an instance dictionary are ordinary
// values and are never bound.
//
// Calling a bound method reuses the existing binder contract
//
//	i64 @scute_bind_N(i32 argc, ptr argv, i64 kwdict, i64 closure)
//
// with self prepended to the caller's positional arguments and the keyword
// dictionary passed through unchanged, which keeps positional defaults,
// keyword-only parameters, *args and **kwargs working exactly as they do for an
// indirect call on the unbound function.
func (e *emitter) emitBoundMethodSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_bound_method_new(i64 %%function, i64 %%self) {
entry:
  %%ptr = call ptr @scute_alloc_words(i64 3)
  store i64 %d, ptr %%ptr
  %%fp = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%function, ptr %%fp
  %%sp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%self, ptr %%sp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

; scute_bound_method_call invokes the stored function with self as the first
; positional argument. A target that is not a function value is an explicit
; TypeError rather than a bad indirect branch.
define internal i64 @scute_bound_method_call(i64 %%bound, i32 %%argc, ptr %%argv, i64 %%kwdict) {
entry:
  %%baddr = and i64 %%bound, -8
  %%bptr = inttoptr i64 %%baddr to ptr
  %%fp = getelementptr i64, ptr %%bptr, i64 1
  %%function = load i64, ptr %%fp
  %%sp = getelementptr i64, ptr %%bptr, i64 2
  %%self = load i64, ptr %%sp
  %%tag = and i64 %%function, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%bad
check:
  %%faddr = and i64 %%function, -8
  %%fptr = inttoptr i64 %%faddr to ptr
  %%fkind = load i64, ptr %%fptr
  %%isfunc = icmp eq i64 %%fkind, %d
  br i1 %%isfunc, label %%build_args, label %%bad
build_args:
  %%n32 = add i32 %%argc, 1
  %%n64 = sext i32 %%n32 to i64
  %%newargv = alloca i64, i64 %%n64
  store i64 %%self, ptr %%newargv
  %%argc64 = sext i32 %%argc to i64
  %%hasextra = icmp sgt i32 %%argc, 0
  br i1 %%hasextra, label %%copy_loop, label %%invoke
copy_loop:
  %%i = phi i64 [ 0, %%build_args ], [ %%next, %%copy_body ]
  %%done = icmp sge i64 %%i, %%argc64
  br i1 %%done, label %%invoke, label %%copy_body
copy_body:
  %%srcp = getelementptr i64, ptr %%argv, i64 %%i
  %%arg = load i64, ptr %%srcp
  %%dstindex = add i64 %%i, 1
  %%dstp = getelementptr i64, ptr %%newargv, i64 %%dstindex
  store i64 %%arg, ptr %%dstp
  %%next = add i64 %%i, 1
  br label %%copy_loop
invoke:
  %%codep = getelementptr i64, ptr %%fptr, i64 1
  %%code = load i64, ptr %%codep
  %%codeptr = inttoptr i64 %%code to ptr
  %%result = call i64 %%codeptr(i32 %%n32, ptr %%newargv, i64 %%kwdict, i64 %%function)
  ret i64 %%result
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_method_value resolves a method name that a class body defines. Instances
; bind the function; classes return the raw function. A built-in container has no
; first-class method value, so using one outside a direct call stays an explicit
; error.
define internal i64 @scute_method_value(i64 %%recv, i64 %%key, ptr %%bad) {
entry:
  %%tag = and i64 %%recv, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%fail
check:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%recv)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%istype = icmp eq i64 %%kind, %d
  %%isinst = icmp eq i64 %%kind, %d
  %%isuser = or i1 %%istype, %%isinst
  br i1 %%isuser, label %%lookup, label %%fail
lookup:
  %%value = call i64 @scute_attr_get(i64 %%recv, i64 %%key)
  ret i64 %%value
fail:
  call void @scute_rt_error(ptr %%bad)
  unreachable
}

; scute_method_arg reads one positional argument for a built-in method call with
; a run-time argc, returning None when the call omitted it.
define internal i64 @scute_method_arg(ptr %%argv, i32 %%argc, i32 %%index) {
entry:
  %%enough = icmp sgt i32 %%argc, %%index
  br i1 %%enough, label %%load, label %%missing
load:
  %%index64 = sext i32 %%index to i64
  %%address = getelementptr i64, ptr %%argv, i64 %%index64
  %%value = load i64, ptr %%address
  ret i64 %%value
missing:
  ret i64 %d
}

`, containerKindBoundMethod, containerKindFunc, m.boundMethodTarget,
		containerKindType, containerKindInstance, tagNone)
}
