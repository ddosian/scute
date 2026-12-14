package native

import "fmt"

// Generator delegation and generator control methods (P7.21).
//
// The resume entry point is deliberately aware of only two things: the state
// word and a pending exception in the cooperative channel. The helpers here
// give that state machine the Python-visible surface:
//
//   - scute_generator_send/throw/close implement generator.send(), .throw()
//     and .close(), including the priming rules, StopIteration.value and
//     GeneratorExit handling;
//   - scute_generator_send_raw/throw_raw resume a delegate without turning
//     completion into StopIteration, because `yield from` treats a delegate's
//     StopIteration as the value of the yield-from expression;
//   - scute_delegate_send/throw/close are the `yield from` adapter: they call
//     the raw helper for generators and report an explicit diagnostic for
//     iterators that do not implement send().
//
// A traceback object is not part of the exception model. throw() accepts a
// missing or None third argument (the common form) and rejects a real third
// argument with CPython's TypeError instead of pretending to attach one.

// emitGeneratorDelegationSupport emits the generator control and delegation
// helpers. They are target-independent LLVM IR like the rest of the runtime.
func (e *emitter) emitGeneratorDelegationSupport() {
	stopIterationClass := exceptionClassAccessor("StopIteration")
	generatorExitClass := exceptionClassAccessor("GeneratorExit")
	text := fmt.Sprintf(`; scute_generator_stop raises StopIteration with the generator's return
; value. CPython uses an empty args tuple when the value is None.
define internal void @scute_generator_stop(i64 %%value) {
entry:
  %%isnone = icmp eq i64 %%value, 3
  br i1 %%isnone, label %%empty, label %%one
empty:
  %%eargs = call i64 @scute_tuple_new(i64 0)
  br label %%build
one:
  %%oargs = call i64 @scute_tuple_new(i64 1)
  call void @scute_tuple_init(i64 %%oargs, i64 0, i64 %%value)
  br label %%build
build:
  %%args = phi i64 [ %%eargs, %%empty ], [ %%oargs, %%one ]
  %%class = call i64 @%s()
  %%exc = call i64 @scute_exception_new(i64 %%class, i64 %%args, i64 3)
  call void @scute_exception_chain(i64 %%exc)
  call void @scute_frame_capture(i64 %%exc)
  store i64 %%exc, ptr @.scute_pending_exception
  ret void
}

; scute_generator_exit_new creates the GeneratorExit instance injected by
; close(). It inherits from BaseException, not Exception.
define internal i64 @scute_generator_exit_new() {
entry:
  %%class = call i64 @%s()
  %%args = call i64 @scute_tuple_new(i64 0)
  %%exc = call i64 @scute_exception_new(i64 %%class, i64 %%args, i64 3)
  call void @scute_exception_chain(i64 %%exc)
  call void @scute_frame_capture(i64 %%exc)
  ret i64 %%exc
}

; scute_generator_resume_raw invokes the generated resume entry point.
define internal { i64, i64 } @scute_generator_resume_raw(i64 %%gen) {
entry:
  %%addr = and i64 %%gen, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%codep = getelementptr i64, ptr %%ptr, i64 %d
  %%code = load i64, ptr %%codep
  %%fn = inttoptr i64 %%code to ptr
  %%pair = call { i64, i64 } %%fn(i64 %%gen)
  ret { i64, i64 } %%pair
}

; scute_generator_send_raw resumes with a sent value without converting
; completion into StopIteration. yield from consumes the pair directly.
define internal { i64, i64 } @scute_generator_send_raw(i64 %%gen, i64 %%value) {
entry:
  %%addr = and i64 %%gen, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%statep = getelementptr i64, ptr %%ptr, i64 %d
  %%state = load i64, ptr %%statep
  %%finished = icmp eq i64 %%state, -1
  br i1 %%finished, label %%done, label %%check
check:
  %%fresh = icmp eq i64 %%state, 0
  %%notnone = icmp ne i64 %%value, 3
  %%bad = and i1 %%fresh, %%notnone
  br i1 %%bad, label %%badsend, label %%store
badsend:
  call void @scute_raise(ptr %s)
  %%b0 = insertvalue { i64, i64 } undef, i64 3, 0
  %%b1 = insertvalue { i64, i64 } %%b0, i64 1, 1
  ret { i64, i64 } %%b1
store:
  %%inputp = getelementptr i64, ptr %%ptr, i64 %d
  store i64 %%value, ptr %%inputp
  %%pair = call { i64, i64 } @scute_generator_resume_raw(i64 %%gen)
  ret { i64, i64 } %%pair
done:
  %%returnp = getelementptr i64, ptr %%ptr, i64 %d
  %%ret = load i64, ptr %%returnp
  %%d0 = insertvalue { i64, i64 } undef, i64 %%ret, 0
  %%d1 = insertvalue { i64, i64 } %%d0, i64 1, 1
  ret { i64, i64 } %%d1
}
`, stopIterationClass, generatorExitClass, generatorCodeWord,
		generatorStateWord, e.str("TypeError: can't send non-None value to a just-started generator"),
		generatorInputWord, generatorReturnWord)
	e.out.WriteString(text)

	e.out.WriteString(fmt.Sprintf(`; scute_generator_throw_raw injects an exception without converting a normal
; completion into StopIteration. A finished or unstarted generator does not run:
; the exception propagates from the throw() call itself, exactly as CPython.
define internal { i64, i64 } @scute_generator_throw_raw(i64 %%gen, i64 %%exc) {
entry:
  %%addr = and i64 %%gen, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%statep = getelementptr i64, ptr %%ptr, i64 %d
  %%state = load i64, ptr %%statep
  %%finished = icmp eq i64 %%state, -1
  br i1 %%finished, label %%done, label %%check
check:
  %%fresh = icmp eq i64 %%state, 0
  br i1 %%fresh, label %%closefresh, label %%inject
closefresh:
  store i64 -1, ptr %%statep
  br label %%done
done:
  store i64 %%exc, ptr @.scute_pending_exception
  %%d0 = insertvalue { i64, i64 } undef, i64 3, 0
  %%d1 = insertvalue { i64, i64 } %%d0, i64 1, 1
  ret { i64, i64 } %%d1
inject:
  store i64 %%exc, ptr @.scute_pending_exception
  %%pair = call { i64, i64 } @scute_generator_resume_raw(i64 %%gen)
  ret { i64, i64 } %%pair
}

; scute_throw_normalize implements throw(type[, value[, tb]]) argument rules.
; It accepts an exception instance or an exception class, constructs a class
; with the optional value, and returns 0 with a pending exception on error.
; A real traceback object is rejected: this runtime has no traceback values.
define internal i64 @scute_throw_normalize(i32 %%argc, ptr %%argv) {
entry:
  %%count = sext i32 %%argc to i64
  %%none = icmp sle i64 %%count, 0
  br i1 %%none, label %%bad_zero, label %%check_tb
bad_zero:
  call void @scute_raise(ptr %s)
  ret i64 0
check_tb:
  %%has3 = icmp sge i64 %%count, 3
  br i1 %%has3, label %%load_tb, label %%load_first
load_tb:
  %%tbaddr = getelementptr i64, ptr %%argv, i64 2
  %%tb = load i64, ptr %%tbaddr
  %%tbnone = icmp eq i64 %%tb, 3
  br i1 %%tbnone, label %%load_first, label %%bad_tb
bad_tb:
  call void @scute_raise(ptr %s)
  ret i64 0
load_first:
  %%a0addr = getelementptr i64, ptr %%argv, i64 0
  %%a0 = load i64, ptr %%a0addr
  %%tag = and i64 %%a0, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check_kind, label %%bad_type
check_kind:
  %%addr = and i64 %%a0, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isexc = icmp eq i64 %%kind, %d
  br i1 %%isexc, label %%instance, label %%check_class
check_class:
  %%istype = icmp eq i64 %%kind, %d
  br i1 %%istype, label %%class, label %%bad_type
instance:
  %%has2i = icmp sge i64 %%count, 2
  br i1 %%has2i, label %%check_instance_value, label %%use_instance
check_instance_value:
  %%ivaddr = getelementptr i64, ptr %%argv, i64 1
  %%iv = load i64, ptr %%ivaddr
  %%ivnone = icmp eq i64 %%iv, 3
  br i1 %%ivnone, label %%use_instance, label %%bad_instance_value
bad_instance_value:
  call void @scute_raise(ptr %s)
  ret i64 0
use_instance:
  ret i64 %%a0
class:
  %%valid = call i64 @scute_is_exception_class(i64 %%a0)
  %%validb = icmp ne i64 %%valid, 0
  br i1 %%validb, label %%class_args, label %%bad_type
class_args:
  %%has2c = icmp sge i64 %%count, 2
  br i1 %%has2c, label %%check_class_value, label %%class_zero
check_class_value:
  %%cvaddr = getelementptr i64, ptr %%argv, i64 1
  %%cv = load i64, ptr %%cvaddr
  %%cvnone = icmp eq i64 %%cv, 3
  br i1 %%cvnone, label %%class_zero, label %%class_one
class_one:
  %%valueaddr = getelementptr i64, ptr %%argv, i64 1
  %%inst = call i64 @scute_exception_construct(i64 %%a0, i32 1, ptr %%valueaddr, i64 0)
  call void @scute_frame_capture(i64 %%inst)
  %%pending = load i64, ptr @.scute_pending_exception
  %%raised = icmp ne i64 %%pending, 0
  br i1 %%raised, label %%failed, label %%done
class_zero:
  %%zeroinst = call i64 @scute_exception_resolve_raw(i64 %%a0)
  %%nonzero = icmp ne i64 %%zeroinst, 0
  br i1 %%nonzero, label %%check_zero_pending, label %%bad_type
check_zero_pending:
  %%zpending = load i64, ptr @.scute_pending_exception
  %%zraised = icmp ne i64 %%zpending, 0
  br i1 %%zraised, label %%failed, label %%zero_done
zero_done:
  ret i64 %%zeroinst
done:
  ret i64 %%inst
bad_type:
  call void @scute_raise(ptr %s)
  ret i64 0
failed:
  ret i64 0
}

; scute_generator_throw is generator.throw(type[, value[, tb]]).
define internal i64 @scute_generator_throw(i64 %%gen, i32 %%argc, ptr %%argv) {
entry:
  %%exc = call i64 @scute_throw_normalize(i32 %%argc, ptr %%argv)
  %%missing = icmp eq i64 %%exc, 0
  br i1 %%missing, label %%failed, label %%check_running
failed:
  ret i64 3
check_running:
  %%addr = and i64 %%gen, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%runp = getelementptr i64, ptr %%ptr, i64 %d
  %%running = load i64, ptr %%runp
  %%busy = icmp ne i64 %%running, 0
  br i1 %%busy, label %%executing, label %%ok
executing:
  call void @scute_raise(ptr %s)
  ret i64 3
ok:
  %%pair = call { i64, i64 } @scute_generator_throw_raw(i64 %%gen, i64 %%exc)
  %%done = extractvalue { i64, i64 } %%pair, 1
  %%finished = icmp ne i64 %%done, 0
  br i1 %%finished, label %%finished_path, label %%yielded
yielded:
  %%value_out = extractvalue { i64, i64 } %%pair, 0
  ret i64 %%value_out
finished_path:
  %%pending = load i64, ptr @.scute_pending_exception
  %%raised = icmp ne i64 %%pending, 0
  br i1 %%raised, label %%propagate, label %%normal
normal:
  %%ret = extractvalue { i64, i64 } %%pair, 0
  call void @scute_generator_stop(i64 %%ret)
  ret i64 3
propagate:
  ret i64 3
}

; scute_generator_send is generator.send(value).
define internal i64 @scute_generator_send(i64 %%gen, i64 %%value) {
entry:
  %%addr = and i64 %%gen, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%runp = getelementptr i64, ptr %%ptr, i64 %d
  %%running = load i64, ptr %%runp
  %%busy = icmp ne i64 %%running, 0
  br i1 %%busy, label %%executing, label %%ok
executing:
  call void @scute_raise(ptr %s)
  ret i64 3
ok:
  %%pair = call { i64, i64 } @scute_generator_send_raw(i64 %%gen, i64 %%value)
  %%done = extractvalue { i64, i64 } %%pair, 1
  %%finished = icmp ne i64 %%done, 0
  br i1 %%finished, label %%finished_path, label %%yielded
yielded:
  %%value_out = extractvalue { i64, i64 } %%pair, 0
  ret i64 %%value_out
finished_path:
  %%pending = load i64, ptr @.scute_pending_exception
  %%raised = icmp ne i64 %%pending, 0
  br i1 %%raised, label %%propagate, label %%normal
normal:
  %%ret = extractvalue { i64, i64 } %%pair, 0
  call void @scute_generator_stop(i64 %%ret)
  ret i64 3
propagate:
  ret i64 3
}

; scute_generator_close is generator.close().
define internal i64 @scute_generator_close(i64 %%gen) {
entry:
  %%addr = and i64 %%gen, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%runp = getelementptr i64, ptr %%ptr, i64 %d
  %%running = load i64, ptr %%runp
  %%busy = icmp ne i64 %%running, 0
  br i1 %%busy, label %%executing, label %%ok
executing:
  call void @scute_raise(ptr %s)
  ret i64 3
ok:
  %%statep = getelementptr i64, ptr %%ptr, i64 %d
  %%state = load i64, ptr %%statep
  %%finished = icmp eq i64 %%state, -1
  br i1 %%finished, label %%none, label %%check
check:
  %%fresh = icmp eq i64 %%state, 0
  br i1 %%fresh, label %%closefresh, label %%inject
closefresh:
  store i64 -1, ptr %%statep
  ret i64 3
inject:
  %%exc = call i64 @scute_generator_exit_new()
  store i64 %%exc, ptr @.scute_pending_exception
  %%pair = call { i64, i64 } @scute_generator_resume_raw(i64 %%gen)
  %%done = extractvalue { i64, i64 } %%pair, 1
  %%stopped = icmp ne i64 %%done, 0
  br i1 %%stopped, label %%stopped_path, label %%ignored
ignored:
  store i64 -1, ptr %%statep
  call void @scute_raise(ptr %s)
  ret i64 3
stopped_path:
  %%pending = load i64, ptr @.scute_pending_exception
  %%raised = icmp ne i64 %%pending, 0
  br i1 %%raised, label %%check_pending, label %%none
none:
  ret i64 3
check_pending:
  %%exc2 = load i64, ptr @.scute_pending_exception
  %%geclass = call i64 @%s()
  %%ge = call i64 @scute_exception_matches(i64 %%exc2, i64 %%geclass)
  %%isge = icmp ne i64 %%ge, 0
  br i1 %%isge, label %%clear, label %%check_stop
clear:
  store i64 0, ptr @.scute_pending_exception
  ret i64 3
check_stop:
  %%siclass = call i64 @%s()
  %%si = call i64 @scute_exception_matches(i64 %%exc2, i64 %%siclass)
  %%isstop = icmp ne i64 %%si, 0
  br i1 %%isstop, label %%raised_stop, label %%propagate
raised_stop:
  call void @scute_raise(ptr %s)
  ret i64 3
propagate:
  ret i64 3
}

; scute_delegate_send sends a non-None value into a yield-from delegate. Only
; generators implement send(); a plain iterator reports the explicit gap.
define internal { i64, i64 } @scute_delegate_send(i64 %%iter, i64 %%value) {
entry:
  %%tag = and i64 %%iter, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%bad
check:
  %%addr = and i64 %%iter, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isgen = icmp eq i64 %%kind, %d
  br i1 %%isgen, label %%gen, label %%bad
gen:
  %%pair = call { i64, i64 } @scute_generator_send_raw(i64 %%iter, i64 %%value)
  ret { i64, i64 } %%pair
bad:
  call void @scute_raise(ptr %s)
  %%b0 = insertvalue { i64, i64 } undef, i64 3, 0
  %%b1 = insertvalue { i64, i64 } %%b0, i64 1, 1
  ret { i64, i64 } %%b1
}

; scute_delegate_throw forwards a thrown exception to a yield-from delegate.
; Iterators without throw() get closed (a no-op in this runtime) and the
; original exception propagates.
define internal { i64, i64 } @scute_delegate_throw(i64 %%iter, i64 %%exc) {
entry:
  %%tag = and i64 %%iter, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%propagate
check:
  %%addr = and i64 %%iter, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isgen = icmp eq i64 %%kind, %d
  br i1 %%isgen, label %%gen, label %%propagate
gen:
  %%pair = call { i64, i64 } @scute_generator_throw_raw(i64 %%iter, i64 %%exc)
  ret { i64, i64 } %%pair
propagate:
  store i64 %%exc, ptr @.scute_pending_exception
  %%p0 = insertvalue { i64, i64 } undef, i64 3, 0
  %%p1 = insertvalue { i64, i64 } %%p0, i64 1, 1
  ret { i64, i64 } %%p1
}

; scute_delegate_close closes a yield-from delegate when GeneratorExit is
; injected. Non-generator delegates are a no-op here.
define internal i64 @scute_delegate_close(i64 %%iter) {
entry:
  %%tag = and i64 %%iter, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%none
check:
  %%addr = and i64 %%iter, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isgen = icmp eq i64 %%kind, %d
  br i1 %%isgen, label %%gen, label %%none
gen:
  %%result = call i64 @scute_generator_close(i64 %%iter)
  ret i64 %%result
none:
  ret i64 3
}
`, generatorStateWord,
		e.str("TypeError: throw() takes at least 1 argument"),
		e.str("TypeError: throw() third argument must be a traceback object"),
		containerKindException, containerKindType,
		e.str("TypeError: instance exception may not have a separate value"),
		e.str("TypeError: exceptions must derive from BaseException"),
		generatorRunningWord, e.str("RuntimeError: generator already executing"),
		generatorRunningWord, e.str("RuntimeError: generator already executing"),
		generatorRunningWord, e.str("RuntimeError: generator already executing"),
		generatorStateWord, e.str("RuntimeError: generator ignored GeneratorExit"),
		generatorExitClass, stopIterationClass, e.str("RuntimeError: generator raised StopIteration"),
		containerKindGenerator, e.str("AttributeError: object has no attribute 'send'"),
		containerKindGenerator, containerKindGenerator))
}
