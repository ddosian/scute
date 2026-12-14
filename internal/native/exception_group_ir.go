package native

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

// Exception groups and except* splitting (P7.17).
//
// BaseExceptionGroup and ExceptionGroup are ordinary type objects built from
// the builtinExceptions table (ExceptionGroup has the second base Exception, so
// it matches `except Exception` and BaseExceptionGroup does not). The group
// payload lives in the exception record: args is the constructor argument tuple
// (message, sequence as passed), word 10 is the normalized tuple of children.
// `message` reads args[0] and `exceptions` reads word 10, which is exactly
// CPython's split between BaseException.args and the group members.
//
// Construction follows BaseExceptionGroup_new: the message must be a str, the
// second argument a non-empty sequence of exception instances, an
// ExceptionGroup (or an ExceptionGroup subclass) rejects BaseException-only
// children, and a plain BaseExceptionGroup containing only Exception children
// is promoted to ExceptionGroup. The constructor then runs the resolved
// __init__, as a class call does.
//
// expect* uses CPython's split() semantics. A whole-value match returns the
// value itself (wrapped in a fresh group when it was a naked exception); a
// group that does not match is split recursively into derived groups with the
// same message, and each derived group copies the original's traceback, cause,
// context and notes so the merge step can recognize re-raised parts by their
// metadata. The end of a try/except* merges clause results exactly like
// _PyExc_PrepReraiseStar: parts that kept the original metadata are projected
// back into the original group structure, parts raised by a clause are added as
// siblings, and the result is raised without new implicit chaining.
//
// Equality is identity. CPython's BaseException has no tp_richcompare and
// BaseExceptionGroup does not add one, so two structurally equal groups compare
// unequal unless they are the same object; Scute keeps the same rule.

// emitExceptionGroupSupport emits the group classes' runtime helpers.
func (e *emitter) emitExceptionGroupSupport() {
	text := `; scute_exception_is_group_class reports whether a type derives from
; BaseExceptionGroup.
define internal i64 @scute_exception_is_group_class(i64 %class) {
entry:
  %base = call i64 @scute_exception_type_BaseExceptionGroup()
  %hit = call i64 @scute_mro_contains(i64 %class, i64 %base)
  ret i64 %hit
}

; scute_exception_is_exception_group reports whether a type derives from the
; ExceptionGroup half of the hierarchy. Derived groups keep that half.
define internal i64 @scute_exception_is_exception_group_class(i64 %class) {
entry:
  %base = call i64 @scute_exception_type_ExceptionGroup()
  %hit = call i64 @scute_mro_contains(i64 %class, i64 %base)
  ret i64 %hit
}

; scute_exception_is_exception_group reports whether a group instance derives
; from the ExceptionGroup half of the hierarchy. Derived groups keep that half.
define internal i64 @scute_exception_is_exception_group(i64 %exc) {
entry:
  %tag = and i64 %exc, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %check, label %no
check:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isexc = icmp eq i64 %kind, @@KIND@@
  br i1 %isexc, label %walk, label %no
walk:
  %classp = getelementptr i64, ptr %ptr, i64 2
  %class = load i64, ptr %classp
  %hit = call i64 @scute_exception_is_exception_group_class(i64 %class)
  ret i64 %hit
no:
  ret i64 0
}

; scute_exception_is_group reports whether an exception instance is a group.
define internal i64 @scute_exception_is_group(i64 %exc) {
entry:
  %tag = and i64 %exc, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %check, label %no
check:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isexc = icmp eq i64 %kind, @@KIND@@
  br i1 %isexc, label %walk, label %no
walk:
  %classp = getelementptr i64, ptr %ptr, i64 2
  %class = load i64, ptr %classp
  %hit = call i64 @scute_exception_is_group_class(i64 %class)
  ret i64 %hit
no:
  ret i64 0
}

; scute_exception_group_message returns args[0].
define internal i64 @scute_exception_group_message(i64 %exc) {
entry:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %argsp = getelementptr i64, ptr %ptr, i64 3
  %args = load i64, ptr %argsp
  %aaddr = and i64 %args, -8
  %aptr = inttoptr i64 %aaddr to ptr
  %msgp = getelementptr i64, ptr %aptr, i64 1
  %msg = load i64, ptr %msgp
  ret i64 %msg
}

; scute_exception_group_children returns the normalized child tuple (word 10).
define internal i64 @scute_exception_group_children(i64 %exc) {
entry:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %childrenp = getelementptr i64, ptr %ptr, i64 @@EXCEPTIONS@@
  %children = load i64, ptr %childrenp
  ret i64 %children
}

; scute_exception_group_count returns the number of direct children.
define internal i64 @scute_exception_group_count(i64 %exc) {
entry:
  %children = call i64 @scute_exception_group_children(i64 %exc)
  %caddr = and i64 %children, -8
  %cptr = inttoptr i64 %caddr to ptr
  %count = load i64, ptr %cptr
  ret i64 %count
}

; scute_exception_group_build allocates the instance and fills word 10. argseq is
; the sequence the user passed (kept in args for repr and .args), children is its
; normalized tuple.
define internal i64 @scute_exception_group_build(i64 %class, i64 %message, i64 %argseq, i64 %children) {
entry:
  %args = call i64 @scute_tuple_new(i64 2)
  call void @scute_tuple_init(i64 %args, i64 0, i64 %message)
  call void @scute_tuple_init(i64 %args, i64 1, i64 %argseq)
  %inst = call i64 @scute_exception_new(i64 %class, i64 %args, i64 3)
  %addr = and i64 %inst, -8
  %ptr = inttoptr i64 %addr to ptr
  %childrenp = getelementptr i64, ptr %ptr, i64 @@EXCEPTIONS@@
  store i64 %children, ptr %childrenp
  ret i64 %inst
}

; scute_exception_group_auto builds a group with CPython's class promotion: a
; BaseExceptionGroup whose children are all Exception instances becomes an
; ExceptionGroup; otherwise it stays a BaseExceptionGroup.
define internal i64 @scute_exception_group_auto(i64 %message, i64 %excs) {
entry:
  %children = call i64 @scute_tuple_from_iterable(i64 %excs)
  %caddr = and i64 %children, -8
  %cptr = inttoptr i64 %caddr to ptr
  %count = load i64, ptr %cptr
  %excclass = call i64 @scute_exception_type_Exception()
  br label %scan
scan:
  %i = phi i64 [ 0, %entry ], [ %next, %body ]
  %all = phi i64 [ 1, %entry ], [ %nextall, %body ]
  %done = icmp sge i64 %i, %count
  br i1 %done, label %decide, label %body
body:
  %off = add i64 %i, 1
  %ep = getelementptr i64, ptr %cptr, i64 %off
  %child = load i64, ptr %ep
  %childaddr = and i64 %child, -8
  %childptr = inttoptr i64 %childaddr to ptr
  %classp = getelementptr i64, ptr %childptr, i64 2
  %class = load i64, ptr %classp
  %matches = call i64 @scute_type_matches(i64 %class, i64 %excclass)
  %prev = icmp ne i64 %all, 0
  %cur = icmp ne i64 %matches, 0
  %both = and i1 %prev, %cur
  %nextall = zext i1 %both to i64
  %next = add i64 %i, 1
  br label %scan
decide:
  %allb = icmp ne i64 %all, 0
  br i1 %allb, label %exgroup, label %basegroup
exgroup:
  %eg = call i64 @scute_exception_type_ExceptionGroup()
  %made = call i64 @scute_exception_group_build(i64 %eg, i64 %message, i64 %excs, i64 %children)
  ret i64 %made
basegroup:
  %bg = call i64 @scute_exception_type_BaseExceptionGroup()
  %made2 = call i64 @scute_exception_group_build(i64 %bg, i64 %message, i64 %excs, i64 %children)
  ret i64 %made2
}

; scute_exception_group_bad_item raises the ValueError CPython reports for a
; child that is not an exception instance.
define internal void @scute_exception_group_bad_item(i64 %index) {
entry:
  %tagged = shl i64 %index, 3
  %num = or i64 %tagged, 1
  %end = call i64 @scute_repr_into(i64 %num, i64 0, ptr @.scute_repr_buf, i64 0, i64 0)
  %numtext = call i64 @scute_str_copy(ptr @.scute_repr_buf, i64 %end)
  %prefixp = ptrtoint ptr @@ITEMPREFIX@@ to i64
  %prefix = or i64 %prefixp, 4
  %p2 = call i64 @scute_str_concat(i64 %prefix, i64 %numtext)
  %suffixp = ptrtoint ptr @@ITEMSUFFIX@@ to i64
  %suffix = or i64 %suffixp, 4
  %message = call i64 @scute_str_concat(i64 %p2, i64 %suffix)
  %maddr = and i64 %message, -8
  %mptr = inttoptr i64 %maddr to ptr
  call void @scute_raise(ptr %mptr)
  ret void
}

; scute_exception_group_bad_message raises CPython's TypeError for a non-str
; message, naming the value's type.
define internal void @scute_exception_group_bad_message(i64 %value) {
entry:
  %typename = call i64 @scute_match_value_type_name(i64 %value)
  %prefixp = ptrtoint ptr @@MSGPREFIX@@ to i64
  %prefix = or i64 %prefixp, 4
  %message = call i64 @scute_str_concat(i64 %prefix, i64 %typename)
  %maddr = and i64 %message, -8
  %mptr = inttoptr i64 %maddr to ptr
  call void @scute_raise(ptr %mptr)
  ret void
}

; scute_exception_group_nest_error raises the "Cannot nest BaseExceptions"
; TypeError. The exact ExceptionGroup names itself; a subclass is named.
define internal void @scute_exception_group_nest_error(i64 %class) {
entry:
  %eg = call i64 @scute_exception_type_ExceptionGroup()
  %same = icmp eq i64 %class, %eg
  br i1 %same, label %fixed, label %named
fixed:
  call void @scute_raise(ptr @@NESTFIXED@@)
  ret void
named:
  %caddr = and i64 %class, -8
  %cptr = inttoptr i64 %caddr to ptr
  %namep = getelementptr i64, ptr %cptr, i64 1
  %name = load i64, ptr %namep
  %prefixp = ptrtoint ptr @@NESTPREFIX@@ to i64
  %prefix = or i64 %prefixp, 4
  %p2 = call i64 @scute_str_concat(i64 %prefix, i64 %name)
  %suffixp = ptrtoint ptr @@NESTSLJ@@ to i64
  %suffix = or i64 %suffixp, 4
  %message = call i64 @scute_str_concat(i64 %p2, i64 %suffix)
  %maddr = and i64 %message, -8
  %mptr = inttoptr i64 %maddr to ptr
  call void @scute_raise(ptr %mptr)
  ret void
}

; scute_exception_group_construct implements BaseExceptionGroup.__new__ plus
; the class call's __init__ step.
define internal i64 @scute_exception_group_construct(i64 %class, i32 %argc, ptr %argv, i64 %kwdict) {
entry:
  %kwcount = call i64 @scute_dict_len_raw(i64 %kwdict)
  %haskw = icmp ne i64 %kwcount, 0
  br i1 %haskw, label %badkw, label %arity
badkw:
  call void @scute_raise(ptr @@NOKW@@)
  ret i64 3
arity:
  %ok = icmp eq i32 %argc, 2
  br i1 %ok, label %checkmessage, label %badarity
badarity:
  call void @scute_raise(ptr @@ARITY@@)
  ret i64 3
checkmessage:
  %msgp = getelementptr i64, ptr %argv, i64 0
  %message = load i64, ptr %msgp
  %msgtag = and i64 %message, 7
  %isstr = icmp eq i64 %msgtag, @@TAGSTR@@
  br i1 %isstr, label %checkseq, label %badmessage
badmessage:
  call void @scute_exception_group_bad_message(i64 %message)
  ret i64 3
checkseq:
  %seqp = getelementptr i64, ptr %argv, i64 1
  %seq = load i64, ptr %seqp
  %seqtag = and i64 %seq, 7
  %islist = icmp eq i64 %seqtag, 6
  %istuple = icmp eq i64 %seqtag, 7
  %isseq = or i1 %islist, %istuple
  br i1 %isseq, label %normalize, label %badseq
badseq:
  call void @scute_raise(ptr @@SEQTYPE@@)
  ret i64 3
normalize:
  %children = call i64 @scute_tuple_from_iterable(i64 %seq)
  %caddr = and i64 %children, -8
  %cptr = inttoptr i64 %caddr to ptr
  %count = load i64, ptr %cptr
  %empty = icmp eq i64 %count, 0
  br i1 %empty, label %badempty, label %validate
badempty:
  call void @scute_raise(ptr @@BADEMPTY@@)
  ret i64 3
validate:
  %excclass = call i64 @scute_exception_type_Exception()
  br label %loop
loop:
  %i = phi i64 [ 0, %validate ], [ %nexti, %next ]
  %nested = phi i64 [ 0, %validate ], [ %nested2, %next ]
  %done = icmp sge i64 %i, %count
  br i1 %done, label %decide, label %element
element:
  %off = add i64 %i, 1
  %ep = getelementptr i64, ptr %cptr, i64 %off
  %elem = load i64, ptr %ep
  %resolved = call i64 @scute_exception_resolve_raw(i64 %elem)
  %invalid = icmp eq i64 %resolved, 0
  br i1 %invalid, label %baditem, label %classify
baditem:
  call void @scute_exception_group_bad_item(i64 %i)
  ret i64 3
classify:
  %raddr = and i64 %resolved, -8
  %rptr = inttoptr i64 %raddr to ptr
  %classp = getelementptr i64, ptr %rptr, i64 2
  %elemclass = load i64, ptr %classp
  %matches = call i64 @scute_type_matches(i64 %elemclass, i64 %excclass)
  %nonbase = icmp eq i64 %matches, 0
  %nonbase64 = zext i1 %nonbase to i64
  %nested2 = or i64 %nested, %nonbase64
  br label %next
next:
  %nexti = add i64 %i, 1
  br label %loop
decide:
  %base = call i64 @scute_exception_type_BaseExceptionGroup()
  %isbasegroup = icmp eq i64 %class, %base
  %egroup = call i64 @scute_exception_type_ExceptionGroup()
  %isexactgroup = icmp eq i64 %class, %egroup
  %hasnested = icmp ne i64 %nested, 0
  br i1 %isexactgroup, label %exact_group, label %check_base
exact_group:
  br i1 %hasnested, label %nestbad, label %build
check_base:
  br i1 %isbasegroup, label %base_group, label %subclass_group
base_group:
  %promote = icmp eq i64 %nested, 0
  br i1 %promote, label %promote_group, label %build
promote_group:
  br label %build
subclass_group:
  br i1 %hasnested, label %subclass_check, label %build
subclass_check:
  %isegsub = call i64 @scute_type_matches(i64 %class, i64 %egroup)
  %badsub = icmp ne i64 %isegsub, 0
  br i1 %badsub, label %nestbad, label %build
nestbad:
  call void @scute_exception_group_nest_error(i64 %class)
  ret i64 3
build:
  %builtclass = phi i64 [ %class, %exact_group ], [ %class, %base_group ], [ %egroup, %promote_group ], [ %class, %subclass_group ], [ %class, %subclass_check ]
  %inst = call i64 @scute_exception_group_build(i64 %builtclass, i64 %message, i64 %seq, i64 %children)
  %ignored = call i64 @scute_exception_call_init(i64 %inst, i64 %builtclass, i32 %argc, ptr %argv, i64 %kwdict)
  ret i64 %inst
}

; scute_exception_derive builds the same-message group CPython's derive
; produces, and copies the state exceptiongroup_subset carries over: cause,
; traceback, context and an independent notes list.
define internal i64 @scute_exception_derive(i64 %orig, i64 %excs) {
entry:
  %msg = call i64 @scute_exception_group_message(i64 %orig)
  %children = call i64 @scute_tuple_from_iterable(i64 %excs)
  %o = call i64 @scute_exception_is_exception_group(i64 %orig)
  %has_eg = icmp ne i64 %o, 0
  br i1 %has_eg, label %use_eg, label %use_base
use_eg:
  %eg = call i64 @scute_exception_type_ExceptionGroup()
  br label %build
use_base:
  %bg = call i64 @scute_exception_type_BaseExceptionGroup()
  br label %build
build:
  %class = phi i64 [ %eg, %use_eg ], [ %bg, %use_base ]
  %derived = call i64 @scute_exception_group_build(i64 %class, i64 %msg, i64 %excs, i64 %children)
  %oaddr = and i64 %orig, -8
  %optr = inttoptr i64 %oaddr to ptr
  %daddr = and i64 %derived, -8
  %dptr = inttoptr i64 %daddr to ptr
  br label %copy
copy:
  %word = phi i64 [ 4, %build ], [ %nextword, %advance ]
  %last = icmp sgt i64 %word, 9
  br i1 %last, label %notes, label %copyword
copyword:
  ; Words 4 (cause), 5 (traceback), 7 (context) and 9 (notes) are copied; 8 is
  ; __suppress_context__, which derive does not carry because setting a cause
  ; always sets it. Word 6 (the instance dict) starts empty.
  %skip8 = icmp eq i64 %word, 8
  br i1 %skip8, label %advance, label %doword
doword:
  %srcp = getelementptr i64, ptr %optr, i64 %word
  %value = load i64, ptr %srcp
  %dstp = getelementptr i64, ptr %dptr, i64 %word
  store i64 %value, ptr %dstp
  br label %advance
advance:
  %nextword = add i64 %word, 1
  br label %copy
notes:
  %notesp = getelementptr i64, ptr %dptr, i64 9
  %notesv = load i64, ptr %notesp
  %hasnotes = icmp ne i64 %notesv, 3
  br i1 %hasnotes, label %notes_copy, label %done
notes_copy:
  %copied = call i64 @scute_list_from_iterable(i64 %notesv)
  store i64 %copied, ptr %notesp
  br label %done
done:
  ret i64 %derived
}

; scute_exception_star_type_valid enforces CPython's rule that an except*
; clause cannot name a BaseExceptionGroup subclass (or a tuple containing one):
; groups are matched structurally by except* itself, never by an explicit
; ExceptionGroup clause. Invalid non-class operands are left to the match
; helper so the diagnostic is the shared one.
define internal i64 @scute_exception_star_type_valid(i64 %type) {
entry:
  %tag = and i64 %type, 7
  %istuple = icmp eq i64 %tag, 7
  br i1 %istuple, label %tuple, label %single
single:
  %ok = call i64 @scute_is_exception_class(i64 %type)
  %okb = icmp ne i64 %ok, 0
  br i1 %okb, label %check, label %valid
tuple:
  %taddr = and i64 %type, -8
  %tptr = inttoptr i64 %taddr to ptr
  %tlen = load i64, ptr %tptr
  br label %loop
loop:
  %i = phi i64 [ 0, %tuple ], [ %next, %elemnext ]
  %done = icmp sge i64 %i, %tlen
  br i1 %done, label %valid, label %elem
elem:
  %off = add i64 %i, 1
  %ep = getelementptr i64, ptr %tptr, i64 %off
  %item = load i64, ptr %ep
  %iok = call i64 @scute_is_exception_class(i64 %item)
  %iokb = icmp ne i64 %iok, 0
  br i1 %iokb, label %checkitem, label %elemnext
checkitem:
  %base = call i64 @scute_exception_type_BaseExceptionGroup()
  %isgroup = call i64 @scute_type_matches(i64 %item, i64 %base)
  %baditem = icmp ne i64 %isgroup, 0
  br i1 %baditem, label %invalid, label %elemnext
elemnext:
  %next = add i64 %i, 1
  br label %loop
check:
  %base2 = call i64 @scute_exception_type_BaseExceptionGroup()
  %isgroup2 = call i64 @scute_type_matches(i64 %type, i64 %base2)
  %bad = icmp ne i64 %isgroup2, 0
  br i1 %bad, label %invalid, label %valid
invalid:
  call void @scute_raise(ptr @@STARGROUP@@)
  ret i64 0
valid:
  ret i64 1
}

; scute_exception_split implements BaseExceptionGroup.split for the except*
; lowering: a value matching the type is a full match (naked exceptions are
; wrapped in the matching group class), a non-matching group is split
; recursively, and a non-matching leaf is the remainder.
define internal { i64, i64 } @scute_exception_split(i64 %exc, i64 %type, i64 %wrap) {
entry:
  %valid = call i64 @scute_exception_star_type_valid(i64 %type)
  %validb = icmp ne i64 %valid, 0
  br i1 %validb, label %validate, label %fail
validate:
  %isgroup = call i64 @scute_exception_is_group(i64 %exc)
  %matches = call i64 @scute_exception_matches(i64 %exc, i64 %type)
  %pending = load i64, ptr @.scute_pending_exception
  %failed = icmp ne i64 %pending, 0
  br i1 %failed, label %fail, label %check
fail:
  %bad0 = insertvalue { i64, i64 } undef, i64 0, 0
  %bad1 = insertvalue { i64, i64 } %bad0, i64 0, 1
  ret { i64, i64 } %bad1
check:
  %full = icmp ne i64 %matches, 0
  br i1 %full, label %fullmatch, label %partial
fullmatch:
  ; A member of a group is returned as itself; only a naked top-level
  ; exception is wrapped in a fresh group, as CHECK_EG_MATCH does.
  %hasgroup = icmp ne i64 %isgroup, 0
  %dowrap = icmp ne i64 %wrap, 0
  %notdowrap = xor i1 %dowrap, true
  %keepself = or i1 %hasgroup, %notdowrap
  br i1 %keepself, label %selfmatch, label %wrapblock
selfmatch:
  %selfpair0 = insertvalue { i64, i64 } undef, i64 %exc, 0
  %selfpair1 = insertvalue { i64, i64 } %selfpair0, i64 3, 1
  ret { i64, i64 } %selfpair1
wrapblock:
  %wrapped = call i64 @scute_tuple_new(i64 1)
  call void @scute_tuple_init(i64 %wrapped, i64 0, i64 %exc)
  %emptyptr = ptrtoint ptr @@EMPTY@@ to i64
  %empty = or i64 %emptyptr, 4
  %group = call i64 @scute_exception_group_auto(i64 %empty, i64 %wrapped)
  %wrappair0 = insertvalue { i64, i64 } undef, i64 %group, 0
  %wrappair1 = insertvalue { i64, i64 } %wrappair0, i64 3, 1
  ret { i64, i64 } %wrappair1
partial:
  %hasgroup2 = icmp ne i64 %isgroup, 0
  br i1 %hasgroup2, label %splitgroup, label %nomatch
nomatch:
  %npair0 = insertvalue { i64, i64 } undef, i64 3, 0
  %npair1 = insertvalue { i64, i64 } %npair0, i64 %exc, 1
  ret { i64, i64 } %npair1
splitgroup:
  %matcheslist = call i64 @scute_list_new(i64 0)
  %restslist = call i64 @scute_list_new(i64 0)
  %matchslot = alloca i64
  %restslot = alloca i64
  store i64 %matcheslist, ptr %matchslot
  store i64 %restslist, ptr %restslot
  %children = call i64 @scute_exception_group_children(i64 %exc)
  %caddr = and i64 %children, -8
  %cptr = inttoptr i64 %caddr to ptr
  %count = load i64, ptr %cptr
  br label %loop
loop:
  %i = phi i64 [ 0, %splitgroup ], [ %next, %advance ]
  %done = icmp sge i64 %i, %count
  br i1 %done, label %finish, label %body
body:
  %off = add i64 %i, 1
  %ep = getelementptr i64, ptr %cptr, i64 %off
  %child = load i64, ptr %ep
  %pair = call { i64, i64 } @scute_exception_split(i64 %child, i64 %type, i64 0)
  %m = extractvalue { i64, i64 } %pair, 0
  %r = extractvalue { i64, i64 } %pair, 1
  %p = load i64, ptr @.scute_pending_exception
  %bad = icmp ne i64 %p, 0
  br i1 %bad, label %abort, label %record
record:
  %isnone_m = icmp eq i64 %m, 3
  br i1 %isnone_m, label %record_rest, label %append_m
append_m:
  %curm = load i64, ptr %matchslot
  %grownm = call i64 @scute_list_append_value(i64 %curm, i64 %m)
  store i64 %grownm, ptr %matchslot
  br label %record_rest
record_rest:
  %isnone_r = icmp eq i64 %r, 3
  br i1 %isnone_r, label %advance, label %append_r
append_r:
  %curr = load i64, ptr %restslot
  %grownr = call i64 @scute_list_append_value(i64 %curr, i64 %r)
  store i64 %grownr, ptr %restslot
  br label %advance
advance:
  %next = add i64 %i, 1
  br label %loop
abort:
  %ab0 = insertvalue { i64, i64 } undef, i64 0, 0
  %ab1 = insertvalue { i64, i64 } %ab0, i64 0, 1
  ret { i64, i64 } %ab1
finish:
  %finalm = load i64, ptr %matchslot
  %finalr = load i64, ptr %restslot
  %mcount = call i64 @scute_list_len_raw(i64 %finalm)
  %rempty = icmp eq i64 %mcount, 0
  %rcount = call i64 @scute_list_len_raw(i64 %finalr)
  %nempty = icmp eq i64 %rcount, 0
  br i1 %rempty, label %no_match_part, label %build_match
no_match_part:
  br label %bundle
build_match:
  %matchgroup = call i64 @scute_exception_derive(i64 %exc, i64 %finalm)
  br label %bundle
bundle:
  %matched = phi i64 [ 3, %no_match_part ], [ %matchgroup, %build_match ]
  br i1 %nempty, label %no_rest_part, label %build_rest
no_rest_part:
  br label %bundle_rest
build_rest:
  %restgroup = call i64 @scute_exception_derive(i64 %exc, i64 %finalr)
  br label %bundle_rest
bundle_rest:
  %rest = phi i64 [ 3, %no_rest_part ], [ %restgroup, %build_rest ]
  %out0 = insertvalue { i64, i64 } undef, i64 %matched, 0
  %out1 = insertvalue { i64, i64 } %out0, i64 %rest, 1
  ret { i64, i64 } %out1
}

; scute_exception_same_metadata compares the fields exceptiongroup_subset
; copies: notes, traceback, cause and context.
define internal i64 @scute_exception_same_metadata(i64 %a, i64 %b) {
entry:
  %aaddr = and i64 %a, -8
  %aptr = inttoptr i64 %aaddr to ptr
  %baddr = and i64 %b, -8
  %bptr = inttoptr i64 %baddr to ptr
  %acausep = getelementptr i64, ptr %aptr, i64 4
  %acause = load i64, ptr %acausep
  %bcausep = getelementptr i64, ptr %bptr, i64 4
  %bcause = load i64, ptr %bcausep
  %c0 = icmp eq i64 %acause, %bcause
  %atbp = getelementptr i64, ptr %aptr, i64 5
  %atb = load i64, ptr %atbp
  %btbp = getelementptr i64, ptr %bptr, i64 5
  %btb = load i64, ptr %btbp
  %c1 = icmp eq i64 %atb, %btb
  %actxp = getelementptr i64, ptr %aptr, i64 7
  %actx = load i64, ptr %actxp
  %bctxp = getelementptr i64, ptr %bptr, i64 7
  %bctx = load i64, ptr %bctxp
  %c2 = icmp eq i64 %actx, %bctx
  %anotesp = getelementptr i64, ptr %aptr, i64 9
  %anotes = load i64, ptr %anotesp
  %bnotesp = getelementptr i64, ptr %bptr, i64 9
  %bnotes = load i64, ptr %bnotesp
  %c3 = icmp eq i64 %anotes, %bnotes
  %all0 = and i1 %c0, %c1
  %all1 = and i1 %all0, %c2
  %all2 = and i1 %all1, %c3
  %result = zext i1 %all2 to i64
  ret i64 %result
}

; scute_exception_leaf_ids appends the identity of every leaf below exc.
define internal i64 @scute_exception_leaf_ids(i64 %exc, i64 %ids) {
entry:
  %isgroup = call i64 @scute_exception_is_group(i64 %exc)
  %hasgroup = icmp ne i64 %isgroup, 0
  br i1 %hasgroup, label %group, label %leaf
leaf:
  %grown = call i64 @scute_list_append_value(i64 %ids, i64 %exc)
  ret i64 %grown
group:
  %children = call i64 @scute_exception_group_children(i64 %exc)
  %caddr = and i64 %children, -8
  %cptr = inttoptr i64 %caddr to ptr
  %count = load i64, ptr %cptr
  br label %loop
loop:
  %i = phi i64 [ 0, %group ], [ %next, %body ]
  %cur = phi i64 [ %ids, %group ], [ %cur2, %body ]
  %done = icmp sge i64 %i, %count
  br i1 %done, label %exit, label %body
body:
  %off = add i64 %i, 1
  %ep = getelementptr i64, ptr %cptr, i64 %off
  %child = load i64, ptr %ep
  %cur2 = call i64 @scute_exception_leaf_ids(i64 %child, i64 %cur)
  %next = add i64 %i, 1
  br label %loop
exit:
  ret i64 %cur
}

; scute_exception_ids_contains tests identity membership in a leaf-id list.
define internal i64 @scute_exception_ids_contains(i64 %ids, i64 %exc) {
entry:
  %addr = and i64 %ids, -8
  %ptr = inttoptr i64 %addr to ptr
  %count = load i64, ptr %ptr
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %cont ]
  %done = icmp sge i64 %i, %count
  br i1 %done, label %no, label %body
body:
  %off = add i64 %i, 2
  %ep = getelementptr i64, ptr %ptr, i64 %off
  %elem = load i64, ptr %ep
  %hit = icmp eq i64 %elem, %exc
  br i1 %hit, label %yes, label %cont
cont:
  %next = add i64 %i, 1
  br label %loop
yes:
  ret i64 1
no:
  ret i64 0
}

; scute_exception_project rebuilds the part of orig whose leaves are listed in
; ids, preserving the original nesting. It returns None when nothing matches.
define internal i64 @scute_exception_project(i64 %orig, i64 %ids) {
entry:
  %isgroup = call i64 @scute_exception_is_group(i64 %orig)
  %hasgroup = icmp ne i64 %isgroup, 0
  br i1 %hasgroup, label %group, label %leaf
leaf:
  %hit = call i64 @scute_exception_ids_contains(i64 %ids, i64 %orig)
  %found = icmp ne i64 %hit, 0
  br i1 %found, label %keep, label %drop
keep:
  ret i64 %orig
drop:
  ret i64 3
group:
  %children = call i64 @scute_exception_group_children(i64 %orig)
  %caddr = and i64 %children, -8
  %cptr = inttoptr i64 %caddr to ptr
  %count = load i64, ptr %cptr
  %empty = call i64 @scute_list_new(i64 0)
  br label %loop
loop:
  %i = phi i64 [ 0, %group ], [ %next, %nextblock ]
  %cur = phi i64 [ %empty, %group ], [ %cur3, %nextblock ]
  %done = icmp sge i64 %i, %count
  br i1 %done, label %exit, label %body
body:
  %off = add i64 %i, 1
  %ep = getelementptr i64, ptr %cptr, i64 %off
  %child = load i64, ptr %ep
  %sub = call i64 @scute_exception_project(i64 %child, i64 %ids)
  %isnone = icmp eq i64 %sub, 3
  br i1 %isnone, label %skip, label %append
append:
  %cur2 = call i64 @scute_list_append_value(i64 %cur, i64 %sub)
  br label %nextblock
skip:
  br label %nextblock
nextblock:
  %cur3 = phi i64 [ %cur2, %append ], [ %cur, %skip ]
  %next = add i64 %i, 1
  br label %loop
exit:
  %kept = call i64 @scute_list_len_raw(i64 %cur)
  %nonecount = icmp eq i64 %kept, 0
  br i1 %nonecount, label %none, label %derive
none:
  ret i64 3
derive:
  %made = call i64 @scute_exception_derive(i64 %orig, i64 %cur)
  ret i64 %made
}

; scute_exception_star_merge_args adapts the IR op's fixed argument array to
; the list-based merge helper.
define internal i64 @scute_exception_star_merge_args(i64 %orig, i64 %count, ptr %argv) {
entry:
  %cell = alloca i64
  %fresh = call i64 @scute_list_new(i64 0)
  store i64 %fresh, ptr %cell
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %body ]
  %done = icmp sge i64 %i, %count
  br i1 %done, label %exit, label %body
body:
  %srcp = getelementptr i64, ptr %argv, i64 %i
  %value = load i64, ptr %srcp
  call void @scute_list_append(ptr %cell, i64 %value)
  %next = add i64 %i, 1
  br label %loop
exit:
  %list = load i64, ptr %cell
  %result = call i64 @scute_exception_star_merge(i64 %orig, i64 %list)
  ret i64 %result
}

; scute_exception_star_merge implements _PyExc_PrepReraiseStar: split the
; clause results into re-raised parts (same metadata as orig) and newly raised
; exceptions, project the re-raised parts back into orig, and combine. A naked
; caught exception keeps CPython's simpler rule and returns its single clause
; result.
define internal i64 @scute_exception_star_merge(i64 %orig, i64 %excs) {
entry:
  %isgroup = call i64 @scute_exception_is_group(i64 %orig)
  %hasgroup = icmp ne i64 %isgroup, 0
  br i1 %hasgroup, label %grouped, label %naked
naked:
  %naddr = and i64 %excs, -8
  %nptr = inttoptr i64 %naddr to ptr
  %ncount = load i64, ptr %nptr
  br label %nloop
nloop:
  %ni = phi i64 [ 0, %naked ], [ %nnext, %ncont ]
  %ndone = icmp sge i64 %ni, %ncount
  br i1 %ndone, label %nempty, label %nbody
nbody:
  %noff = add i64 %ni, 2
  %nep = getelementptr i64, ptr %nptr, i64 %noff
  %nelem = load i64, ptr %nep
  %nisnone = icmp eq i64 %nelem, 3
  br i1 %nisnone, label %ncont, label %nreturn
ncont:
  %nnext = add i64 %ni, 1
  br label %nloop
nreturn:
  ret i64 %nelem
nempty:
  ret i64 3
grouped:
  %raised = call i64 @scute_list_new(i64 0)
  %reraised = call i64 @scute_list_new(i64 0)
  %raisedslot = alloca i64
  %reraisedslot = alloca i64
  store i64 %raised, ptr %raisedslot
  store i64 %reraised, ptr %reraisedslot
  %eaddr = and i64 %excs, -8
  %eptr = inttoptr i64 %eaddr to ptr
  %ecount = load i64, ptr %eptr
  br label %loop
loop:
  %i = phi i64 [ 0, %grouped ], [ %next, %advance ]
  %done = icmp sge i64 %i, %ecount
  br i1 %done, label %collect, label %body
body:
  %off = add i64 %i, 2
  %ep = getelementptr i64, ptr %eptr, i64 %off
  %elem = load i64, ptr %ep
  %isnone = icmp eq i64 %elem, 3
  br i1 %isnone, label %advance, label %classify
classify:
  %same = call i64 @scute_exception_same_metadata(i64 %elem, i64 %orig)
  %issame = icmp ne i64 %same, 0
  br i1 %issame, label %append_reraised, label %append_raised
append_reraised:
  %cur_r = load i64, ptr %reraisedslot
  %grown_r = call i64 @scute_list_append_value(i64 %cur_r, i64 %elem)
  store i64 %grown_r, ptr %reraisedslot
  br label %advance
append_raised:
  %cur_a = load i64, ptr %raisedslot
  %grown_a = call i64 @scute_list_append_value(i64 %cur_a, i64 %elem)
  store i64 %grown_a, ptr %raisedslot
  br label %advance
advance:
  %next = add i64 %i, 1
  br label %loop
collect:
  ; Collect leaf identities of the re-raised parts.
  %final_r = load i64, ptr %reraisedslot
  %rcount = call i64 @scute_list_len_raw(i64 %final_r)
  %final_raddr = and i64 %final_r, -8
  %final_rptr = inttoptr i64 %final_raddr to ptr
  %ids = call i64 @scute_list_new(i64 0)
  br label %idloop
idloop:
  %ii = phi i64 [ 0, %collect ], [ %iinext, %idbody ]
  %idcur = phi i64 [ %ids, %collect ], [ %idnext, %idbody ]
  %iddone = icmp sge i64 %ii, %rcount
  br i1 %iddone, label %project, label %idbody
idbody:
  %ioff = add i64 %ii, 2
  %iep = getelementptr i64, ptr %final_rptr, i64 %ioff
  %ielem = load i64, ptr %iep
  %idnext = call i64 @scute_exception_leaf_ids(i64 %ielem, i64 %idcur)
  %iinext = add i64 %ii, 1
  br label %idloop
project:
  %proj = call i64 @scute_exception_project(i64 %orig, i64 %idcur)
  %raisedlist = load i64, ptr %raisedslot
  %raisedcount = call i64 @scute_list_len_raw(i64 %raisedlist)
  %zeroraised = icmp eq i64 %raisedcount, 0
  br i1 %zeroraised, label %only_projection, label %combine
only_projection:
  ret i64 %proj
combine:
  %projnone = icmp eq i64 %proj, 3
  br i1 %projnone, label %final, label %combine_proj
combine_proj:
  %withproj = call i64 @scute_list_append_value(i64 %raisedlist, i64 %proj)
  store i64 %withproj, ptr %raisedslot
  br label %final
final:
  %final_raised = load i64, ptr %raisedslot
  %final_count = call i64 @scute_list_len_raw(i64 %final_raised)
  %one = icmp eq i64 %final_count, 1
  br i1 %one, label %single, label %makegroup
single:
  %onlyone = call i64 @scute_list_get_raw(i64 %final_raised, i64 0)
  ret i64 %onlyone
makegroup:
  %emptyptr = ptrtoint ptr @@EMPTY@@ to i64
  %empty = or i64 %emptyptr, 4
  %group = call i64 @scute_exception_group_auto(i64 %empty, i64 %final_raised)
  ret i64 %group
}

; scute_exception_group_text_into renders str(group): the message, the child
; count and CPython's "(N sub-exception[s])" suffix.
define internal i64 @scute_exception_group_text_into(i64 %exc, ptr %buf, i64 %pos) {
entry:
  %msg = call i64 @scute_exception_group_message(i64 %exc)
  %p1 = call i64 @scute_repr_into(i64 %msg, i64 0, ptr %buf, i64 %pos, i64 0)
  %p2 = call i64 @scute_repr_cstr(ptr @@OPENPAREN@@, ptr %buf, i64 %p1)
  %count = call i64 @scute_exception_group_count(i64 %exc)
  %tagged = shl i64 %count, 3
  %num = or i64 %tagged, 1
  %p3 = call i64 @scute_repr_into(i64 %num, i64 0, ptr %buf, i64 %p2, i64 0)
  %p4 = call i64 @scute_repr_cstr(ptr @@SUBEXC@@, ptr %buf, i64 %p3)
  %plural = icmp sgt i64 %count, 1
  br i1 %plural, label %many, label %one
many:
  %p5 = call i64 @scute_repr_cstr(ptr @@PLURAL@@, ptr %buf, i64 %p4)
  br label %close
one:
  br label %close
close:
  %base = phi i64 [ %p5, %many ], [ %p4, %one ]
  %p6 = call i64 @scute_repr_cstr(ptr @@CLOSEPAREN@@, ptr %buf, i64 %base)
  ret i64 %p6
}

`
	replacer := strings.NewReplacer(
		"@@KIND@@", fmt.Sprintf("%d", containerKindException),
		"@@EXCEPTIONS@@", fmt.Sprintf("%d", exceptionWordExceptions),
		"@@TAGSTR@@", fmt.Sprintf("%d", tagStr),
		"@@ITEMPREFIX@@", e.str("ValueError: Item "),
		"@@ITEMSUFFIX@@", e.str(" of second argument (exceptions) is not an exception"),
		"@@MSGPREFIX@@", e.str("TypeError: BaseExceptionGroup.__new__() argument 1 must be str, not "),
		"@@NESTFIXED@@", e.str("TypeError: Cannot nest BaseExceptions in an ExceptionGroup"),
		"@@NESTPREFIX@@", e.str("TypeError: Cannot nest BaseExceptions in '"),
		"@@NESTSLJ@@", e.str("'"),
		"@@NOKW@@", e.str("TypeError: BaseExceptionGroup() takes no keyword arguments"),
		"@@ARITY@@", e.str("TypeError: BaseExceptionGroup.__new__() takes exactly 2 arguments"),
		"@@SEQTYPE@@", e.str("TypeError: second argument (exceptions) must be a sequence"),
		"@@BADEMPTY@@", e.str("ValueError: second argument (exceptions) must be a non-empty sequence"),
		"@@EMPTY@@", e.str(""),
		"@@OPENPAREN@@", e.str(" ("),
		"@@SUBEXC@@", e.str(" sub-exception"),
		"@@PLURAL@@", e.str("s"),
		"@@CLOSEPAREN@@", e.str(")"),
		"@@STARGROUP@@", e.str("TypeError: catching ExceptionGroup with except* is not allowed. Use except instead."),
	)
	e.out.WriteString(replacer.Replace(text))
}

// splitExceptionGroup lowers OpSplitExceptionGroup: split a caught value by a
// target type into the matching part and the remainder, each possibly None.
func (e *emitter) splitExceptionGroup(instr *ir.Instruction) error {
	if len(instr.Args) != 3 || len(instr.Results) != 2 {
		return fmt.Errorf("native: SPLIT_EXCEPTION_GROUP needs a value, a type, a wrap flag and two results")
	}
	value, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	typ, err := e.value(instr.Args[1])
	if err != nil {
		return err
	}
	wrap, err := e.value(instr.Args[2])
	if err != nil {
		return err
	}
	pair := e.temp()
	e.line("  %s = call { i64, i64 } @scute_exception_split(i64 %s, i64 %s, i64 %s)", pair, value, typ, wrap)
	matched := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 0", matched, pair)
	rest := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 1", rest, pair)
	e.defineResult(instr.Results[0].ID, "i64 "+matched)
	e.defineResult(instr.Results[1].ID, "i64 "+rest)
	return nil
}

// mergeExceptionGroup lowers OpMergeExceptionGroup: combine the original caught
// exception with the per-clause results into the exception (or None) a
// try/except* statement must raise when it finishes.
func (e *emitter) mergeExceptionGroup(instr *ir.Instruction) error {
	if len(instr.Args) < 2 || len(instr.Results) != 1 {
		return fmt.Errorf("native: MERGE_EXCEPTION_GROUP needs a caught exception, clause results and one result")
	}
	original, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	count := len(instr.Args) - 1
	array := e.temp()
	e.line("  %s = alloca i64, i32 %d", array, count)
	for index, arg := range instr.Args[1:] {
		value, err := e.value(arg)
		if err != nil {
			return err
		}
		slot := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i32 %d", slot, array, index)
		e.line("  store i64 %s, ptr %s", value, slot)
	}
	merged := e.temp()
	e.line("  %s = call i64 @scute_exception_star_merge_args(i64 %s, i64 %d, ptr %s)",
		merged, original, count, array)
	e.defineResult(instr.Results[0].ID, "i64 "+merged)
	return nil
}
