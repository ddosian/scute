package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// User-defined types and instances emitted as target-independent LLVM IR.
//
// Type and instance values are boxed objects (tag 0). The layouts are:
//
//	type:     [kind = 15][name][bases][dict][total slots][mro][flags][slot base][layout root]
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

func (e *emitter) emitObjectSupport(m containerMessages) {
	e.emitInheritanceSupport(m)
	e.emitTypeSupport(m)
	e.emitDescriptorSupport(m)
}

func (e *emitter) emitTypeSupport(m containerMessages) {
	e.emitTypeConstructors(m)
	e.emitAttrGet(m)
	e.emitAttrSet(m)
	e.emitAttrDelete(m)
	e.emitClassCall(m)
	e.emitTypeOf(m)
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
  %%ptr = call ptr @scute_alloc_words(i64 9)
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
  br i1 %%isgen, label %%gen_attr, label %%checkexc
checkexc:
  %%isexc = icmp eq i64 %%kind, %d
  br i1 %%isexc, label %%exception_attr, label %%checkmodule
checkmodule:
  %%ismodule = icmp eq i64 %%kind, %d
  br i1 %%ismodule, label %%module_lookup, label %%checkproperty
module_lookup:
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
  %%erolep = getelementptr i64, ptr %%ptr, i64 1
  %%erole = load i64, ptr %%erolep
  %%eisinst = icmp eq i64 %%erole, 1
  br i1 %%eisinst, label %%exc_instance, label %%exc_class
exc_instance:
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
  br i1 %%iscause, label %%exc_cause_ok, label %%missing_attr
exc_cause_ok:
  %%causep = getelementptr i64, ptr %%ptr, i64 4
  %%exc_cause = load i64, ptr %%causep
  ret i64 %%exc_cause
exc_class:
  %%isclassrole = icmp eq i64 %%erole, 0
  br i1 %%isclassrole, label %%exc_class_name, label %%bad
exc_class_name:
  %%nameptr = ptrtoint ptr %s to i64
  %%namekey = or i64 %%nameptr, %d
  %%isname = icmp eq i64 %%key, %%namekey
  br i1 %%isname, label %%exc_name_ok, label %%bad
exc_name_ok:
  %%classnamep = getelementptr i64, ptr %%ptr, i64 2
  %%classname = load i64, ptr %%classnamep
  ret i64 %%classname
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
  ret i64 %%dvalue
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
  ret i64 %%nvalue
plain_class:
  ret i64 %%classval
fallback:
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
  br i1 %%hastype, label %%type_value, label %%missing_attr
type_value:
  %%dk3 = call i64 @scute_descriptor_kind(i64 %%value2)
  %%isdesc3 = icmp ne i64 %%dk3, 0
  br i1 %%isdesc3, label %%type_descriptor, label %%type_plain
type_descriptor:
  %%tvalue = call i64 @scute_descriptor_get(i64 %%value2, i64 %d, i64 %%obj)
  ret i64 %%tvalue
type_plain:
  ret i64 %%value2
missing_attr:
  call void @scute_raise(ptr %s)
  ret i64 3
gen_attr:
  call void @scute_raise(ptr %s)
  ret i64 3
bad:
  call void @scute_raise(ptr %s)
  ret i64 3
}
`,
		containerKindInstance, containerKindType, containerKindGenerator,
		containerKindException, containerKindModule,
		e.str(exceptionArgsName), tagStr,
		e.str("__cause__"), tagStr,
		e.str("__name__"), tagStr,
		containerKindProperty, containerKindSuper,
		e.str("__mro__"), tagStr,
		tagNone, m.attrMissing,
		m.genAttr, m.attrMissing)
}

func (e *emitter) emitAttrSet(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal void @scute_attr_set(i64 %%obj, i64 %%key, i64 %%value) {
entry:
  %%sahookptr = ptrtoint ptr %s to i64
  %%setattrkey = or i64 %%sahookptr, %d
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
  br i1 %%istype, label %%type_set, label %%bad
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
  %%dp = getelementptr i64, ptr %%ptr, i64 2
  %%dict = load i64, ptr %%dp
  %%nodict = icmp eq i64 %%dict, 0
  br i1 %%nodict, label %%no_dict, label %%store
store:
  %%live = call i64 @scute_dict_put(i64 %%dict, i64 %%key, i64 %%value)
  store i64 %%live, ptr %%dp
  ret void
no_dict:
  call void @scute_rt_error(ptr %s)
  unreachable
type_set:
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
		e.str("__setattr__"), tagStr, containerKindInstance, containerKindType,
		m.slotsNoDict, m.attrTarget)
}

func (e *emitter) emitAttrDelete(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal void @scute_attr_delete(i64 %%obj, i64 %%key) {
entry:
  %%dahookptr = ptrtoint ptr %s to i64
  %%delattrkey = or i64 %%dahookptr, %d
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
  br i1 %%istype, label %%type_delete, label %%bad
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
  %%tdp = getelementptr i64, ptr %%ptr, i64 3
  %%tdict = load i64, ptr %%tdp
  %%tidx = call i64 @scute_dict_find_index(i64 %%tdict, i64 %%key)
  %%tmissing = icmp slt i64 %%tidx, 0
  br i1 %%tmissing, label %%missing_delete, label %%do_type_delete
do_type_delete:
  call void @scute_dict_delete(i64 %%tdict, i64 %%key)
  ret void
missing_delete:
  call void @scute_raise(ptr %s)
  ret void
bad:
  call void @scute_raise(ptr %s)
  ret void
}
`,
		e.str("__delattr__"), tagStr, containerKindInstance, containerKindType,
		m.attrMissing, m.attrTarget)
}

func (e *emitter) emitClassCall(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_class_call allocates an instance and runs __init__. The __init__ binder
; receives the instance prepended to the caller's positional arguments, while
; the keyword dictionary is passed through unchanged.
define internal i64 @scute_class_call(i64 %%type, i32 %%argc, ptr %%argv, i64 %%kwdict) {
entry:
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
		e.str("__init__"), tagStr, containerKindFunc, m.notCallable,
		tagNone, m.classInitValue, m.classArgs)
}

func (e *emitter) emitTypeOf(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_type_of implements the one-argument type() builtin for user objects and
; exception instances. type(C) is the singleton "type" object; type(instance) is
; the instance's class, and type(exception) synthesises the built-in exception
; class value from the instance's recorded name.
define internal i64 @scute_type_of(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%unsupported
check:
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isinst = icmp eq i64 %%kind, %d
  br i1 %%isinst, label %%instance, label %%checktype
checktype:
  %%istype = icmp eq i64 %%kind, %d
  br i1 %%istype, label %%class, label %%checkexc
checkexc:
  %%isexc = icmp eq i64 %%kind, %d
  br i1 %%isexc, label %%exception, label %%unsupported
exception:
  %%erolep = getelementptr i64, ptr %%ptr, i64 1
  %%erole = load i64, ptr %%erolep
  %%eisinst = icmp eq i64 %%erole, 1
  br i1 %%eisinst, label %%exc_type, label %%class
exc_type:
  %%enamep = getelementptr i64, ptr %%ptr, i64 2
  %%ename = load i64, ptr %%enamep
  %%ebase = call i64 @scute_exception_base(i64 %%ename)
  %%eclass = call i64 @scute_exception_class(i64 %%ename, i64 %%ebase)
  ret i64 %%eclass
instance:
  %%tp = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%tp
  ret i64 %%type
class:
  %%current = load i64, ptr @.scute_type_object
  %%exists = icmp ne i64 %%current, 0
  br i1 %%exists, label %%have, label %%create
create:
  %%nameptr = ptrtoint ptr %s to i64
  %%name = or i64 %%nameptr, %d
  %%bases = call i64 @scute_list_new(i64 0)
  %%dict = call i64 @scute_dict_new(i64 0)
  %%made = call i64 @scute_type_new(i64 %%name, i64 %%bases, i64 %%dict)
  store i64 %%made, ptr @.scute_type_object
  br label %%have
have:
  %%result = phi i64 [ %%current, %%class ], [ %%made, %%create ]
  ret i64 %%result
unsupported:
  call void @scute_rt_error(ptr %s)
  unreachable
}
`,
		containerKindInstance, containerKindType, containerKindException, e.str("type"), tagStr,
		m.typeUnsupported)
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

// emitTypeBuiltin lowers the one-argument type() builtin for user objects.
func (e *emitter) emitTypeBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("type", instr); err != nil {
		return err
	}
	if len(instr.Call) != 1 {
		return fmt.Errorf("native: type() with %d arguments is not supported yet", len(instr.Call))
	}
	value, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_type_of(i64 %s)", value))
	return nil
}

func (e *emitter) taggedString(value string) string {
	pointer := e.temp()
	e.line("  %s = ptrtoint ptr %s to i64", pointer, e.str(value))
	tagged := e.temp()
	e.line("  %s = or i64 %s, %d", tagged, pointer, tagStr)
	return tagged
}
