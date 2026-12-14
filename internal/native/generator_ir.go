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
//	[kind = 19][resume state][frame pointer][resume function pointer]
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
// The final return value is not preserved yet: StopIteration.value belongs to
// P7.21. A `return` simply ends the generator and the iteration protocol
// reports done.

const (
	generatorHeaderWords = 4
	generatorStateWord   = 1
	generatorFrameWord   = 2
	generatorCodeWord    = 3
)

// generatorFrame records the per-function frame layout and, while the resume
// body is being emitted, the registers that address it.
type generatorFrame struct {
	values   map[int]int
	frameReg string
	statePtr string
}

// generatorResume is one resumable point, identified by the continuation label
// after a YIELD and the state value that selects it.
type generatorResume struct {
	state int
	label string
}

type generatorKey struct {
	block   int
	ordinal int
}

// generatorFunction emits the creation and resume entry points for one
// generator unit.
func (e *emitter) generatorFunction(index int, fn *ir.Function) error {
	if fn.IsAsync || fn.IsAsyncGenerator || fn.IsCoroutine {
		return fmt.Errorf("native: async generators and coroutines are not supported yet")
	}
	if fn.Kind == ir.ComprehensionUnit {
		return fmt.Errorf("native: generator expressions are not supported yet (P7.22)")
	}
	if err := e.checkGeneratorOps(fn); err != nil {
		return err
	}
	frame := generatorFrameLayout(fn)
	if err := e.emitGeneratorCreate(index, fn, frame); err != nil {
		return err
	}
	return e.emitGeneratorResume(index, fn, frame)
}

// checkGeneratorOps rejects suspension forms that belong to later milestones
// before they reach the generic unsupported-op path.
func (e *emitter) checkGeneratorOps(fn *ir.Function) error {
	for _, block := range fn.Blocks {
		for _, instr := range block.Instructions {
			switch instr.Op {
			case ir.OpYieldFrom:
				return fmt.Errorf("native: yield from is not supported yet (P7.21)")
			case ir.OpAwait:
				return fmt.Errorf("native: await in a generator is not supported yet (P7.23)")
			case ir.OpRaise, ir.OpReraise, ir.OpCatch, ir.OpMatchException:
				return fmt.Errorf("native: exceptions in generators are not supported yet (P7.21)")
			}
		}
	}
	return nil
}

// generatorFrameLayout assigns a frame word to every SSA value defined in the
// unit. Spilling all values instead of a liveness-selected subset keeps the
// resume paths simple and correct; the optimizer can shrink the frame later.
func generatorFrameLayout(fn *ir.Function) *generatorFrame {
	frame := &generatorFrame{values: make(map[int]int)}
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
		}
	}
	return frame
}

// beginPlainFunction clears the generator spill state for ordinary units.
func (e *emitter) beginPlainFunction() {
	e.genFrame = nil
	e.genSpill = false
	e.appendCells = make(map[int]string)
	// The frame record is per emitted function; function() pushes a new one
	// before the entry block.
	e.frameReg = ""
	e.frameLines = nil
}

func (e *emitter) emitGeneratorCreate(index int, fn *ir.Function, frame *generatorFrame) error {
	e.beginPlainFunction()
	size := len(fn.Slots) + len(frame.values)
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
	e.line("  %s = ptrtoint ptr @scute_gen_%d to i64", code, index)
	generator := e.temp()
	e.line("  %s = call i64 @scute_generator_new(i64 %s, ptr %s)", generator, code, framePtr)
	e.line("  ret i64 %s", generator)
	e.line("}")
	e.line("")
	return nil
}

func (e *emitter) emitGeneratorResume(index int, fn *ir.Function, frame *generatorFrame) error {
	e.genFrame = frame
	e.genSpill = true
	e.appendCells = make(map[int]string)
	// Generator bodies stay off the frame stack until P7.21 gives them
	// exception propagation across suspensions.
	e.frameReg = ""
	e.frameLines = nil
	resumes, byKey := generatorResumes(fn)

	e.line("define internal { i64, i64 } @scute_gen_%d(i64 %%gen) {", index)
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
	p0 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } undef, i64 %d, 0", p0, tagNone)
	p1 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } %s, i64 1, 1", p1, p0)
	e.line("  ret { i64, i64 } %s", p1)
	for _, block := range fn.Blocks {
		if err := e.generatorBlock(fn, block, byKey); err != nil {
			return err
		}
	}
	e.line("}")
	e.line("")
	return nil
}

// generatorResumes numbers every YIELD continuation in program order. State 0
// is the function entry, so resume states start at one.
func generatorResumes(fn *ir.Function) ([]generatorResume, map[generatorKey]generatorResume) {
	var list []generatorResume
	byKey := make(map[generatorKey]generatorResume)
	state := 1
	for _, block := range fn.Blocks {
		ordinal := 0
		for _, instr := range block.Instructions {
			if instr.Op != ir.OpYield {
				continue
			}
			resume := generatorResume{state: state, label: fmt.Sprintf("genr%d", state)}
			list = append(list, resume)
			byKey[generatorKey{block: block.ID, ordinal: ordinal}] = resume
			ordinal++
			state++
		}
	}
	return list, byKey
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

// generatorBlock emits one IR block, splitting it at each YIELD into a
// suspension return and a labelled continuation.
func (e *emitter) generatorBlock(fn *ir.Function, block *ir.Block, resumes map[generatorKey]generatorResume) error {
	e.line("b%d:", block.ID)
	ordinal := 0
	for _, instr := range block.Instructions {
		switch instr.Op {
		case ir.OpYield:
			resume, ok := resumes[generatorKey{block: block.ID, ordinal: ordinal}]
			if !ok {
				return fmt.Errorf("native: yield in b%d has no resume state", block.ID)
			}
			ordinal++
			if err := e.emitGeneratorYield(instr, resume.state); err != nil {
				return err
			}
			e.line("%s:", resume.label)
			if err := e.storeGeneratorNone(instr.Results, 0); err != nil {
				return err
			}
		case ir.OpReturn:
			return e.emitGeneratorReturn()
		default:
			if err := e.instruction(fn, block, instr); err != nil {
				return err
			}
			if checksPending(instr) {
				e.generatorPendingCheck()
			}
		}
	}
	return nil
}

// generatorPendingCheck stops a generator body when a converted helper raised.
// Generator exception propagation (yield from suspension frames, next() raising
// at the caller) is P7.21, so the bootstrap reports the exception immediately
// instead of leaving the pending flag set across resumes. This is the only
// place the channel is deliberately not wired to a handler.
func (e *emitter) generatorPendingCheck() {
	pending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
	set := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", set, pending)
	raised := e.label("gen_raise")
	cont := e.label("gen_ok")
	e.line("  br i1 %s, label %%%s, label %%%s", set, raised, cont)
	e.line("%s:", raised)
	e.emitUncaughtReport(pending)
	e.line("%s:", cont)
}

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
	p0 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } undef, i64 %s, 0", p0, value)
	p1 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } %s, i64 0, 1", p1, p0)
	e.line("  ret { i64, i64 } %s", p1)
	return nil
}

func (e *emitter) emitGeneratorReturn() error {
	if e.genFrame == nil || e.genFrame.statePtr == "" {
		return fmt.Errorf("native: return outside a generator frame")
	}
	e.line("  store i64 -1, ptr %s", e.genFrame.statePtr)
	p0 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } undef, i64 %d, 0", p0, tagNone)
	p1 := e.temp()
	e.line("  %s = insertvalue { i64, i64 } %s, i64 1, 1", p1, p0)
	e.line("  ret { i64, i64 } %s", p1)
	return nil
}

// storeGeneratorNone records the value sent by a plain next() into a resumed
// YIELD result. send() is P7.21, so the resumed expression is always None.
func (e *emitter) storeGeneratorNone(results []*ir.Value, index int) error {
	if index >= len(results) || results[index] == nil {
		return nil
	}
	if e.genFrame == nil {
		return nil
	}
	offset, ok := e.genFrame.values[results[index].ID]
	if !ok {
		return nil
	}
	target := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %d", target, e.genFrame.frameReg, offset)
	e.line("  store i64 %d, ptr %s", tagNone, target)
	return nil
}

// emitGeneratorSupport emits the generator object constructor and the next()
// helper shared by every generator.
func (e *emitter) emitGeneratorSupport(m containerMessages) {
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
  call void @scute_rt_error(ptr %s)
  unreachable
propagate:
  ret i64 3
}
`, generatorHeaderWords, containerKindGenerator, generatorStateWord,
		generatorFrameWord, generatorCodeWord, m.stopIteration)
}
