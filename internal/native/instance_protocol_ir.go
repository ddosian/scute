package native

import "fmt"

// Instance iteration and subscription hooks (P7.31).
//
// The pure-Python standard-library batch needs three protocols that the class
// core did not expose yet: `for x in instance`, `instance[key]` and
// `instance[key] = value`. They are implemented here as the same type-level
// hook lookups the operator core uses, so an instance dictionary can never
// shadow them and a hook defined in a base class is visible through the MRO.
//
// Only the generator/iterator form is accepted from `__iter__`: the runtime has
// no `__next__` dispatch, so an object that returns itself (an iterator class)
// is rejected explicitly instead of being treated as an iterable. A generator
// object, which is what the pure-Python modules return, is the supported lazy
// iterator.
//
// The hooks are ordinary user methods. This file adds no new Python names and
// no new value kinds; it only connects the existing item and iteration
// primitives to the existing dunder lookup.

// emitInstanceProtocolSupport emits the instance hook helpers used by item and
// iteration dispatch.
func (e *emitter) emitInstanceProtocolSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_instance_iter implements `+"`for x in instance`"+`
; through __iter__. The returned value must be an iterator (kind 8) or a
; generator (kind 19); anything else is the explicit non-iterator diagnostic.
define internal i64 @scute_instance_iter(i64 %%value) {
entry:
  %%nameaddr = ptrtoint ptr %s to i64
  %%name = or i64 %%nameaddr, %d
  %%pair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%name)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%call, label %%missing
call:
  %%func = extractvalue { i64, i64 } %%pair, 1
  %%result = call i64 @scute_dunder_call0(i64 %%func, i64 %%value)
  %%pending = load i64, ptr @.scute_pending_exception
  %%raised = icmp ne i64 %%pending, 0
  br i1 %%raised, label %%propagate, label %%check
propagate:
  ret i64 3
check:
  %%tag = and i64 %%result, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check_kind, label %%bad
check_kind:
  %%addr = and i64 %%result, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isiter = icmp eq i64 %%kind, %d
  %%isgen = icmp eq i64 %%kind, %d
  %%ok = or i1 %%isiter, %%isgen
  br i1 %%ok, label %%done, label %%bad
done:
  ret i64 %%result
missing:
  call void @scute_raise(ptr %s)
  ret i64 3
bad:
  call void @scute_raise(ptr %s)
  ret i64 3
}

; scute_instance_getitem implements LOAD_ITEM on a user instance through
; __getitem__ and scute_instance_setitem/scute_instance_delitem implement
; STORE_ITEM/DELETE_ITEM through __setitem__/__delitem__.
define internal i64 @scute_instance_getitem(i64 %%value, i64 %%index) {
entry:
  %%nameaddr = ptrtoint ptr %s to i64
  %%name = or i64 %%nameaddr, %d
  %%pair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%name)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%call, label %%missing
call:
  %%func = extractvalue { i64, i64 } %%pair, 1
  %%result = call i64 @scute_dunder_call1(i64 %%func, i64 %%value, i64 %%index)
  ret i64 %%result
missing:
  call void @scute_raise(ptr %s)
  ret i64 3
}

define internal void @scute_instance_setitem(i64 %%value, i64 %%index, i64 %%item) {
entry:
  %%nameaddr = ptrtoint ptr %s to i64
  %%name = or i64 %%nameaddr, %d
  %%pair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%name)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%call, label %%missing
call:
  %%func = extractvalue { i64, i64 } %%pair, 1
  %%ignored = call i64 @scute_dunder_call2(i64 %%func, i64 %%value, i64 %%index, i64 %%item)
  ret void
missing:
  call void @scute_raise(ptr %s)
  ret void
}

define internal void @scute_instance_delitem(i64 %%value, i64 %%index) {
entry:
  %%nameaddr = ptrtoint ptr %s to i64
  %%name = or i64 %%nameaddr, %d
  %%pair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%name)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%call, label %%missing
call:
  %%func = extractvalue { i64, i64 } %%pair, 1
  %%result = call i64 @scute_dunder_call1(i64 %%func, i64 %%value, i64 %%index)
  ret void
missing:
  call void @scute_raise(ptr %s)
  ret void
}
`, e.str("__iter__"), tagStr,
		containerKindIter, containerKindGenerator,
		m.notIterable,
		m.dunderIter,
		e.str("__getitem__"), tagStr,
		m.notSubscript,
		e.str("__setitem__"), tagStr,
		m.assignGeneric,
		e.str("__delitem__"), tagStr,
		m.deleteGeneric)
}
