package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// Coroutines and await (P7.23) emitted as target-independent LLVM IR.
//
// A coroutine function produces the same two entry points a generator does:
//
//	@scute_fn_N(i32, ptr, i64)          creates a fresh coroutine object
//	@scute_coro_N(i64) -> i64           runs the coroutine body to completion
//
// The coroutine object is a boxed object (tag 0, kind 29):
//
//	[kind = 29][state][frame pointer][body pointer]
//
// Creation is lazy exactly like a generator: it allocates the heap frame,
// initialises cells, and binds parameters (including defaults resolved by the
// caller), so calling an async function never runs the body. The state word is
// 0 while fresh, 1 while the body runs and 2 once it completed; re-running a
// started coroutine is the explicit RuntimeError CPython raises.
//
// There is no event loop yet, so a coroutine never suspends to its driver: an
// `await` drives the awaited coroutine to completion through scute_coro_start
// before the outer body continues. That is the coroutine protocol reduced to
// the synchronous case, which is what the supported slice (coroutine-to-
// coroutine await) covers. The tests use a tiny CPython-compatible driver that
// calls `coro.send(None)` and catches StopIteration, so the same fixture runs
// under both CPython and Scute. `send` is available only on coroutines and
// only accepts None; generator send/throw/close remains P7.21.
//
// The body is emitted as an ordinary i64 function over the heap frame, not as
// a resume state machine, because nothing can suspend it. Slots and cells live
// in the frame allocated at creation, so parameters and closures keep working.
// Await and every converted helper propagate through the cooperative exception
// channel: the body returns leaving the pending exception set, and the driver
// (`send` or an outer await) checks it. This also lets try/except/finally and
// loops around await work without the generator state machine.
//
// Custom `__await__` objects and generator-based coroutines are not driven
// yet: they need yield delegation (P7.21) to propagate suspension values. The
// runtime reports that limitation explicitly instead of faking scheduling.

const (
	coroutineFresh   = 0
	coroutineRunning = 1
	coroutineDone    = 2
)

// coroutineFunction emits the creation and body entry points for one coroutine
// unit.
func (e *emitter) coroutineFunction(index int, fn *ir.Function) error {
	if err := e.checkCoroutineOps(fn); err != nil {
		return err
	}
	if err := e.emitCoroutineCreate(index, fn); err != nil {
		return err
	}
	return e.emitCoroutineBody(index, fn)
}

// checkCoroutineOps rejects suspension forms that do not belong in a coroutine
// body. Async iteration and async context managers execute inline because every
// awaitable in the supported slice completes synchronously, so they are legal
// here (P7.24). YIELD belongs to async generators, which take the generator
// path. YIELD_FROM remains P7.21.
func (e *emitter) checkCoroutineOps(fn *ir.Function) error {
	for _, block := range fn.Blocks {
		for _, instr := range block.Instructions {
			switch instr.Op {
			case ir.OpYield:
				return fmt.Errorf("native: yield inside a coroutine must be lowered as an async generator")
			case ir.OpYieldFrom:
				return fmt.Errorf("native: yield from is not supported yet (P7.21)")
			}
		}
	}
	return nil
}

// emitCoroutineCreate allocates the frame, initialises cells, binds parameters
// and returns the fresh coroutine object. The body does not run here.
func (e *emitter) emitCoroutineCreate(index int, fn *ir.Function) error {
	e.beginPlainFunction()
	size := len(fn.Slots)
	if size == 0 {
		// scute_alloc_words(0) is legal but a one-word frame keeps every
		// getelementptr inside the allocation.
		size = 1
	}
	e.line("define i64 @scute_fn_%d(i32 %%argc, ptr %%argv, i64 %%closure) {", index)
	e.line("entry:")
	framePtr := e.temp()
	e.line("  %s = call ptr @scute_alloc_words(i64 %d)", framePtr, size)
	for i, slot := range fn.Slots {
		switch slot.Kind {
		case ir.CellSlot:
			e.line("  %%cell%d = getelementptr i64, ptr %s, i64 %d", i, framePtr, i)
			cell := e.temp()
			e.line("  %s = call i64 @scute_cell_new()", cell)
			e.line("  store i64 %s, ptr %%cell%d", cell, i)
		case ir.FreeSlot:
			e.line("  %%cell%d = getelementptr i64, ptr %s, i64 %d", i, framePtr, i)
		default:
			e.line("  %%slot%d = getelementptr i64, ptr %s, i64 %d", i, framePtr, i)
			e.line("  store i64 %d, ptr %%slot%d", localUnbound, i)
		}
	}
	if err := e.bindClosure(fn); err != nil {
		return err
	}
	if err := e.bindParameters(fn); err != nil {
		return err
	}
	code := e.temp()
	e.line("  %s = ptrtoint ptr @scute_coro_%d to i64", code, index)
	coroutine := e.temp()
	e.line("  %s = call i64 @scute_coroutine_new(i64 %s, ptr %s)", coroutine, code, framePtr)
	e.line("  ret i64 %s", coroutine)
	e.line("}")
	e.line("")
	return nil
}

// emitCoroutineBody emits the coroutine body as a single-shot i64 function.
// Await is lowered inline, so no value or slot must survive a suspension and
// the frame only carries slots and cells.
func (e *emitter) emitCoroutineBody(index int, fn *ir.Function) error {
	e.beginPlainFunction()
	e.unwind = e.label("coro_unwind")
	e.line("define internal i64 @scute_coro_%d(i64 %%gen) {", index)
	e.line("entry:")
	objAddr := e.temp()
	e.line("  %s = and i64 %%gen, -8", objAddr)
	objPtr := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", objPtr, objAddr)
	frameWordPtr := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %d", frameWordPtr, objPtr, generatorFrameWord)
	frameWord := e.temp()
	e.line("  %s = load i64, ptr %s", frameWord, frameWordPtr)
	frameReg := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", frameReg, frameWord)
	for i, slot := range fn.Slots {
		switch slot.Kind {
		case ir.CellSlot, ir.FreeSlot:
			e.line("  %%cell%d = getelementptr i64, ptr %s, i64 %d", i, frameReg, i)
		default:
			e.line("  %%slot%d = getelementptr i64, ptr %s, i64 %d", i, frameReg, i)
		}
	}
	e.prepareAppendCells(fn)
	e.beginFrame(fn)
	e.line("  br label %%b%d", fn.Entry.ID)
	for _, block := range fn.Blocks {
		if err := e.block(fn, block); err != nil {
			return err
		}
	}
	e.line("%s:", e.unwind)
	e.endFrame()
	e.line("  ret i64 %d", tagNone)
	e.line("}")
	e.line("")
	return nil
}

// emitCoroutineSupport emits the coroutine object constructor, the one-shot
// driver, the narrow send() binder and the awaitable driver shared by every
// coroutine.
func (e *emitter) emitCoroutineSupport() {
	fmt.Fprintf(&e.out, `define internal i64 @scute_coroutine_new(i64 %%code, ptr %%frame) {
entry:
  %%ptr = call ptr @scute_alloc_words(i64 %d)
  store i64 %d, ptr %%ptr
  %%statep = getelementptr i64, ptr %%ptr, i64 %d
  store i64 0, ptr %%statep
  %%framep = getelementptr i64, ptr %%ptr, i64 %d
  %%frameaddr = ptrtoint ptr %%frame to i64
  store i64 %%frameaddr, ptr %%framep
  %%codep = getelementptr i64, ptr %%ptr, i64 %d
  store i64 %%code, ptr %%codep
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

; scute_coro_start runs a fresh coroutine body once. The body returns a value
; or leaves a pending exception. Re-entering or reusing a started coroutine is
; the explicit RuntimeError CPython raises.
define internal i64 @scute_coro_start(i64 %%coro) {
entry:
  %%tag = and i64 %%coro, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%bad
check:
  %%addr = and i64 %%coro, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%iscoro = icmp eq i64 %%kind, %d
  br i1 %%iscoro, label %%checkstate, label %%bad
checkstate:
  %%statep = getelementptr i64, ptr %%ptr, i64 %d
  %%state = load i64, ptr %%statep
  %%fresh = icmp eq i64 %%state, %d
  br i1 %%fresh, label %%run, label %%started
started:
  %%running = icmp eq i64 %%state, 1
  br i1 %%running, label %%runningmsg, label %%reusemsg
runningmsg:
  call void @scute_raise(ptr %s)
  ret i64 3
reusemsg:
  call void @scute_raise(ptr %s)
  ret i64 3
run:
  store i64 %d, ptr %%statep
  %%codep = getelementptr i64, ptr %%ptr, i64 %d
  %%code = load i64, ptr %%codep
  %%fn = inttoptr i64 %%code to ptr
  %%result = call i64 %%fn(i64 %%coro)
  store i64 %d, ptr %%statep
  ret i64 %%result
bad:
  call void @scute_raise(ptr %s)
  ret i64 3
}

; scute_coro_send_bind is bound to a coroutine as its send method. It accepts
; exactly send(None); a non-None send would require a suspension point, which
; this milestone does not have. On completion it raises StopIteration(result),
; which is how a CPython driver observes the coroutine result.
define internal i64 @scute_coro_send_bind(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {
entry:
  %%one = icmp eq i32 %%argc, 2
  br i1 %%one, label %%keywords, label %%arity
arity:
  call void @scute_raise(ptr %s)
  ret i64 3
keywords:
  %%kwn = call i64 @scute_dict_len_raw(i64 %%kwdict)
  %%kwextra = icmp ne i64 %%kwn, 0
  br i1 %%kwextra, label %%badkw, label %%bindargs
badkw:
  call void @scute_raise(ptr %s)
  ret i64 3
bindargs:
  %%selfp = getelementptr i64, ptr %%argv, i64 0
  %%self = load i64, ptr %%selfp
  %%valuep = getelementptr i64, ptr %%argv, i64 1
  %%value = load i64, ptr %%valuep
  %%isnone = icmp eq i64 %%value, 3
  br i1 %%isnone, label %%start, label %%nonnone
nonnone:
  call void @scute_raise(ptr %s)
  ret i64 3
start:
  %%result = call i64 @scute_coro_start(i64 %%self)
  %%pending = load i64, ptr @.scute_pending_exception
  %%raised = icmp ne i64 %%pending, 0
  br i1 %%raised, label %%propagate, label %%stop
propagate:
  ret i64 3
stop:
  %%class = call i64 @scute_exception_type_StopIteration()
  %%args = call i64 @scute_tuple_new(i64 1)
  call void @scute_tuple_init(i64 %%args, i64 0, i64 %%result)
  %%exc = call i64 @scute_exception_new(i64 %%class, i64 %%args, i64 3)
  call void @scute_exception_chain(i64 %%exc)
  call void @scute_frame_capture(i64 %%exc)
  store i64 %%exc, ptr @.scute_pending_exception
  ret i64 3
}

; scute_coroutine_send_method builds the narrow coroutine send method value: a
; function object whose code is scute_coro_send_bind, bound to the coroutine
; with the ordinary bound-method layout.
define internal i64 @scute_coroutine_send_method(i64 %%coro) {
entry:
  %%code = ptrtoint ptr @scute_coro_send_bind to i64
  %%fn = call i64 @scute_function_new(i64 %%code, i64 1, i64 1, i64 0, i64 1)
  %%bound = call i64 @scute_bound_method_new(i64 %%fn, i64 %%coro)
  ret i64 %%bound
}

; scute_await_value drives the awaitable operand of AWAIT. Coroutine objects
; run to completion synchronously; everything else is an explicit TypeError.
; An instance with a custom __await__ needs yield delegation (P7.21) to carry
; suspension values, so it is rejected instead of being driven incorrectly.
define internal i64 @scute_await_value(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%plain
check:
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%iscoro = icmp eq i64 %%kind, %d
  br i1 %%iscoro, label %%coro, label %%checkasend
checkasend:
  %%isasend = icmp eq i64 %%kind, %d
  br i1 %%isasend, label %%asend, label %%checkaclose
checkaclose:
  %%isaclose = icmp eq i64 %%kind, %d
  br i1 %%isaclose, label %%aclose, label %%checkathrow
checkathrow:
  %%isathrow = icmp eq i64 %%kind, %d
  br i1 %%isathrow, label %%athrow, label %%checkinstance
checkinstance:
  %%isinst = icmp eq i64 %%kind, %d
  br i1 %%isinst, label %%custom, label %%plain
coro:
  %%result = call i64 @scute_coro_start(i64 %%value)
  ret i64 %%result
asend:
  %%anextresult = call i64 @scute_async_anext_start(i64 %%value)
  ret i64 %%anextresult
aclose:
  %%aclosevalue = call i64 @scute_async_iter_aclose(i64 %%value)
  ret i64 %%aclosevalue
athrow:
  %%athrowvalue = call i64 @scute_async_iter_athrow(i64 %%value)
  ret i64 %%athrowvalue
custom:
  call void @scute_raise(ptr %s)
  ret i64 3
plain:
  call void @scute_raise(ptr %s)
  ret i64 3
}
`, generatorHeaderWords, containerKindCoroutine, generatorStateWord,
		generatorFrameWord, generatorCodeWord,
		containerKindCoroutine, generatorStateWord, coroutineFresh,
		e.str("RuntimeError: coroutine is being awaited already"),
		e.str("RuntimeError: cannot reuse already awaited coroutine"),
		coroutineRunning, generatorCodeWord, coroutineDone,
		e.str("TypeError: coroutine object expected"),
		e.str("TypeError: send() takes exactly one argument"),
		e.str("TypeError: send() takes no keyword arguments"),
		e.str("RuntimeError: can't send non-None value to a just-started coroutine"),
		containerKindCoroutine, containerKindAsyncAnExt, containerKindAsyncAClose,
		containerKindAsyncAThrow, containerKindInstance,
		e.str("TypeError: awaiting a custom __await__ object is not supported yet (P7.23)"),
		e.str("TypeError: object can't be used in 'await' expression"))
}
