package native

import (
	"fmt"
	"strings"
)

// Cooperative error channel (ADR-0012).
//
// Runtime helpers that belong to a converted raising family do not call
// scute_rt_error. They call scute_raise, which stores a boxed exception
// instance in @.scute_pending_exception, and then return their documented
// sentinel (usually None, tag 3, or a done pair for iterators). The emitter
// checks the slot after every converted instruction and branches to the
// innermost ExceptionRegion.Handler or, for unprotected blocks, to the
// function unwind edge. main reports a pending exception that reaches the
// module boundary with the same scute_uncaught_report path explicit raise used
// before the channel landed.
//
// Converted raising families (P7.13):
//
//   - index and key lookup: LOAD_ITEM/STORE_ITEM/DELETE_ITEM through
//     scute_item_get/scute_item_set/scute_item_delete, scute_index_int,
//     scute_str_index, scute_list_set, scute_list_delete and
//     scute_dict_get/scute_dict_delete/scute_dict_key_error;
//   - attribute access: LOAD_ATTR/STORE_ATTR/DELETE_ATTR through
//     scute_attr_get/scute_attr_set/scute_attr_delete;
//   - call failures: not-callable dispatch, direct-call binding errors,
//     indirect binder arity/keyword/duplicate errors, class construction and
//     exception-constructor keywords;
//   - arithmetic and comparison (P7.13b): BINARY/INPLACE_BINARY/UNARY/COMPARE
//     through scute_binary_value/scute_numeric_binary, the bigint division,
//     shift, power and conversion helpers, scute_unary_value, the float
//     arithmetic and comparison helpers, and the container equality, ordering
//     and membership helpers. Division by zero, overflow, unsupported operand
//     types and unorderable types set the pending slot and return the helper's
//     sentinel;
//   - unpacking and iteration (P7.13b): UNPACK/GET_ITER/ITER_NEXT through
//     scute_unpack_iter, scute_unpack_error, scute_get_iter, scute_iter_next
//     and scute_iter_check. Unpack count errors, non-iterable objects,
//     non-iterator values and dict/set size changes during iteration set the
//     pending slot; unpack helpers return a zero-initialised result, iterator
//     helpers return None or an exhausted pair so callers stop iterating.
//
// Still calling scute_rt_error (converted by later packages, never silently
// ignored): slicing and string-format errors, container repr limits, allocator
// exhaustion, unhashable keys, operator-hook result validation, conversions
// outside the bigint helpers, and unsupported stdlib/method targets. They
// terminate the process with their historical message. A generator body
// reports a converted helper's pending exception immediately because generator
// unwinding is P7.21. Matrix multiplication and integer true division stay
// explicit unsupported-construct diagnostics in the assembly runtimes.
//
// scute_raise accepts the interned "TypeName: message" diagnostics used by the
// existing helpers and splits them at run time, so every message stays exactly
// as it was. Exception instances keep a single string argument, which the
// uncaught report renders without quotes, preserving the historical stderr
// text. The first catchable fixtures also needed type(exc).__name__,
// exc.__cause__ and KeyError's repr-style str; those live with the existing
// exception attribute helpers in object_ir.go and exception_ir.go.

func (e *emitter) emitErrorChannelSupport() {
	text := `; scute_raise splits "TypeName: message" and stores a pending
; exception instance. The parse happens at run time because every helper keeps
; using its interned diagnostic string unchanged.
define internal void @scute_raise(ptr %text) {
entry:
  %lenp = alloca i64
  %colp = alloca i64
  store i64 0, ptr %lenp
  store i64 -1, ptr %colp
  br label %scan
scan:
  %i = load i64, ptr %lenp
  %p = getelementptr i8, ptr %text, i64 %i
  %c = load i8, ptr %p
  %zero = icmp eq i8 %c, 0
  br i1 %zero, label %done, label %body
body:
  %iscolon = icmp eq i8 %c, 58
  %current = load i64, ptr %colp
  %unset = icmp slt i64 %current, 0
  %take = and i1 %iscolon, %unset
  br i1 %take, label %setcol, label %advance
setcol:
  store i64 %i, ptr %colp
  br label %advance
advance:
  %next = add i64 %i, 1
  store i64 %next, ptr %lenp
  br label %scan
done:
  %len = load i64, ptr %lenp
  %col = load i64, ptr %colp
  %hascol = icmp sge i64 %col, 0
  br i1 %hascol, label %typed, label %untyped
typed:
  %name = call i64 @scute_str_copy(ptr %text, i64 %col)
  %mstart = add i64 %col, 2
  %endok = icmp sle i64 %mstart, %len
  br i1 %endok, label %textok, label %untyped
textok:
  %mlen = sub i64 %len, %mstart
  %mptr = getelementptr i8, ptr %text, i64 %mstart
  %message = call i64 @scute_str_copy(ptr %mptr, i64 %mlen)
  br label %build
untyped:
  %fallbackp = ptrtoint ptr @@RUNTIMEERR@@ to i64
  %fallback = or i64 %fallbackp, 4
  %whole = call i64 @scute_str_copy(ptr %text, i64 %len)
  br label %build
build:
  %typename = phi i64 [ %name, %textok ], [ %fallback, %untyped ]
  %textarg = phi i64 [ %message, %textok ], [ %whole, %untyped ]
  %args = call i64 @scute_tuple_new(i64 1)
  call void @scute_tuple_init(i64 %args, i64 0, i64 %textarg)
  %exc = call i64 @scute_exception_new(i64 %typename, i64 %args, i64 3)
  call void @scute_frame_capture(i64 %exc)
  store i64 %exc, ptr @.scute_pending_exception
  ret void
}

; scute_class_named reports whether class's own name equals name. Only built-in
; exception classes participate; inheritance is P7.08.
define internal i64 @scute_class_named(i64 %class, i64 %name) {
entry:
  %tag = and i64 %class, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %check, label %no
check:
  %addr = and i64 %class, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isexc = icmp eq i64 %kind, @@KIND@@
  br i1 %isexc, label %role, label %no
role:
  %rolep = getelementptr i64, ptr %ptr, i64 1
  %r = load i64, ptr %rolep
  %isclass = icmp eq i64 %r, 0
  br i1 %isclass, label %compare, label %no
compare:
  %namep = getelementptr i64, ptr %ptr, i64 2
  %cname = load i64, ptr %namep
  %eq = call i64 @scute_equal_value(i64 %cname, i64 %name)
  ret i64 %eq
no:
  ret i64 0
}

; scute_exception_is_named checks a class or a tuple of classes.
define internal i64 @scute_exception_is_named(i64 %type, i64 %name) {
entry:
  %tag = and i64 %type, 7
  %istuple = icmp eq i64 %tag, 7
  br i1 %istuple, label %tuple, label %single
single:
  %hit = call i64 @scute_class_named(i64 %type, i64 %name)
  ret i64 %hit
tuple:
  %taddr = and i64 %type, -8
  %tptr = inttoptr i64 %taddr to ptr
  %tlen = load i64, ptr %tptr
  br label %loop
loop:
  %i = phi i64 [ 0, %tuple ], [ %next, %cont ]
  %done = icmp sge i64 %i, %tlen
  br i1 %done, label %no, label %body
body:
  %off = add i64 %i, 1
  %ep = getelementptr i64, ptr %tptr, i64 %off
  %elem = load i64, ptr %ep
  %found = call i64 @scute_class_named(i64 %elem, i64 %name)
  %yes = icmp ne i64 %found, 0
  br i1 %yes, label %matched, label %cont
cont:
  %next = add i64 %i, 1
  br label %loop
matched:
  ret i64 1
no:
  ret i64 0
}

; scute_exception_matches walks the caught instance's built-in base chain, so a
; subclass name matches an ancestor clause. Instances only store their class
; name, so scute_exception_base supplies the parent name from the fixed table.
define internal i64 @scute_exception_matches(i64 %exc, i64 %type) {
entry:
  %eaddr = and i64 %exc, -8
  %eptr = inttoptr i64 %eaddr to ptr
  %namep = getelementptr i64, ptr %eptr, i64 2
  %name = load i64, ptr %namep
  br label %loop
loop:
  %cur = phi i64 [ %name, %entry ], [ %base, %next ]
  %hit = call i64 @scute_exception_is_named(i64 %type, i64 %cur)
  %yes = icmp ne i64 %hit, 0
  br i1 %yes, label %found, label %up
up:
  %base = call i64 @scute_exception_base(i64 %cur)
  %isnone = icmp eq i64 %base, 3
  br i1 %isnone, label %no, label %next
next:
  br label %loop
found:
  ret i64 1
no:
  ret i64 0
}

`
	replacer := strings.NewReplacer(
		"@@KIND@@", fmt.Sprintf("%d", containerKindException),
		"@@RUNTIMEERR@@", e.str("RuntimeError"),
	)
	e.out.WriteString(replacer.Replace(text))
	e.emitExceptionBaseLookup()
}

// emitExceptionBaseLookup emits scute_exception_base: the immediate base name of
// a built-in exception name, or None. The table is generated from
// builtinExceptions so names and parents cannot drift.
func (e *emitter) emitExceptionBaseLookup() {
	e.line("define internal i64 @scute_exception_base(i64 %%name) {")
	e.line("entry:")
	for _, entry := range builtinExceptions {
		if entry.base == "" {
			continue
		}
		name := e.taggedString(entry.name)
		eq := e.temp()
		e.line("  %s = call i64 @scute_equal_value(i64 %%name, i64 %s)", eq, name)
		hit := e.temp()
		e.line("  %s = icmp ne i64 %s, 0", hit, eq)
		match := e.label("base_match")
		next := e.label("base_next")
		e.line("  br i1 %s, label %%%s, label %%%s", hit, match, next)
		e.line("%s:", match)
		e.line("  ret i64 %s", e.taggedString(entry.base))
		e.line("%s:", next)
	}
	e.line("  ret i64 %d", tagNone)
	e.line("}")
	e.line("")
}
