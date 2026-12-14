package native

import (
	"fmt"
	"strings"
)

// Async generators, async iteration and async context managers (P7.24).
//
// An async generator is a suspended state machine with its own object kind
// (30). Its layout matches a generator:
//
//	[kind = 30][resume state][frame pointer][resume function pointer]
//
// Creation is lazy and identical to the synchronous case: the frame, cells and
// parameters are initialised, but no body instruction runs until the first
// __anext__/asend. `await` inside the body drives its operand to completion
// synchronously, exactly like `await` in a coroutine, because the supported
// slice has no external suspension source. A `yield` suspends to the caller and
// the state word records the continuation. Exhaustion stores -1, so the
// generator is single-pass and later __anext__ calls keep raising
// StopAsyncIteration.
//
// The asynchronous protocol objects are separate boxed kinds:
//
//	__anext__/asend -> [kind = 31][state][async generator]   (an awaitable)
//	aclose          -> [kind = 32][state][async generator]   (an awaitable)
//	athrow          -> [kind = 33][state][async generator][exception]
//
// Awaiting an __anext__ object resumes the generator once and returns the
// yielded value, or raises StopAsyncIteration when the generator completed.
// Awaiting aclose marks an unstarted or suspended generator exhausted and
// returns None; generator bodies with finally/except are already rejected by
// the generator slice (P7.21), so there is no cleanup block to run. Awaiting
// athrow terminates the generator and re-raises the supplied exception, which
// is the observable behaviour for a body without exception handling. awaitable
// objects are single-shot; reusing one is the RuntimeError CPython raises.
//
// async for lowers to GET_ITER/ITER_NEXT with the IR Async flag set. The
// runtime calls __aiter__, then __anext__ and awaits the result. The supported
// slice has no suspension, so the await completes inline; iteration is still
// driven by the real protocol, not by faking scheduling. async with lowers to
// WITH_ENTER/WITH_EXIT with Async set and awaits __aenter__/__aexit__ through
// the same rule. All helpers use the cooperative exception channel, so a
// missing hook, a failing await or a non-StopAsyncIteration error reaches the
// enclosing handler or the driver.
//
// Event-loop contract: there is no scheduler. A coroutine is driven to
// completion by `coro.send(None)` (raising StopIteration with the result) and
// every await completes synchronously. A real event loop needs an external
// suspension source, which this slice does not have; see the P7.24 report.

// emitAsyncIterationSupport emits the async generator constructor, protocol
// attrs, awaitable drivers, async iteration and async with helpers.
func (e *emitter) emitAsyncIterationSupport() {
	text := `define internal i64 @scute_async_generator_new(i64 %code, ptr %frame) {
entry:
  %ptr = call ptr @scute_alloc_words(i64 @@HEADER_WORDS@@)
  store i64 @@KIND_AGEN@@, ptr %ptr
  %statep = getelementptr i64, ptr %ptr, i64 @@STATE_WORD@@
  store i64 0, ptr %statep
  %framep = getelementptr i64, ptr %ptr, i64 @@FRAME_WORD@@
  %frameaddr = ptrtoint ptr %frame to i64
  store i64 %frameaddr, ptr %framep
  %codep = getelementptr i64, ptr %ptr, i64 @@CODE_WORD@@
  store i64 %code, ptr %codep
  %addr = ptrtoint ptr %ptr to i64
  ret i64 %addr
}

; scute_type_name_or_object returns the type's __name__ for a runtime value, or
; the string "object" for a value kind without a built-in type object. It is
; used only to render protocol diagnostics.
define internal i64 @scute_type_name_or_object(i64 %value) {
entry:
  %type = call i64 @scute_type_of_optional(i64 %value)
  %known = icmp ne i64 %type, 0
  br i1 %known, label %have, label %fallback
have:
  %taddr = and i64 %type, -8
  %tptr = inttoptr i64 %taddr to ptr
  %namep = getelementptr i64, ptr %tptr, i64 1
  %name = load i64, ptr %namep
  ret i64 %name
fallback:
  %otag = and i64 %value, 7
  %isobj = icmp eq i64 %otag, 0
  br i1 %isobj, label %kindcheck, label %object
kindcheck:
  %oaddr = and i64 %value, -8
  %optr = inttoptr i64 %oaddr to ptr
  %okind = load i64, ptr %optr
  %isgen = icmp eq i64 %okind, @@KIND_GEN@@
  br i1 %isgen, label %gen, label %checkcoro
checkcoro:
  %iscoro = icmp eq i64 %okind, @@KIND_CORO@@
  br i1 %iscoro, label %coro, label %checkagen
checkagen:
  %isagen = icmp eq i64 %okind, @@KIND_AGEN@@
  br i1 %isagen, label %agen, label %object
gen:
  %genp = ptrtoint ptr @@STR_GENERATOR@@ to i64
  %genname = or i64 %genp, @@TAG_STR@@
  ret i64 %genname
coro:
  %corop = ptrtoint ptr @@STR_COROUTINE@@ to i64
  %coroname = or i64 %corop, @@TAG_STR@@
  ret i64 %coroname
agen:
  %agenp = ptrtoint ptr @@STR_ASYNC_GENERATOR@@ to i64
  %agenname = or i64 %agenp, @@TAG_STR@@
  ret i64 %agenname
object:
  %objectp = ptrtoint ptr @@STR_OBJECT@@ to i64
  %objname = or i64 %objectp, @@TAG_STR@@
  ret i64 %objname
}

define internal void @scute_async_iterable_type_error(i64 %value) {
entry:
  %name = call i64 @scute_type_name_or_object(i64 %value)
  %prefixp = ptrtoint ptr @@STR_ASYNC_FOR_PREFIX@@ to i64
  %prefix = or i64 %prefixp, @@TAG_STR@@
  %message = call i64 @scute_str_concat(i64 %prefix, i64 %name)
  %addr = and i64 %message, -8
  %ptr = inttoptr i64 %addr to ptr
  call void @scute_raise(ptr %ptr)
  ret void
}

define internal void @scute_async_manager_type_error(i64 %value) {
entry:
  %name = call i64 @scute_type_name_or_object(i64 %value)
  %quote1p = ptrtoint ptr @@STR_QUOTE@@ to i64
  %quote1 = or i64 %quote1p, @@TAG_STR@@
  %quoted = call i64 @scute_str_concat(i64 %quote1, i64 %name)
  %suffixp = ptrtoint ptr @@STR_ASYNC_WITH_SUFFIX@@ to i64
  %suffix = or i64 %suffixp, @@TAG_STR@@
  %message = call i64 @scute_str_concat(i64 %quoted, i64 %suffix)
  %addr = and i64 %message, -8
  %ptr = inttoptr i64 %addr to ptr
  call void @scute_raise(ptr %ptr)
  ret void
}

define internal void @scute_async_iterator_type_error(i64 %value) {
entry:
  %name = call i64 @scute_type_name_or_object(i64 %value)
  %prefixp = ptrtoint ptr @@STR_ASYNC_ANEXT_PREFIX@@ to i64
  %prefix = or i64 %prefixp, @@TAG_STR@@
  %message = call i64 @scute_str_concat(i64 %prefix, i64 %name)
  %addr = and i64 %message, -8
  %ptr = inttoptr i64 %addr to ptr
  call void @scute_raise(ptr %ptr)
  ret void
}

; scute_async_generator_method builds one bound protocol method for an async
; generator. The method value uses the ordinary function/bound-method layout.
define internal i64 @scute_async_generator_method(i64 %agen, i64 %code) {
entry:
  %fn = call i64 @scute_function_new(i64 %code, i64 0, i64 1, i64 0, i64 0)
  %bound = call i64 @scute_bound_method_new(i64 %fn, i64 %agen)
  ret i64 %bound
}

; scute_async_generator_attr resolves the async generator protocol attrs. It
; returns (found, value) so scute_attr_get can raise the ordinary
; AttributeError for any other name.
define internal { i64, i64 } @scute_async_generator_attr(i64 %obj, i64 %key) {
entry:
  %aiterp = ptrtoint ptr @@STR_AITER@@ to i64
  %aiterkey = or i64 %aiterp, @@TAG_STR@@
  %isaiter = icmp eq i64 %key, %aiterkey
  br i1 %isaiter, label %aiter, label %check_anext
aiter:
  %aitercode = ptrtoint ptr @scute_agen_aiter_bind to i64
  %aitervalue = call i64 @scute_async_generator_method(i64 %obj, i64 %aitercode)
  %aiter0 = insertvalue { i64, i64 } undef, i64 1, 0
  %aiter1 = insertvalue { i64, i64 } %aiter0, i64 %aitervalue, 1
  ret { i64, i64 } %aiter1
check_anext:
  %anextp = ptrtoint ptr @@STR_ANEXT@@ to i64
  %anextkey = or i64 %anextp, @@TAG_STR@@
  %isanext = icmp eq i64 %key, %anextkey
  br i1 %isanext, label %anext, label %check_asend
anext:
  %anextcode = ptrtoint ptr @scute_agen_anext_bind to i64
  %anextvalue = call i64 @scute_async_generator_method(i64 %obj, i64 %anextcode)
  %anext0 = insertvalue { i64, i64 } undef, i64 1, 0
  %anext1 = insertvalue { i64, i64 } %anext0, i64 %anextvalue, 1
  ret { i64, i64 } %anext1
check_asend:
  %asendp = ptrtoint ptr @@STR_ASEND@@ to i64
  %asendkey = or i64 %asendp, @@TAG_STR@@
  %isasend = icmp eq i64 %key, %asendkey
  br i1 %isasend, label %asend, label %check_aclose
asend:
  %asendcode = ptrtoint ptr @scute_agen_asend_bind to i64
  %asendvalue = call i64 @scute_async_generator_method(i64 %obj, i64 %asendcode)
  %asend0 = insertvalue { i64, i64 } undef, i64 1, 0
  %asend1 = insertvalue { i64, i64 } %asend0, i64 %asendvalue, 1
  ret { i64, i64 } %asend1
check_aclose:
  %aclkeyp = ptrtoint ptr @@STR_ACLOSE@@ to i64
  %aclosekey = or i64 %aclkeyp, @@TAG_STR@@
  %isaclose = icmp eq i64 %key, %aclosekey
  br i1 %isaclose, label %aclose, label %check_athrow
aclose:
  %aclosecode = ptrtoint ptr @scute_agen_aclose_bind to i64
  %aclosevalue = call i64 @scute_async_generator_method(i64 %obj, i64 %aclosecode)
  %aclose0 = insertvalue { i64, i64 } undef, i64 1, 0
  %aclose1 = insertvalue { i64, i64 } %aclose0, i64 %aclosevalue, 1
  ret { i64, i64 } %aclose1
check_athrow:
  %athp = ptrtoint ptr @@STR_ATHROW@@ to i64
  %athrowkey = or i64 %athp, @@TAG_STR@@
  %isathrow = icmp eq i64 %key, %athrowkey
  br i1 %isathrow, label %athrow, label %missing
athrow:
  %athrowcode = ptrtoint ptr @scute_agen_athrow_bind to i64
  %athrowvalue = call i64 @scute_async_generator_method(i64 %obj, i64 %athrowcode)
  %athrow0 = insertvalue { i64, i64 } undef, i64 1, 0
  %athrow1 = insertvalue { i64, i64 } %athrow0, i64 %athrowvalue, 1
  ret { i64, i64 } %athrow1
missing:
  %missing0 = insertvalue { i64, i64 } undef, i64 0, 0
  %missing1 = insertvalue { i64, i64 } %missing0, i64 @@NONE@@, 1
  ret { i64, i64 } %missing1
}

define internal i64 @scute_agen_aiter_bind(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %argok = icmp eq i32 %argc, 1
  br i1 %argok, label %keywords, label %arity
arity:
  call void @scute_raise(ptr @@MSG_AITER_ARITY@@)
  ret i64 @@NONE@@
keywords:
  %kwn = call i64 @scute_dict_len_raw(i64 %kwdict)
  %kwsome = icmp ne i64 %kwn, 0
  br i1 %kwsome, label %badkw, label %ok
badkw:
  call void @scute_raise(ptr @@MSG_NO_KEYWORDS@@)
  ret i64 @@NONE@@
ok:
  %selfp = getelementptr i64, ptr %argv, i64 0
  %self = load i64, ptr %selfp
  ret i64 %self
}

define internal i64 @scute_agen_anext_bind(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %argok = icmp eq i32 %argc, 1
  br i1 %argok, label %keywords, label %arity
arity:
  call void @scute_raise(ptr @@MSG_ANEXT_ARITY@@)
  ret i64 @@NONE@@
keywords:
  %kwn = call i64 @scute_dict_len_raw(i64 %kwdict)
  %kwsome = icmp ne i64 %kwn, 0
  br i1 %kwsome, label %badkw, label %ok
badkw:
  call void @scute_raise(ptr @@MSG_NO_KEYWORDS@@)
  ret i64 @@NONE@@
ok:
  %selfp = getelementptr i64, ptr %argv, i64 0
  %self = load i64, ptr %selfp
  %awaitable = call i64 @scute_async_anext_new(i64 %self)
  ret i64 %awaitable
}

; asend(None) is the same single-shot step as __anext__ in this slice. A
; non-None value would require sending a value into the suspension point,
; which is P7.21's suspend/resume protocol, so it is rejected explicitly.
define internal i64 @scute_agen_asend_bind(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %argok = icmp eq i32 %argc, 2
  br i1 %argok, label %keywords, label %arity
arity:
  call void @scute_raise(ptr @@MSG_ASEND_ARITY@@)
  ret i64 @@NONE@@
keywords:
  %kwn = call i64 @scute_dict_len_raw(i64 %kwdict)
  %kwsome = icmp ne i64 %kwn, 0
  br i1 %kwsome, label %badkw, label %checkvalue
badkw:
  call void @scute_raise(ptr @@MSG_NO_KEYWORDS@@)
  ret i64 @@NONE@@
checkvalue:
  %valuep = getelementptr i64, ptr %argv, i64 1
  %value = load i64, ptr %valuep
  %isnone = icmp eq i64 %value, @@NONE@@
  br i1 %isnone, label %ok, label %nonnone
nonnone:
  call void @scute_raise(ptr @@MSG_ASEND_NONNONE@@)
  ret i64 @@NONE@@
ok:
  %selfp = getelementptr i64, ptr %argv, i64 0
  %self = load i64, ptr %selfp
  %awaitable = call i64 @scute_async_anext_new(i64 %self)
  ret i64 %awaitable
}

define internal i64 @scute_agen_aclose_bind(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %argok = icmp eq i32 %argc, 1
  br i1 %argok, label %keywords, label %arity
arity:
  call void @scute_raise(ptr @@MSG_ACLOSE_ARITY@@)
  ret i64 @@NONE@@
keywords:
  %kwn = call i64 @scute_dict_len_raw(i64 %kwdict)
  %kwsome = icmp ne i64 %kwn, 0
  br i1 %kwsome, label %badkw, label %ok
badkw:
  call void @scute_raise(ptr @@MSG_NO_KEYWORDS@@)
  ret i64 @@NONE@@
ok:
  %selfp = getelementptr i64, ptr %argv, i64 0
  %self = load i64, ptr %selfp
  %awaitable = call i64 @scute_async_aclose_new(i64 %self)
  ret i64 %awaitable
}

; athrow accepts one exception instance or class, which is the form the
; supported generator slice can honour: the generator terminates and the
; exception propagates. The (type, value, traceback) form needs exception
; construction from a triple and is rejected explicitly.
define internal i64 @scute_agen_athrow_bind(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %argok = icmp eq i32 %argc, 2
  br i1 %argok, label %keywords, label %arity
arity:
  call void @scute_raise(ptr @@MSG_ATHROW_ARITY@@)
  ret i64 @@NONE@@
keywords:
  %kwn = call i64 @scute_dict_len_raw(i64 %kwdict)
  %kwsome = icmp ne i64 %kwn, 0
  br i1 %kwsome, label %badkw, label %resolve
badkw:
  call void @scute_raise(ptr @@MSG_NO_KEYWORDS@@)
  ret i64 @@NONE@@
resolve:
  %selfp = getelementptr i64, ptr %argv, i64 0
  %self = load i64, ptr %selfp
  %excp = getelementptr i64, ptr %argv, i64 1
  %excvalue = load i64, ptr %excp
  %typeclass = call i64 @scute_exception_type_TypeError()
  %exc = call i64 @scute_exception_resolve(i64 %excvalue, i64 %typeclass, ptr @@MSG_RAISE_TYPE@@)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %propagate, label %make
propagate:
  ret i64 @@NONE@@
make:
  %awaitable = call i64 @scute_async_athrow_new(i64 %self, i64 %exc)
  ret i64 %awaitable
}

define internal i64 @scute_async_anext_new(i64 %agen) {
entry:
  %ptr = call ptr @scute_alloc_words(i64 3)
  store i64 @@KIND_ANEXT@@, ptr %ptr
  %statep = getelementptr i64, ptr %ptr, i64 1
  store i64 0, ptr %statep
  %agenp = getelementptr i64, ptr %ptr, i64 2
  store i64 %agen, ptr %agenp
  %addr = ptrtoint ptr %ptr to i64
  ret i64 %addr
}

define internal i64 @scute_async_aclose_new(i64 %agen) {
entry:
  %ptr = call ptr @scute_alloc_words(i64 3)
  store i64 @@KIND_ACLOSE@@, ptr %ptr
  %statep = getelementptr i64, ptr %ptr, i64 1
  store i64 0, ptr %statep
  %agenp = getelementptr i64, ptr %ptr, i64 2
  store i64 %agen, ptr %agenp
  %addr = ptrtoint ptr %ptr to i64
  ret i64 %addr
}

define internal i64 @scute_async_athrow_new(i64 %agen, i64 %exc) {
entry:
  %ptr = call ptr @scute_alloc_words(i64 4)
  store i64 @@KIND_ATHROW@@, ptr %ptr
  %statep = getelementptr i64, ptr %ptr, i64 1
  store i64 0, ptr %statep
  %agenp = getelementptr i64, ptr %ptr, i64 2
  store i64 %agen, ptr %agenp
  %excp = getelementptr i64, ptr %ptr, i64 3
  store i64 %exc, ptr %excp
  %addr = ptrtoint ptr %ptr to i64
  ret i64 %addr
}

; scute_async_anext_start is the awaited form of __anext__/asend. It resumes
; the async generator once. A pending exception set by the body wins over
; exhaustion, so the driver propagates the original failure.
define internal i64 @scute_async_anext_start(i64 %obj) {
entry:
  %tag = and i64 %obj, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %check, label %bad
check:
  %addr = and i64 %obj, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isanext = icmp eq i64 %kind, @@KIND_ANEXT@@
  br i1 %isanext, label %checkstate, label %bad
checkstate:
  %statep = getelementptr i64, ptr %ptr, i64 1
  %state = load i64, ptr %statep
  %fresh = icmp eq i64 %state, 0
  br i1 %fresh, label %run, label %reuse
reuse:
  call void @scute_raise(ptr @@MSG_ANEXT_REUSE@@)
  ret i64 @@NONE@@
bad:
  call void @scute_raise(ptr @@MSG_BAD_ASEND@@)
  ret i64 @@NONE@@
run:
  store i64 1, ptr %statep
  %agenp = getelementptr i64, ptr %ptr, i64 2
  %agen = load i64, ptr %agenp
  %agenaddr = and i64 %agen, -8
  %agenptr = inttoptr i64 %agenaddr to ptr
  %agenkind = load i64, ptr %agenptr
  %isagen = icmp eq i64 %agenkind, @@KIND_AGEN@@
  br i1 %isagen, label %resume, label %bad
resume:
  %codep = getelementptr i64, ptr %agenptr, i64 @@CODE_WORD@@
  %code = load i64, ptr %codep
  %fn = inttoptr i64 %code to ptr
  %pair = call { i64, i64 } %fn(i64 %agen)
  %value = extractvalue { i64, i64 } %pair, 0
  %done = extractvalue { i64, i64 } %pair, 1
  store i64 2, ptr %statep
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %propagate, label %checkdone
propagate:
  ret i64 @@NONE@@
checkdone:
  %finished = icmp ne i64 %done, 0
  br i1 %finished, label %exhausted, label %ok
exhausted:
  %class = call i64 @scute_exception_type_StopAsyncIteration()
  %args = call i64 @scute_tuple_new(i64 0)
  %exc = call i64 @scute_exception_new(i64 %class, i64 %args, i64 @@NONE@@)
  call void @scute_exception_chain(i64 %exc)
  call void @scute_frame_capture(i64 %exc)
  store i64 %exc, ptr @.scute_pending_exception
  ret i64 @@NONE@@
ok:
  ret i64 %value
}

; scute_async_iter_aclose is the awaited form of aclose. The supported
; generator slice has no finally/except blocks, so closing means marking the
; generator exhausted without a body continuation.
define internal i64 @scute_async_iter_aclose(i64 %obj) {
entry:
  %tag = and i64 %obj, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %check, label %bad
check:
  %addr = and i64 %obj, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isaclose = icmp eq i64 %kind, @@KIND_ACLOSE@@
  br i1 %isaclose, label %checkstate, label %bad
checkstate:
  %statep = getelementptr i64, ptr %ptr, i64 1
  %state = load i64, ptr %statep
  %fresh = icmp eq i64 %state, 0
  br i1 %fresh, label %close, label %reuse
reuse:
  call void @scute_raise(ptr @@MSG_ACLOSE_REUSE@@)
  ret i64 @@NONE@@
bad:
  call void @scute_raise(ptr @@MSG_BAD_ACLOSE@@)
  ret i64 @@NONE@@
close:
  store i64 1, ptr %statep
  %agenp = getelementptr i64, ptr %ptr, i64 2
  %agen = load i64, ptr %agenp
  %agenaddr = and i64 %agen, -8
  %agenptr = inttoptr i64 %agenaddr to ptr
  %agenkind = load i64, ptr %agenptr
  %isagen = icmp eq i64 %agenkind, @@KIND_AGEN@@
  br i1 %isagen, label %mark, label %bad
mark:
  %agenstatep = getelementptr i64, ptr %agenptr, i64 @@STATE_WORD@@
  store i64 -1, ptr %agenstatep
  store i64 2, ptr %statep
  ret i64 @@NONE@@
}

; scute_async_iter_athrow is the awaited form of athrow. The generator slice
; has no exception handlers, so terminating the generator and publishing the
; supplied exception is the observable CPython behaviour for supported bodies.
define internal i64 @scute_async_iter_athrow(i64 %obj) {
entry:
  %tag = and i64 %obj, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %check, label %bad
check:
  %addr = and i64 %obj, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isathrow = icmp eq i64 %kind, @@KIND_ATHROW@@
  br i1 %isathrow, label %checkstate, label %bad
checkstate:
  %statep = getelementptr i64, ptr %ptr, i64 1
  %state = load i64, ptr %statep
  %fresh = icmp eq i64 %state, 0
  br i1 %fresh, label %throw, label %reuse
reuse:
  call void @scute_raise(ptr @@MSG_ATHROW_REUSE@@)
  ret i64 @@NONE@@
bad:
  call void @scute_raise(ptr @@MSG_BAD_ATHROW@@)
  ret i64 @@NONE@@
throw:
  store i64 1, ptr %statep
  %agenp = getelementptr i64, ptr %ptr, i64 2
  %agen = load i64, ptr %agenp
  %agenaddr = and i64 %agen, -8
  %agenptr = inttoptr i64 %agenaddr to ptr
  %agenkind = load i64, ptr %agenptr
  %isagen = icmp eq i64 %agenkind, @@KIND_AGEN@@
  br i1 %isagen, label %mark, label %bad
mark:
  %agenstatep = getelementptr i64, ptr %agenptr, i64 @@STATE_WORD@@
  store i64 -1, ptr %agenstatep
  %excp = getelementptr i64, ptr %ptr, i64 3
  %exc = load i64, ptr %excp
  store i64 %exc, ptr @.scute_pending_exception
  store i64 2, ptr %statep
  ret i64 @@NONE@@
}

; scute_get_aiter implements GET_ITER with the IR Async flag: it resolves
; __aiter__ and calls it. Async generators answer it through the protocol attr
; above; a user async iterable supplies its own __aiter__.
define internal i64 @scute_get_aiter(i64 %value) {
entry:
  %keyp = ptrtoint ptr @@STR_AITER@@ to i64
  %key = or i64 %keyp, @@TAG_STR@@
  %hook = call i64 @scute_attr_get(i64 %value, i64 %key)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %missing, label %invoke
missing:
  store i64 0, ptr @.scute_pending_exception
  call void @scute_async_iterable_type_error(i64 %value)
  ret i64 @@NONE@@
invoke:
  %iter = call i64 @scute_call_value(i64 %hook, i32 0, ptr null, i64 0)
  ret i64 %iter
}

; scute_iter_next_async implements ITER_NEXT with the IR Async flag: resolve
; __anext__, call it and await the result inline. StopAsyncIteration ends the
; loop; any other pending exception stays on the channel and the emitter's
; pending check propagates it.
define internal { i64, i64 } @scute_iter_next_async(i64 %iterator) {
entry:
  %keyp = ptrtoint ptr @@STR_ANEXT@@ to i64
  %key = or i64 %keyp, @@TAG_STR@@
  %hook = call i64 @scute_attr_get(i64 %iterator, i64 %key)
  %p1 = load i64, ptr @.scute_pending_exception
  %r1 = icmp ne i64 %p1, 0
  br i1 %r1, label %missing, label %invoke
missing:
  store i64 0, ptr @.scute_pending_exception
  call void @scute_async_iterator_type_error(i64 %iterator)
  br label %failed
invoke:
  %awaitable = call i64 @scute_call_value(i64 %hook, i32 0, ptr null, i64 0)
  %p2 = load i64, ptr @.scute_pending_exception
  %r2 = icmp ne i64 %p2, 0
  br i1 %r2, label %failed, label %await
await:
  %value = call i64 @scute_await_value(i64 %awaitable)
  %p3 = load i64, ptr @.scute_pending_exception
  %r3 = icmp ne i64 %p3, 0
  br i1 %r3, label %checkstop, label %yield
checkstop:
  %stopclass = call i64 @scute_exception_type_StopAsyncIteration()
  %matches = call i64 @scute_exception_matches(i64 %p3, i64 %stopclass)
  %isstop = icmp ne i64 %matches, 0
  br i1 %isstop, label %stop, label %failed
stop:
  store i64 0, ptr @.scute_pending_exception
  %s0 = insertvalue { i64, i64 } undef, i64 @@NONE@@, 0
  %s1 = insertvalue { i64, i64 } %s0, i64 1, 1
  ret { i64, i64 } %s1
failed:
  %f0 = insertvalue { i64, i64 } undef, i64 @@NONE@@, 0
  %f1 = insertvalue { i64, i64 } %f0, i64 1, 1
  ret { i64, i64 } %f1
yield:
  %y0 = insertvalue { i64, i64 } undef, i64 %value, 0
  %y1 = insertvalue { i64, i64 } %y0, i64 0, 1
  ret { i64, i64 } %y1
}

; scute_async_with_enter resolves __aexit__ and __aenter__ and awaits the
; entry hook. The protocol failure messages match the synchronous helper.
define internal { i64, i64 } @scute_async_with_enter(i64 %manager) {
entry:
  %exitkeyp = ptrtoint ptr @@STR_AEXIT@@ to i64
  %exitkey = or i64 %exitkeyp, @@TAG_STR@@
  %exit = call i64 @scute_attr_get(i64 %manager, i64 %exitkey)
  %failexit = load i64, ptr @.scute_pending_exception
  %noexit = icmp ne i64 %failexit, 0
  br i1 %noexit, label %no_exit, label %enter_lookup
enter_lookup:
  %enterkeyp = ptrtoint ptr @@STR_AENTER@@ to i64
  %enterkey = or i64 %enterkeyp, @@TAG_STR@@
  %enter = call i64 @scute_attr_get(i64 %manager, i64 %enterkey)
  %failenter = load i64, ptr @.scute_pending_exception
  %noenter = icmp ne i64 %failenter, 0
  br i1 %noenter, label %no_enter, label %call_enter
call_enter:
  %awaitable = call i64 @scute_call_value(i64 %enter, i32 0, ptr null, i64 0)
  %failcall = load i64, ptr @.scute_pending_exception
  %nocall = icmp ne i64 %failcall, 0
  br i1 %nocall, label %enter_failed, label %await_enter
await_enter:
  %entered = call i64 @scute_await_value(i64 %awaitable)
  %failawait = load i64, ptr @.scute_pending_exception
  %noawait = icmp ne i64 %failawait, 0
  br i1 %noawait, label %enter_failed, label %ok
ok:
  %r0 = insertvalue { i64, i64 } undef, i64 %exit, 0
  %r1 = insertvalue { i64, i64 } %r0, i64 %entered, 1
  ret { i64, i64 } %r1
enter_failed:
  %e0 = insertvalue { i64, i64 } undef, i64 %exit, 0
  %e1 = insertvalue { i64, i64 } %e0, i64 @@NONE@@, 1
  ret { i64, i64 } %e1
no_exit:
  call void @scute_async_manager_type_error(i64 %manager)
  %x0 = insertvalue { i64, i64 } undef, i64 @@NONE@@, 0
  %x1 = insertvalue { i64, i64 } %x0, i64 @@NONE@@, 1
  ret { i64, i64 } %x1
no_enter:
  call void @scute_async_manager_type_error(i64 %manager)
  %y0 = insertvalue { i64, i64 } undef, i64 @@NONE@@, 0
  %y1 = insertvalue { i64, i64 } %y0, i64 @@NONE@@, 1
  ret { i64, i64 } %y1
}

; scute_async_with_exit calls __aexit__(type, exc, None) and awaits the result,
; then reduces it to a tagged bool. The traceback is None until P7.16.
define internal i64 @scute_async_with_exit(i64 %manager, i64 %exit, i64 %exc) {
entry:
  %argv = alloca i64, i64 3
  %isnone = icmp eq i64 %exc, @@NONE@@
  br i1 %isnone, label %normal, label %exceptional
normal:
  store i64 @@NONE@@, ptr %argv
  %n1p = getelementptr i64, ptr %argv, i64 1
  store i64 @@NONE@@, ptr %n1p
  %n2p = getelementptr i64, ptr %argv, i64 2
  store i64 @@NONE@@, ptr %n2p
  br label %invoke
exceptional:
  %type = call i64 @scute_type_of(i64 %exc)
  store i64 %type, ptr %argv
  %e1p = getelementptr i64, ptr %argv, i64 1
  store i64 %exc, ptr %e1p
  %e2p = getelementptr i64, ptr %argv, i64 2
  store i64 @@NONE@@, ptr %e2p
  br label %invoke
invoke:
  %awaitable = call i64 @scute_call_value(i64 %exit, i32 3, ptr %argv, i64 0)
  %failed = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %failed, 0
  br i1 %raised, label %propagate, label %await
await:
  %result = call i64 @scute_await_value(i64 %awaitable)
  %failedawait = load i64, ptr @.scute_pending_exception
  %raisedawait = icmp ne i64 %failedawait, 0
  br i1 %raisedawait, label %propagate, label %truth
truth:
  %raw = call i64 @scute_truth_value(i64 %result)
  %shifted = shl i64 %raw, 3
  %tagged = or i64 %shifted, @@TAG_BOOL@@
  ret i64 %tagged
propagate:
  ret i64 @@NONE@@
}
`
	replacer := strings.NewReplacer(
		"@@HEADER_WORDS@@", fmt.Sprintf("%d", generatorHeaderWords),
		"@@KIND_AGEN@@", fmt.Sprintf("%d", containerKindAsyncGenerator),
		"@@KIND_GEN@@", fmt.Sprintf("%d", containerKindGenerator),
		"@@KIND_CORO@@", fmt.Sprintf("%d", containerKindCoroutine),
		"@@KIND_ANEXT@@", fmt.Sprintf("%d", containerKindAsyncAnExt),
		"@@KIND_ACLOSE@@", fmt.Sprintf("%d", containerKindAsyncAClose),
		"@@KIND_ATHROW@@", fmt.Sprintf("%d", containerKindAsyncAThrow),
		"@@STATE_WORD@@", fmt.Sprintf("%d", generatorStateWord),
		"@@FRAME_WORD@@", fmt.Sprintf("%d", generatorFrameWord),
		"@@CODE_WORD@@", fmt.Sprintf("%d", generatorCodeWord),
		"@@TAG_STR@@", fmt.Sprintf("%d", tagStr),
		"@@TAG_BOOL@@", fmt.Sprintf("%d", tagBool),
		"@@NONE@@", fmt.Sprintf("%d", tagNone),
		"@@STR_AITER@@", e.str("__aiter__"),
		"@@STR_ANEXT@@", e.str("__anext__"),
		"@@STR_ASEND@@", e.str("asend"),
		"@@STR_ACLOSE@@", e.str("aclose"),
		"@@STR_ATHROW@@", e.str("athrow"),
		"@@STR_AEXIT@@", e.str("__aexit__"),
		"@@STR_AENTER@@", e.str("__aenter__"),
		"@@STR_OBJECT@@", e.str("object"),
		"@@STR_GENERATOR@@", e.str("generator"),
		"@@STR_COROUTINE@@", e.str("coroutine"),
		"@@STR_ASYNC_GENERATOR@@", e.str("async_generator"),
		"@@STR_QUOTE@@", e.str("TypeError: '"),
		"@@STR_ASYNC_FOR_PREFIX@@", e.str("TypeError: 'async for' requires an object with __aiter__ method, got "),
		"@@STR_ASYNC_ANEXT_PREFIX@@", e.str("TypeError: 'async for' received an object from __aiter__ that does not implement __anext__: "),
		"@@STR_ASYNC_WITH_SUFFIX@@", e.str("' object does not support the asynchronous context manager protocol"),
		"@@MSG_AITER_ARITY@@", e.str("TypeError: __aiter__() takes no arguments"),
		"@@MSG_ANEXT_ARITY@@", e.str("TypeError: __anext__() takes no arguments"),
		"@@MSG_ASEND_ARITY@@", e.str("TypeError: asend() takes exactly one argument"),
		"@@MSG_ACLOSE_ARITY@@", e.str("TypeError: aclose() takes no arguments"),
		"@@MSG_ATHROW_ARITY@@", e.str("TypeError: athrow() takes exactly one exception argument"),
		"@@MSG_NO_KEYWORDS@@", e.str("TypeError: protocol method takes no keyword arguments"),
		"@@MSG_ASEND_NONNONE@@", e.str("RuntimeError: can't send non-None value into an async generator"),
		"@@MSG_RAISE_TYPE@@", e.str(raiseTypeMessage),
		"@@MSG_ANEXT_REUSE@@", e.str("RuntimeError: cannot reuse already awaited __anext__()/asend()/athrow() object"),
		"@@MSG_ACLOSE_REUSE@@", e.str("RuntimeError: cannot reuse already awaited __anext__()/asend()/athrow() object"),
		"@@MSG_ATHROW_REUSE@@", e.str("RuntimeError: cannot reuse already awaited __anext__()/asend()/athrow() object"),
		"@@MSG_BAD_ASEND@@", e.str("RuntimeError: __anext__ awaitable is not an async generator step"),
		"@@MSG_BAD_ACLOSE@@", e.str("RuntimeError: aclose awaitable is not an async generator step"),
		"@@MSG_BAD_ATHROW@@", e.str("RuntimeError: athrow awaitable is not an async generator step"),
	)
	e.out.WriteString(replacer.Replace(text))
}
