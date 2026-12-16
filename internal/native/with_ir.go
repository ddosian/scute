package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// Context-manager protocol (P7.18).
//
// WITH_ENTER evaluates a manager, resolves __exit__ and __enter__ through the
// ordinary attribute protocol, and calls __enter__ with no arguments. The
// lowering keeps the manager and the bound __exit__ value for WITH_EXIT.
//
// WITH_EXIT calls __exit__(exc_type, exc_value, traceback). The lowering passes
// None on a normal completion and the caught exception instance on the
// exceptional path. The traceback argument is None until P7.16 introduces
// traceback objects. The result is the truthiness of __exit__'s return value,
// tagged as a bool.
//
// Both helpers run under the cooperative error channel. A missing protocol
// method replaces the attribute error with CPython's TypeError for a value that
// does not support the context-manager protocol; a failing __enter__ or
// __exit__ leaves the pending exception for the emitter's check after the IR
// instruction. Async context managers are P7.24 and are rejected here instead
// of running the synchronous protocol.

// withEnter lowers OpWithEnter.
func (e *emitter) withEnter(instr *ir.Instruction) error {
	if len(instr.Args) != 1 || len(instr.Results) != 3 {
		return fmt.Errorf("native: WITH_ENTER needs one manager and three results")
	}
	manager, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	helper := "scute_with_enter"
	if instr.Async {
		helper = "scute_async_with_enter"
	}
	pair := e.temp()
	e.line("  %s = call { i64, i64 } @%s(i64 %s)", pair, helper, manager)
	exit := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 0", exit, pair)
	entered := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 1", entered, pair)
	for index, result := range instr.Results {
		if result == nil {
			return fmt.Errorf("native: WITH_ENTER has a nil result")
		}
		switch index {
		case 0:
			e.defineResult(result.ID, "i64 "+manager)
		case 1:
			e.defineResult(result.ID, "i64 "+exit)
		default:
			e.defineResult(result.ID, "i64 "+entered)
		}
	}
	return nil
}

// withExit lowers OpWithExit.
func (e *emitter) withExit(instr *ir.Instruction) error {
	if len(instr.Args) != 3 || len(instr.Results) != 1 {
		return fmt.Errorf("native: WITH_EXIT needs a manager, an exit and an exception")
	}
	manager, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	exit, err := e.value(instr.Args[1])
	if err != nil {
		return err
	}
	exc, err := e.value(instr.Args[2])
	if err != nil {
		return err
	}
	helper := "scute_with_exit"
	if instr.Async {
		helper = "scute_async_with_exit"
	}
	e.assign(instr, fmt.Sprintf("call i64 @%s(i64 %s, i64 %s, i64 %s)", helper, manager, exit, exc))
	return nil
}

// emitWithSupport emits the IR helpers behind WITH_ENTER and WITH_EXIT. They
// reuse the attribute, call, truth and type helpers so the protocol behaves
// exactly like the equivalent Python attribute access and call.
func (e *emitter) emitWithSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_with_enter resolves __exit__ and __enter__ and calls the enter hook.
; A missing hook becomes the TypeError CPython reports for a value that does
; not implement the context-manager protocol. File objects implement the
; protocol directly: __enter__ returns self and __exit__ closes the file.
define internal { i64, i64 } @scute_with_enter(i64 %%manager) {
entry:
  %%tagm = and i64 %%manager, 7
  %%isobjm = icmp eq i64 %%tagm, 0
  br i1 %%isobjm, label %%with_check_file, label %%with_not_file
with_check_file:
  %%maddr = and i64 %%manager, -8
  %%mptr = inttoptr i64 %%maddr to ptr
  %%mkind = load i64, ptr %%mptr
  %%isfilem = icmp eq i64 %%mkind, %d
  br i1 %%isfilem, label %%with_file_enter, label %%with_not_file
with_file_enter:
  %%wf0 = insertvalue { i64, i64 } undef, i64 %%manager, 0
  %%wf1 = insertvalue { i64, i64 } %%wf0, i64 %%manager, 1
  ret { i64, i64 } %%wf1
with_not_file:
  %%exitkeyp = ptrtoint ptr %s to i64
  %%exitkey = or i64 %%exitkeyp, %d
  %%exit = call i64 @scute_attr_get(i64 %%manager, i64 %%exitkey)
  %%pendingexit = load i64, ptr @.scute_pending_exception
  %%failexit = icmp ne i64 %%pendingexit, 0
  br i1 %%failexit, label %%no_exit, label %%enter_lookup
enter_lookup:
  %%enterkeyp = ptrtoint ptr %s to i64
  %%enterkey = or i64 %%enterkeyp, %d
  %%enter = call i64 @scute_attr_get(i64 %%manager, i64 %%enterkey)
  %%pendingenter = load i64, ptr @.scute_pending_exception
  %%failenter = icmp ne i64 %%pendingenter, 0
  br i1 %%failenter, label %%no_enter, label %%call_enter
call_enter:
  %%entered = call i64 @scute_call_value(i64 %%enter, i32 0, ptr null, i64 0)
  %%r0 = insertvalue { i64, i64 } undef, i64 %%exit, 0
  %%r1 = insertvalue { i64, i64 } %%r0, i64 %%entered, 1
  ret { i64, i64 } %%r1
no_exit:
  call void @scute_raise(ptr %s)
  %%x0 = insertvalue { i64, i64 } undef, i64 %d, 0
  %%x1 = insertvalue { i64, i64 } %%x0, i64 %d, 1
  ret { i64, i64 } %%x1
no_enter:
  call void @scute_raise(ptr %s)
  %%y0 = insertvalue { i64, i64 } undef, i64 %d, 0
  %%y1 = insertvalue { i64, i64 } %%y0, i64 %d, 1
  ret { i64, i64 } %%y1
}

; scute_with_exit calls __exit__(None, None, None) on the normal path and
; __exit__(type(exc), exc, None) on the exceptional path. The traceback is
; None until P7.16. File objects close and return False. The result is a
; tagged bool.
define internal i64 @scute_with_exit(i64 %%manager, i64 %%exit, i64 %%exc) {
entry:
  %%wtag = and i64 %%manager, 7
  %%wisobj = icmp eq i64 %%wtag, 0
  br i1 %%wisobj, label %%with_exit_check_file, label %%with_exit_regular
with_exit_check_file:
  %%waddr = and i64 %%manager, -8
  %%wptr = inttoptr i64 %%waddr to ptr
  %%wkind = load i64, ptr %%wptr
  %%wisfile = icmp eq i64 %%wkind, %d
  br i1 %%wisfile, label %%with_exit_file, label %%with_exit_regular
with_exit_file:
  %%wclose = call i64 @scute_m_file_close(i64 %%manager, i64 3, i64 3, i64 0)
  ret i64 %d
with_exit_regular:
  %%argv = alloca i64, i64 3
  %%isnone = icmp eq i64 %%exc, %d
  br i1 %%isnone, label %%normal, label %%exceptional
normal:
  store i64 %d, ptr %%argv
  %%n1p = getelementptr i64, ptr %%argv, i64 1
  store i64 %d, ptr %%n1p
  %%n2p = getelementptr i64, ptr %%argv, i64 2
  store i64 %d, ptr %%n2p
  br label %%invoke
exceptional:
  %%type = call i64 @scute_type_of(i64 %%exc)
  store i64 %%type, ptr %%argv
  %%e1p = getelementptr i64, ptr %%argv, i64 1
  store i64 %%exc, ptr %%e1p
  %%e2p = getelementptr i64, ptr %%argv, i64 2
  store i64 %d, ptr %%e2p
  br label %%invoke
invoke:
  %%result = call i64 @scute_call_value(i64 %%exit, i32 3, ptr %%argv, i64 0)
  %%raw = call i64 @scute_truth_value(i64 %%result)
  %%shifted = shl i64 %%raw, 3
  %%tagged = or i64 %%shifted, %d
  ret i64 %%tagged
}

`,
		containerKindFile,
		e.str("__exit__"), tagStr,
		e.str("__enter__"), tagStr,
		m.withExitProtocol,
		tagNone, tagNone,
		m.withEnterProtocol,
		tagNone, tagNone,
		containerKindFile, tagBool,
		tagNone,
		tagNone, tagNone, tagNone,
		tagNone,
		tagBool)
}
