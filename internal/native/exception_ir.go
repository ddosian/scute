package native

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

// Exception values and explicit raise (P7.12).
//
// An exception value is a boxed object (tag 0) with logical kind 18. The layout
// is six i64 words:
//
//	[kind = 18][role][type name][payload][cause][traceback]
//
// role 0 is a built-in exception class and therefore a callable constructor:
// `payload` names the immediate base class (a tagged string, or None for
// BaseException) and `cause` is None. role 1 is an exception instance:
// `payload` is the tagged tuple of positional constructor arguments and `cause`
// is either None or another exception instance. `traceback` is None until the
// value is raised (P7.16); scute_frame_capture replaces it with the tuple of
// frame records current at the raise site.
//
// The class hierarchy is limited to the built-in names below. User-defined
// exception classes inherit from Exception and therefore need the P7.08
// inheritance core; P7.12 reports them as unsupported instead of pretending
// they work. Catching, matching by MRO, implicit context, traceback frames and
// exception groups are P7.13-P7.17.
//
// `raise` resolves its operand through scute_exception_resolve, which converts
// a class to an instance with no arguments and turns any other value into a
// TypeError with CPython's message. The resolved instance's cause is stored,
// then the exception is published on the cooperative channel: a protected block
// branches to its handler, otherwise the function returns to its unwind edge
// and main renders the uncaught report through scute_rt_uncaught. Raised
// exceptions never go through scute_rt_error; that entry stays the internal
// diagnostics path.

// builtinException describes one built-in exception class and its immediate
// base. The table is immutable and iterated in source order only.
type builtinException struct {
	name string
	base string
}

// builtinExceptions is the supported BaseException hierarchy. Adding a name
// here is the only registration needed: exception names resolve as statically
// lowered builtins, constructors accept positional arguments, and the class
// object records its base for the future MRO work.
var builtinExceptions = [...]builtinException{
	{"BaseException", ""},
	{"Exception", "BaseException"},
	{"ArithmeticError", "Exception"},
	{"LookupError", "Exception"},
	{"ValueError", "Exception"},
	{"TypeError", "Exception"},
	{"KeyError", "LookupError"},
	{"IndexError", "LookupError"},
	{"AttributeError", "Exception"},
	{"NameError", "Exception"},
	{"RuntimeError", "Exception"},
	{"ZeroDivisionError", "ArithmeticError"},
	{"OverflowError", "ArithmeticError"},
	{"MemoryError", "Exception"},
	{"AssertionError", "Exception"},
	{"NotImplementedError", "RuntimeError"},
	{"RecursionError", "RuntimeError"},
	{"StopIteration", "Exception"},
	{"ImportError", "Exception"},
	{"ModuleNotFoundError", "ImportError"},
	{"SystemExit", "BaseException"},
}

const (
	uncaughtReportHeader     = "Traceback (most recent call last):\n"
	uncaughtCauseSeparator   = "\n\nThe above exception was the direct cause of the following exception:\n\n"
	raiseTypeMessage         = "exceptions must derive from BaseException"
	raiseCauseMessage        = "exception causes must derive from BaseException"
	noActiveExceptionMessage = "RuntimeError: No active exception to reraise"
	exceptionArgsName        = "args"
)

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

// exceptionClassValue emits the runtime class value for a built-in exception
// name. Each load allocates a fresh class object; P7.12 does not rely on class
// identity and the singleton table can arrive with the type work in P7.08.
func (e *emitter) exceptionClassValue(name string) string {
	base := fmt.Sprintf("%d", tagNone)
	if parent, ok := exceptionBase(name); ok && parent != "" {
		base = e.taggedString(parent)
	}
	className := e.taggedString(name)
	value := e.temp()
	e.line("  %s = call i64 @scute_exception_class(i64 %s, i64 %s)", value, className, base)
	return value
}

// exceptionConstruct lowers a direct built-in exception constructor call such
// as ValueError("msg"). Keyword arguments are rejected explicitly; CPython's
// BaseException constructor takes positional arguments only.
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
	args := e.exceptionArgs(values)
	e.assign(instr, fmt.Sprintf("call i64 @scute_exception_new(i64 %s, i64 %s, i64 %d)",
		e.taggedString(name), args, tagNone))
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

	typeName := e.taggedString("TypeError")
	target := e.temp()
	e.line("  %s = call i64 @scute_exception_resolve(i64 %s, i64 %s, ptr %s)",
		target, exc, typeName, e.str(raiseTypeMessage))
	e.line("  store i64 %s, ptr %s", target, targetSlot)
	e.line("  store i64 %d, ptr %s", tagNone, causeSlot)

	if len(instr.Args) > 1 && instr.Args[1] != nil {
		cause, err := e.value(instr.Args[1])
		if err != nil {
			return err
		}
		resolved := e.temp()
		e.line("  %s = call i64 @scute_exception_cause(i64 %s)", resolved, cause)
		invalid := e.temp()
		e.line("  %s = icmp eq i64 %s, 0", invalid, resolved)
		good := e.label("raise_cause")
		bad := e.label("raise_cause_type")
		merge := e.label("raise_ready")
		e.line("  br i1 %s, label %%%s, label %%%s", invalid, bad, good)
		e.line("%s:", bad)
		message := e.taggedString(raiseCauseMessage)
		args := e.exceptionArgs([]string{message})
		replacement := e.temp()
		e.line("  %s = call i64 @scute_exception_new(i64 %s, i64 %s, i64 %d)",
			replacement, typeName, args, tagNone)
		e.line("  store i64 %s, ptr %s", replacement, targetSlot)
		e.line("  br label %%%s", merge)
		e.line("%s:", good)
		e.line("  store i64 %s, ptr %s", resolved, causeSlot)
		e.line("  br label %%%s", merge)
		e.line("%s:", merge)
	}

	finalTarget := e.temp()
	e.line("  %s = load i64, ptr %s", finalTarget, targetSlot)
	finalCause := e.temp()
	e.line("  %s = load i64, ptr %s", finalCause, causeSlot)
	e.line("  call void @scute_exception_set_cause(i64 %s, i64 %s)", finalTarget, finalCause)
	e.line("  call void @scute_frame_capture(i64 %s)", finalTarget)
	if e.genSpill {
		// Generator bodies do not participate in the cooperative channel yet
		// (P7.21); keep the immediate uncaught report so they cannot emit a
		// return of the wrong shape.
		e.emitUncaughtReport(finalTarget)
		return nil
	}
	e.line("  store i64 %s, ptr @.scute_pending_exception", finalTarget)
	e.emitPropagate(block)
	return nil
}

// catch lowers OpCatch, the first instruction of an exception handler: it
// takes the pending exception, clears the flag and records the current
// exception for a bare RERAISE.
func (e *emitter) catch(instr *ir.Instruction) error {
	value := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", value)
	e.line("  store i64 0, ptr @.scute_pending_exception")
	e.line("  store i64 %s, ptr @.scute_current_exception", value)
	e.assign(instr, "i64 "+value)
	return nil
}

// matchException lowers the MATCH_EXCEPTION terminator. Matching walks the
// caught exception's built-in base chain, so `except LookupError` catches an
// IndexError. Tuples of classes are supported; matching by a user-defined class
// waits for inheritance (P7.08).
func (e *emitter) matchException(instr *ir.Instruction) error {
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
	cond := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", cond, matched)
	e.line("  br i1 %s, label %%b%d, label %%b%d", cond, instr.Blocks[0].ID, instr.Blocks[1].ID)
	return nil
}

// reraise lowers the RERAISE terminator: it restores the current exception into
// the pending slot and unwinds. A bare reraise with no active exception is a
// RuntimeError, matching CPython.
func (e *emitter) reraise(block *ir.Block) error {
	current := e.temp()
	e.line("  %s = load i64, ptr @.scute_current_exception", current)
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

// emitPropagate ends a raising terminator by branching to the innermost
// exception handler for block, or to the function unwind edge. main reports a
// pending exception that reaches the module boundary.
func (e *emitter) emitPropagate(block *ir.Block) {
	if n := len(block.ExceptionRegions); n > 0 {
		e.line("  br label %%b%d", block.ExceptionRegions[n-1].Handler.ID)
		return
	}
	e.line("  br label %%%s", e.unwind)
}

// emitExceptionSupport emits the compiled exception object helpers. The
// assembly runtimes only provide scute_rt_uncaught (write the report to stderr
// and exit 1); everything above that lives here so targets cannot drift.
func (e *emitter) emitExceptionSupport(m containerMessages) {
	text := `define internal i64 @scute_exception_class(i64 %name, i64 %base) {
entry:
  %ptr = call ptr @scute_alloc_words(i64 6)
  store i64 @@KIND@@, ptr %ptr
  %rolep = getelementptr i64, ptr %ptr, i64 1
  store i64 0, ptr %rolep
  %namep = getelementptr i64, ptr %ptr, i64 2
  store i64 %name, ptr %namep
  %basep = getelementptr i64, ptr %ptr, i64 3
  store i64 %base, ptr %basep
  %causep = getelementptr i64, ptr %ptr, i64 4
  store i64 3, ptr %causep
  %tbp = getelementptr i64, ptr %ptr, i64 5
  store i64 3, ptr %tbp
  %addr = ptrtoint ptr %ptr to i64
  ret i64 %addr
}

define internal i64 @scute_exception_new(i64 %name, i64 %args, i64 %cause) {
entry:
  %ptr = call ptr @scute_alloc_words(i64 6)
  store i64 @@KIND@@, ptr %ptr
  %rolep = getelementptr i64, ptr %ptr, i64 1
  store i64 1, ptr %rolep
  %namep = getelementptr i64, ptr %ptr, i64 2
  store i64 %name, ptr %namep
  %argsp = getelementptr i64, ptr %ptr, i64 3
  store i64 %args, ptr %argsp
  %causep = getelementptr i64, ptr %ptr, i64 4
  store i64 %cause, ptr %causep
  %tbp = getelementptr i64, ptr %ptr, i64 5
  store i64 3, ptr %tbp
  %addr = ptrtoint ptr %ptr to i64
  ret i64 %addr
}

; scute_exception_resolve_raw returns the value unchanged when it is an
; exception instance, constructs a fresh instance for a class, and returns 0 for
; every other value.
define internal i64 @scute_exception_resolve_raw(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %check, label %bad
check:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isexc = icmp eq i64 %kind, @@KIND@@
  br i1 %isexc, label %role, label %bad
role:
  %rolep = getelementptr i64, ptr %ptr, i64 1
  %r = load i64, ptr %rolep
  %isinst = icmp eq i64 %r, 1
  br i1 %isinst, label %instance, label %checkclass
checkclass:
  %isclass = icmp eq i64 %r, 0
  br i1 %isclass, label %class, label %bad
instance:
  ret i64 %value
class:
  %namep = getelementptr i64, ptr %ptr, i64 2
  %name = load i64, ptr %namep
  %empty = call i64 @scute_tuple_new(i64 0)
  %made = call i64 @scute_exception_new(i64 %name, i64 %empty, i64 3)
  ret i64 %made
bad:
  ret i64 0
}

; scute_exception_resolve always returns an exception instance. A non-exception
; operand becomes TypeError(message), matching CPython's raise diagnostics.
define internal i64 @scute_exception_resolve(i64 %value, i64 %typeName, ptr %message) {
entry:
  %resolved = call i64 @scute_exception_resolve_raw(i64 %value)
  %bad = icmp eq i64 %resolved, 0
  br i1 %bad, label %invalid, label %ok
invalid:
  %msgp = ptrtoint ptr %message to i64
  %msg = or i64 %msgp, 4
  %args = call i64 @scute_tuple_new(i64 1)
  call void @scute_tuple_init(i64 %args, i64 0, i64 %msg)
  %err = call i64 @scute_exception_new(i64 %typeName, i64 %args, i64 3)
  ret i64 %err
ok:
  ret i64 %resolved
}

; scute_exception_cause returns None for None, an exception instance for a
; class or instance, and 0 for an invalid explicit cause.
define internal i64 @scute_exception_cause(i64 %value) {
entry:
  %isnone = icmp eq i64 %value, 3
  br i1 %isnone, label %none, label %resolve
none:
  ret i64 3
resolve:
  %resolved = call i64 @scute_exception_resolve_raw(i64 %value)
  ret i64 %resolved
}

define internal void @scute_exception_set_cause(i64 %exc, i64 %cause) {
entry:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %causep = getelementptr i64, ptr %ptr, i64 4
  store i64 %cause, ptr %causep
  ret void
}

; scute_exception_text_into renders str(args) at buf+pos: nothing for no
; arguments, the argument itself for one, and the tuple otherwise.
define internal i64 @scute_exception_text_into(i64 %exc, ptr %buf, i64 %pos) {
entry:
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
  %enamep = getelementptr i64, ptr %ptr, i64 2
  %ename = load i64, ptr %enamep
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
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %namep = getelementptr i64, ptr %ptr, i64 2
  %name = load i64, ptr %namep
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
; "Name: message" line. An exception with no recorded frames (an explicitly
; constructed cause that was never raised) prints only its line, as CPython
; does.
define internal i64 @scute_traceback_chunk(i64 %exc, i64 %header) {
entry:
  %frames = call i64 @scute_traceback_frames(i64 %exc)
  %emptyptr = ptrtoint ptr @@EMPTY@@ to i64
  %empty = or i64 %emptyptr, 4
  %hasframes = icmp ne i64 %frames, %empty
  %line = call i64 @scute_exception_line_value(i64 %exc)
  br i1 %hasframes, label %framed, label %plain
framed:
  %withheader = call i64 @scute_str_concat(i64 %header, i64 %frames)
  %full = call i64 @scute_str_concat(i64 %withheader, i64 %line)
  ret i64 %full
plain:
  ret i64 %line
}

; scute_uncaught_report renders the uncaught report. Explicit causes are
; printed first with CPython's chaining sentence. Implicit context and notes are
; P7.17.
define internal i64 @scute_uncaught_report(i64 %exc, ptr %header, ptr %separator) {
entry:
  %headerp = ptrtoint ptr %header to i64
  %headerv = or i64 %headerp, 4
  %causeaddr = and i64 %exc, -8
  %excptr = inttoptr i64 %causeaddr to ptr
  %causep2 = getelementptr i64, ptr %excptr, i64 4
  %cause = load i64, ptr %causep2
  %isnone = icmp eq i64 %cause, 3
  br i1 %isnone, label %done, label %chained
chained:
  %causereport = call i64 @scute_traceback_chunk(i64 %cause, i64 %headerv)
  %sepp = ptrtoint ptr %separator to i64
  %sep = or i64 %sepp, 4
  %joined = call i64 @scute_str_concat(i64 %causereport, i64 %sep)
  %chunk = call i64 @scute_traceback_chunk(i64 %exc, i64 %headerv)
  %full = call i64 @scute_str_concat(i64 %joined, i64 %chunk)
  ret i64 %full
done:
  %base = call i64 @scute_traceback_chunk(i64 %exc, i64 %headerv)
  ret i64 %base
}

; scute_exception_repr_into renders repr(instance): Name(repr(args)...).
define internal i64 @scute_exception_repr_into(i64 %exc, ptr %buf, i64 %pos) {
entry:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %namep = getelementptr i64, ptr %ptr, i64 2
  %name = load i64, ptr %namep
  %nameaddr = and i64 %name, -8
  %nameptr = inttoptr i64 %nameaddr to ptr
  %openpos = call i64 @scute_repr_cstr(ptr %nameptr, ptr %buf, i64 %pos)
  %lparen = call i64 @scute_repr_putc(ptr %buf, i64 %openpos, i8 40)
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

; scute_exception_call invokes a built-in exception class value reached through
; an indirect call. Keywords are refused because the constructor takes
; positional arguments only.
define internal i64 @scute_exception_call(i64 %cls, i32 %argc, ptr %argv, i64 %kwdict) {
entry:
  %isnull = icmp eq i64 %kwdict, 0
  br i1 %isnull, label %build, label %checkkw
checkkw:
  %klen = call i64 @scute_dict_len_raw(i64 %kwdict)
  %has = icmp sgt i64 %klen, 0
  br i1 %has, label %keyword, label %build
keyword:
  call void @scute_rt_error(ptr @@KEYWORDERR@@)
  unreachable
build:
  %count = sext i32 %argc to i64
  %args = call i64 @scute_tuple_new(i64 %count)
  br label %loop
loop:
  %i = phi i64 [ 0, %build ], [ %next, %body ]
  %done = icmp sge i64 %i, %count
  br i1 %done, label %finish, label %body
body:
  %srcp = getelementptr i64, ptr %argv, i64 %i
  %value = load i64, ptr %srcp
  call void @scute_tuple_init(i64 %args, i64 %i, i64 %value)
  %next = add i64 %i, 1
  br label %loop
finish:
  %addr = and i64 %cls, -8
  %ptr = inttoptr i64 %addr to ptr
  %namep = getelementptr i64, ptr %ptr, i64 2
  %name = load i64, ptr %namep
  %result = call i64 @scute_exception_new(i64 %name, i64 %args, i64 3)
  ret i64 %result
}

`
	replacer := strings.NewReplacer(
		"@@KIND@@", fmt.Sprintf("%d", containerKindException),
		"@@KEYNAME@@", e.str("KeyError"),
		"@@SEP@@", e.str(": "),
		"@@COMMA@@", e.str(", "),
		"@@KEYWORDERR@@", m.exceptionKeyword,
		"@@EMPTY@@", e.str(""),
	)
	e.out.WriteString(replacer.Replace(text))
}
