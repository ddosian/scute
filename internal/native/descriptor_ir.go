package native

import (
	"fmt"
)

// Descriptors, properties and slot storage emitted as target-independent LLVM
// IR.
//
// P7.07 implements the attribute protocol for the own-class model (inheritance
// is P7.08):
//
//	instance lookup: data descriptor in the class dict, instance dictionary,
//	                 non-data descriptor or plain class value, __getattr__
//	instance set:    __setattr__, data descriptor __set__, instance dictionary
//	instance delete: __delattr__, data descriptor __delete__, instance dictionary
//	class lookup:    the class dict value; descriptors with __get__ receive
//	                 (None, cls), which binds functions only when an instance is
//	                 present and returns property/slot objects unchanged
//
// A user-defined descriptor is an instance whose class defines __get__ (and
// optionally __set__/__delete__). Functions are non-data descriptors that bind
// the receiver, matching P7.06. Property objects (kind 22) and slot descriptors
// (kind 23) are built-in data descriptors:
//
//	property:       [kind = 22][fget][fset][fdel][doc]
//	slot descriptor:[kind = 23][name][index]
//
// Slot instances have no general dictionary: the class stores the slot count in
// the type's fifth word (-1 means "no __slots__"), and the instance allocates
// that many trailing words. An unset slot is the -1 sentinel.
//
// The descriptor hooks (__getattr__, __setattr__, __delattr__) share a depth
// counter so a hook that re-enters attribute access fails with an explicit
// RecursionError instead of exhausting the native stack. Property descriptors
// are emitted separately in property_ir.go; this file covers user descriptors,
// slot descriptors and the BUILD_CLASS helpers that install slots and call
// __set_name__.
func (e *emitter) emitDescriptorSupport(m containerMessages) {
	e.line("@.scute_attr_hook_depth = internal global i64 0, align 8")
	e.line("")
	e.emitPropertySupport(m)
	e.emitSlotSupport(m)
	e.emitDescriptorHelpers(m)
	e.emitDescriptorFallback()
}

// emitDescriptorFallback emits the epilogue shared by descriptor reads. A
// descriptor whose __get__ raises AttributeError must give __getattr__ a chance,
// exactly like CPython's slot_tp_getattr_hook; every other failure, and an
// AttributeError without a __getattr__ hook, stays pending for the caller.
func (e *emitter) emitDescriptorFallback() {
	fmt.Fprintf(&e.out, `; scute_descriptor_result finishes a descriptor read. It returns the read value
; untouched on success. A pending AttributeError is routed to __getattr__ when
; the class defines one; otherwise the original failure is left pending.
define internal i64 @scute_descriptor_result(i64 %%value, i64 %%obj, i64 %%type, i64 %%key) {
entry:
  %%pending = load i64, ptr @.scute_pending_exception
  %%failed = icmp ne i64 %%pending, 0
  br i1 %%failed, label %%check, label %%done
check:
  %%attrptr = ptrtoint ptr %s to i64
  %%attrname = or i64 %%attrptr, %d
  %%isattrraw = call i64 @scute_pending_is_named(i64 %%attrname)
  %%isattr = icmp ne i64 %%isattrraw, 0
  br i1 %%isattr, label %%try_hook, label %%done
try_hook:
  %%hookptr = ptrtoint ptr %s to i64
  %%hookkey = or i64 %%hookptr, %d
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%hookkey)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%call_hook, label %%done
call_hook:
  store i64 0, ptr @.scute_pending_exception
  %%result = call i64 @scute_instance_getattr_hook(i64 %%obj, i64 %%type, i64 %%key)
  ret i64 %%result
done:
  ret i64 %%value
}
`, e.str("AttributeError"), tagStr, e.str("__getattr__"), tagStr)
}

func (e *emitter) emitSlotSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_slot_new builds a slot descriptor (kind 23) for __slots__.
define internal i64 @scute_slot_new(i64 %%name, i64 %%index) {
entry:
  %%ptr = call ptr @scute_alloc_words(i64 3)
  store i64 %d, ptr %%ptr
  %%namep = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%name, ptr %%namep
  %%indexp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%index, ptr %%indexp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

define internal i64 @scute_slot_get(i64 %%slot, i64 %%inst) {
entry:
  %%saddr = and i64 %%slot, -8
  %%sptr = inttoptr i64 %%saddr to ptr
  %%ip = getelementptr i64, ptr %%sptr, i64 2
  %%index = load i64, ptr %%ip
  %%iaddr = and i64 %%inst, -8
  %%iptr = inttoptr i64 %%iaddr to ptr
  %%off = add i64 %%index, 3
  %%vp = getelementptr i64, ptr %%iptr, i64 %%off
  %%value = load i64, ptr %%vp
  %%unset = icmp eq i64 %%value, -1
  br i1 %%unset, label %%missing, label %%ok
ok:
  ret i64 %%value
missing:
  call void @scute_raise(ptr %s)
  ret i64 3
}

define internal void @scute_slot_set(i64 %%slot, i64 %%inst, i64 %%value) {
entry:
  %%icssprev = load i64, ptr @.scute_inline_cache_epoch
  %%icssnext = add i64 %%icssprev, 1
  store i64 %%icssnext, ptr @.scute_inline_cache_epoch
  %%saddr = and i64 %%slot, -8
  %%sptr = inttoptr i64 %%saddr to ptr
  %%ip = getelementptr i64, ptr %%sptr, i64 2
  %%index = load i64, ptr %%ip
  %%iaddr = and i64 %%inst, -8
  %%iptr = inttoptr i64 %%iaddr to ptr
  %%off = add i64 %%index, 3
  %%vp = getelementptr i64, ptr %%iptr, i64 %%off
  store i64 %%value, ptr %%vp
  ret void
}

define internal void @scute_slot_del(i64 %%slot, i64 %%inst) {
entry:
  %%icsdprev = load i64, ptr @.scute_inline_cache_epoch
  %%icsdnext = add i64 %%icsdprev, 1
  store i64 %%icsdnext, ptr @.scute_inline_cache_epoch
  %%saddr = and i64 %%slot, -8
  %%sptr = inttoptr i64 %%saddr to ptr
  %%ip = getelementptr i64, ptr %%sptr, i64 2
  %%index = load i64, ptr %%ip
  %%iaddr = and i64 %%inst, -8
  %%iptr = inttoptr i64 %%iaddr to ptr
  %%off = add i64 %%index, 3
  %%vp = getelementptr i64, ptr %%iptr, i64 %%off
  store i64 -1, ptr %%vp
  ret void
}
`,
		containerKindSlotDescriptor,
		m.slotUnset)
}

func (e *emitter) emitDescriptorHelpers(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_descriptor_kind classifies a class-dict value:
;   0 plain value, 1 data descriptor, 2 non-data descriptor.
define internal i64 @scute_descriptor_kind(i64 %%value) {
entry:
  %%getptr = ptrtoint ptr %s to i64
  %%getkey = or i64 %%getptr, %d
  %%setptr = ptrtoint ptr %s to i64
  %%setkey = or i64 %%setptr, %d
  %%delptr = ptrtoint ptr %s to i64
  %%delkey = or i64 %%delptr, %d
  %%tag = and i64 %%value, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%plain
check:
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isprop = icmp eq i64 %%kind, %d
  br i1 %%isprop, label %%data, label %%check_slot
check_slot:
  %%isslot = icmp eq i64 %%kind, %d
  br i1 %%isslot, label %%data, label %%check_func
check_func:
  %%isfunc = icmp eq i64 %%kind, %d
  br i1 %%isfunc, label %%nondata, label %%check_classmethod
check_classmethod:
  %%iscm = icmp eq i64 %%kind, %d
  %%issm = icmp eq i64 %%kind, %d
  %%iswrapper = or i1 %%iscm, %%issm
  br i1 %%iswrapper, label %%nondata, label %%check_instance
check_instance:
  %%isinst = icmp eq i64 %%kind, %d
  br i1 %%isinst, label %%instance, label %%plain
instance:
  %%tp = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%tp
  %%getpair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%getkey)
  %%hasget = extractvalue { i64, i64 } %%getpair, 0
  %%hasgetb = icmp ne i64 %%hasget, 0
  br i1 %%hasgetb, label %%check_getter, label %%plain
check_getter:
  %%getval = extractvalue { i64, i64 } %%getpair, 1
  %%gvtag = and i64 %%getval, 7
  %%gvobj = icmp eq i64 %%gvtag, 0
  br i1 %%gvobj, label %%check_getkind, label %%bad_getter
check_getkind:
  %%gvaddr = and i64 %%getval, -8
  %%gvptr = inttoptr i64 %%gvaddr to ptr
  %%gvkind = load i64, ptr %%gvptr
  %%gvfunc = icmp eq i64 %%gvkind, %d
  br i1 %%gvfunc, label %%check_setter, label %%bad_getter
check_setter:
  %%setpair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%setkey)
  %%hasset = extractvalue { i64, i64 } %%setpair, 0
  %%hassetb = icmp ne i64 %%hasset, 0
  br i1 %%hassetb, label %%data, label %%check_deleter
check_deleter:
  %%delpair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%delkey)
  %%hasdel = extractvalue { i64, i64 } %%delpair, 0
  %%hasdelb = icmp ne i64 %%hasdel, 0
  br i1 %%hasdelb, label %%data, label %%nondata
data:
  ret i64 1
nondata:
  ret i64 2
plain:
  ret i64 0
bad_getter:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_descriptor_data_set reports whether a class-dict value intercepts
; assignment (property, slot, or a user descriptor defining __set__/__delete__).
define internal i64 @scute_descriptor_data_set(i64 %%value) {
entry:
  %%getptr = ptrtoint ptr %s to i64
  %%getkey = or i64 %%getptr, %d
  %%setptr = ptrtoint ptr %s to i64
  %%setkey = or i64 %%setptr, %d
  %%delptr = ptrtoint ptr %s to i64
  %%delkey = or i64 %%delptr, %d
  %%tag = and i64 %%value, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%plain
check:
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isprop = icmp eq i64 %%kind, %d
  br i1 %%isprop, label %%yes, label %%check_slot
check_slot:
  %%isslot = icmp eq i64 %%kind, %d
  br i1 %%isslot, label %%yes, label %%check_instance
check_instance:
  %%isinst = icmp eq i64 %%kind, %d
  br i1 %%isinst, label %%instance, label %%plain
instance:
  %%tp = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%tp
  %%setpair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%setkey)
  %%hasset = extractvalue { i64, i64 } %%setpair, 0
  %%hassetb = icmp ne i64 %%hasset, 0
  br i1 %%hassetb, label %%yes, label %%check_deleter
check_deleter:
  %%delpair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%delkey)
  %%hasdel = extractvalue { i64, i64 } %%delpair, 0
  %%hasdelb = icmp ne i64 %%hasdel, 0
  br i1 %%hasdelb, label %%yes, label %%plain
yes:
  ret i64 1
plain:
  ret i64 0
}

; scute_descriptor_get invokes __get__ for a class-dict value. obj is None for a
; class-level access, in which case functions, properties and slot descriptors
; return themselves.
define internal i64 @scute_descriptor_get(i64 %%value, i64 %%obj, i64 %%owner) {
entry:
  %%getptr = ptrtoint ptr %s to i64
  %%getkey = or i64 %%getptr, %d
  %%setptr = ptrtoint ptr %s to i64
  %%setkey = or i64 %%setptr, %d
  %%delptr = ptrtoint ptr %s to i64
  %%delkey = or i64 %%delptr, %d
  %%tag = and i64 %%value, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%plain
check:
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isprop = icmp eq i64 %%kind, %d
  br i1 %%isprop, label %%prop, label %%check_slot
prop:
  %%pnone = icmp eq i64 %%obj, %d
  br i1 %%pnone, label %%self, label %%prop_get
prop_get:
  %%pvalue = call i64 @scute_property_get(i64 %%value, i64 %%obj)
  ret i64 %%pvalue
check_slot:
  %%isslot = icmp eq i64 %%kind, %d
  br i1 %%isslot, label %%slot, label %%check_func
slot:
  %%snone = icmp eq i64 %%obj, %d
  br i1 %%snone, label %%self, label %%slot_get
slot_get:
  %%svalue = call i64 @scute_slot_get(i64 %%value, i64 %%obj)
  ret i64 %%svalue
check_func:
  %%isfunc = icmp eq i64 %%kind, %d
  br i1 %%isfunc, label %%func, label %%check_classmethod
check_classmethod:
  %%iscm = icmp eq i64 %%kind, %d
  br i1 %%iscm, label %%cm, label %%check_staticmethod
check_staticmethod:
  %%issm = icmp eq i64 %%kind, %d
  br i1 %%issm, label %%sm, label %%user
cm:
  %%cmfn = call i64 @scute_descriptor_wrapped(i64 %%value)
  %%cmbound = call i64 @scute_bound_method_new(i64 %%cmfn, i64 %%owner)
  ret i64 %%cmbound
sm:
  %%smfn = call i64 @scute_descriptor_wrapped(i64 %%value)
  ret i64 %%smfn
func:
  %%fnone = icmp eq i64 %%obj, %d
  br i1 %%fnone, label %%self, label %%bind
bind:
  %%bound = call i64 @scute_bound_method_new(i64 %%value, i64 %%obj)
  ret i64 %%bound
user:
  %%tp = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%tp
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%getkey)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%user_get, label %%self
user_get:
  %%getfn = extractvalue { i64, i64 } %%pair, 1
  %%argv = alloca i64, i64 3
  store i64 %%value, ptr %%argv
  %%first = getelementptr i64, ptr %%argv, i64 1
  store i64 %%obj, ptr %%first
  %%second = getelementptr i64, ptr %%argv, i64 2
  store i64 %%owner, ptr %%second
  %%result = call i64 @scute_call_value(i64 %%getfn, i32 3, ptr %%argv, i64 0)
  ret i64 %%result
self:
  ret i64 %%value
plain:
  ret i64 %%value
}

define internal void @scute_descriptor_set(i64 %%value, i64 %%obj, i64 %%newvalue) {
entry:
  %%getptr = ptrtoint ptr %s to i64
  %%getkey = or i64 %%getptr, %d
  %%setptr = ptrtoint ptr %s to i64
  %%setkey = or i64 %%setptr, %d
  %%delptr = ptrtoint ptr %s to i64
  %%delkey = or i64 %%delptr, %d
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isprop = icmp eq i64 %%kind, %d
  br i1 %%isprop, label %%prop, label %%check_slot
prop:
  call void @scute_property_set(i64 %%value, i64 %%obj, i64 %%newvalue)
  ret void
check_slot:
  %%isslot = icmp eq i64 %%kind, %d
  br i1 %%isslot, label %%slot, label %%user
slot:
  call void @scute_slot_set(i64 %%value, i64 %%obj, i64 %%newvalue)
  ret void
user:
  %%tp = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%tp
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%setkey)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%call, label %%readonly
call:
  %%setfn = extractvalue { i64, i64 } %%pair, 1
  %%argv = alloca i64, i64 3
  store i64 %%value, ptr %%argv
  %%first = getelementptr i64, ptr %%argv, i64 1
  store i64 %%obj, ptr %%first
  %%second = getelementptr i64, ptr %%argv, i64 2
  store i64 %%newvalue, ptr %%second
  %%result = call i64 @scute_call_value(i64 %%setfn, i32 3, ptr %%argv, i64 0)
  ret void
readonly:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal void @scute_descriptor_delete(i64 %%value, i64 %%obj) {
entry:
  %%getptr = ptrtoint ptr %s to i64
  %%getkey = or i64 %%getptr, %d
  %%setptr = ptrtoint ptr %s to i64
  %%setkey = or i64 %%setptr, %d
  %%delptr = ptrtoint ptr %s to i64
  %%delkey = or i64 %%delptr, %d
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isprop = icmp eq i64 %%kind, %d
  br i1 %%isprop, label %%prop, label %%check_slot
prop:
  call void @scute_property_del(i64 %%value, i64 %%obj)
  ret void
check_slot:
  %%isslot = icmp eq i64 %%kind, %d
  br i1 %%isslot, label %%slot, label %%user
slot:
  call void @scute_slot_del(i64 %%value, i64 %%obj)
  ret void
user:
  %%tp = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%tp
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%delkey)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%call, label %%readonly
call:
  %%delfn = extractvalue { i64, i64 } %%pair, 1
  %%argv = alloca i64, i64 2
  store i64 %%value, ptr %%argv
  %%first = getelementptr i64, ptr %%argv, i64 1
  store i64 %%obj, ptr %%first
  %%result = call i64 @scute_call_value(i64 %%delfn, i32 2, ptr %%argv, i64 0)
  ret void
readonly:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_call_hook invokes an attribute hook with a shared depth counter so a
; hook that re-enters attribute access fails explicitly instead of exhausting
; the native stack.
define internal i64 @scute_call_hook(i64 %%hook, i32 %%argc, ptr %%argv) {
entry:
  %%depth = load i64, ptr @.scute_attr_hook_depth
  %%next = add i64 %%depth, 1
  %%too = icmp sgt i64 %%next, 100
  br i1 %%too, label %%deep, label %%call
call:
  store i64 %%next, ptr @.scute_attr_hook_depth
  %%result = call i64 @scute_call_value(i64 %%hook, i32 %%argc, ptr %%argv, i64 0)
  %%after = load i64, ptr @.scute_attr_hook_depth
  %%dec = sub i64 %%after, 1
  store i64 %%dec, ptr @.scute_attr_hook_depth
  ret i64 %%result
deep:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_instance_getattr_hook runs __getattr__(instance, name) after normal
; lookup failed.
define internal i64 @scute_instance_getattr_hook(i64 %%inst, i64 %%type, i64 %%key) {
entry:
  %%hookptr = ptrtoint ptr %s to i64
  %%getattrkey = or i64 %%hookptr, %d
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%getattrkey)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%call, label %%missing
call:
  %%hook = extractvalue { i64, i64 } %%pair, 1
  %%argv = alloca i64, i64 2
  store i64 %%inst, ptr %%argv
  %%first = getelementptr i64, ptr %%argv, i64 1
  store i64 %%key, ptr %%first
  %%result = call i64 @scute_call_hook(i64 %%hook, i32 2, ptr %%argv)
  ret i64 %%result
missing:
  call void @scute_raise(ptr %s)
  ret i64 3
}

; scute_instance_setattr_hook runs __setattr__(instance, name, value).
define internal void @scute_instance_setattr_hook(i64 %%inst, i64 %%hook, i64 %%key, i64 %%value) {
entry:
  %%argv = alloca i64, i64 3
  store i64 %%inst, ptr %%argv
  %%first = getelementptr i64, ptr %%argv, i64 1
  store i64 %%key, ptr %%first
  %%second = getelementptr i64, ptr %%argv, i64 2
  store i64 %%value, ptr %%second
  %%result = call i64 @scute_call_hook(i64 %%hook, i32 3, ptr %%argv)
  ret void
}

; scute_instance_delattr_hook runs __delattr__(instance, name).
define internal void @scute_instance_delattr_hook(i64 %%inst, i64 %%hook, i64 %%key) {
entry:
  %%argv = alloca i64, i64 2
  store i64 %%inst, ptr %%argv
  %%first = getelementptr i64, ptr %%argv, i64 1
  store i64 %%key, ptr %%first
  %%result = call i64 @scute_call_hook(i64 %%hook, i32 2, ptr %%argv)
  ret void
}

; scute_type_apply_slots installs slot descriptors for a __slots__ declaration
; and records the slot count in the type. The fifth type word stays -1 when the
; class has no __slots__, which keeps the general instance dictionary.
define internal i64 @scute_type_apply_slots(i64 %%type) {
entry:
  %%slotsptr = ptrtoint ptr %s to i64
  %%slotskey = or i64 %%slotsptr, %d
  %%dictptr = ptrtoint ptr %s to i64
  %%banneddictkey = or i64 %%dictptr, %d
  %%weakptr = ptrtoint ptr %s to i64
  %%bannedweakkey = or i64 %%weakptr, %d
  %%taddr = and i64 %%type, -8
  %%tptr = inttoptr i64 %%taddr to ptr
  %%dp = getelementptr i64, ptr %%tptr, i64 3
  %%rawdict = load i64, ptr %%dp
  %%live = call i64 @scute_resolve_boxed(i64 %%rawdict)
  %%index = call i64 @scute_dict_find_index(i64 %%live, i64 %%slotskey)
  %%absent = icmp slt i64 %%index, 0
  br i1 %%absent, label %%none, label %%present
none:
  %%noflagp = getelementptr i64, ptr %%tptr, i64 6
  store i64 1, ptr %%noflagp
  ret i64 0
present:
  %%slots = call i64 @scute_dict_get(i64 %%live, i64 %%slotskey)
  %%sbp = getelementptr i64, ptr %%tptr, i64 4
  %%slotbase = load i64, ptr %%sbp
  %%stag = and i64 %%slots, 7
  %%islist = icmp eq i64 %%stag, 6
  br i1 %%islist, label %%list_count, label %%check_tuple
list_count:
  %%lcount = call i64 @scute_list_len_raw(i64 %%slots)
  br label %%iter_setup
check_tuple:
  %%istuple = icmp eq i64 %%stag, 7
  br i1 %%istuple, label %%tuple_count, label %%bad_type
tuple_count:
  %%tuaddr = and i64 %%slots, -8
  %%tuptr = inttoptr i64 %%tuaddr to ptr
  %%tcount = load i64, ptr %%tuptr
  br label %%iter_setup
iter_setup:
  %%count = phi i64 [ %%lcount, %%list_count ], [ %%tcount, %%tuple_count ]
  %%listkind = phi i1 [ true, %%list_count ], [ false, %%tuple_count ]
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%iter_setup ], [ %%next, %%cont ]
  %%dict = phi i64 [ %%live, %%iter_setup ], [ %%dictnext, %%cont ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%finish, label %%body
body:
  br i1 %%listkind, label %%from_list, label %%from_tuple
from_list:
  %%litem = call i64 @scute_list_get_raw(i64 %%slots, i64 %%i)
  br label %%have_item
from_tuple:
  %%taddr2 = and i64 %%slots, -8
  %%tptr2 = inttoptr i64 %%taddr2 to ptr
  %%toff = add i64 %%i, 1
  %%tp2 = getelementptr i64, ptr %%tptr2, i64 %%toff
  %%titem = load i64, ptr %%tp2
  br label %%have_item
have_item:
  %%item = phi i64 [ %%litem, %%from_list ], [ %%titem, %%from_tuple ]
  %%itag = and i64 %%item, 7
  %%isstr = icmp eq i64 %%itag, 4
  br i1 %%isstr, label %%check_name, label %%bad_item
check_name:
  %%isdict = call i64 @scute_equal_value(i64 %%item, i64 %%banneddictkey)
  %%isdictb = icmp ne i64 %%isdict, 0
  %%isweak = call i64 @scute_equal_value(i64 %%item, i64 %%bannedweakkey)
  %%isweakb = icmp ne i64 %%isweak, 0
  %%banned = or i1 %%isdictb, %%isweakb
  br i1 %%banned, label %%reject_name, label %%check_conflict
check_conflict:
  %%existing = call i64 @scute_dict_find_index(i64 %%dict, i64 %%item)
  %%conflict = icmp sge i64 %%existing, 0
  br i1 %%conflict, label %%name_conflict, label %%install
install:
  %%slotindex = add i64 %%slotbase, %%i
  %%slot = call i64 @scute_slot_new(i64 %%item, i64 %%slotindex)
  %%dictnext = call i64 @scute_dict_put(i64 %%dict, i64 %%item, i64 %%slot)
  br label %%cont
cont:
  %%next = add i64 %%i, 1
  br label %%loop
finish:
  store i64 %%dict, ptr %%dp
  %%total = add i64 %%slotbase, %%count
  %%sp = getelementptr i64, ptr %%tptr, i64 4
  store i64 %%total, ptr %%sp
  %%basep = getelementptr i64, ptr %%tptr, i64 7
  store i64 %%slotbase, ptr %%basep
  %%rootp = getelementptr i64, ptr %%tptr, i64 8
  store i64 %%type, ptr %%rootp
  %%flagp = getelementptr i64, ptr %%tptr, i64 6
  store i64 0, ptr %%flagp
  ret i64 %%count
bad_type:
  call void @scute_rt_error(ptr %s)
  unreachable
bad_item:
  call void @scute_rt_error(ptr %s)
  unreachable
reject_name:
  call void @scute_rt_error(ptr %s)
  unreachable
name_conflict:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_type_set_names calls __set_name__(descriptor, owner, name) once for each
; class-dict descriptor after the type exists.
define internal void @scute_type_set_names(i64 %%type) {
entry:
  %%nameptr = ptrtoint ptr %s to i64
  %%setnamekey = or i64 %%nameptr, %d
  %%taddr = and i64 %%type, -8
  %%tptr = inttoptr i64 %%taddr to ptr
  %%dp = getelementptr i64, ptr %%tptr, i64 3
  %%rawdict = load i64, ptr %%dp
  %%live = call i64 @scute_resolve_boxed(i64 %%rawdict)
  %%len = call i64 @scute_dict_len_raw(i64 %%live)
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%cont ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%exit, label %%body
body:
  %%value = call i64 @scute_dict_value_at(i64 %%live, i64 %%i)
  %%tag = and i64 %%value, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check_kind, label %%cont
check_kind:
  %%vaddr = and i64 %%value, -8
  %%vptr = inttoptr i64 %%vaddr to ptr
  %%vkind = load i64, ptr %%vptr
  %%isinst = icmp eq i64 %%vkind, %d
  br i1 %%isinst, label %%check_hook, label %%cont
check_hook:
  %%vtp = getelementptr i64, ptr %%vptr, i64 1
  %%vtype = load i64, ptr %%vtp
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%vtype, i64 %%setnamekey)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%invoke, label %%cont
invoke:
  %%hook = extractvalue { i64, i64 } %%pair, 1
  %%key = call i64 @scute_dict_key_at(i64 %%live, i64 %%i)
  %%argv = alloca i64, i64 3
  store i64 %%value, ptr %%argv
  %%first = getelementptr i64, ptr %%argv, i64 1
  store i64 %%type, ptr %%first
  %%second = getelementptr i64, ptr %%argv, i64 2
  store i64 %%key, ptr %%second
  %%result = call i64 @scute_call_value(i64 %%hook, i32 3, ptr %%argv, i64 0)
  br label %%cont
cont:
  %%next = add i64 %%i, 1
  br label %%loop
exit:
  ret void
}
`,
		e.str("__get__"), tagStr, e.str("__set__"), tagStr, e.str("__delete__"), tagStr,
		containerKindProperty, containerKindSlotDescriptor, containerKindFunc,
		containerKindClassMethod, containerKindStaticMethod, containerKindInstance,
		containerKindFunc, m.descriptorGet,
		e.str("__get__"), tagStr, e.str("__set__"), tagStr, e.str("__delete__"), tagStr,
		containerKindProperty, containerKindSlotDescriptor, containerKindInstance,
		e.str("__get__"), tagStr, e.str("__set__"), tagStr, e.str("__delete__"), tagStr,
		containerKindProperty, tagNone, containerKindSlotDescriptor, tagNone, containerKindFunc,
		containerKindClassMethod, containerKindStaticMethod, tagNone,
		e.str("__get__"), tagStr, e.str("__set__"), tagStr, e.str("__delete__"), tagStr,
		containerKindProperty, containerKindSlotDescriptor, m.descriptorSet,
		e.str("__get__"), tagStr, e.str("__set__"), tagStr, e.str("__delete__"), tagStr,
		containerKindProperty, containerKindSlotDescriptor, m.descriptorSet,
		m.hookRecursion,
		e.str("__getattr__"), tagStr, m.attrMissing,
		e.str("__slots__"), tagStr, e.str("__dict__"), tagStr,
		e.str("__weakref__"), tagStr,
		m.slotsType, m.slotsType, m.slotsBanned, m.slotsConflict,
		e.str("__set_name__"), tagStr, containerKindInstance)
}
