package native

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

// Generator state machine emitted as target-independent LLVM IR.
//
// A generator function produces two generated entry points:
//
//	@scute_fn_N(i32, ptr, i64)          creates a suspended generator object
//	@scute_gen_N(i64) -> {i64, i64}     resumes it until the next yield/return
//
// The generator object is a boxed object (tag 0, kind 19):
//
//	[kind = 19][resume state][frame pointer][resume code pointer]
//	[sent value][return value][running flag]
//
// The frame is a heap array owning every slot and every SSA temporary of the
// original unit, so a suspended generator keeps its locals, cells and live
// values across calls. Slots occupy the first words at their slot index; values
// follow in definition order. Resuming jumps directly to the continuation label
// after the instruction that yielded, which is the explicit state machine the
// IR already implies: no LLVM coroutine intrinsics are involved.
//
// The body is lazy. Creation only allocates the frame, initialises cells and
// binds parameters (including defaults resolved by the caller), so code before
// the first yield runs only on the first resume. Exhaustion stores -1 in the
// state word, so later resumes keep reporting done instead of restarting the
// body. A generator is therefore single-pass and is its own iterator.
//
// State 0 means "created, not started"; a positive state selects the labelled
// continuation after a yield; -1 means exhausted. The sent-value word carries
// the operand of send()/the value next() sends (None for next). A pending
// exception in the cooperative channel is the injected throw()/close()
// exception: every resume continuation checks it before using the sent value,
// so the exception is raised at the suspended yield expression exactly as
// CPython does. The running flag makes a nested send/throw/close report
// "generator already executing" instead of corrupting the frame.
//
// A return inside the body stores StopIteration.value in the return word and
// marks the state exhausted. The iteration protocol reports done; next(),
// send() and throw() turn that into StopIteration(value), while a `for` loop
// simply stops. YIELD_FROM is emitted as an explicit delegation loop in
// generatorBlock: it forwards sent values to the delegate, forwards injected
// exceptions, closes the delegate on GeneratorExit, and propagates the
// delegate's StopIteration.value as the expression result.

const (
	generatorHeaderWords = 7
	generatorKindWord    = 0
	generatorStateWord   = 1
	generatorFrameWord   = 2
	generatorCodeWord    = 3
	generatorInputWord   = 4
	generatorReturnWord  = 5
	generatorRunningWord = 6
)

// generatorFrame records the per-function frame layout and, while the resume
// body is being emitted, the registers that address it.
type generatorFrame struct {
	values     map[int]int
	yield      map[*ir.Instruction]generatorYieldFrom
	words      int
	frameReg   string
	statePtr   string
	inputPtr   string
	returnPtr  string
	runningPtr string
}

// generatorYieldFrom is the frame storage reserved for one YIELD_FROM
// delegation. The words hold the delegate, the value to forward on the next
// step, and the pair returned by the most recent next()/send() step.
type generatorYieldFrom struct {
	delegate  int
	sent      int
	pairValue int
	pairDone  int
}

// generatorResume is one resumable point, identified by the continuation label
// after a YIELD/YIELD_FROM and the state value that selects it.
type generatorResume struct {
	state int
	label string
}

type generatorKey struct {
	block   int
	ordinal int
}

// generatorShape selects the suspended-function flavour sharing the resume
// state machine: a synchronous generator (kind 19) or an async generator
// (kind 30). The state machine itself is identical; the differences are the
// object constructor, the resume symbol, whether AWAIT is legal in the body,
// and how a pending exception leaves a resume.
type generatorShape struct {
	resumeSymbol string
	allowAwait   bool
	async        bool
}

// generatorFunction emits the creation and resume entry points for one
// generator unit.
func (e *emitter) generatorFunction(index int, fn *ir.Function) error {
	if fn.IsAsync || fn.IsAsyncGenerator || fn.IsCoroutine {
		return fmt.Errorf("native: async generators and coroutines are not supported yet")
	}
	return e.emitGeneratorUnit(index, fn, generatorShape{
		resumeSymbol: "scute_gen_%d",
	})
}

// asyncGeneratorFunction emits an async generator unit (P7.24). The body is the
// same lazy resume state machine as a synchronous generator, with two
// differences: AWAIT is legal (the supported slice drives the awaited value to
// completion synchronously) and a pending exception leaves the resume so the
// awaiting driver sees it instead of terminating the process.
func (e *emitter) asyncGeneratorFunction(index int, fn *ir.Function) error {
	if fn.Kind == ir.ComprehensionUnit {
		return fmt.Errorf("native: async generator expressions are not supported yet (P7.22)")
	}
	if !fn.IsAsyncGenerator {
		return fmt.Errorf("native: async generator unit is missing its flag")
	}
	return e.emitGeneratorUnit(index, fn, generatorShape{
		resumeSymbol: "scute_agen_%d",
		allowAwait:   true,
		async:        true,
	})
}

// emitGeneratorUnit emits both entry points for one suspended-function unit.
func (e *emitter) emitGeneratorUnit(index int, fn *ir.Function, shape generatorShape) error {
	if err := e.checkGeneratorOps(fn, shape.allowAwait, shape.async); err != nil {
		return err
	}
	frame := generatorFrameLayout(fn)
	if err := e.emitGeneratorCreate(index, fn, frame, shape); err != nil {
		return err
	}
	return e.emitGeneratorResume(index, fn, frame, shape)
}

// checkGeneratorOps rejects suspension forms that belong to later milestones
// before they reach the generic unsupported-op path. Synchronous generators
// gained yield-from delegation and exception handling in P7.21/P7.22; async
// generators still reject those forms because their suspension frames are not
// modelled yet.
func (e *emitter) checkGeneratorOps(fn *ir.Function, allowAwait, async bool) error {
	for _, block := range fn.Blocks {
		for _, instr := range block.Instructions {
			switch instr.Op {
			case ir.OpYieldFrom:
				if async {
					return fmt.Errorf("native: yield from is not supported in an async generator yet (P7.21)")
				}
			case ir.OpAwait:
				if !allowAwait {
					return fmt.Errorf("native: await in a generator is not supported yet (P7.23)")
				}
			case ir.OpRaise, ir.OpReraise, ir.OpCatch, ir.OpMatchException:
				if async {
					return fmt.Errorf("native: exceptions in generators are not supported yet (P7.21)")
				}
			}
		}
	}
	return nil
}

// generatorFrameLayout assigns a frame word to every SSA value defined in the
// unit and reserves the persistent state of every YIELD_FROM delegation.
// Spilling all values instead of a liveness-selected subset keeps the resume
// paths simple and correct; the optimizer can shrink the frame later.
func generatorFrameLayout(fn *ir.Function) *generatorFrame {
	frame := &generatorFrame{
		values: make(map[int]int),
		yield:  make(map[*ir.Instruction]generatorYieldFrom),
	}
	next := len(fn.Slots)
	for _, block := range fn.Blocks {
		for _, instr := range block.Instructions {
			for _, result := range instr.Results {
				if result == nil {
					continue
				}
				if _, ok := frame.values[result.ID]; ok {
					continue
				}
				frame.values[result.ID] = next
				next++
			}
			if instr.Op == ir.OpYieldFrom {
				frame.yield[instr] = generatorYieldFrom{
					delegate:  next,
					sent:      next + 1,
					pairValue: next + 2,
					pairDone:  next + 3,
				}
				next += 4
			}
		}
	}
	frame.words = next
	return frame
}

// beginPlainFunction clears the generator spill state for ordinary units.
func (e *emitter) beginPlainFunction() {
	e.genFrame = nil
	e.genSpill = false
	e.genAsync = false
	e.appendCells = make(map[int]string)
	// The frame record is per emitted function; function() pushes a new one
	// before the entry block.
	e.frameReg = ""
	e.frameLines = nil
}

func (e *emitter) emitGeneratorCreate(index int, fn *ir.Function, frame *generatorFrame, shape generatorShape) error {
	e.beginPlainFunction()
	size := frame.words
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
	e.line("  %s = ptrtoint ptr @"+shape.resumeSymbol+" to i64", code, index)
	resume := "scute_generator_new"
	if shape.async {
		resume = "scute_async_generator_new"
	}
	generator := e.temp()
	e.line("  %s = call i64 @%s(i64 %s, ptr %s)", generator, resume, code, framePtr)
	e.line("  ret i64 %s", generator)
	e.line("}")
	e.line("")
	return nil
}

func (e *emitter) emitGeneratorResume(index int, fn *ir.Function, frame *generatorFrame, shape generatorShape) error {
	e.genFrame = frame
	e.genSpill = true
	e.genAsync = shape.async
	e.appendCells = make(map[int]string)
	// Generator bodies now run on the cooperative channel: a converted helper
	// or an injected throw branches to the handler or to the resume return.
	e.unwind = "gen_done"
	e.frameReg = ""
	e.frameLines = nil
	resumes, byInstr := generatorResumes(fn)

	e.line("define internal { i64, i64 } @"+shape.resumeSymbol+"(i64 %%gen) {", index)
	e.line("entry:")
	objAddr := e.temp()
	e.line("  %s = and i64 %%gen, -8", objAddr)
	objPtr := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", objPtr, objAddr)
	statePtr := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %d", statePtr, objPtr, generatorStateWord)
	state := e.temp()
	e.line("  %s = load i64, ptr %s", state, statePtr)
	frameWordPtr := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %d", frameWordPtr, objPtr, generatorFrameWord)
	frameWord := e.temp()
	e.line("  %s = load i64, ptr %s", frameWord, frameWordPtr)
	frameReg := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", frameReg, frameWord)
	frame.frameReg = frameReg
	frame.statePtr = statePtr
	frame.inputPtr = e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %d", frame.inputPtr, objPtr, generatorInputWord)
	frame.returnPtr = e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %d", frame.returnPtr, objPtr, generatorReturnWord)
	frame.runningPtr = e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %d", frame.runningPtr, objPtr, generatorRunningWord)
	e.line("  store i64 1, ptr %s", frame.runningPtr)
	e.beginFrame(fn)

	for i, slot := range fn.Slots {
		switch slot.Kind {
		case ir.CellSlot, ir.FreeSlot:
			e.line("  %%cell%d = getelementptr i64, ptr %s, i64 %d", i, frameReg, i)
		default:
			e.line("  %%slot%d = getelementptr i64, ptr %s, i64 %d", i, frameReg, i)
		}
	}

	e.emitGeneratorDispatch(fn, state, resumes)
	e.line("gen_done:")
	e.line("  store i64 -1, ptr %s", frame.statePtr)
	e.line("  store i64 0, ptr %s", frame.runningPtr)
	returnValue := e.temp()
	e.line("  %s = load i64, ptr %s", returnValue, frame.returnPtr)
	// CPython reports StopIteration.value only on the first exhaustion; later
	// resumes raise StopIteration with no value. Clearing the word here, after
	// the value has been loaded for this resume, matches that.
	e.line("  store i64 %d, ptr %s", tagNone, frame.returnPtr)
	p0 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } undef, i64 %s, 0", p0, returnValue)
	p1 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } %s, i64 1, 1", p1, p0)
	e.endFrame()
	e.line("  ret { i64, i64 } %s", p1)
	for _, block := range fn.Blocks {
		if err := e.generatorBlock(fn, block, byInstr); err != nil {
			return err
		}
	}
	e.line("}")
	e.line("")
	return nil
}

// generatorResumes numbers every YIELD and YIELD_FROM continuation in program
// order. State 0 is the function entry, so resume states start at one.
func generatorResumes(fn *ir.Function) ([]generatorResume, map[*ir.Instruction]generatorResume) {
	var list []generatorResume
	byInstr := make(map[*ir.Instruction]generatorResume)
	state := 1
	for _, block := range fn.Blocks {
		for _, instr := range block.Instructions {
			if instr.Op != ir.OpYield && instr.Op != ir.OpYieldFrom {
				continue
			}
			resume := generatorResume{state: state, label: fmt.Sprintf("genr%d", state)}
			list = append(list, resume)
			byInstr[instr] = resume
			state++
		}
	}
	return list, byInstr
}

func (e *emitter) emitGeneratorDispatch(fn *ir.Function, state string, resumes []generatorResume) {
	var line strings.Builder
	fmt.Fprintf(&line, "  switch i64 %s, label %%gen_done [ i64 0, label %%b%d", state, fn.Entry.ID)
	for _, resume := range resumes {
		fmt.Fprintf(&line, " i64 %d, label %%%s", resume.state, resume.label)
	}
	line.WriteString(" ]")
	e.line("%s", line.String())
}

// generatorBlock emits one IR block, splitting it at each YIELD/YIELD_FROM into
// a suspension return and a labelled continuation.
func (e *emitter) generatorBlock(fn *ir.Function, block *ir.Block, resumes map[*ir.Instruction]generatorResume) error {
	e.line("b%d:", block.ID)
	for _, instr := range block.Instructions {
		if tracebackLineUpdate(instr) {
			e.setFrameLine(instr)
		}
		switch instr.Op {
		case ir.OpYield:
			resume, ok := resumes[instr]
			if !ok {
				return fmt.Errorf("native: yield in b%d has no resume state", block.ID)
			}
			if err := e.emitGeneratorYield(instr, resume.state); err != nil {
				return err
			}
			e.line("%s:", resume.label)
			e.emitGeneratorResumeValue(block, instr)
		case ir.OpYieldFrom:
			if err := e.emitGeneratorYieldFrom(block, instr, resumes[instr]); err != nil {
				return err
			}
		case ir.OpReturn:
			return e.emitGeneratorReturn(instr)
		default:
			if err := e.instruction(fn, block, instr); err != nil {
				return err
			}
			if checksPending(instr) {
				e.pendingCheck(block)
			}
		}
	}
	return nil
}

// generatorExitOnPending ends an async-generator resume with the pending
// exception still published and the generator marked exhausted. The awaiting
// __anext__ driver then propagates the original failure. It reports whether it
// emitted the exit, so synchronous generators keep their immediate report.
func (e *emitter) generatorExitOnPending() bool {
	if !e.genAsync || e.genFrame == nil || e.genFrame.statePtr == "" {
		return false
	}
	e.line("  store i64 -1, ptr %s", e.genFrame.statePtr)
	p0 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } undef, i64 %d, 0", p0, tagNone)
	p1 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } %s, i64 1, 1", p1, p0)
	e.line("  ret { i64, i64 } %s", p1)
	return true
}

// emitGeneratorYield stores the yielded value and suspends. The labelled
// continuation reloads the sent value or dispatches an injected exception.
func (e *emitter) emitGeneratorYield(instr *ir.Instruction, nextState int) error {
	if e.genFrame == nil || e.genFrame.statePtr == "" {
		return fmt.Errorf("native: yield outside a generator frame")
	}
	value := fmt.Sprintf("%d", tagNone)
	if len(instr.Args) > 0 && instr.Args[0] != nil {
		loaded, err := e.value(instr.Args[0])
		if err != nil {
			return err
		}
		value = loaded
	}
	e.line("  store i64 %d, ptr %s", nextState, e.genFrame.statePtr)
	e.line("  store i64 0, ptr %s", e.genFrame.runningPtr)
	p0 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } undef, i64 %s, 0", p0, value)
	p1 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } %s, i64 0, 1", p1, p0)
	e.endFrame()
	e.line("  ret { i64, i64 } %s", p1)
	return nil
}

// emitGeneratorResumeValue continues after a yield. A pending exception wins
// over the sent value and is raised at the yield expression, so a throw()
// resumes inside the block's try/finally region rather than after it.
func (e *emitter) emitGeneratorResumeValue(block *ir.Block, instr *ir.Instruction) {
	pending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
	set := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", set, pending)
	ready := e.label("gen_sent")
	e.line("  br i1 %s, label %%%s, label %%%s", set, e.pendingTarget(block), ready)
	e.line("%s:", ready)
	if len(instr.Results) == 0 || instr.Results[0] == nil || e.genFrame == nil {
		return
	}
	offset, ok := e.genFrame.values[instr.Results[0].ID]
	if !ok {
		return
	}
	input := e.temp()
	e.line("  %s = load i64, ptr %s", input, e.genFrame.inputPtr)
	target := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %d", target, e.genFrame.frameReg, offset)
	e.line("  store i64 %s, ptr %s", input, target)
}

func (e *emitter) emitGeneratorReturn(instr *ir.Instruction) error {
	if e.genFrame == nil || e.genFrame.statePtr == "" {
		return fmt.Errorf("native: return outside a generator frame")
	}
	value := fmt.Sprintf("%d", tagNone)
	if len(instr.Args) > 0 && instr.Args[0] != nil {
		loaded, err := e.value(instr.Args[0])
		if err != nil {
			return err
		}
		value = loaded
	}
	e.line("  store i64 %s, ptr %s", value, e.genFrame.returnPtr)
	e.line("  br label %%gen_done")
	return nil
}

// emitGeneratorYieldFrom lowers `yield from iterable` as an explicit delegation
// loop. CPython's algorithm is reproduced step by step: next()/send() into the
// delegate, propagate its yielded values, treat its StopIteration as the
// expression result, forward thrown exceptions with throw(), and close the
// delegate when GeneratorExit is injected.
func (e *emitter) emitGeneratorYieldFrom(block *ir.Block, instr *ir.Instruction, resume generatorResume) error {
	if e.genFrame == nil || len(instr.Args) != 1 || instr.Args[0] == nil {
		return fmt.Errorf("native: YIELD_FROM needs one operand inside a generator")
	}
	slots, ok := e.genFrame.yield[instr]
	if !ok {
		return fmt.Errorf("native: yield from has no frame storage")
	}
	id := resume.state
	delegate := fmt.Sprintf("yf%d", id)
	loop := delegate + "_loop"
	next := delegate + "_next"
	send := delegate + "_send"
	after := delegate + "_after"
	inject := delegate + "_inject"
	closePath := delegate + "_close"
	throwPath := delegate + "_throw"
	yieldPath := delegate + "_yield"
	finish := delegate + "_finish"
	propagate := delegate + "_propagate"
	cont := delegate + "_cont"

	arg, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	iter := e.temp()
	e.line("  %s = call i64 @scute_get_iter(i64 %s)", iter, arg)
	e.emitGeneratorPendingGuard(block, delegate+"_iter_ok")
	e.line("%s:", delegate+"_iter_ok")
	e.storeGeneratorFrameWord(slots.delegate, iter)
	e.storeGeneratorFrameWord(slots.sent, fmt.Sprintf("%d", tagNone))
	e.line("  br label %%%s", loop)

	// Resume after yielding a delegated value. A pending exception is the
	// caller's throw()/close() and is handled before reading the sent value.
	e.line("%s:", resume.label)
	pending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
	set := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", set, pending)
	e.line("  br i1 %s, label %%%s, label %%%s", set, inject, delegate+"_resume")
	e.line("%s:", delegate+"_resume")
	input := e.temp()
	e.line("  %s = load i64, ptr %s", input, e.genFrame.inputPtr)
	e.storeGeneratorFrameWord(slots.sent, input)
	e.line("  br label %%%s", loop)

	e.line("%s:", inject)
	exc := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", exc)
	e.line("  store i64 0, ptr @.scute_pending_exception")
	genExitClass := e.exceptionClassValue("GeneratorExit")
	isExit := e.temp()
	e.line("  %s = call i64 @scute_exception_matches(i64 %s, i64 %s)", isExit, exc, genExitClass)
	exitCond := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", exitCond, isExit)
	e.line("  br i1 %s, label %%%s, label %%%s", exitCond, closePath, throwPath)

	e.line("%s:", closePath)
	delegateValue := e.loadGeneratorFrameWord(slots.delegate)
	e.line("  call i64 @scute_delegate_close(i64 %s)", delegateValue)
	closePending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", closePending)
	closeSet := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", closeSet, closePending)
	e.line("  br i1 %s, label %%%s, label %%%s", closeSet, propagate, delegate+"_rethrow")
	e.line("%s:", delegate+"_rethrow")
	e.line("  store i64 %s, ptr @.scute_pending_exception", exc)
	e.line("  br label %%%s", propagate)

	e.line("%s:", throwPath)
	delegateValue = e.loadGeneratorFrameWord(slots.delegate)
	pairThrow := e.temp()
	e.line("  %s = call { i64, i64 } @scute_delegate_throw(i64 %s, i64 %s)", pairThrow, delegateValue, exc)
	throwValue := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 0", throwValue, pairThrow)
	throwDone := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 1", throwDone, pairThrow)
	e.storeGeneratorFrameWord(slots.pairValue, throwValue)
	e.storeGeneratorFrameWord(slots.pairDone, throwDone)
	e.emitGeneratorPendingGuard(block, delegate+"_thrown_ok")
	e.line("%s:", delegate+"_thrown_ok")
	e.line("  br label %%%s", after)

	e.line("%s:", loop)
	sent := e.loadGeneratorFrameWord(slots.sent)
	isNone := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", isNone, sent, tagNone)
	e.line("  br i1 %s, label %%%s, label %%%s", isNone, next, send)

	e.line("%s:", next)
	delegateValue = e.loadGeneratorFrameWord(slots.delegate)
	pairNext := e.temp()
	e.line("  %s = call { i64, i64 } @scute_iter_next(i64 %s)", pairNext, delegateValue)
	nextValue := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 0", nextValue, pairNext)
	nextDone := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 1", nextDone, pairNext)
	e.storeGeneratorFrameWord(slots.pairValue, nextValue)
	e.storeGeneratorFrameWord(slots.pairDone, nextDone)
	e.line("  br label %%%s", after)

	e.line("%s:", send)
	delegateValue = e.loadGeneratorFrameWord(slots.delegate)
	pairSend := e.temp()
	e.line("  %s = call { i64, i64 } @scute_delegate_send(i64 %s, i64 %s)", pairSend, delegateValue, sent)
	sendValue := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 0", sendValue, pairSend)
	sendDone := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 1", sendDone, pairSend)
	e.storeGeneratorFrameWord(slots.pairValue, sendValue)
	e.storeGeneratorFrameWord(slots.pairDone, sendDone)
	e.line("  br label %%%s", after)

	e.line("%s:", after)
	value := e.loadGeneratorFrameWord(slots.pairValue)
	done := e.loadGeneratorFrameWord(slots.pairDone)
	e.emitGeneratorPendingGuard(block, delegate+"_step_ok")
	e.line("%s:", delegate+"_step_ok")
	finished := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", finished, done)
	e.line("  br i1 %s, label %%%s, label %%%s", finished, finish, yieldPath)

	e.line("%s:", yieldPath)
	e.line("  store i64 %d, ptr %s", resume.state, e.genFrame.statePtr)
	e.line("  store i64 0, ptr %s", e.genFrame.runningPtr)
	p0 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } undef, i64 %s, 0", p0, value)
	p1 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } %s, i64 0, 1", p1, p0)
	e.endFrame()
	e.line("  ret { i64, i64 } %s", p1)

	e.line("%s:", finish)
	if len(instr.Results) > 0 && instr.Results[0] != nil {
		e.defineResult(instr.Results[0].ID, "i64 "+value)
	}
	e.line("  br label %%%s", cont)

	e.line("%s:", propagate)
	e.line("  br label %%%s", e.pendingTarget(block))
	e.line("%s:", cont)
	return nil
}

func (e *emitter) storeGeneratorFrameWord(offset int, value string) {
	target := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %d", target, e.genFrame.frameReg, offset)
	e.line("  store i64 %s, ptr %s", value, target)
}

func (e *emitter) loadGeneratorFrameWord(offset int) string {
	target := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %d", target, e.genFrame.frameReg, offset)
	value := e.temp()
	e.line("  %s = load i64, ptr %s", value, target)
	return value
}

func (e *emitter) emitGeneratorPendingGuard(block *ir.Block, ok string) {
	pending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
	set := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", set, pending)
	e.line("  br i1 %s, label %%%s, label %%%s", set, e.pendingTarget(block), ok)
}

// emitGeneratorSupport emits the generator object constructor and the next()
// helper shared by every generator.
func (e *emitter) emitGeneratorSupport() {
	fmt.Fprintf(&e.out, `define internal i64 @scute_generator_new(i64 %%code, ptr %%frame) {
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
  %%inputp = getelementptr i64, ptr %%ptr, i64 %d
  store i64 3, ptr %%inputp
  %%returnp = getelementptr i64, ptr %%ptr, i64 %d
  store i64 3, ptr %%returnp
  %%runningp = getelementptr i64, ptr %%ptr, i64 %d
  store i64 0, ptr %%runningp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

define internal i64 @scute_next_value(i64 %%iter, i64 %%default, i64 %%hasdefault) {
entry:
  %%pair = call { i64, i64 } @scute_iter_next(i64 %%iter)
  %%value = extractvalue { i64, i64 } %%pair, 0
  %%done = extractvalue { i64, i64 } %%pair, 1
  %%finished = icmp ne i64 %%done, 0
  br i1 %%finished, label %%exhausted, label %%ok
ok:
  ret i64 %%value
exhausted:
  %%has = icmp ne i64 %%hasdefault, 0
  br i1 %%has, label %%use_default, label %%raise
use_default:
  ret i64 %%default
raise:
  ; next() raises StopIteration only when the iterator itself ended. If the
  ; iterator helper already raised (a non-iterator or a dict/set size change),
  ; its pending exception must travel to the caller instead.
  %%next_pending = load i64, ptr @.scute_pending_exception
  %%next_raised = icmp ne i64 %%next_pending, 0
  br i1 %%next_raised, label %%propagate, label %%stop
stop:
  call void @scute_generator_stop(i64 %%value)
  ret i64 3
propagate:
  ret i64 3
}
`, generatorHeaderWords, containerKindGenerator, generatorStateWord,
		generatorFrameWord, generatorCodeWord, generatorInputWord,
		generatorReturnWord, generatorRunningWord)
}
