package native

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

// Exception values, exception classes and explicit raise (P7.12/P7.14/P7.16/P7.17).
//
// A built-in exception class is a real type object (kind 15) created lazily
// through one interned accessor per name, so `ValueError` is a stable class
// whose MRO is the built-in hierarchy followed by `object`. That is what lets
// `class MyError(Exception)` build a normal type through the P7.08 MRO core,
// and it is how except clauses, isinstance and issubclass share one matching
// rule: walk the exception instance's class MRO. BaseExceptionGroup and
// ExceptionGroup are part of that table; ExceptionGroup declares the second
// base Exception, so it matches `except Exception` while BaseExceptionGroup
// does not.
//
// An exception instance is a boxed object (tag 0) with logical kind 18 and
// eleven words:
//
//	[kind=18][role=1][class][args][cause][traceback][dict]
//	[context][suppress][notes][exceptions]
//
// `class` is the interned built-in class or the user-defined subclass type,
// `args` is the tuple of constructor arguments, `cause` is None or the explicit
// `raise ... from` exception, `traceback` is None until the value is raised
// (P7.16; scute_frame_capture replaces it with the tuple of frame records
// current at the raise site), and `dict` holds user attributes set by an
// __init__ override or later assignment. The role word stays 1 so older
// kind-based checks keep a single meaning.
//
// The P7.17 words are the implicit __context__ (0 when unset, CPython's NULL),
// the __suppress_context__ flag, the __notes__ list (None until add_note) and
// the normalized child tuple of an exception group (None for every other
// exception). Keeping one fixed layout lets the chaining, notes and group
// helpers run without a per-class branch; the group details live in
// exception_group_ir.go and the handled-exception stack in
// exception_state_ir.go.
//
// `raise` resolves its operand through scute_exception_resolve, which accepts
// an instance or an exception class (constructed with no arguments) and turns
// any other value into a TypeError with CPython's message. The resolved
// instance's explicit cause is stored only when a `from` clause is present, and
// any `from` clause sets __suppress_context__. Raising while another exception
// is handled records it in __context__ (exception_state_ir.go). The exception
// is then published on the cooperative channel: a protected block branches to
// its handler, otherwise the function returns to its unwind edge and main
// renders the uncaught report through scute_rt_uncaught. Raised exceptions
// never go through scute_rt_error; that entry stays the internal diagnostics
// path.
//
// Direct construction of a built-in exception class uses scute_exception_new,
// while scute_class_call routes every exception subclass through
// scute_exception_construct, which pre-fills args from the constructor
// arguments (as BaseException.__new__ does) and then runs the resolved
// __init__. BaseExceptionGroup takes a validating path in
// scute_exception_group_construct. BaseException installs the built-in
// __init__ and add_note binders in its class dictionary, so
// super().__init__(...), inherited construction, keyword rejection and notes
// all match CPython.

// builtinException describes one built-in exception class and its immediate
// base. The table is immutable and iterated in source order only.
type builtinException struct {
	name string
	base string
}

// builtinExceptions is the supported BaseException hierarchy in topological
// order: an entry's base always appears before it. Adding a name here is the
// only registration needed; the class accessor, the name lookup and the MRO
// come from this table.
//
// ExceptionGroup is the one class with a second base: CPython defines
// `class ExceptionGroup(BaseExceptionGroup, Exception)`, so an ExceptionGroup
// matches `except Exception` and a BaseExceptionGroup does not.
var builtinExceptions = [...]builtinException{
	{"BaseException", ""},
	{"Exception", "BaseException"},
	{"BaseExceptionGroup", "BaseException"},
	{"ExceptionGroup", "BaseExceptionGroup"},
	{"ArithmeticError", "Exception"},
	{"LookupError", "Exception"},
	{"ValueError", "Exception"},
	{"UnicodeError", "ValueError"},
	{"UnicodeEncodeError", "UnicodeError"},
	{"UnicodeDecodeError", "UnicodeError"},
	{"TypeError", "Exception"},
	{"KeyError", "LookupError"},
	{"IndexError", "LookupError"},
	{"AttributeError", "Exception"},
	{"NameError", "Exception"},
	{"UnboundLocalError", "NameError"},
	{"RuntimeError", "Exception"},
	{"ZeroDivisionError", "ArithmeticError"},
	{"OverflowError", "ArithmeticError"},
	{"MemoryError", "Exception"},
	{"AssertionError", "Exception"},
	{"NotImplementedError", "RuntimeError"},
	{"RecursionError", "RuntimeError"},
	{"StopIteration", "Exception"},
	{"GeneratorExit", "BaseException"},
	{"StopAsyncIteration", "Exception"},
	{"ImportError", "Exception"},
	{"ModuleNotFoundError", "ImportError"},
	{"OSError", "Exception"},
	{"FileNotFoundError", "OSError"},
	{"PermissionError", "OSError"},
	{"FileExistsError", "OSError"},
	{"IsADirectoryError", "OSError"},
	{"NotADirectoryError", "OSError"},
	{"EOFError", "Exception"},
	{"SystemExit", "BaseException"},
}

// exceptionExtraBases returns the bases a built-in exception class declares in
// addition to its primary base. Only ExceptionGroup needs one today.
func exceptionExtraBases(name string) []string {
	if name == "ExceptionGroup" {
		return []string{"Exception"}
	}
	return nil
}

// Exception instance layout. Words 0-6 are the P7.12/P7.14/P7.16 record; words
// 7-10 are P7.17 state. Keeping one fixed layout for every built-in and
// user-defined exception is what lets the attribute, chaining and group helpers
// run without a per-class branch.
const (
	exceptionWordContext    = 7
	exceptionWordSuppress   = 8
	exceptionWordNotes      = 9
	exceptionWordExceptions = 10
	exceptionWords          = 11
)

const (
	uncaughtReportHeader     = "Traceback (most recent call last):\n"
	uncaughtCauseSeparator   = "\n\nThe above exception was the direct cause of the following exception:\n\n"
	uncaughtContextSep       = "\n\nDuring handling of the above exception, another exception occurred:\n\n"
	raiseTypeMessage         = "exceptions must derive from BaseException"
	raiseCauseMessage        = "exception causes must derive from BaseException"
	noActiveExceptionMessage = "RuntimeError: No active exception to reraise"
	exceptionArgsName        = "args"
)

// exceptionClassAccessor returns the LLVM accessor that returns the interned
// type object for a built-in exception name.
func exceptionClassAccessor(name string) string {
	return "scute_exception_type_" + name
}

// nativeException reports whether name is a statically lowered built-in
// exception class.
func nativeException(name string) bool {
	for _, entry := range builtinExceptions {
		if entry.name == name {
			return true
		}
	}
	return false
}

// exceptionBase returns the immediate base of a built-in exception class.
func exceptionBase(name string) (string, bool) {
	for _, entry := range builtinExceptions {
		if entry.name == name {
			return entry.base, true
		}
	}
	return "", false
}

// exceptionClassValue emits a call to the interned accessor for a built-in
// exception class. Every load of the same name returns the same type object.
func (e *emitter) exceptionClassValue(name string) string {
	value := e.temp()
	e.line("  %s = call i64 @%s()", value, exceptionClassAccessor(name))
	return value
}

// exceptionConstruct lowers a direct built-in exception constructor call such
// as ValueError("msg"). Keyword arguments are rejected explicitly; CPython's
// BaseException constructor takes positional arguments only.
//
// The two group classes are constructed through scute_exception_construct
// because BaseExceptionGroup validates its arguments (message type, non-empty
// sequence of exceptions, BaseException nesting) and stores the normalized
// child tuple; building them with scute_exception_new would skip both.
func (e *emitter) exceptionConstruct(instr *ir.Instruction, name string) error {
	if err := e.checkPositional(name, instr); err != nil {
		return err
	}
	values := make([]string, 0, len(instr.Call))
	for _, arg := range instr.Call {
		value, err := e.value(arg.Value)
		if err != nil {
			return err
		}
		values = append(values, value)
	}
	class := e.exceptionClassValue(name)
	if name == "BaseExceptionGroup" || name == "ExceptionGroup" {
		args := "null"
		if len(values) > 0 {
			array := e.temp()
			e.line("  %s = alloca i64, i32 %d", array, len(values))
			for index, value := range values {
				slot := e.temp()
				e.line("  %s = getelementptr i64, ptr %s, i32 %d", slot, array, index)
				e.line("  store i64 %s, ptr %s", value, slot)
			}
			args = array
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_exception_construct(i64 %s, i32 %d, ptr %s, i64 0)",
			class, len(values), args))
		return nil
	}
	args := e.exceptionArgs(values)
	e.assign(instr, fmt.Sprintf("call i64 @scute_exception_new(i64 %s, i64 %s, i64 %d)",
		class, args, tagNone))
	return nil
}

// exceptionArgs materialises a runtime tuple from already-emitted values.
func (e *emitter) exceptionArgs(values []string) string {
	tuple := e.temp()
	e.line("  %s = call i64 @scute_tuple_new(i64 %d)", tuple, len(values))
	for index, value := range values {
		e.line("  call void @scute_tuple_init(i64 %s, i64 %d, i64 %s)", tuple, index, value)
	}
	return tuple
}

// raise lowers OpRaise: resolve/normalise the operand, store an explicit cause
// when present, and hand the exception to the cooperative channel. Inside a
// protected block the terminator branches to the innermost handler; otherwise
// it branches to the function's unwind edge so the caller (or main) reports it.
func (e *emitter) raise(block *ir.Block, instr *ir.Instruction) error {
	if len(instr.Args) < 1 || instr.Args[0] == nil {
		return fmt.Errorf("native: RAISE has no exception")
	}
	exc, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	targetSlot := e.temp()
	e.line("  %s = alloca i64", targetSlot)
	causeSlot := e.temp()
	e.line("  %s = alloca i64", causeSlot)

	typeClass := e.exceptionClassValue("TypeError")
	target := e.temp()
	e.line("  %s = call i64 @scute_exception_resolve(i64 %s, i64 %s, ptr %s)",
		target, exc, typeClass, e.str(raiseTypeMessage))
	e.line("  store i64 %s, ptr %s", target, targetSlot)
	e.line("  store i64 %d, ptr %s", tagNone, causeSlot)

	// Resolving a class operand runs its __init__ with no arguments, which can
	// itself raise. That pending exception wins, exactly as in CPython.
	pending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
	set := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", set, pending)
	resolved := e.label("raise_resolved")
	e.line("  br i1 %s, label %%%s, label %%%s", set, e.pendingTarget(block), resolved)
	e.line("%s:", resolved)

	if len(instr.Args) > 1 && instr.Args[1] != nil {
		cause, err := e.value(instr.Args[1])
		if err != nil {
			return err
		}
		resolvedCause := e.temp()
		e.line("  %s = call i64 @scute_exception_cause(i64 %s)", resolvedCause, cause)
		invalid := e.temp()
		e.line("  %s = icmp eq i64 %s, 0", invalid, resolvedCause)
		good := e.label("raise_cause")
		bad := e.label("raise_cause_type")
		merge := e.label("raise_ready")
		e.line("  br i1 %s, label %%%s, label %%%s", invalid, bad, good)
		e.line("%s:", bad)
		message := e.taggedString(raiseCauseMessage)
		args := e.exceptionArgs([]string{message})
		replacement := e.temp()
		e.line("  %s = call i64 @scute_exception_new(i64 %s, i64 %s, i64 %d)",
			replacement, typeClass, args, tagNone)
		e.line("  store i64 %s, ptr %s", replacement, targetSlot)
		e.line("  br label %%%s", merge)
		e.line("%s:", good)
		e.line("  store i64 %s, ptr %s", resolvedCause, causeSlot)
		e.line("  br label %%%s", merge)
		e.line("%s:", merge)
	}

	finalTarget := e.temp()
	e.line("  %s = load i64, ptr %s", finalTarget, targetSlot)
	// Only an explicit `raise ... from` touches __cause__; re-raising an
	// exception object preserves the cause it already carries. An explicit
	// clause -- including `from None` -- also suppresses context display, as
	// PyException_SetCause does.
	if len(instr.Args) > 1 && instr.Args[1] != nil {
		finalCause := e.temp()
		e.line("  %s = load i64, ptr %s", finalCause, causeSlot)
		e.line("  call void @scute_exception_set_cause(i64 %s, i64 %s)", finalTarget, finalCause)
		e.line("  call void @scute_exception_set_suppress(i64 %s, i64 1)", finalTarget)
	}
	if !instr.NoChain {
		e.line("  call void @scute_exception_chain(i64 %s)", finalTarget)
	}
	e.line("  call void @scute_frame_capture(i64 %s)", finalTarget)
	e.line("  store i64 %s, ptr @.scute_pending_exception", finalTarget)
	e.emitPropagate(block)
	return nil
}

// catch lowers OpCatch, the first instruction of an exception handler: it
// takes the pending exception, clears the flag and makes it the currently
// handled exception. The handled-exception stack keeps the previous value so
// POP_EXCEPT can restore it when the handler ends.
func (e *emitter) catch(instr *ir.Instruction) error {
	value := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", value)
	e.line("  store i64 0, ptr @.scute_pending_exception")
	e.line("  call void @scute_except_push(i64 %s)", value)
	e.assign(instr, "i64 "+value)
	return nil
}

// pushExcept lowers OpPushExcept: it makes the operand the currently handled
// exception without touching the pending slot. The except* lowering uses it so
// a clause body sees the matched subgroup, exactly as CHECK_EG_MATCH does.
func (e *emitter) pushExcept(instr *ir.Instruction) error {
	value, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	e.line("  call void @scute_except_push(i64 %s)", value)
	return nil
}

// popExcept lowers OpPopExcept: it restores the handled exception saved by the
// matching CATCH or PUSH_EXCEPT.
func (e *emitter) popExcept() {
	e.line("  call void @scute_except_pop()")
}

// matchException lowers the MATCH_EXCEPTION terminator. Matching walks the
// caught instance's class MRO, so `except LookupError` catches an IndexError
// and `except BaseException` catches a user subclass. Tuple targets are tested
// in order; a non-exception class operand sets the pending TypeError and
// propagates instead of silently failing to match.
func (e *emitter) matchException(block *ir.Block, instr *ir.Instruction) error {
	if len(instr.Args) != 2 || len(instr.Blocks) != 2 {
		return fmt.Errorf("native: MATCH_EXCEPTION needs an exception, a type and two blocks")
	}
	exc, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	typ, err := e.value(instr.Args[1])
	if err != nil {
		return err
	}
	matched := e.temp()
	e.line("  %s = call i64 @scute_exception_matches(i64 %s, i64 %s)", matched, exc, typ)
	pending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
	set := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", set, pending)
	decide := e.label("match_exception")
	e.line("  br i1 %s, label %%%s, label %%%s", set, e.pendingTarget(block), decide)
	e.line("%s:", decide)
	cond := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", cond, matched)
	e.line("  br i1 %s, label %%b%d, label %%b%d", cond, instr.Blocks[0].ID, instr.Blocks[1].ID)
	return nil
}

// reraise lowers the RERAISE terminator: it republishes the caught exception
// and unwinds without recapturing its traceback, so a bare re-raise reports the
// original raise frames. An optional operand names the exception the lowering
// selected (the innermost handler's caught value); otherwise the runtime's
// active-exception slot is used. A bare reraise with no active exception is a
// RuntimeError, matching CPython.
func (e *emitter) reraise(block *ir.Block, instr *ir.Instruction) error {
	var current string
	if len(instr.Args) > 0 && instr.Args[0] != nil {
		value, err := e.value(instr.Args[0])
		if err != nil {
			return err
		}
		current = value
	} else {
		current = e.temp()
		e.line("  %s = load i64, ptr @.scute_current_exception", current)
	}
	missing := e.temp()
	e.line("  %s = icmp eq i64 %s, 0", missing, current)
	have := e.label("reraise")
	none := e.label("reraise_none")
	e.line("  br i1 %s, label %%%s, label %%%s", missing, none, have)
	e.line("%s:", none)
	e.line("  call void @scute_raise(ptr %s)", e.str(noActiveExceptionMessage))
	e.emitPropagate(block)
	e.line("%s:", have)
	e.line("  store i64 %s, ptr @.scute_pending_exception", current)
	e.emitPropagate(block)
	return nil
}

// pendingTarget names the block a pending exception propagates to: the
// innermost handler protecting block, or the function unwind edge. The current
// block is skipped when it is that handler, which cannot happen for well-formed
// regions but would otherwise emit a self-loop.
func (e *emitter) pendingTarget(block *ir.Block) string {
	for i := len(block.ExceptionRegions) - 1; i >= 0; i-- {
		handler := block.ExceptionRegions[i].Handler
		if handler != nil && handler.ID != block.ID {
			return fmt.Sprintf("b%d", handler.ID)
		}
	}
	return e.unwind
}

// emitPropagate ends a raising terminator by branching to the innermost
// exception handler for block, or to the function unwind edge. main reports a
// pending exception that reaches the module boundary.
func (e *emitter) emitPropagate(block *ir.Block) {
	e.line("  br label %%%s", e.pendingTarget(block))
}

// emitExceptionSupport emits the interned built-in exception classes, the
// exception value constructors and the compiled rendering helpers. The assembly
// runtimes only provide scute_rt_uncaught (write the report to stderr and exit
// 1); everything above that lives in Go so targets cannot drift.
func (e *emitter) emitExceptionSupport(m containerMessages) {
	e.emitExceptionClassAccessors()
	e.emitExceptionNameLookup()
	e.emitExceptionConstruction(m)
	e.emitExceptionRendering()
}

// emitExceptionRendering emits str/repr rendering, the uncaught report and the
// attribute fallback used by exception instances.
func (e *emitter) emitExceptionRendering() {
	text := `; scute_exception_text_into renders str(args) at buf+pos: nothing for no
; arguments, the argument itself for one, and the tuple otherwise. A KeyError's
; single argument is rendered with repr, matching CPython.
define internal i64 @scute_exception_text_into(i64 %exc, ptr %buf, i64 %pos) {
entry:
  %isgroup = call i64 @scute_exception_is_group(i64 %exc)
  %isgroupb = icmp ne i64 %isgroup, 0
  br i1 %isgroupb, label %group, label %plain
group:
  %gpos = call i64 @scute_exception_group_text_into(i64 %exc, ptr %buf, i64 %pos)
  ret i64 %gpos
plain:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %argsp = getelementptr i64, ptr %ptr, i64 3
  %args = load i64, ptr %argsp
  %aaddr = and i64 %args, -8
  %aptr = inttoptr i64 %aaddr to ptr
  %len = load i64, ptr %aptr
  %zero = icmp eq i64 %len, 0
  br i1 %zero, label %empty, label %checkone
checkone:
  %one = icmp eq i64 %len, 1
  br i1 %one, label %single, label %many
single:
  %ep = getelementptr i64, ptr %aptr, i64 1
  %value = load i64, ptr %ep
  %ename = call i64 @scute_exception_class_name(i64 %exc)
  %keyp = ptrtoint ptr @@KEYNAME@@ to i64
  %keyname = or i64 %keyp, 4
  %iskey = call i64 @scute_equal_value(i64 %ename, i64 %keyname)
  %keyrepr = icmp ne i64 %iskey, 0
  %flag = select i1 %keyrepr, i64 1, i64 0
  %singlepos = call i64 @scute_repr_into(i64 %value, i64 %flag, ptr %buf, i64 %pos, i64 0)
  ret i64 %singlepos
many:
  %manypos = call i64 @scute_repr_into(i64 %args, i64 0, ptr %buf, i64 %pos, i64 0)
  ret i64 %manypos
empty:
  ret i64 %pos
}

; scute_exception_line_value renders "Name: message" (or just "Name" when the
; instance has no arguments) as a fresh tagged string.
define internal i64 @scute_exception_line_value(i64 %exc) {
entry:
  %name = call i64 @scute_exception_class_name(i64 %exc)
  %end = call i64 @scute_exception_text_into(i64 %exc, ptr @.scute_repr_buf, i64 0)
  %text = call i64 @scute_str_copy(ptr @.scute_repr_buf, i64 %end)
  %empty = icmp eq i64 %end, 0
  br i1 %empty, label %plain, label %withtext
plain:
  ret i64 %name
withtext:
  %sepp = ptrtoint ptr @@SEP@@ to i64
  %sep = or i64 %sepp, 4
  %prefix = call i64 @scute_str_concat(i64 %name, i64 %sep)
  %line = call i64 @scute_str_concat(i64 %prefix, i64 %text)
  ret i64 %line
}

; scute_traceback_chunk renders one exception's part of the report: the
; traceback header and frames when the exception carries a traceback, then its
; "Name: message" line and the __notes__ lines. An exception with no recorded
; frames (an explicitly constructed cause that was never raised) prints only
; its line, as CPython does.
define internal i64 @scute_traceback_chunk(i64 %exc, i64 %header) {
entry:
  %frames = call i64 @scute_traceback_frames(i64 %exc)
  %emptyptr = ptrtoint ptr @@EMPTY@@ to i64
  %empty = or i64 %emptyptr, 4
  %hasframes = icmp ne i64 %frames, %empty
  %line = call i64 @scute_exception_line_value(i64 %exc)
  %notes = call i64 @scute_exception_notes_text(i64 %exc)
  %withnotes = call i64 @scute_str_concat(i64 %line, i64 %notes)
  br i1 %hasframes, label %framed, label %plain
framed:
  %withheader = call i64 @scute_str_concat(i64 %header, i64 %frames)
  %full = call i64 @scute_str_concat(i64 %withheader, i64 %withnotes)
  ret i64 %full
plain:
  ret i64 %withnotes
}

; scute_exception_chain_report renders an exception and the chain that led to
; it. An explicit cause prints with CPython's "direct cause" sentence; otherwise
; an unsuppressed __context__ prints with the "during handling" sentence. The
; depth bound stops a context cycle from recursing forever.
define internal i64 @scute_exception_chain_report(i64 %exc, i64 %header, i64 %causesep, i64 %contextsep, i64 %depth) {
entry:
  %deep = icmp sge i64 %depth, 100
  br i1 %deep, label %plain, label %checkcause
checkcause:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %causep = getelementptr i64, ptr %ptr, i64 4
  %cause = load i64, ptr %causep
  %hascause = icmp ne i64 %cause, 3
  br i1 %hascause, label %causepath, label %checkcontext
causepath:
  %nextdepth = add i64 %depth, 1
  %prefix = call i64 @scute_exception_chain_report(i64 %cause, i64 %header, i64 %causesep, i64 %contextsep, i64 %nextdepth)
  %joined = call i64 @scute_str_concat(i64 %prefix, i64 %causesep)
  %chunk = call i64 @scute_traceback_chunk(i64 %exc, i64 %header)
  %full = call i64 @scute_str_concat(i64 %joined, i64 %chunk)
  ret i64 %full
checkcontext:
  %contextp = getelementptr i64, ptr %ptr, i64 7
  %context = load i64, ptr %contextp
  %hascontext = icmp ne i64 %context, 0
  %suppressp = getelementptr i64, ptr %ptr, i64 8
  %suppress = load i64, ptr %suppressp
  %suppressed = icmp ne i64 %suppress, 0
  %showcontext = and i1 %hascontext, %suppressed
  %visible = xor i1 %showcontext, true
  %usecontext = and i1 %hascontext, %visible
  br i1 %usecontext, label %contextpath, label %plain
contextpath:
  %nextdepth2 = add i64 %depth, 1
  %prefix2 = call i64 @scute_exception_chain_report(i64 %context, i64 %header, i64 %causesep, i64 %contextsep, i64 %nextdepth2)
  %joined2 = call i64 @scute_str_concat(i64 %prefix2, i64 %contextsep)
  %chunk2 = call i64 @scute_traceback_chunk(i64 %exc, i64 %header)
  %full2 = call i64 @scute_str_concat(i64 %joined2, i64 %chunk2)
  ret i64 %full2
plain:
  %base = call i64 @scute_traceback_chunk(i64 %exc, i64 %header)
  ret i64 %base
}

; scute_uncaught_report renders the full uncaught report for exc.
define internal i64 @scute_uncaught_report(i64 %exc, ptr %header, ptr %causesep, ptr %contextsep) {
entry:
  %headerp = ptrtoint ptr %header to i64
  %headerv = or i64 %headerp, 4
  %causep = ptrtoint ptr %causesep to i64
  %causev = or i64 %causep, 4
  %contextp = ptrtoint ptr %contextsep to i64
  %contextv = or i64 %contextp, 4
  %report = call i64 @scute_exception_chain_report(i64 %exc, i64 %headerv, i64 %causev, i64 %contextv, i64 0)
  ret i64 %report
}

; scute_exception_repr_into renders repr(instance): Name(repr(args)...).
define internal i64 @scute_exception_repr_into(i64 %exc, ptr %buf, i64 %pos) {
entry:
  %name = call i64 @scute_exception_class_name(i64 %exc)
  %nameaddr = and i64 %name, -8
  %nameptr = inttoptr i64 %nameaddr to ptr
  %openpos = call i64 @scute_repr_cstr(ptr %nameptr, ptr %buf, i64 %pos)
  %lparen = call i64 @scute_repr_putc(ptr %buf, i64 %openpos, i8 40)
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %argsp = getelementptr i64, ptr %ptr, i64 3
  %args = load i64, ptr %argsp
  %aaddr = and i64 %args, -8
  %aptr = inttoptr i64 %aaddr to ptr
  %len = load i64, ptr %aptr
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %nextblock ]
  %p = phi i64 [ %lparen, %entry ], [ %pnext, %nextblock ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %close, label %body
body:
  %needsep = icmp sgt i64 %i, 0
  br i1 %needsep, label %separator, label %element
separator:
  %sp = call i64 @scute_repr_cstr(ptr @@COMMA@@, ptr %buf, i64 %p)
  br label %element
element:
  %start = phi i64 [ %p, %body ], [ %sp, %separator ]
  %off = add i64 %i, 1
  %ep = getelementptr i64, ptr %aptr, i64 %off
  %elem = load i64, ptr %ep
  %pnext = call i64 @scute_repr_into(i64 %elem, i64 1, ptr %buf, i64 %start, i64 0)
  br label %nextblock
nextblock:
  %next = add i64 %i, 1
  br label %loop
close:
  %rparen = call i64 @scute_repr_putc(ptr %buf, i64 %p, i8 41)
  ret i64 %rparen
}

; scute_exception_attr_get is the attribute fallback for exception instances:
; class descriptors, the instance dictionary, then __getattr__. The args,
; __cause__, __class__ and __dict__ names are handled by scute_attr_get.
define internal i64 @scute_exception_attr_get(i64 %exc, i64 %key) {
entry:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  ; StopIteration.value is the generator return value carried in args[0].
  %valuekeyptr = ptrtoint ptr @@VALUEKEY@@ to i64
  %valuekey = or i64 %valuekeyptr, @@STRTAG@@
  %isvaluekey = icmp eq i64 %key, %valuekey
  br i1 %isvaluekey, label %check_value, label %value_done
check_value:
  %stopclass = call i64 @@@STOPCLASS@@()
  %isstop = call i64 @scute_exception_matches(i64 %exc, i64 %stopclass)
  %isstopb = icmp ne i64 %isstop, 0
  br i1 %isstopb, label %value_read, label %value_done
value_read:
  %valueargs = getelementptr i64, ptr %ptr, i64 3
  %valueargsval = load i64, ptr %valueargs
  %valueargsaddr = and i64 %valueargsval, -8
  %valueargsptr = inttoptr i64 %valueargsaddr to ptr
  %valuecount = load i64, ptr %valueargsptr
  %valueempty = icmp eq i64 %valuecount, 0
  br i1 %valueempty, label %value_none, label %value_first
value_none:
  ret i64 3
value_first:
  %valuefirstp = getelementptr i64, ptr %valueargsptr, i64 1
  %valuefirst = load i64, ptr %valuefirstp
  ret i64 %valuefirst
value_done:
  %classp = getelementptr i64, ptr %ptr, i64 2
  %class = load i64, ptr %classp
  %pair = call { i64, i64 } @scute_type_lookup_optional(i64 %class, i64 %key)
  %found = extractvalue { i64, i64 } %pair, 0
  %classval = extractvalue { i64, i64 } %pair, 1
  %has = icmp ne i64 %found, 0
  br i1 %has, label %check_data, label %instance_dict
check_data:
  %dk = call i64 @scute_descriptor_kind(i64 %classval)
  %isdata = icmp eq i64 %dk, 1
  br i1 %isdata, label %data_get, label %instance_dict
data_get:
  %dvalue = call i64 @scute_descriptor_get(i64 %classval, i64 %exc, i64 %class)
  ret i64 %dvalue
instance_dict:
  %dictp = getelementptr i64, ptr %ptr, i64 6
  %dict = load i64, ptr %dictp
  %live = call i64 @scute_resolve_boxed(i64 %dict)
  %idx = call i64 @scute_dict_find_index(i64 %live, i64 %key)
  %missing = icmp slt i64 %idx, 0
  br i1 %missing, label %class_value, label %dict_found
dict_found:
  %value = call i64 @scute_dict_get(i64 %live, i64 %key)
  ret i64 %value
class_value:
  %has2 = icmp ne i64 %found, 0
  br i1 %has2, label %class_descriptor, label %hook
class_descriptor:
  %dk2 = call i64 @scute_descriptor_kind(i64 %classval)
  %isdesc = icmp ne i64 %dk2, 0
  br i1 %isdesc, label %nondata_get, label %plain_class
nondata_get:
  %nvalue = call i64 @scute_descriptor_get(i64 %classval, i64 %exc, i64 %class)
  ret i64 %nvalue
plain_class:
  ret i64 %classval
hook:
  %hookv = call i64 @scute_instance_getattr_hook(i64 %exc, i64 %class, i64 %key)
  ret i64 %hookv
}

`
	replacer := strings.NewReplacer(
		"@@KEYNAME@@", e.str("KeyError"),
		"@@SEP@@", e.str(": "),
		"@@COMMA@@", e.str(", "),
		"@@EMPTY@@", e.str(""),
		"@@VALUEKEY@@", e.str("value"),
		"@@STRTAG@@", fmt.Sprintf("%d", tagStr),
		"@@STOPCLASS@@", exceptionClassAccessor("StopIteration"),
	)
	e.out.WriteString(replacer.Replace(text))
}
