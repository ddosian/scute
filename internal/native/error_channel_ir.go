package native

import (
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
// terminate the process with their historical message. Generator bodies use
// the same channel as ordinary functions: a pending exception goes to the
// innermost handler or leaves the resume entry point, where next()/send()/
// throw() propagate it to the caller. Matrix multiplication and integer true
// division stay explicit unsupported-construct diagnostics in the assembly
// runtimes.
//
// scute_raise accepts the interned "TypeName: message" diagnostics used by the
// existing helpers and splits them at run time, so every message stays exactly
// as it was. The name is resolved to the interned built-in exception class;
// exception instances keep a single string argument, which the uncaught report
// renders without quotes, preserving the historical stderr text. The first
// catchable fixtures also needed type(exc).__name__, exc.__cause__ and
// KeyError's repr-style str; those live with the existing exception attribute
// helpers in object_ir.go and exception_ir.go. Matching by class MRO and user
// exception classes are P7.14 (see exception_ir.go).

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
  %exc = call i64 @scute_exception_new_named(i64 %typename, i64 %args, i64 3)
  call void @scute_exception_chain(i64 %exc)
  call void @scute_frame_capture(i64 %exc)
  store i64 %exc, ptr @.scute_pending_exception
  ret void
}

`
	replacer := strings.NewReplacer(
		"@@RUNTIMEERR@@", e.str("RuntimeError"),
	)
	e.out.WriteString(replacer.Replace(text))
}
