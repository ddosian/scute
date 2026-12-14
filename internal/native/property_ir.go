package native

import "fmt"

// Property descriptors (kind 22) emitted as target-independent LLVM IR.
//
// A property object is laid out as
//
//	[kind = 22][fget][fset][fdel][doc]
//
// with None for absent accessors. It is a data descriptor: instance lookup
// calls fget (an AttributeError when absent), assignment calls fset, deletion
// calls fdel, and class-level access returns the property itself. The
// .getter/.setter/.deleter accessors are bound methods that return a new
// property with the replaced accessor, matching CPython.

func (e *emitter) emitPropertySupport(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_property_new builds a property descriptor with fget/fset/fdel and
; doc function values (None for absent accessors).
define internal i64 @scute_property_new(i64 %%fget, i64 %%fset, i64 %%fdel, i64 %%doc) {
entry:
  %%ptr = call ptr @scute_alloc_words(i64 5)
  store i64 %d, ptr %%ptr
  %%fgetp = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%fget, ptr %%fgetp
  %%fsetp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%fset, ptr %%fsetp
  %%fdelp = getelementptr i64, ptr %%ptr, i64 3
  store i64 %%fdel, ptr %%fdelp
  %%docp = getelementptr i64, ptr %%ptr, i64 4
  store i64 %%doc, ptr %%docp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

; scute_property_replace copies a property, replacing one accessor. Property
; .getter/.setter/.deleter return a new property object, as in CPython.
define internal i64 @scute_property_replace(i64 %%prop, i64 %%which, i64 %%fnew) {
entry:
  %%addr = and i64 %%prop, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%fgetp = getelementptr i64, ptr %%ptr, i64 1
  %%fget = load i64, ptr %%fgetp
  %%fsetp = getelementptr i64, ptr %%ptr, i64 2
  %%fset = load i64, ptr %%fsetp
  %%fdelp = getelementptr i64, ptr %%ptr, i64 3
  %%fdel = load i64, ptr %%fdelp
  %%docp = getelementptr i64, ptr %%ptr, i64 4
  %%doc = load i64, ptr %%docp
  %%isgetter = icmp eq i64 %%which, 1
  br i1 %%isgetter, label %%pick_getter, label %%check_setter
pick_getter:
  %%newget = call i64 @scute_property_new(i64 %%fnew, i64 %%fset, i64 %%fdel, i64 %%doc)
  ret i64 %%newget
check_setter:
  %%issetter = icmp eq i64 %%which, 2
  br i1 %%issetter, label %%pick_setter, label %%pick_deleter
pick_setter:
  %%newset = call i64 @scute_property_new(i64 %%fget, i64 %%fnew, i64 %%fdel, i64 %%doc)
  ret i64 %%newset
pick_deleter:
  %%newdel = call i64 @scute_property_new(i64 %%fget, i64 %%fset, i64 %%fnew, i64 %%doc)
  ret i64 %%newdel
}

define internal i64 @scute_prop_getter_call(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {
entry:
  %%ok = icmp eq i32 %%argc, 2
  br i1 %%ok, label %%body, label %%bad
body:
  %%p0 = getelementptr i64, ptr %%argv, i64 0
  %%prop = load i64, ptr %%p0
  %%p1 = getelementptr i64, ptr %%argv, i64 1
  %%fn = load i64, ptr %%p1
  %%result = call i64 @scute_property_replace(i64 %%prop, i64 1, i64 %%fn)
  ret i64 %%result
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal i64 @scute_prop_setter_call(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {
entry:
  %%ok = icmp eq i32 %%argc, 2
  br i1 %%ok, label %%body, label %%bad
body:
  %%p0 = getelementptr i64, ptr %%argv, i64 0
  %%prop = load i64, ptr %%p0
  %%p1 = getelementptr i64, ptr %%argv, i64 1
  %%fn = load i64, ptr %%p1
  %%result = call i64 @scute_property_replace(i64 %%prop, i64 2, i64 %%fn)
  ret i64 %%result
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal i64 @scute_prop_deleter_call(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {
entry:
  %%ok = icmp eq i32 %%argc, 2
  br i1 %%ok, label %%body, label %%bad
body:
  %%p0 = getelementptr i64, ptr %%argv, i64 0
  %%prop = load i64, ptr %%p0
  %%p1 = getelementptr i64, ptr %%argv, i64 1
  %%fn = load i64, ptr %%p1
  %%result = call i64 @scute_property_replace(i64 %%prop, i64 3, i64 %%fn)
  ret i64 %%result
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_prop_accessor builds the bound accessor value for .getter/.setter/
; .deleter. The bound method prepends the property and the accessor binder
; returns a new property with the replaced accessor.
define internal i64 @scute_prop_accessor(i64 %%prop, i64 %%which) {
entry:
  %%isgetter = icmp eq i64 %%which, 1
  br i1 %%isgetter, label %%getter, label %%check_setter
getter:
  %%gcode = ptrtoint ptr @scute_prop_getter_call to i64
  %%gfn = call i64 @scute_function_new(i64 %%gcode, i64 1, i64 1, i64 0, i64 1)
  %%gbound = call i64 @scute_bound_method_new(i64 %%gfn, i64 %%prop)
  ret i64 %%gbound
check_setter:
  %%issetter = icmp eq i64 %%which, 2
  br i1 %%issetter, label %%setter, label %%deleter
setter:
  %%scode = ptrtoint ptr @scute_prop_setter_call to i64
  %%sfn = call i64 @scute_function_new(i64 %%scode, i64 1, i64 1, i64 0, i64 1)
  %%sbound = call i64 @scute_bound_method_new(i64 %%sfn, i64 %%prop)
  ret i64 %%sbound
deleter:
  %%dcode = ptrtoint ptr @scute_prop_deleter_call to i64
  %%dfn = call i64 @scute_function_new(i64 %%dcode, i64 1, i64 1, i64 0, i64 1)
  %%dbound = call i64 @scute_bound_method_new(i64 %%dfn, i64 %%prop)
  ret i64 %%dbound
}

define internal i64 @scute_property_get(i64 %%prop, i64 %%obj) {
entry:
  %%addr = and i64 %%prop, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%fp = getelementptr i64, ptr %%ptr, i64 1
  %%fget = load i64, ptr %%fp
  %%missing = icmp eq i64 %%fget, %d
  br i1 %%missing, label %%no_getter, label %%call
call:
  %%argv = alloca i64
  store i64 %%obj, ptr %%argv
  %%result = call i64 @scute_call_value(i64 %%fget, i32 1, ptr %%argv, i64 0)
  ret i64 %%result
no_getter:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal void @scute_property_set(i64 %%prop, i64 %%obj, i64 %%value) {
entry:
  %%addr = and i64 %%prop, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%fp = getelementptr i64, ptr %%ptr, i64 2
  %%fset = load i64, ptr %%fp
  %%missing = icmp eq i64 %%fset, %d
  br i1 %%missing, label %%no_setter, label %%call
call:
  %%argv = alloca i64, i64 2
  store i64 %%obj, ptr %%argv
  %%second = getelementptr i64, ptr %%argv, i64 1
  store i64 %%value, ptr %%second
  %%result = call i64 @scute_call_value(i64 %%fset, i32 2, ptr %%argv, i64 0)
  ret void
no_setter:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal void @scute_property_del(i64 %%prop, i64 %%obj) {
entry:
  %%addr = and i64 %%prop, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%fp = getelementptr i64, ptr %%ptr, i64 3
  %%fdel = load i64, ptr %%fp
  %%missing = icmp eq i64 %%fdel, %d
  br i1 %%missing, label %%no_deleter, label %%call
call:
  %%argv = alloca i64
  store i64 %%obj, ptr %%argv
  %%result = call i64 @scute_call_value(i64 %%fdel, i32 1, ptr %%argv, i64 0)
  ret void
no_deleter:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_prop_attr implements attribute reads on a property object itself:
; .getter/.setter/.deleter build accessors, fget/fset/fdel/__doc__ expose the
; stored values, and anything else is an AttributeError.
define internal i64 @scute_prop_attr(i64 %%prop, i64 %%key) {
entry:
  %%getterptr = ptrtoint ptr %s to i64
  %%getterkey = or i64 %%getterptr, %d
  %%isgetter = icmp eq i64 %%key, %%getterkey
  br i1 %%isgetter, label %%getter, label %%check_setter
getter:
  %%gresult = call i64 @scute_prop_accessor(i64 %%prop, i64 1)
  ret i64 %%gresult
check_setter:
  %%setterptr = ptrtoint ptr %s to i64
  %%setterkey = or i64 %%setterptr, %d
  %%issetter = icmp eq i64 %%key, %%setterkey
  br i1 %%issetter, label %%setter, label %%check_deleter
setter:
  %%sresult = call i64 @scute_prop_accessor(i64 %%prop, i64 2)
  ret i64 %%sresult
check_deleter:
  %%deleterptr = ptrtoint ptr %s to i64
  %%deleterkey = or i64 %%deleterptr, %d
  %%isdeleter = icmp eq i64 %%key, %%deleterkey
  br i1 %%isdeleter, label %%deleter, label %%check_fields
deleter:
  %%dresult = call i64 @scute_prop_accessor(i64 %%prop, i64 3)
  ret i64 %%dresult
check_fields:
  %%addr = and i64 %%prop, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%fgetptr = ptrtoint ptr %s to i64
  %%fgetkey = or i64 %%fgetptr, %d
  %%isfget = icmp eq i64 %%key, %%fgetkey
  br i1 %%isfget, label %%fget, label %%check_fset
fget:
  %%fgetp = getelementptr i64, ptr %%ptr, i64 1
  %%fgetv = load i64, ptr %%fgetp
  ret i64 %%fgetv
check_fset:
  %%fsetptr = ptrtoint ptr %s to i64
  %%fsetkey = or i64 %%fsetptr, %d
  %%isfset = icmp eq i64 %%key, %%fsetkey
  br i1 %%isfset, label %%fset, label %%check_fdel
fset:
  %%fsetp = getelementptr i64, ptr %%ptr, i64 2
  %%fsetv = load i64, ptr %%fsetp
  ret i64 %%fsetv
check_fdel:
  %%fdelptr = ptrtoint ptr %s to i64
  %%fdelkey = or i64 %%fdelptr, %d
  %%isfdel = icmp eq i64 %%key, %%fdelkey
  br i1 %%isfdel, label %%fdel, label %%check_doc
fdel:
  %%fdelp = getelementptr i64, ptr %%ptr, i64 3
  %%fdelv = load i64, ptr %%fdelp
  ret i64 %%fdelv
check_doc:
  %%docptr = ptrtoint ptr %s to i64
  %%dockey = or i64 %%docptr, %d
  %%isdoc = icmp eq i64 %%key, %%dockey
  br i1 %%isdoc, label %%doc, label %%missing
doc:
  %%docp = getelementptr i64, ptr %%ptr, i64 4
  %%docv = load i64, ptr %%docp
  ret i64 %%docv
missing:
  call void @scute_rt_error(ptr %s)
  unreachable
}
`,
		containerKindProperty,
		m.propertyArity, m.propertyArity, m.propertyArity,
		tagNone, m.propertyGetter,
		tagNone, m.propertySetter,
		tagNone, m.propertyDeleter,
		e.str("getter"), tagStr,
		e.str("setter"), tagStr,
		e.str("deleter"), tagStr,
		e.str("fget"), tagStr,
		e.str("fset"), tagStr,
		e.str("fdel"), tagStr,
		e.str("__doc__"), tagStr,
		m.attrMissing)
}
