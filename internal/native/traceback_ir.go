package native

import (
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

// Native frame metadata and uncaught tracebacks (P7.16).
//
// Every generated Python function and the module entry push one frame record
// on a process-global stack at entry and pop it on return or on the unwind
// edge. A frame record holds three pieces of metadata:
//
//	[previous top][function name][file name][current line]
//
// The name is the IR unit's short name, which is CPython's co_name: `<module>`
// for a module body, the class name for a class body, `<lambda>`/`<listcomp>`
// for synthetic units and the bare function name for functions and methods.
// The file is the module's display name recorded in IR.ModuleInfo. The line is
// updated before every instruction whose helper can raise, so a caller frame
// records the call site and a callee frame records the failing instruction.
//
// The stack is a linked list of heap records. Popped records go to a free list
// and are reused, so the steady-state cost is bounded by the deepest call
// chain instead of growing with call count. The allocator never frees, and
// frame reuse is exactly why a raised exception copies the stack: recording
// live records would let a later call overwrite an exception's traceback.
//
// scute_raise and explicit raise call scute_frame_capture, which copies the
// frame chain into a tuple of private [name][file][line] records on the
// exception (word 5). scute_uncaught_report renders those records as CPython's
// frames:
//
//	  File "file", line N, in name
//
// Source-line echoes, precise column markers and traceback objects are not
// emitted: the artifact carries no source text, and `__traceback__` needs
// frame/code objects (P7.16 scope is the uncaught text). A generator resume
// pushes its frame for the duration of the resume, so exceptions raised inside
// generators report the generator frame alongside its callers.
//
// There is no Python frame object; frames exist only for reporting. Frames do
// not survive a caught-and-re-raised exception incorrectly: explicit `raise`
// recaptures and RERAISE keeps the recorded copy, which is immutable.

// moduleOf returns the module metadata owning fn, walking parent units until a
// module body is reached. It returns nil for synthetic programs that carry no
// module table, as the emitter's unit tests construct.
func (e *emitter) moduleOf(fn *ir.Function) *ir.ModuleInfo {
	for fn != nil {
		if index, ok := e.moduleIndex[fn]; ok {
			if index >= 0 && index < len(e.program.Modules) {
				return &e.program.Modules[index]
			}
			return nil
		}
		fn = fn.Parent
	}
	return nil
}

// beginFrame emits the frame-stack push for the current plain function and
// remembers its record and source line table. The record is defined before the
// entry block, so it dominates every block that updates the current line.
func (e *emitter) beginFrame(fn *ir.Function) {
	name := fn.Name
	if name == "" {
		name = "<module>"
	}
	file := ""
	line := 1
	if info := e.moduleOf(fn); info != nil {
		file = info.File
		e.frameLines = info.LineStarts
		line = info.LineFor(fn.Span.Start)
	} else {
		e.frameLines = nil
	}
	frame := e.temp()
	e.line("  %s = call ptr @scute_frame_push(i64 %s, i64 %s, i64 %d)",
		frame, e.taggedString(name), e.taggedString(file), line)
	e.frameReg = frame
}

// endFrame emits a frame-stack pop. It does not clear the emitter's record
// register: the remaining blocks of the same function still need it until the
// function body is fully emitted.
func (e *emitter) endFrame() {
	if e.frameReg == "" {
		return
	}
	e.line("  call void @scute_frame_pop()")
}

// setFrameLine updates the current frame's recorded line to the line of instr's
// source range.
func (e *emitter) setFrameLine(instr *ir.Instruction) {
	if e.frameReg == "" {
		return
	}
	line := 1
	if len(e.frameLines) > 0 {
		line = lineForOffset(e.frameLines, instr.Span.Start)
	}
	target := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 3", target, e.frameReg)
	e.line("  store i64 %d, ptr %s", line, target)
}

// lineForOffset maps a byte offset to a one-based line using an ascending line
// start table. Offsets before the first line report line 1.
func lineForOffset(starts []int, offset int) int {
	low, high := 0, len(starts)
	for low < high {
		mid := (low + high) / 2
		if starts[mid] <= offset {
			low = mid + 1
		} else {
			high = mid
		}
	}
	if low == 0 {
		return 1
	}
	return low
}

// tracebackLineUpdate reports whether instr must refresh the current frame line
// before it runs. It covers exactly the instructions that can raise through the
// cooperative channel plus explicit raise and bare re-raise, whose snapshots
// must name the failing statement. Non-raising instructions cannot start an
// unwind, so they leave the line alone.
func tracebackLineUpdate(instr *ir.Instruction) bool {
	if instr == nil {
		return false
	}
	switch instr.Op {
	case ir.OpRaise, ir.OpReraise:
		return true
	}
	return checksPending(instr)
}

// emitTracebackSupport emits the frame stack and the traceback renderer. All of
// it is target-independent LLVM IR; the assembly runtimes only write the final
// report, so every target sees identical traceback text.
func (e *emitter) emitTracebackSupport() {
	e.line("@.scute_frame_top = internal global i64 0, align 8")
	e.line("@.scute_frame_free = internal global i64 0, align 8")
	e.line("")

	text := `; scute_frame_push links a fresh or recycled frame record below the current
; top and makes it current. Records are four words: previous top, function
; name, file name and current line.
define internal ptr @scute_frame_push(i64 %name, i64 %file, i64 %line) {
entry:
  %free = load i64, ptr @.scute_frame_free
  %hasfree = icmp ne i64 %free, 0
  br i1 %hasfree, label %reuse, label %alloc
reuse:
  %reused = inttoptr i64 %free to ptr
  %nextfree = load i64, ptr %reused
  store i64 %nextfree, ptr @.scute_frame_free
  br label %fill
alloc:
  %fresh = call ptr @scute_alloc_words(i64 4)
  br label %fill
fill:
  %ptr = phi ptr [ %reused, %reuse ], [ %fresh, %alloc ]
  %prev = load i64, ptr @.scute_frame_top
  store i64 %prev, ptr %ptr
  %namep = getelementptr i64, ptr %ptr, i64 1
  store i64 %name, ptr %namep
  %filep = getelementptr i64, ptr %ptr, i64 2
  store i64 %file, ptr %filep
  %linep = getelementptr i64, ptr %ptr, i64 3
  store i64 %line, ptr %linep
  %addr = ptrtoint ptr %ptr to i64
  store i64 %addr, ptr @.scute_frame_top
  ret ptr %ptr
}

; scute_frame_pop unlinks the top frame and returns it to the free list. Word
; zero is reused as the free-list link once the previous top has been loaded.
define internal void @scute_frame_pop() {
entry:
  %top = load i64, ptr @.scute_frame_top
  %empty = icmp eq i64 %top, 0
  br i1 %empty, label %done, label %pop
pop:
  %ptr = inttoptr i64 %top to ptr
  %prev = load i64, ptr %ptr
  store i64 %prev, ptr @.scute_frame_top
  %free = load i64, ptr @.scute_frame_free
  store i64 %free, ptr %ptr
  %addr = ptrtoint ptr %ptr to i64
  store i64 %addr, ptr @.scute_frame_free
  br label %done
done:
  ret void
}

; scute_frame_capture copies the current frame stack into exc's traceback slot.
; The tuple is ordered oldest first, like CPython's traceback chain, and every
; element points to a private three-word copy: live frame records are recycled,
; so the snapshot must not alias them.
define internal void @scute_frame_capture(i64 %exc) {
entry:
  %top = load i64, ptr @.scute_frame_top
  br label %count
count:
  %cur = phi i64 [ %top, %entry ], [ %prev, %countbody ]
  %n = phi i64 [ 0, %entry ], [ %inc, %countbody ]
  %done = icmp eq i64 %cur, 0
  br i1 %done, label %build, label %countbody
countbody:
  %live = inttoptr i64 %cur to ptr
  %prev = load i64, ptr %live
  %inc = add i64 %n, 1
  br label %count
build:
  %nonecount = icmp eq i64 %n, 0
  br i1 %nonecount, label %empty, label %fill
empty:
  %emptyaddr = and i64 %exc, -8
  %emptyptr = inttoptr i64 %emptyaddr to ptr
  %emptytbp = getelementptr i64, ptr %emptyptr, i64 5
  store i64 3, ptr %emptytbp
  ret void
fill:
  %tuple = call i64 @scute_tuple_new(i64 %n)
  %oldest = sub i64 %n, 1
  br label %loop
loop:
  %cur2 = phi i64 [ %top, %fill ], [ %prev2, %loop ]
  %idx = phi i64 [ %oldest, %fill ], [ %dec, %loop ]
  %live2 = inttoptr i64 %cur2 to ptr
  %copy = call ptr @scute_alloc_words(i64 3)
  %namep = getelementptr i64, ptr %live2, i64 1
  %name = load i64, ptr %namep
  store i64 %name, ptr %copy
  %filep = getelementptr i64, ptr %live2, i64 2
  %file = load i64, ptr %filep
  %filecopy = getelementptr i64, ptr %copy, i64 1
  store i64 %file, ptr %filecopy
  %linep = getelementptr i64, ptr %live2, i64 3
  %line = load i64, ptr %linep
  %linecopy = getelementptr i64, ptr %copy, i64 2
  store i64 %line, ptr %linecopy
  %copyaddr = ptrtoint ptr %copy to i64
  call void @scute_tuple_init(i64 %tuple, i64 %idx, i64 %copyaddr)
  %prev2 = load i64, ptr %live2
  %dec = sub i64 %idx, 1
  %atroot = icmp eq i64 %prev2, 0
  br i1 %atroot, label %store, label %loop
store:
  %saddr = and i64 %exc, -8
  %sptr = inttoptr i64 %saddr to ptr
  %tbp = getelementptr i64, ptr %sptr, i64 5
  store i64 %tuple, ptr %tbp
  ret void
}

; scute_traceback_frame_value renders one copied frame as
;   File "file", line N, in name
; followed by a newline. The line number is rendered through the shared repr
; buffer so there is no separate integer formatter.
define internal i64 @scute_traceback_frame_value(ptr %frame) {
entry:
  %name = load i64, ptr %frame
  %filep = getelementptr i64, ptr %frame, i64 1
  %file = load i64, ptr %filep
  %linep = getelementptr i64, ptr %frame, i64 2
  %line = load i64, ptr %linep
  %taggedline = shl i64 %line, 3
  %linenum = or i64 %taggedline, 1
  %end = call i64 @scute_repr_into(i64 %linenum, i64 0, ptr @.scute_repr_buf, i64 0, i64 0)
  %linetext = call i64 @scute_str_copy(ptr @.scute_repr_buf, i64 %end)
  %prefixp = ptrtoint ptr @@FILEPREFIX@@ to i64
  %prefix = or i64 %prefixp, 4
  %p1 = call i64 @scute_str_concat(i64 %prefix, i64 %file)
  %midp = ptrtoint ptr @@LINEMID@@ to i64
  %mid = or i64 %midp, 4
  %p2 = call i64 @scute_str_concat(i64 %p1, i64 %mid)
  %p3 = call i64 @scute_str_concat(i64 %p2, i64 %linetext)
  %inp = ptrtoint ptr @@INNAME@@ to i64
  %in = or i64 %inp, 4
  %p4 = call i64 @scute_str_concat(i64 %p3, i64 %in)
  %p5 = call i64 @scute_str_concat(i64 %p4, i64 %name)
  %nlp = ptrtoint ptr @@NEWLINE@@ to i64
  %nl = or i64 %nlp, 4
  %p6 = call i64 @scute_str_concat(i64 %p5, i64 %nl)
  ret i64 %p6
}

; scute_traceback_frames concatenates the exception's recorded frame lines,
; oldest first, or returns the empty string when it carries no traceback.
define internal i64 @scute_traceback_frames(i64 %exc) {
entry:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %tbp = getelementptr i64, ptr %ptr, i64 5
  %tb = load i64, ptr %tbp
  %none = icmp eq i64 %tb, 3
  %emptyptr = ptrtoint ptr @@EMPTY@@ to i64
  %empty = or i64 %emptyptr, 4
  br i1 %none, label %notraceback, label %walk
notraceback:
  ret i64 %empty
walk:
  %taddr = and i64 %tb, -8
  %tptr = inttoptr i64 %taddr to ptr
  %len = load i64, ptr %tptr
  br label %loop
loop:
  %i = phi i64 [ 0, %walk ], [ %next, %body ]
  %acc = phi i64 [ %empty, %walk ], [ %acc2, %body ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %finish, label %body
body:
  %off = add i64 %i, 1
  %ep = getelementptr i64, ptr %tptr, i64 %off
  %framerec = load i64, ptr %ep
  %frameptr = inttoptr i64 %framerec to ptr
  %piece = call i64 @scute_traceback_frame_value(ptr %frameptr)
  %acc2 = call i64 @scute_str_concat(i64 %acc, i64 %piece)
  %next = add i64 %i, 1
  br label %loop
finish:
  ret i64 %acc
}

`
	replacer := strings.NewReplacer(
		"@@FILEPREFIX@@", e.str("  File \""),
		"@@LINEMID@@", e.str("\", line "),
		"@@INNAME@@", e.str(", in "),
		"@@NEWLINE@@", e.str("\n"),
		"@@EMPTY@@", e.str(""),
	)
	e.out.WriteString(replacer.Replace(text))
}
