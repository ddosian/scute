package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// User-defined types and instances emitted as target-independent LLVM IR.
//
// Type and instance values are boxed objects (tag 0). The layouts are:
//
//	type:     [kind = 15][name][bases][dict][total slots][mro][flags][slot base][layout root][metaclass]
//	instance: [kind = 16][type][dict or 0][slot0]...[slotN]
//
// `name` is a tagged string; `bases` is a tagged list; `dict` is a tagged
// dictionary holding the class or instance namespace; `mro` is an internal
// tagged list of types (see inheritance_ir.go); `flags` bit 0 records whether
// instances carry a general dictionary; `slot base` is the number of slot words
// inherited from the bases; `layout root` identifies the class that owns the
// current slot layout, which is what detects incompatible multiple-inheritance
// slot layouts. Dictionaries may grow by leaving a superseded record at the old
// address, so every helper resolves the pointer before use and the stable
// tagged alias may be kept anywhere.
//
// P7.06 added method binding: reading a function-valued class attribute through
// an instance returns a bound method (kind 17, see bound_method_ir.go), while
// reading it through the class returns the raw function.
//
// P7.07 adds the descriptor protocol (see descriptor_ir.go). Instance lookup
// consults a data descriptor in the class dictionary before the instance
// dictionary, then the instance dictionary, then non-data descriptors and plain
// class values, and finally the __getattr__ hook. Assignment and deletion call
// __setattr__/__delattr__ when the class defines them, then a data descriptor
// __set__/__delete__, then the instance dictionary. Classes with __slots__ have
// a slot count in the type object; their instances carry fixed slot words and
// no general dictionary. P7.08 makes every class lookup walk the C3 MRO, so the
// attribute, descriptor, operator and __init__ protocols inherit as in CPython.
//
// P7.11 adds __getattribute__ interception and the __dict__/__class__ instance
// and type attributes; the type objects themselves live in type_object_ir.go
// and the dynamic-attribute builtins in introspection_ir.go.

func (e *emitter) emitObjectSupport(m containerMessages) {
	e.emitInheritanceSupport(m)
	e.emitTypeSupport(m)
	e.emitDescriptorSupport(m)
	e.emitMetaclassSupport(m)
}

func (e *emitter) emitTypeSupport(m containerMessages) {
	e.emitTypeConstructors(m)
	e.emitAttrGet(m)
	e.emitAttrSet(m)
	e.emitAttrDelete(m)
	e.emitClassCall(m)
}

func (e *emitter) emitTypeConstructors(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_module_new builds a module object: [kind][name][dict].
define internal i64 @scute_module_new(i64 %%name, i64 %%dict) {
entry:
  %%ptr = call ptr @scute_alloc_words(i64 3)
  store i64 %d, ptr %%ptr
  %%namep = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%name, ptr %%namep
  %%dictp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%dict, ptr %%dictp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

; scute_module_set_attr adds or replaces one module dictionary entry. Imported
; submodules attach themselves to their parent package through this helper, and
; module finalization uses it so those attachments survive. Dictionaries may
; grow by allocating a replacement, so the live pointer is written back.
define internal void @scute_module_set_attr(i64 %%module, i64 %%key, i64 %%value) {
entry:
  %%tag = and i64 %%module, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%object, label %%bad
object:
  %%addr = and i64 %%module, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%ismodule = icmp eq i64 %%kind, %d
  br i1 %%ismodule, label %%set, label %%bad
set:
  %%dp = getelementptr i64, ptr %%ptr, i64 2
  %%dict = load i64, ptr %%dp
  %%live = call i64 @scute_dict_put(i64 %%dict, i64 %%key, i64 %%value)
  store i64 %%live, ptr %%dp
  ret void
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_module_get_optional reads one module dictionary entry without raising.
; The first result word is 1 when the key is present, 0 when absent; the second
; is the value (None when absent). From-imports use it to try the package
; attribute before importing a submodule of the same name.
define internal { i64, i64 } @scute_module_get_optional(i64 %%module, i64 %%key) {
entry:
  %%tag = and i64 %%module, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%object, label %%bad
object:
  %%addr = and i64 %%module, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%ismodule = icmp eq i64 %%kind, %d
  br i1 %%ismodule, label %%lookup, label %%bad
lookup:
  %%dp = getelementptr i64, ptr %%ptr, i64 2
  %%dict = load i64, ptr %%dp
  %%live = call i64 @scute_resolve_boxed(i64 %%dict)
  %%idx = call i64 @scute_dict_find_index(i64 %%live, i64 %%key)
  %%missing = icmp slt i64 %%idx, 0
  br i1 %%missing, label %%absent, label %%found
found:
  %%value = call i64 @scute_dict_get(i64 %%live, i64 %%key)
  %%p0 = insertvalue { i64, i64 } undef, i64 1, 0
  %%p1 = insertvalue { i64, i64 } %%p0, i64 %%value, 1
  ret { i64, i64 } %%p1
absent:
  %%a0 = insertvalue { i64, i64 } undef, i64 0, 0
  %%a1 = insertvalue { i64, i64 } %%a0, i64 %d, 1
  ret { i64, i64 } %%a1
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_type_new allocates a standalone type with no bases and an MRO of just
; itself. BUILD_CLASS uses scute_type_build instead; this constructor serves the
; synthetic "type" and "object" singletons.
define internal i64 @scute_type_new(i64 %%name, i64 %%bases, i64 %%dict) {
entry:
  %%ptr = call ptr @scute_alloc_words(i64 10)
  store i64 %d, ptr %%ptr
  %%namep = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%name, ptr %%namep
  %%basesp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%bases, ptr %%basesp
  %%dictp = getelementptr i64, ptr %%ptr, i64 3
  store i64 %%dict, ptr %%dictp
  %%slotsp = getelementptr i64, ptr %%ptr, i64 4
  store i64 0, ptr %%slotsp
  %%flagsp = getelementptr i64, ptr %%ptr, i64 6
  store i64 1, ptr %%flagsp
  %%basep = getelementptr i64, ptr %%ptr, i64 7
  store i64 0, ptr %%basep
  %%rootp = getelementptr i64, ptr %%ptr, i64 8
  store i64 0, ptr %%rootp
  %%metap = getelementptr i64, ptr %%ptr, i64 9
  store i64 0, ptr %%metap
  %%addr = ptrtoint ptr %%ptr to i64
  %%mro = call i64 @scute_mro_one(i64 %%addr)
  %%mrop = getelementptr i64, ptr %%ptr, i64 5
  store i64 %%mro, ptr %%mrop
  ret i64 %%addr
}

; scute_instance_new allocates an instance. Type word 4 is the total number of
; trailing slot words (inherited plus own); type word 6 bit 0 records whether the
; instance also carries a general dictionary. An unset slot is the -1 sentinel.
define internal i64 @scute_instance_new(i64 %%type) {
entry:
  %%taddr = and i64 %%type, -8
  %%tptr = inttoptr i64 %%taddr to ptr
  %%slotsp = getelementptr i64, ptr %%tptr, i64 4
  %%slots = load i64, ptr %%slotsp
  %%flagsp = getelementptr i64, ptr %%tptr, i64 6
  %%flags = load i64, ptr %%flagsp
  %%dictbit = and i64 %%flags, 1
  %%hasdict = icmp ne i64 %%dictbit, 0
  %%words = add i64 %%slots, 3
  %%ptr = call ptr @scute_alloc_words(i64 %%words)
  store i64 %d, ptr %%ptr
  %%typep = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%type, ptr %%typep
  %%dictp = getelementptr i64, ptr %%ptr, i64 2
  br i1 %%hasdict, label %%make_dict, label %%init_slots
make_dict:
  %%dict = call i64 @scute_dict_new(i64 0)
  store i64 %%dict, ptr %%dictp
  br label %%slots_ready
init_slots:
  store i64 0, ptr %%dictp
  br label %%slots_ready
slots_ready:
  br label %%slot_loop
slot_loop:
  %%i = phi i64 [ 0, %%slots_ready ], [ %%next, %%slot_body ]
  %%done = icmp sge i64 %%i, %%slots
  br i1 %%done, label %%built, label %%slot_body
slot_body:
  %%off = add i64 %%i, 3
  %%vp = getelementptr i64, ptr %%ptr, i64 %%off
  store i64 -1, ptr %%vp
  %%next = add i64 %%i, 1
  br label %%slot_loop
built:
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

; scute_type_lookup_optional searches a type's C3 MRO for a key. The first
; result word is 1 when the key was found, 0 otherwise; the second is the value
; (None when absent). The MRO starts with the type itself, so own-class entries
; win exactly as before P7.08.
define internal { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%key) {
entry:
  %%tag = and i64 %%type, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%bad
check:
  %%addr = and i64 %%type, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%istype = icmp eq i64 %%kind, %d
  br i1 %%istype, label %%walk, label %%bad
walk:
  %%mrop = getelementptr i64, ptr %%ptr, i64 5
  %%mro = load i64, ptr %%mrop
  %%len = call i64 @scute_list_len_raw(i64 %%mro)
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%walk ], [ %%next, %%continue ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%absent, label %%body
body:
  %%class = call i64 @scute_list_get_raw(i64 %%mro, i64 %%i)
  %%caddr = and i64 %%class, -8
  %%cptr = inttoptr i64 %%caddr to ptr
  %%dp = getelementptr i64, ptr %%cptr, i64 3
  %%dict = load i64, ptr %%dp
  %%live = call i64 @scute_resolve_boxed(i64 %%dict)
  %%index = call i64 @scute_dict_find_index(i64 %%live, i64 %%key)
  %%missing = icmp slt i64 %%index, 0
  br i1 %%missing, label %%continue, label %%found
continue:
  %%next = add i64 %%i, 1
  br label %%loop
found:
  %%value = call i64 @scute_dict_get(i64 %%live, i64 %%key)
  %%p0 = insertvalue { i64, i64 } undef, i64 1, 0
  %%p1 = insertvalue { i64, i64 } %%p0, i64 %%value, 1
  ret { i64, i64 } %%p1
absent:
  %%a0 = insertvalue { i64, i64 } undef, i64 0, 0
  %%a1 = insertvalue { i64, i64 } %%a0, i64 %d, 1
  ret { i64, i64 } %%a1
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}
`,
		containerKindModule,
		containerKindModule, e.str("TypeError: module attribute target is not a module"),
		containerKindModule, tagNone, m.attrMissing,
		containerKindType,
		containerKindInstance,
		containerKindType, tagNone, m.notAType)
}

func (e *emitter) emitAttrGet(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_attr_get(i64 %%obj, i64 %%key) {
entry:
  %%gap = ptrtoint ptr %s to i64
  %%getattrkey = or i64 %%gap, %d
  %%ghp = ptrtoint ptr %s to i64
  %%hookkey = or i64 %%ghp, %d
  %%dictp = ptrtoint ptr %s to i64
  %%dictkey = or i64 %%dictp, %d
  %%classp = ptrtoint ptr %s to i64
  %%classkey = or i64 %%classp, %d
  %%attrp = ptrtoint ptr %s to i64
  %%attrname = or i64 %%attrp, %d
  %%tag = and i64 %%obj, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%object, label %%bad
object:
  %%addr = and i64 %%obj, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isinst = icmp eq i64 %%kind, %d
  br i1 %%isinst, label %%instance, label %%checktype
checktype:
  %%istype = icmp eq i64 %%kind, %d
  br i1 %%istype, label %%type_lookup, label %%checkgen
checkgen:
  %%isgen = icmp eq i64 %%kind, %d
  br i1 %%isgen, label %%gen_attr, label %%checkagen
checkagen:
  %%isagen = icmp eq i64 %%kind, %d
  br i1 %%isagen, label %%agen_attr, label %%checkcoro
checkcoro:
  %%iscoro = icmp eq i64 %%kind, %d
  br i1 %%iscoro, label %%coro_attr, label %%checkexc
checkexc:
  %%isexc = icmp eq i64 %%kind, %d
  br i1 %%isexc, label %%exception_attr, label %%checkmodule
checkmodule:
  %%ismodule = icmp eq i64 %%kind, %d
  br i1 %%ismodule, label %%module_lookup, label %%checkfile
checkfile:
  ; containerKindFile = 36
  %%isfile = icmp eq i64 %%kind, 36
  br i1 %%isfile, label %%file_attr, label %%checkstat
checkstat:
  ; containerKindStat = 37
  %%isstat = icmp eq i64 %%kind, 37
  br i1 %%isstat, label %%stat_attr, label %%checkproperty
file_attr:
  %%fileattr = call i64 @scute_file_attr_get(i64 %%obj, i64 %%key)
  ret i64 %%fileattr
stat_attr:
  %%statattr = call i64 @scute_stat_attr(i64 %%obj, i64 %%key)
  ret i64 %%statattr
module_lookup:
  %%ismoduledict = icmp eq i64 %%key, %%dictkey
  br i1 %%ismoduledict, label %%module_return_dict, label %%module_find
module_return_dict:
  %%mddp = getelementptr i64, ptr %%ptr, i64 2
  %%mddict = load i64, ptr %%mddp
  %%mdlive = call i64 @scute_resolve_boxed(i64 %%mddict)
  ret i64 %%mdlive
module_find:
  %%mdp = getelementptr i64, ptr %%ptr, i64 2
  %%mdict = load i64, ptr %%mdp
  %%mlive = call i64 @scute_resolve_boxed(i64 %%mdict)
  %%midx = call i64 @scute_dict_find_index(i64 %%mlive, i64 %%key)
  %%mmissing = icmp slt i64 %%midx, 0
  br i1 %%mmissing, label %%missing_attr, label %%module_found
module_found:
  %%mvalue = call i64 @scute_dict_get(i64 %%mlive, i64 %%key)
  ret i64 %%mvalue
exception_attr:
  ; P7.14: kind 18 values are always instances. args, __cause__, __class__ and
  ; __dict__ come from the fixed layout; every other name runs the class
  ; descriptor/instance-dictionary protocol through scute_exception_attr_get.
  %%argsptr = ptrtoint ptr %s to i64
  %%argskey = or i64 %%argsptr, %d
  %%isargs = icmp eq i64 %%key, %%argskey
  br i1 %%isargs, label %%exc_args_ok, label %%exc_cause_check
exc_args_ok:
  %%excargsp = getelementptr i64, ptr %%ptr, i64 3
  %%excargs = load i64, ptr %%excargsp
  ret i64 %%excargs
exc_cause_check:
  %%causeptr = ptrtoint ptr %s to i64
  %%causekey = or i64 %%causeptr, %d
  %%iscause = icmp eq i64 %%key, %%causekey
  br i1 %%iscause, label %%exc_cause_ok, label %%exc_class_check
exc_cause_ok:
  %%causep = getelementptr i64, ptr %%ptr, i64 4
  %%exc_cause = load i64, ptr %%causep
  ret i64 %%exc_cause
exc_class_check:
  %%isexcclass = icmp eq i64 %%key, %%classkey
  br i1 %%isexcclass, label %%exc_class_ok, label %%exc_context_check
exc_class_ok:
  %%excclassp = getelementptr i64, ptr %%ptr, i64 2
  %%excclass = load i64, ptr %%excclassp
  ret i64 %%excclass
exc_context_check:
  %%ctxptr = ptrtoint ptr %s to i64
  %%ctxkey = or i64 %%ctxptr, %d
  %%isctx = icmp eq i64 %%key, %%ctxkey
  br i1 %%isctx, label %%exc_context_ok, label %%exc_suppress_check
exc_context_ok:
  %%excctxp = getelementptr i64, ptr %%ptr, i64 7
  %%excctx = load i64, ptr %%excctxp
  %%ctxnone = icmp eq i64 %%excctx, 0
  %%ctxvalue = select i1 %%ctxnone, i64 3, i64 %%excctx
  ret i64 %%ctxvalue
exc_suppress_check:
  %%suppptr = ptrtoint ptr %s to i64
  %%suppkey = or i64 %%suppptr, %d
  %%issupp = icmp eq i64 %%key, %%suppkey
  br i1 %%issupp, label %%exc_suppress_ok, label %%exc_notes_check
exc_suppress_ok:
  %%excsuppp = getelementptr i64, ptr %%ptr, i64 8
  %%excsupp = load i64, ptr %%excsuppp
  %%supptrue = icmp ne i64 %%excsupp, 0
  %%suppvalue = select i1 %%supptrue, i64 %d, i64 %d
  ret i64 %%suppvalue
exc_notes_check:
  %%noteskeyptr = ptrtoint ptr %s to i64
  %%noteskey = or i64 %%noteskeyptr, %d
  %%isnotes = icmp eq i64 %%key, %%noteskey
  br i1 %%isnotes, label %%exc_notes_ok, label %%exc_message_check
exc_notes_ok:
  %%excnotesp = getelementptr i64, ptr %%ptr, i64 9
  %%excnotes = load i64, ptr %%excnotesp
  %%notesnone = icmp eq i64 %%excnotes, 3
  br i1 %%notesnone, label %%exc_fallback, label %%exc_notes_value
exc_notes_value:
  ret i64 %%excnotes
exc_message_check:
  %%msgkeyptr = ptrtoint ptr %s to i64
  %%msgkey = or i64 %%msgkeyptr, %d
  %%ismsg = icmp eq i64 %%key, %%msgkey
  br i1 %%ismsg, label %%exc_message_ok, label %%exc_exceptions_check
exc_message_ok:
  %%ismsggroup = call i64 @scute_exception_is_group(i64 %%obj)
  %%ismsgg = icmp ne i64 %%ismsggroup, 0
  br i1 %%ismsgg, label %%exc_message_group, label %%exc_fallback
exc_message_group:
  %%excmsgg = call i64 @scute_exception_group_message(i64 %%obj)
  ret i64 %%excmsgg
exc_exceptions_check:
  %%excskeyptr = ptrtoint ptr %s to i64
  %%excskey = or i64 %%excskeyptr, %d
  %%isexcs = icmp eq i64 %%key, %%excskey
  br i1 %%isexcs, label %%exc_exceptions_ok, label %%exc_dict_check
exc_exceptions_ok:
  %%isexcsgroup = call i64 @scute_exception_is_group(i64 %%obj)
  %%isexcsg = icmp ne i64 %%isexcsgroup, 0
  br i1 %%isexcsg, label %%exc_exceptions_group, label %%exc_fallback
exc_exceptions_group:
  %%excexcsp = call i64 @scute_exception_group_children(i64 %%obj)
  ret i64 %%excexcsp
exc_dict_check:
  %%isexcdict = icmp eq i64 %%key, %%dictkey
  br i1 %%isexcdict, label %%exc_dict_ok, label %%exc_value_check
exc_dict_ok:
  %%excdictp = getelementptr i64, ptr %%ptr, i64 6
  %%excdict = load i64, ptr %%excdictp
  %%excDictLive = call i64 @scute_resolve_boxed(i64 %%excdict)
  ret i64 %%excDictLive
exc_value_check:
  ; P7.23: StopIteration.value is args[0] when present and None otherwise,
  ; which is what a coroutine driver reads after catching StopIteration.
  %%valuekeyptr = ptrtoint ptr %s to i64
  %%valuekey = or i64 %%valuekeyptr, %d
  %%isvalue = icmp eq i64 %%key, %%valuekey
  br i1 %%isvalue, label %%exc_value_stop, label %%exc_fallback
exc_value_stop:
  %%stopclass = call i64 @scute_exception_type_StopIteration()
  %%isstop = call i64 @scute_exception_matches(i64 %%obj, i64 %%stopclass)
  %%isstopb = icmp ne i64 %%isstop, 0
  br i1 %%isstopb, label %%exc_value_get, label %%exc_fallback
exc_value_get:
  %%vargsp = getelementptr i64, ptr %%ptr, i64 3
  %%vargs = load i64, ptr %%vargsp
  %%vtpladdr = and i64 %%vargs, -8
  %%vtplptr = inttoptr i64 %%vtpladdr to ptr
  %%vtplcount = load i64, ptr %%vtplptr
  %%vhas = icmp sgt i64 %%vtplcount, 0
  br i1 %%vhas, label %%exc_value_first, label %%exc_value_none
exc_value_first:
  %%vfirstp = getelementptr i64, ptr %%vtplptr, i64 1
  %%vfirst = load i64, ptr %%vfirstp
  ret i64 %%vfirst
exc_value_none:
  ret i64 %d
exc_fallback:
  %%excvalue = call i64 @scute_exception_attr_get(i64 %%obj, i64 %%key)
  ret i64 %%excvalue
checkproperty:
  %%isprop = icmp eq i64 %%kind, %d
  br i1 %%isprop, label %%property_attr, label %%checksuper
checksuper:
  %%issuper = icmp eq i64 %%kind, %d
  br i1 %%issuper, label %%super_attr, label %%bad
super_attr:
  %%superresult = call i64 @scute_super_attr(i64 %%obj, i64 %%key)
  ret i64 %%superresult
property_attr:
  %%presult = call i64 @scute_prop_attr(i64 %%obj, i64 %%key)
  ret i64 %%presult
instance:
  %%tp = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%tp
  %%gapair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%getattrkey)
  %%gafound = extractvalue { i64, i64 } %%gapair, 0
  %%hasga = icmp ne i64 %%gafound, 0
  br i1 %%hasga, label %%getattribute, label %%instance_lookup
getattribute:
  ; __getattribute__ runs for every instance attribute read, before the normal
  ; descriptor/dictionary protocol and before __getattr__.
  %%gahook = extractvalue { i64, i64 } %%gapair, 1
  %%gaargv = alloca i64, i64 2
  store i64 %%obj, ptr %%gaargv
  %%gaarg1 = getelementptr i64, ptr %%gaargv, i64 1
  store i64 %%key, ptr %%gaarg1
  %%garesult = call i64 @scute_call_hook(i64 %%gahook, i32 2, ptr %%gaargv)
  %%gapending = load i64, ptr @.scute_pending_exception
  %%gafailed = icmp ne i64 %%gapending, 0
  br i1 %%gafailed, label %%getattribute_failed, label %%getattribute_done
getattribute_failed:
  %%isattrhit = call i64 @scute_pending_is_named(i64 %%attrname)
  %%isattr = icmp ne i64 %%isattrhit, 0
  br i1 %%isattr, label %%getattribute_fallback, label %%getattribute_done
getattribute_fallback:
  ; A raising __getattribute__ hands control to __getattr__, exactly as
  ; CPython's slot_tp_getattr_hook does. Without a __getattr__ hook the original
  ; AttributeError stays pending.
  %%hookpair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%hookkey)
  %%hookfound = extractvalue { i64, i64 } %%hookpair, 0
  %%hashook = icmp ne i64 %%hookfound, 0
  br i1 %%hashook, label %%getattribute_call_hook, label %%getattribute_done
getattribute_call_hook:
  store i64 0, ptr @.scute_pending_exception
  %%gavalue = call i64 @scute_instance_getattr_hook(i64 %%obj, i64 %%type, i64 %%key)
  ret i64 %%gavalue
getattribute_done:
  ret i64 %%garesult
instance_lookup:
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%key)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%classval = extractvalue { i64, i64 } %%pair, 1
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%check_data, label %%instance_dict
check_data:
  %%dk = call i64 @scute_descriptor_kind(i64 %%classval)
  %%isdata = icmp eq i64 %%dk, 1
  br i1 %%isdata, label %%data_get, label %%instance_dict
data_get:
  %%dvalue = call i64 @scute_descriptor_get(i64 %%classval, i64 %%obj, i64 %%type)
  %%dresult = call i64 @scute_descriptor_result(i64 %%dvalue, i64 %%obj, i64 %%type, i64 %%key)
  ret i64 %%dresult
instance_dict:
  %%dp = getelementptr i64, ptr %%ptr, i64 2
  %%dict = load i64, ptr %%dp
  %%nodict = icmp eq i64 %%dict, 0
  br i1 %%nodict, label %%class_value, label %%dict_lookup
dict_lookup:
  %%live = call i64 @scute_resolve_boxed(i64 %%dict)
  %%idx = call i64 @scute_dict_find_index(i64 %%live, i64 %%key)
  %%missing = icmp slt i64 %%idx, 0
  br i1 %%missing, label %%class_value, label %%instance_found
instance_found:
  %%value = call i64 @scute_dict_get(i64 %%live, i64 %%key)
  ret i64 %%value
class_value:
  %%has2 = icmp ne i64 %%found, 0
  br i1 %%has2, label %%class_descriptor, label %%fallback
class_descriptor:
  %%dk2 = call i64 @scute_descriptor_kind(i64 %%classval)
  %%isdesc = icmp ne i64 %%dk2, 0
  br i1 %%isdesc, label %%nondata_get, label %%plain_class
nondata_get:
  %%nvalue = call i64 @scute_descriptor_get(i64 %%classval, i64 %%obj, i64 %%type)
  %%nresult = call i64 @scute_descriptor_result(i64 %%nvalue, i64 %%obj, i64 %%type, i64 %%key)
  ret i64 %%nresult
plain_class:
  ret i64 %%classval
fallback:
  ; __dict__ and __class__ come from the instance's storage rather than a
  ; dictionary entry. A slotted instance has no __dict__, so the name falls
  ; through to __getattr__/AttributeError like any other missing attribute.
  %%isdictname = icmp eq i64 %%key, %%dictkey
  br i1 %%isdictname, label %%fallback_dict, label %%fallback_class
fallback_dict:
  %%fdp = getelementptr i64, ptr %%ptr, i64 2
  %%fdict = load i64, ptr %%fdp
  %%hasfdict = icmp ne i64 %%fdict, 0
  br i1 %%hasfdict, label %%return_fdict, label %%fallback_hook
return_fdict:
  %%flive = call i64 @scute_resolve_boxed(i64 %%fdict)
  ret i64 %%flive
fallback_class:
  %%isclassname = icmp eq i64 %%key, %%classkey
  br i1 %%isclassname, label %%return_fclass, label %%fallback_hook
return_fclass:
  ret i64 %%type
fallback_hook:
  %%hook = call i64 @scute_instance_getattr_hook(i64 %%obj, i64 %%type, i64 %%key)
  ret i64 %%hook
type_lookup:
  %%mrokeyptr = ptrtoint ptr %s to i64
  %%mrokey = or i64 %%mrokeyptr, %d
  %%ismro = icmp eq i64 %%key, %%mrokey
  br i1 %%ismro, label %%type_mro_value, label %%type_lookup_body
type_mro_value:
  %%mrovalue = call i64 @scute_type_mro_tuple(i64 %%obj)
  ret i64 %%mrovalue
type_lookup_body:
  %%pair2 = call { i64, i64 } @scute_type_lookup_optional(i64 %%obj, i64 %%key)
  %%found2 = extractvalue { i64, i64 } %%pair2, 0
  %%value2 = extractvalue { i64, i64 } %%pair2, 1
  %%hastype = icmp ne i64 %%found2, 0
  br i1 %%hastype, label %%type_value, label %%type_special
type_value:
  %%dk3 = call i64 @scute_descriptor_kind(i64 %%value2)
  %%isdesc3 = icmp ne i64 %%dk3, 0
  br i1 %%isdesc3, label %%type_descriptor, label %%type_plain
type_descriptor:
  %%tvalue = call i64 @scute_descriptor_get(i64 %%value2, i64 %d, i64 %%obj)
  ret i64 %%tvalue
type_plain:
  ret i64 %%value2
type_special:
  ; A type provides its namespace as __dict__ and itself as __class__.
  %%istypedict = icmp eq i64 %%key, %%dictkey
  br i1 %%istypedict, label %%type_return_dict, label %%type_check_class
type_return_dict:
  %%tsdp = getelementptr i64, ptr %%ptr, i64 3
  %%tsdict = load i64, ptr %%tsdp
  %%tslive = call i64 @scute_resolve_boxed(i64 %%tsdict)
  ret i64 %%tslive
type_check_class:
  %%istypeclass = icmp eq i64 %%key, %%classkey
  br i1 %%istypeclass, label %%type_return_class, label %%missing_attr
type_return_class:
  %%typeclass = call i64 @scute_type_metaclass(i64 %%obj)
  ret i64 %%typeclass
missing_attr:
  call void @scute_raise(ptr %s)
  ret i64 3
gen_attr:
  ; Generators expose the two state introspection attributes that do not need
  ; frame or code objects. gi_suspended is true only while paused at a yield;
  ; gi_running is true while the resume body is executing.
  %%gsstatep = getelementptr i64, ptr %%ptr, i64 1
  %%gsstate = load i64, ptr %%gsstatep
  %%gsrunp = getelementptr i64, ptr %%ptr, i64 6
  %%gsrun = load i64, ptr %%gsrunp
  %%gsuspkeyptr = ptrtoint ptr %s to i64
  %%gsuspkey = or i64 %%gsuspkeyptr, %d
  %%issusp = icmp eq i64 %%key, %%gsuspkey
  br i1 %%issusp, label %%gen_suspended, label %%gen_running_check
gen_suspended:
  %%gsstarted = icmp sgt i64 %%gsstate, 0
  %%gsidle = icmp eq i64 %%gsrun, 0
  %%gssusp = and i1 %%gsstarted, %%gsidle
  %%gssuspval = zext i1 %%gssusp to i64
  %%gssuspshift = shl i64 %%gssuspval, 3
  %%gssuspbool = or i64 %%gssuspshift, %d
  ret i64 %%gssuspbool
gen_running_check:
  %%gsrunkeyptr = ptrtoint ptr %s to i64
  %%gsrunkey = or i64 %%gsrunkeyptr, %d
  %%isrun = icmp eq i64 %%key, %%gsrunkey
  br i1 %%isrun, label %%gen_running_value, label %%gen_missing
gen_running_value:
  %%gsrunbool = icmp ne i64 %%gsrun, 0
  %%gsrunval = zext i1 %%gsrunbool to i64
  %%gsrunshift = shl i64 %%gsrunval, 3
  %%gsrunres = or i64 %%gsrunshift, %d
  ret i64 %%gsrunres
gen_missing:
  call void @scute_raise(ptr %s)
  ret i64 3
agen_attr:
  ; P7.24: an async generator implements __aiter__, __anext__, asend, aclose
  ; and the limited athrow form through the async iteration helper.
  %%agenpair = call { i64, i64 } @scute_async_generator_attr(i64 %%obj, i64 %%key)
  %%agenfound = extractvalue { i64, i64 } %%agenpair, 0
  %%agenhas = icmp ne i64 %%agenfound, 0
  br i1 %%agenhas, label %%agen_value, label %%agen_missing
agen_value:
  %%agenval = extractvalue { i64, i64 } %%agenpair, 1
  ret i64 %%agenval
agen_missing:
  call void @scute_raise(ptr %s)
  ret i64 3
coro_attr:
  ; P7.23: a coroutine exposes the narrow send method used by the documented
  ; protocol driver. Other coroutine attributes and throw/close are later
  ; milestones and stay explicit errors.
  %%corosendp = ptrtoint ptr %s to i64
  %%corosendkey = or i64 %%corosendp, %d
  %%iscorosend = icmp eq i64 %%key, %%corosendkey
  br i1 %%iscorosend, label %%coro_send, label %%coro_missing
coro_send:
  %%coromethod = call i64 @scute_coroutine_send_method(i64 %%obj)
  ret i64 %%coromethod
coro_missing:
  call void @scute_raise(ptr %s)
  ret i64 3
bad:
  call void @scute_raise(ptr %s)
  ret i64 3
}
`,
		e.str("__getattribute__"), tagStr,
		e.str("__getattr__"), tagStr,
		e.str("__dict__"), tagStr,
		e.str("__class__"), tagStr,
		e.str("AttributeError"), tagStr,
		containerKindInstance, containerKindType, containerKindGenerator, containerKindAsyncGenerator, containerKindCoroutine,
		containerKindException, containerKindModule,
		e.str(exceptionArgsName), tagStr,
		e.str("__cause__"), tagStr,
		e.str("__context__"), tagStr,
		e.str("__suppress_context__"), tagStr,
		(1<<3)|tagBool, tagBool,
		e.str("__notes__"), tagStr,
		e.str("message"), tagStr,
		e.str("exceptions"), tagStr,
		e.str("value"), tagStr, tagNone,
		containerKindProperty, containerKindSuper,
		e.str("__mro__"), tagStr,
		tagNone, m.attrMissing,
		e.str("gi_suspended"), tagStr, tagBool,
		e.str("gi_running"), tagStr, tagBool,
		m.genAttr,
		e.str("AttributeError: async generator object has no attribute"),
		e.str("send"), tagStr,
		e.str("AttributeError: coroutine object has no attribute"), m.attrMissing)
}

func (e *emitter) emitAttrSet(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal void @scute_attr_set(i64 %%obj, i64 %%key, i64 %%value) {
entry:
  %%sahookptr = ptrtoint ptr %s to i64
  %%setattrkey = or i64 %%sahookptr, %d
  %%dictptr = ptrtoint ptr %s to i64
  %%dictkey = or i64 %%dictptr, %d
  %%classptr = ptrtoint ptr %s to i64
  %%classkey = or i64 %%classptr, %d
  %%execargsptr = ptrtoint ptr %s to i64
  %%excargskey = or i64 %%execargsptr, %d
  %%exccauseptr = ptrtoint ptr %s to i64
  %%exccausekey = or i64 %%exccauseptr, %d
  %%excctxptr = ptrtoint ptr %s to i64
  %%excctxkey = or i64 %%excctxptr, %d
  %%excsuppptr = ptrtoint ptr %s to i64
  %%excsuppkey = or i64 %%excsuppptr, %d
  %%excnotesptr = ptrtoint ptr %s to i64
  %%excnoteskey = or i64 %%excnotesptr, %d
  %%excmsgptr = ptrtoint ptr %s to i64
  %%excmsgkey = or i64 %%excmsgptr, %d
  %%excexcskeyptr = ptrtoint ptr %s to i64
  %%excexcskey = or i64 %%excexcskeyptr, %d
  %%tag = and i64 %%obj, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%object, label %%bad
object:
  %%addr = and i64 %%obj, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isinst = icmp eq i64 %%kind, %d
  br i1 %%isinst, label %%instance, label %%checktype
checktype:
  %%istype = icmp eq i64 %%kind, %d
  br i1 %%istype, label %%type_set, label %%checkexc
checkexc:
  %%isexc = icmp eq i64 %%kind, %d
  br i1 %%isexc, label %%exception_set, label %%bad
instance:
  %%tp = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%tp
  %%hookpair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%setattrkey)
  %%hookfound = extractvalue { i64, i64 } %%hookpair, 0
  %%hashook = icmp ne i64 %%hookfound, 0
  br i1 %%hashook, label %%hook, label %%check_descriptor
hook:
  %%hookval = extractvalue { i64, i64 } %%hookpair, 1
  call void @scute_instance_setattr_hook(i64 %%obj, i64 %%hookval, i64 %%key, i64 %%value)
  ret void
check_descriptor:
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%key)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%maybe_descriptor, label %%instance_store
maybe_descriptor:
  %%classval = extractvalue { i64, i64 } %%pair, 1
  %%isdata = call i64 @scute_descriptor_data_set(i64 %%classval)
  %%data = icmp ne i64 %%isdata, 0
  br i1 %%data, label %%descriptor_set, label %%instance_store
descriptor_set:
  call void @scute_descriptor_set(i64 %%classval, i64 %%obj, i64 %%value)
  ret void
instance_store:
  ; __dict__ replaces the instance namespace and __class__ changes the real
  ; class; both bypass ordinary entry storage, so they are handled (or
  ; refused) explicitly instead of silently creating a shadowing entry.
  %%isdictname = icmp eq i64 %%key, %%dictkey
  br i1 %%isdictname, label %%replace_dict, label %%check_classname
check_classname:
  %%isclassname = icmp eq i64 %%key, %%classkey
  br i1 %%isclassname, label %%refuse_class_assign, label %%store_target
refuse_class_assign:
  call void @scute_raise(ptr %s)
  ret void
replace_dict:
  %%dp = getelementptr i64, ptr %%ptr, i64 2
  %%dict = load i64, ptr %%dp
  %%nodict = icmp eq i64 %%dict, 0
  br i1 %%nodict, label %%no_dict, label %%replace_check
replace_check:
  %%vt = and i64 %%value, 7
  %%vobj = icmp eq i64 %%vt, 0
  br i1 %%vobj, label %%replace_kind, label %%replace_bad
replace_kind:
  %%livedict = call i64 @scute_resolve_boxed(i64 %%value)
  %%vaddr = and i64 %%livedict, -8
  %%vptr = inttoptr i64 %%vaddr to ptr
  %%vkind = load i64, ptr %%vptr
  %%isdict = icmp eq i64 %%vkind, %d
  br i1 %%isdict, label %%replace_ok, label %%replace_bad
replace_ok:
  %%icrdprev = load i64, ptr @.scute_inline_cache_epoch
  %%icrdnext = add i64 %%icrdprev, 1
  store i64 %%icrdnext, ptr @.scute_inline_cache_epoch
  store i64 %%livedict, ptr %%dp
  ret void
replace_bad:
  call void @scute_raise(ptr %s)
  ret void
store_target:
  %%ndp = getelementptr i64, ptr %%ptr, i64 2
  %%ndict = load i64, ptr %%ndp
  %%hasnodict = icmp eq i64 %%ndict, 0
  br i1 %%hasnodict, label %%no_dict, label %%store
store:
  %%live = call i64 @scute_dict_put(i64 %%ndict, i64 %%key, i64 %%value)
  store i64 %%live, ptr %%ndp
  ret void
no_dict:
  call void @scute_rt_error(ptr %s)
  unreachable
exception_set:
  ; Exception instances keep args and __cause__ in fixed words, replace or
  ; refuse __dict__/__class__, and otherwise honour a data descriptor before
  ; storing into the attribute dictionary that an __init__ override can use.
  %%eisargs = icmp eq i64 %%key, %%excargskey
  br i1 %%eisargs, label %%exc_store_args, label %%exc_check_cause
exc_store_args:
  %%excargsaddr = getelementptr i64, ptr %%ptr, i64 3
  store i64 %%value, ptr %%excargsaddr
  ret void
exc_check_cause:
  %%eiscause = icmp eq i64 %%key, %%exccausekey
  br i1 %%eiscause, label %%exc_store_cause, label %%exc_check_context
exc_store_cause:
  %%exccauseaddr = getelementptr i64, ptr %%ptr, i64 4
  store i64 %%value, ptr %%exccauseaddr
  ; Setting __cause__ also sets __suppress_context__, like
  ; PyException_SetCause, including when the new cause is None.
  %%excsuppaddr = getelementptr i64, ptr %%ptr, i64 8
  store i64 1, ptr %%excsuppaddr
  ret void
exc_check_context:
  %%eisctx = icmp eq i64 %%key, %%excctxkey
  br i1 %%eisctx, label %%exc_store_context, label %%exc_check_suppress
exc_store_context:
  ; __context__ is an exception instance or None; None clears the slot.
  %%isctxnone = icmp eq i64 %%value, 3
  %%ctxraw = select i1 %%isctxnone, i64 0, i64 %%value
  %%excctxaddr = getelementptr i64, ptr %%ptr, i64 7
  store i64 %%ctxraw, ptr %%excctxaddr
  ret void
exc_check_suppress:
  %%eissupp = icmp eq i64 %%key, %%excsuppkey
  br i1 %%eissupp, label %%exc_store_suppress, label %%exc_check_notes
exc_store_suppress:
  %%suppraw = call i64 @scute_rt_truth(i64 %%value)
  %%excsuppp = getelementptr i64, ptr %%ptr, i64 8
  store i64 %%suppraw, ptr %%excsuppp
  ret void
exc_check_notes:
  %%eisnotes = icmp eq i64 %%key, %%excnoteskey
  br i1 %%eisnotes, label %%exc_store_notes, label %%exc_check_message
exc_store_notes:
  %%excnotesaddr = getelementptr i64, ptr %%ptr, i64 9
  store i64 %%value, ptr %%excnotesaddr
  ret void
exc_check_message:
  ; message and exceptions are READONLY members on a group; on a non-group the
  ; name falls through to the normal class/dict protocol.
  %%eismsg = icmp eq i64 %%key, %%excmsgkey
  %%eisexcs = icmp eq i64 %%key, %%excexcskey
  %%isgroupname = or i1 %%eismsg, %%eisexcs
  br i1 %%isgroupname, label %%exc_group_member, label %%exc_check_dict
exc_group_member:
  %%setgroup = call i64 @scute_exception_is_group(i64 %%obj)
  %%setgroupb = icmp ne i64 %%setgroup, 0
  br i1 %%setgroupb, label %%exc_readonly, label %%exc_check_dict
exc_readonly:
  call void @scute_raise_readonly()
  ret void
exc_check_dict:
  %%eisdictname = icmp eq i64 %%key, %%dictkey
  br i1 %%eisdictname, label %%exc_replace_dict, label %%exc_check_class
exc_check_class:
  %%eisclassname = icmp eq i64 %%key, %%classkey
  br i1 %%eisclassname, label %%refuse_class_assign, label %%exc_descriptor
exc_descriptor:
  %%exctp = getelementptr i64, ptr %%ptr, i64 2
  %%exctype = load i64, ptr %%exctp
  %%excpair = call { i64, i64 } @scute_type_lookup_optional(i64 %%exctype, i64 %%key)
  %%excfound = extractvalue { i64, i64 } %%excpair, 0
  %%exchas = icmp ne i64 %%excfound, 0
  br i1 %%exchas, label %%exc_maybe_descriptor, label %%exc_store_dict
exc_maybe_descriptor:
  %%excclassval = extractvalue { i64, i64 } %%excpair, 1
  %%excdata = call i64 @scute_descriptor_data_set(i64 %%excclassval)
  %%excintercept = icmp ne i64 %%excdata, 0
  br i1 %%excintercept, label %%exc_descriptor_set, label %%exc_store_dict
exc_descriptor_set:
  call void @scute_descriptor_set(i64 %%excclassval, i64 %%obj, i64 %%value)
  ret void
exc_store_dict:
  %%excdictp = getelementptr i64, ptr %%ptr, i64 6
  %%excdict = load i64, ptr %%excdictp
  %%exclive = call i64 @scute_dict_put(i64 %%excdict, i64 %%key, i64 %%value)
  store i64 %%exclive, ptr %%excdictp
  ret void
exc_replace_dict:
  %%excvt = and i64 %%value, 7
  %%excvobj = icmp eq i64 %%excvt, 0
  br i1 %%excvobj, label %%exc_replace_kind, label %%exc_replace_bad
exc_replace_kind:
  %%exclivedict = call i64 @scute_resolve_boxed(i64 %%value)
  %%excvaddr = and i64 %%exclivedict, -8
  %%excvptr = inttoptr i64 %%excvaddr to ptr
  %%excvkind = load i64, ptr %%excvptr
  %%excisdict = icmp eq i64 %%excvkind, %d
  br i1 %%excisdict, label %%exc_replace_ok, label %%exc_replace_bad
exc_replace_ok:
  %%icreprev = load i64, ptr @.scute_inline_cache_epoch
  %%icreneht = add i64 %%icreprev, 1
  store i64 %%icreneht, ptr @.scute_inline_cache_epoch
  %%excnewdictp = getelementptr i64, ptr %%ptr, i64 6
  store i64 %%exclivedict, ptr %%excnewdictp
  ret void
exc_replace_bad:
  call void @scute_raise(ptr %s)
  ret void
type_set:
  %%istypedict = icmp eq i64 %%key, %%dictkey
  br i1 %%istypedict, label %%type_dict_readonly, label %%type_check_class
type_dict_readonly:
  call void @scute_raise(ptr %s)
  ret void
type_check_class:
  %%istypeclass = icmp eq i64 %%key, %%classkey
  br i1 %%istypeclass, label %%refuse_class_assign, label %%type_mutability
type_mutability:
  ; Built-in type objects are immutable, like CPython's int and str.
  %%builtinraw = call i64 @scute_is_builtin_type(i64 %%obj)
  %%isbuiltin = icmp ne i64 %%builtinraw, 0
  br i1 %%isbuiltin, label %%type_readonly, label %%type_put
type_readonly:
  call void @scute_raise(ptr %s)
  ret void
type_put:
  %%tdp = getelementptr i64, ptr %%ptr, i64 3
  %%tdict = load i64, ptr %%tdp
  %%tlive = call i64 @scute_dict_put(i64 %%tdict, i64 %%key, i64 %%value)
  store i64 %%tlive, ptr %%tdp
  ret void
bad:
  call void @scute_raise(ptr %s)
  ret void
}
`,
		e.str("__setattr__"), tagStr,
		e.str("__dict__"), tagStr,
		e.str("__class__"), tagStr,
		e.str(exceptionArgsName), tagStr,
		e.str("__cause__"), tagStr,
		e.str("__context__"), tagStr,
		e.str("__suppress_context__"), tagStr,
		e.str("__notes__"), tagStr,
		e.str("message"), tagStr,
		e.str("exceptions"), tagStr,
		containerKindInstance, containerKindType, containerKindException,
		m.classAssign,
		containerKindDict,
		m.dictAssign,
		m.slotsNoDict,
		containerKindDict,
		m.dictAssign,
		m.typeDictAssign,
		m.typeReadonly,
		m.attrTarget)
}

func (e *emitter) emitAttrDelete(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal void @scute_attr_delete(i64 %%obj, i64 %%key) {
entry:
  %%dahookptr = ptrtoint ptr %s to i64
  %%delattrkey = or i64 %%dahookptr, %d
  %%excargsptr = ptrtoint ptr %s to i64
  %%excargskey = or i64 %%excargsptr, %d
  %%tag = and i64 %%obj, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%object, label %%bad
object:
  %%addr = and i64 %%obj, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isinst = icmp eq i64 %%kind, %d
  br i1 %%isinst, label %%instance, label %%checktype
checktype:
  %%istype = icmp eq i64 %%kind, %d
  br i1 %%istype, label %%type_delete, label %%checkexc
checkexc:
  %%isexc = icmp eq i64 %%kind, %d
  br i1 %%isexc, label %%exception_delete, label %%bad
instance:
  %%tp = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%tp
  %%hookpair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%delattrkey)
  %%hookfound = extractvalue { i64, i64 } %%hookpair, 0
  %%hashook = icmp ne i64 %%hookfound, 0
  br i1 %%hashook, label %%hook, label %%check_descriptor
hook:
  %%hookval = extractvalue { i64, i64 } %%hookpair, 1
  call void @scute_instance_delattr_hook(i64 %%obj, i64 %%hookval, i64 %%key)
  ret void
check_descriptor:
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%key)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%maybe_descriptor, label %%instance_delete
maybe_descriptor:
  %%classval = extractvalue { i64, i64 } %%pair, 1
  %%isdata = call i64 @scute_descriptor_data_set(i64 %%classval)
  %%data = icmp ne i64 %%isdata, 0
  br i1 %%data, label %%descriptor_delete, label %%instance_delete
descriptor_delete:
  call void @scute_descriptor_delete(i64 %%classval, i64 %%obj)
  ret void
instance_delete:
  %%dp = getelementptr i64, ptr %%ptr, i64 2
  %%dict = load i64, ptr %%dp
  %%nodict = icmp eq i64 %%dict, 0
  br i1 %%nodict, label %%missing_delete, label %%do_instance_delete
do_instance_delete:
  %%live = call i64 @scute_resolve_boxed(i64 %%dict)
  %%idx = call i64 @scute_dict_find_index(i64 %%live, i64 %%key)
  %%missing = icmp slt i64 %%idx, 0
  br i1 %%missing, label %%missing_delete, label %%delete
delete:
  call void @scute_dict_delete(i64 %%live, i64 %%key)
  ret void
type_delete:
  %%builtinraw = call i64 @scute_is_builtin_type(i64 %%obj)
  %%isbuiltin = icmp ne i64 %%builtinraw, 0
  br i1 %%isbuiltin, label %%type_readonly_delete, label %%type_delete_entry
type_readonly_delete:
  call void @scute_raise(ptr %s)
  ret void
type_delete_entry:
  %%tdp = getelementptr i64, ptr %%ptr, i64 3
  %%tdict = load i64, ptr %%tdp
  %%tidx = call i64 @scute_dict_find_index(i64 %%tdict, i64 %%key)
  %%tmissing = icmp slt i64 %%tidx, 0
  br i1 %%tmissing, label %%missing_delete, label %%do_type_delete
do_type_delete:
  call void @scute_dict_delete(i64 %%tdict, i64 %%key)
  ret void
exception_delete:
  ; args may not be deleted in CPython; every other name follows the data
  ; descriptor then attribute-dictionary protocol.
  %%eisdelargs = icmp eq i64 %%key, %%excargskey
  br i1 %%eisdelargs, label %%exc_args_undeletable, label %%exc_del_descriptor
exc_args_undeletable:
  call void @scute_raise(ptr %s)
  ret void
exc_del_descriptor:
  %%exctp = getelementptr i64, ptr %%ptr, i64 2
  %%exctype = load i64, ptr %%exctp
  %%excpair = call { i64, i64 } @scute_type_lookup_optional(i64 %%exctype, i64 %%key)
  %%excfound = extractvalue { i64, i64 } %%excpair, 0
  %%exchas = icmp ne i64 %%excfound, 0
  br i1 %%exchas, label %%exc_maybe_descriptor, label %%exc_delete_dict
exc_maybe_descriptor:
  %%excclassval = extractvalue { i64, i64 } %%excpair, 1
  %%excdata = call i64 @scute_descriptor_data_set(i64 %%excclassval)
  %%excintercept = icmp ne i64 %%excdata, 0
  br i1 %%excintercept, label %%exc_descriptor_delete, label %%exc_delete_dict
exc_descriptor_delete:
  call void @scute_descriptor_delete(i64 %%excclassval, i64 %%obj)
  ret void
exc_delete_dict:
  %%excdictp = getelementptr i64, ptr %%ptr, i64 6
  %%excdict = load i64, ptr %%excdictp
  %%exclive = call i64 @scute_resolve_boxed(i64 %%excdict)
  %%excidx = call i64 @scute_dict_find_index(i64 %%exclive, i64 %%key)
  %%excmissing = icmp slt i64 %%excidx, 0
  br i1 %%excmissing, label %%missing_delete, label %%exc_do_delete
exc_do_delete:
  call void @scute_dict_delete(i64 %%exclive, i64 %%key)
  ret void
missing_delete:
  call void @scute_raise(ptr %s)
  ret void
bad:
  call void @scute_raise(ptr %s)
  ret void
}
`,
		e.str("__delattr__"), tagStr,
		e.str(exceptionArgsName), tagStr,
		containerKindInstance, containerKindType, containerKindException,
		m.typeReadonlyDelete, e.str("TypeError: args may not be deleted"),
		m.attrMissing, m.attrTarget)
}

// emitClassCall emits the call protocol for class objects. Calling an ordinary
// class allocates an instance and runs __init__; calling a class that derives
// from the built-in type object (a metaclass) runs the class-creation protocol
// instead, exactly like CPython's type_call dispatch through tp_new.
func (e *emitter) emitClassCall(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_class_call allocates an instance and runs __init__. The __init__ binder
; receives the instance prepended to the caller's positional arguments, while
; the keyword dictionary is passed through unchanged. A class whose MRO
; contains the built-in type object is a metaclass, so the call creates a class
; through scute_type_create instead of allocating an instance. Exception
; subclasses take the P7.14 path: the instance is a kind-18 exception value and
; args is filled before __init__ runs, like BaseException.__new__.
define internal i64 @scute_class_call(i64 %%type, i32 %%argc, ptr %%argv, i64 %%kwdict) {
entry:
  %%excraw = call i64 @scute_is_exception_class(i64 %%type)
  %%isexception = icmp ne i64 %%excraw, 0
  br i1 %%isexception, label %%exception_type, label %%builtin_check
exception_type:
  %%exception_result = call i64 @scute_exception_construct(i64 %%type, i32 %%argc, ptr %%argv, i64 %%kwdict)
  ret i64 %%exception_result
builtin_check:
  %%builtinraw = call i64 @scute_is_builtin_type(i64 %%type)
  %%isbuiltin = icmp ne i64 %%builtinraw, 0
  br i1 %%isbuiltin, label %%builtin_type, label %%check_metaclass
builtin_type:
  call void @scute_raise(ptr %s)
  ret i64 3
check_metaclass:
  %%typeobj = call i64 @scute_type_type_value()
  %%meta_hit = call i64 @scute_mro_contains(i64 %%type, i64 %%typeobj)
  %%is_metaclass = icmp ne i64 %%meta_hit, 0
  br i1 %%is_metaclass, label %%metaclass_call, label %%allocate
metaclass_call:
  %%exact = icmp eq i32 %%argc, 3
  br i1 %%exact, label %%build_class, label %%bad_metaclass_args
build_class:
  %%namep = getelementptr i64, ptr %%argv, i64 0
  %%name = load i64, ptr %%namep
  %%basesp = getelementptr i64, ptr %%argv, i64 1
  %%bases = load i64, ptr %%basesp
  %%nsp = getelementptr i64, ptr %%argv, i64 2
  %%ns = load i64, ptr %%nsp
  %%created = call i64 @scute_type_create(i64 %%type, i64 %%name, i64 %%bases, i64 %%ns, i64 %%kwdict)
  ret i64 %%created
bad_metaclass_args:
  call void @scute_raise(ptr %s)
  ret i64 3
allocate:
  %%classmeta = call i64 @scute_type_metaclass(i64 %%type)
  %%callptr = ptrtoint ptr %s to i64
  %%callkey = or i64 %%callptr, %d
  %%callpair = call { i64, i64 } @scute_type_lookup_optional(i64 %%classmeta, i64 %%callkey)
  %%callfound = extractvalue { i64, i64 } %%callpair, 0
  %%has_call = icmp ne i64 %%callfound, 0
  br i1 %%has_call, label %%metaclass_call_hook, label %%allocate_instance
metaclass_call_hook:
  call void @scute_raise(ptr %s)
  ret i64 3
allocate_instance:
  %%inst = call i64 @scute_instance_new(i64 %%type)
  %%initptr = ptrtoint ptr %s to i64
  %%initkey = or i64 %%initptr, %d
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%initkey)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%init = extractvalue { i64, i64 } %%pair, 1
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%check_init, label %%no_init
check_init:
  %%iaddr = and i64 %%init, -8
  %%iptr = inttoptr i64 %%iaddr to ptr
  %%ikind = load i64, ptr %%iptr
  %%isfunc = icmp eq i64 %%ikind, %d
  br i1 %%isfunc, label %%build_args, label %%not_callable
not_callable:
  call void @scute_raise(ptr %s)
  ret i64 3
build_args:
  %%n32 = add i32 %%argc, 1
  %%n64 = sext i32 %%n32 to i64
  %%newargv = alloca i64, i64 %%n64
  store i64 %%inst, ptr %%newargv
  %%argc64 = sext i32 %%argc to i64
  %%hasextra = icmp sgt i32 %%argc, 0
  br i1 %%hasextra, label %%copy_loop, label %%invoke
copy_loop:
  %%i = phi i64 [ 0, %%build_args ], [ %%next, %%copy_body ]
  %%done = icmp sge i64 %%i, %%argc64
  br i1 %%done, label %%invoke, label %%copy_body
copy_body:
  %%srcp = getelementptr i64, ptr %%argv, i64 %%i
  %%arg = load i64, ptr %%srcp
  %%dstindex = add i64 %%i, 1
  %%dstp = getelementptr i64, ptr %%newargv, i64 %%dstindex
  store i64 %%arg, ptr %%dstp
  %%next = add i64 %%i, 1
  br label %%copy_loop
invoke:
  %%codep = getelementptr i64, ptr %%iptr, i64 1
  %%code = load i64, ptr %%codep
  %%codeptr = inttoptr i64 %%code to ptr
  %%result = call i64 %%codeptr(i32 %%n32, ptr %%newargv, i64 %%kwdict, i64 %%init)
  %%isnone = icmp eq i64 %%result, %d
  br i1 %%isnone, label %%ok, label %%bad_return
bad_return:
  call void @scute_raise(ptr %s)
  ret i64 3
ok:
  ret i64 %%inst
no_init:
  %%hasargs = icmp sgt i32 %%argc, 0
  br i1 %%hasargs, label %%too_many, label %%ok
too_many:
  call void @scute_raise(ptr %s)
  ret i64 3
}
`,
		e.str("TypeError: calling a built-in type object indirectly is not supported yet; call the type directly"),
		m.metaclassCallArgs,
		e.str("__call__"), tagStr, m.metaclassCallHook,
		e.str("__init__"), tagStr, containerKindFunc, m.notCallable,
		tagNone, m.classInitValue, m.classArgs)
}

// emitPropertyBuiltin lowers the callable `property(fget=None, fset=None,
// fdel=None, doc=None)` builtin. Positional and keyword forms are supported;
// star-expanded arguments are refused explicitly.
func (e *emitter) emitPropertyBuiltin(instr *ir.Instruction) error {
	names := []string{"fget", "fset", "fdel", "doc"}
	values := map[string]string{
		"fget": fmt.Sprintf("%d", tagNone),
		"fset": fmt.Sprintf("%d", tagNone),
		"fdel": fmt.Sprintf("%d", tagNone),
		"doc":  fmt.Sprintf("%d", tagNone),
	}
	seen := make(map[string]bool)
	positional := 0
	for _, arg := range instr.Call {
		if arg.Value == nil {
			return fmt.Errorf("native: property() has an argument without a value")
		}
		var name string
		switch arg.Kind {
		case ir.PositionalArg:
			if positional >= len(names) {
				return fmt.Errorf("native: property() takes at most 4 arguments")
			}
			name = names[positional]
			positional++
		case ir.KeywordArg:
			name = arg.Name
			switch name {
			case "fget", "fset", "fdel", "doc":
			default:
				return fmt.Errorf("native: property() got an unexpected keyword argument %q", name)
			}
		default:
			return fmt.Errorf("native: property() does not support *args or **kwargs yet")
		}
		if seen[name] {
			return fmt.Errorf("native: property() got multiple values for argument %q", name)
		}
		value, err := e.value(arg.Value)
		if err != nil {
			return err
		}
		values[name] = value
		seen[name] = true
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_property_new(i64 %s, i64 %s, i64 %s, i64 %s)",
		values["fget"], values["fset"], values["fdel"], values["doc"]))
	return nil
}

func (e *emitter) taggedString(value string) string {
	pointer := e.temp()
	e.line("  %s = ptrtoint ptr %s to i64", pointer, e.str(value))
	tagged := e.temp()
	e.line("  %s = or i64 %s, %d", tagged, pointer, tagStr)
	return tagged
}
