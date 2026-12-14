package native

import (
	"fmt"
	"strings"
)

// Handled-exception state, implicit chaining and notes (P7.17).
//
// CPython keeps a stack of "currently handled" exceptions. PUSH_EXC_INFO makes
// the caught exception current while an except, except* or with handler runs;
// POP_EXCEPT restores the previous one when the handler ends, including on the
// paths that leave the handler with a new exception or a transfer. A new
// exception raised while another is current records it in __context__ unless it
// is the same object, which is CPython's implicit exception chain.
//
// The runtime mirrors that stack in @.scute_except_stack, a linked list of
// [previous stack record][previous handled exception] pairs, and mirrors the
// current handled exception in @.scute_current_exception. CATCH pushes, the
// POP_EXCEPT IR op pops, PUSH_EXCEPT pushes a value the compiler selected (the
// matched part of an except* group), and every raise goes through
// scute_exception_chain before it is published.
//
// The state is process-global, like CPython's thread state. Scute has no
// threads, so no locking is needed; a future threading model gives each thread
// its own slot.
//
// scute_exception_add_note is installed as BaseException.add_note. It follows
// CPython's BaseException_add_note: the argument must be a str, __notes__ is
// created as a list on first use, and a non-list __notes__ is an explicit
// TypeError. scute_exception_notes_text renders the note lines that the
// uncaught report appends below the exception line.

// emitExceptionStateSupport emits the handled-exception stack, implicit
// chaining and add_note.
func (e *emitter) emitExceptionStateSupport(m containerMessages) {
	e.line("@.scute_except_stack = internal global i64 0, align 8")
	e.line("")

	text := `; scute_except_push saves the current handled exception and makes exc
; current. Records are two words: previous stack record and previous handled
; exception.
define internal void @scute_except_push(i64 %exc) {
entry:
  %rec = call ptr @scute_alloc_words(i64 2)
  %top = load i64, ptr @.scute_except_stack
  store i64 %top, ptr %rec
  %prevp = getelementptr i64, ptr %rec, i64 1
  %prev = load i64, ptr @.scute_current_exception
  store i64 %prev, ptr %prevp
  %addr = ptrtoint ptr %rec to i64
  store i64 %addr, ptr @.scute_except_stack
  store i64 %exc, ptr @.scute_current_exception
  ret void
}

; scute_except_pop restores the handled exception saved by the matching push.
; An empty stack is a no-op so a malformed region cannot corrupt the state.
define internal void @scute_except_pop() {
entry:
  %top = load i64, ptr @.scute_except_stack
  %empty = icmp eq i64 %top, 0
  br i1 %empty, label %done, label %pop
pop:
  %ptr = inttoptr i64 %top to ptr
  %prevstack = load i64, ptr %ptr
  %prevp = getelementptr i64, ptr %ptr, i64 1
  %prev = load i64, ptr %prevp
  store i64 %prevstack, ptr @.scute_except_stack
  store i64 %prev, ptr @.scute_current_exception
  br label %done
done:
  ret void
}

; scute_exception_chain records implicit chaining: when an exception is raised
; while another is being handled, the new exception's __context__ becomes the
; handled one. Raising the handled exception itself changes nothing, and with
; no handled exception the previous __context__ is preserved, both matching
; CPython's _PyErr_SetObject.
define internal void @scute_exception_chain(i64 %exc) {
entry:
  %current = load i64, ptr @.scute_current_exception
  %same = icmp eq i64 %current, %exc
  br i1 %same, label %done, label %check
check:
  %none = icmp eq i64 %current, 0
  br i1 %none, label %done, label %store
store:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %contextp = getelementptr i64, ptr %ptr, i64 @@CONTEXT@@
  store i64 %current, ptr %contextp
  br label %done
done:
  ret void
}

; scute_exception_set_suppress stores the __suppress_context__ flag.
define internal void @scute_exception_set_suppress(i64 %exc, i64 %suppress) {
entry:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %suppressp = getelementptr i64, ptr %ptr, i64 @@SUPPRESS@@
  store i64 %suppress, ptr %suppressp
  ret void
}

; scute_raise_readonly reports an assignment to a read-only exception member
; (message and exceptions on a group).
define internal void @scute_raise_readonly() {
entry:
  call void @scute_raise(ptr @@READONLY@@)
  ret void
}

; scute_exception_add_note implements BaseException.add_note.
define internal i64 @scute_exception_add_note(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %kwcount = call i64 @scute_dict_len_raw(i64 %kwdict)
  %haskw = icmp ne i64 %kwcount, 0
  br i1 %haskw, label %badkw, label %arity
badkw:
  call void @scute_raise(ptr @@NOKW@@)
  ret i64 3
arity:
  %okarity = icmp eq i32 %argc, 2
  br i1 %okarity, label %checknote, label %badarity
badarity:
  %prefixp = ptrtoint ptr @@ARITYPREFIX@@ to i64
  %prefix = or i64 %prefixp, 4
  %givenraw = sext i32 %argc to i64
  %given = sub i64 %givenraw, 1
  %tagged = shl i64 %given, 3
  %givennum = or i64 %tagged, 1
  %end = call i64 @scute_repr_into(i64 %givennum, i64 0, ptr @.scute_repr_buf, i64 0, i64 0)
  %giventext = call i64 @scute_str_copy(ptr @.scute_repr_buf, i64 %end)
  %p2 = call i64 @scute_str_concat(i64 %prefix, i64 %giventext)
  %suffixp = ptrtoint ptr @@ARITYSUFFIX@@ to i64
  %suffix = or i64 %suffixp, 4
  %message = call i64 @scute_str_concat(i64 %p2, i64 %suffix)
  %maddr = and i64 %message, -8
  %mptr = inttoptr i64 %maddr to ptr
  call void @scute_raise(ptr %mptr)
  ret i64 3
checknote:
  %notep = getelementptr i64, ptr %argv, i64 1
  %note = load i64, ptr %notep
  %notetag = and i64 %note, 7
  %isstr = icmp eq i64 %notetag, @@TAGSTR@@
  br i1 %isstr, label %loadself, label %badnote
badnote:
  %typen = call i64 @scute_match_value_type_name(i64 %note)
  %noteprefixp = ptrtoint ptr @@NOTESTRPREFIX@@ to i64
  %noteprefix = or i64 %noteprefixp, 4
  %np2 = call i64 @scute_str_concat(i64 %noteprefix, i64 %typen)
  %notelast = ptrtoint ptr @@SQUOTE@@ to i64
  %notelastv = or i64 %notelast, 4
  %notemsg = call i64 @scute_str_concat(i64 %np2, i64 %notelastv)
  %naddr = and i64 %notemsg, -8
  %nptr = inttoptr i64 %naddr to ptr
  call void @scute_raise(ptr %nptr)
  ret i64 3
loadself:
  %selfp = getelementptr i64, ptr %argv, i64 0
  %self = load i64, ptr %selfp
  %selfaddr = and i64 %self, -8
  %selfptr = inttoptr i64 %selfaddr to ptr
  %notesp = getelementptr i64, ptr %selfptr, i64 @@NOTES@@
  %notes = load i64, ptr %notesp
  %missing = icmp eq i64 %notes, 3
  br i1 %missing, label %create, label %checklist
create:
  %fresh = call i64 @scute_list_new(i64 0)
  store i64 %fresh, ptr %notesp
  br label %append
checklist:
  %listtag = and i64 %notes, 7
  %islist = icmp eq i64 %listtag, 6
  br i1 %islist, label %append, label %badnotes
badnotes:
  call void @scute_raise(ptr @@NOTESLIST@@)
  ret i64 3
append:
  %current = phi i64 [ %fresh, %create ], [ %notes, %checklist ]
  %grown = call i64 @scute_list_append_value(i64 %current, i64 %note)
  store i64 %grown, ptr %notesp
  ret i64 3
}

; scute_exception_notes_text renders every note as a line ("str(note)\n"), or
; the empty string when there are no notes.
define internal i64 @scute_exception_notes_text(i64 %exc) {
entry:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %notesp = getelementptr i64, ptr %ptr, i64 @@NOTES@@
  %notes = load i64, ptr %notesp
  %missing = icmp eq i64 %notes, 3
  %emptyptr = ptrtoint ptr @@EMPTY@@ to i64
  %empty = or i64 %emptyptr, 4
  br i1 %missing, label %none, label %walk
none:
  ret i64 %empty
walk:
  %naddr = and i64 %notes, -8
  %nptr = inttoptr i64 %naddr to ptr
  %len = load i64, ptr %nptr
  br label %loop
loop:
  %i = phi i64 [ 0, %walk ], [ %next, %body ]
  %acc = phi i64 [ %empty, %walk ], [ %acc2, %body ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %finish, label %body
body:
  %off = add i64 %i, 2
  %ep = getelementptr i64, ptr %nptr, i64 %off
  %note = load i64, ptr %ep
  %end = call i64 @scute_repr_into(i64 %note, i64 0, ptr @.scute_repr_buf, i64 0, i64 0)
  %text = call i64 @scute_str_copy(ptr @.scute_repr_buf, i64 %end)
  %nlp = ptrtoint ptr @@NEWLINE@@ to i64
  %nl = or i64 %nlp, 4
  %line = call i64 @scute_str_concat(i64 %nl, i64 %text)
  %acc2 = call i64 @scute_str_concat(i64 %acc, i64 %line)
  %next = add i64 %i, 1
  br label %loop
finish:
  ret i64 %acc
}

`
	replacer := strings.NewReplacer(
		"@@CONTEXT@@", fmt.Sprintf("%d", exceptionWordContext),
		"@@SUPPRESS@@", fmt.Sprintf("%d", exceptionWordSuppress),
		"@@NOTES@@", fmt.Sprintf("%d", exceptionWordNotes),
		"@@TAGSTR@@", fmt.Sprintf("%d", tagStr),
		"@@NOKW@@", e.str("TypeError: BaseException.add_note() takes no keyword arguments"),
		"@@ARITYPREFIX@@", e.str("TypeError: BaseException.add_note() takes exactly one argument ("),
		"@@ARITYSUFFIX@@", e.str(" given)"),
		"@@NOTESTRPREFIX@@", e.str("TypeError: note must be a str, not '"),
		"@@SQUOTE@@", e.str("'"),
		"@@NOTESLIST@@", e.str("TypeError: Cannot add note: __notes__ is not a list"),
		"@@READONLY@@", e.str("AttributeError: readonly attribute"),
		"@@EMPTY@@", e.str(""),
		"@@NEWLINE@@", e.str("\n"),
	)
	e.out.WriteString(replacer.Replace(text))
}
