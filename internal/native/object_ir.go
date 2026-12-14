package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// User-defined types and instances emitted as target-independent LLVM IR.
//
// Type and instance values are boxed objects (tag 0). The layouts are:
//
//	type:     [kind = 15][name][bases][dict]
//	instance: [kind = 16][type][dict]
//
// `name` is a tagged string; `bases` is a tagged list (empty in P7.05 because
// inheritance is P7.08); `dict` is a tagged dictionary holding the class or
// instance namespace. Dictionaries may grow by leaving a superseded record at
// the old address, so every helper resolves the pointer before use and the
// stable tagged alias may be kept anywhere.
//
// P7.06 adds method binding on top of the type/instance core: reading a
// function-valued class attribute through an instance returns a bound method
// (kind 17, see bound_method_ir.go), while reading it through the class returns
// the raw function. Function values in an instance dictionary are ordinary
// values and are never bound. The descriptor protocol beyond plain functions is
// P7.07, so any other class attribute is returned unchanged.

func (e *emitter) emitObjectSupport(m containerMessages) {
	e.emitTypeSupport(m)
}

func (e *emitter) emitTypeSupport(m containerMessages) {
	initKey := e.str("__init__")
	typeName := e.str("type")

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

define internal i64 @scute_type_new(i64 %%name, i64 %%bases, i64 %%dict) {
entry:
  %%ptr = call ptr @scute_alloc_words(i64 4)
  store i64 %d, ptr %%ptr
  %%namep = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%name, ptr %%namep
  %%basesp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%bases, ptr %%basesp
  %%dictp = getelementptr i64, ptr %%ptr, i64 3
  store i64 %%dict, ptr %%dictp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

define internal i64 @scute_instance_new(i64 %%type) {
entry:
  %%ptr = call ptr @scute_alloc_words(i64 3)
  store i64 %d, ptr %%ptr
  %%typep = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%type, ptr %%typep
  %%dict = call i64 @scute_dict_new(i64 0)
  %%dictp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%dict, ptr %%dictp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

; scute_type_lookup_optional searches a type's own namespace. The first result
; word is 1 when the key was found, 0 otherwise; the second is the value (None
; when absent). Inheritance (P7.08) will extend this to the bases list.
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
  br i1 %%istype, label %%lookup, label %%bad
lookup:
  %%dp = getelementptr i64, ptr %%ptr, i64 3
  %%dict = load i64, ptr %%dp
  %%live = call i64 @scute_resolve_boxed(i64 %%dict)
  %%index = call i64 @scute_dict_find_index(i64 %%live, i64 %%key)
  %%missing = icmp slt i64 %%index, 0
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

define internal i64 @scute_attr_get(i64 %%obj, i64 %%key) {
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
  br i1 %%ismodule, label %%module_lookup, label %%bad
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
  br i1 %%eisinst, label %%exc_args, label %%bad
exc_args:
  %%argsptr = ptrtoint ptr %s to i64
  %%argskey = or i64 %%argsptr, %d
  %%isargs = icmp eq i64 %%key, %%argskey
  br i1 %%isargs, label %%exc_args_ok, label %%missing_attr
exc_args_ok:
  %%excargsp = getelementptr i64, ptr %%ptr, i64 3
  %%excargs = load i64, ptr %%excargsp
  ret i64 %%excargs
instance:
  %%dp = getelementptr i64, ptr %%ptr, i64 2
  %%dict = load i64, ptr %%dp
  %%live = call i64 @scute_resolve_boxed(i64 %%dict)
  %%idx = call i64 @scute_dict_find_index(i64 %%live, i64 %%key)
  %%missing = icmp slt i64 %%idx, 0
  br i1 %%missing, label %%instance_class, label %%instance_found
instance_found:
  %%value = call i64 @scute_dict_get(i64 %%live, i64 %%key)
  ret i64 %%value
instance_class:
  %%tp = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%tp
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%key)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%classval = extractvalue { i64, i64 } %%pair, 1
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%class_found, label %%missing_attr
class_found:
  %%vtag = and i64 %%classval, 7
  %%vobj = icmp eq i64 %%vtag, 0
  br i1 %%vobj, label %%check_func, label %%class_value
check_func:
  %%vaddr = and i64 %%classval, -8
  %%vptr = inttoptr i64 %%vaddr to ptr
  %%vkind = load i64, ptr %%vptr
  %%isfunc = icmp eq i64 %%vkind, %d
  br i1 %%isfunc, label %%method, label %%class_value
method:
  %%bound = call i64 @scute_bound_method_new(i64 %%classval, i64 %%obj)
  ret i64 %%bound
class_value:
  ret i64 %%classval
type_lookup:
  %%pair2 = call { i64, i64 } @scute_type_lookup_optional(i64 %%obj, i64 %%key)
  %%found2 = extractvalue { i64, i64 } %%pair2, 0
  %%value2 = extractvalue { i64, i64 } %%pair2, 1
  %%has2 = icmp ne i64 %%found2, 0
  br i1 %%has2, label %%type_value, label %%missing_attr
type_value:
  ret i64 %%value2
missing_attr:
  call void @scute_rt_error(ptr %s)
  unreachable
gen_attr:
  call void @scute_rt_error(ptr %s)
  unreachable
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal void @scute_attr_set(i64 %%obj, i64 %%key, i64 %%value) {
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
  br i1 %%istype, label %%type_set, label %%bad
instance:
  %%dp = getelementptr i64, ptr %%ptr, i64 2
  %%dict = load i64, ptr %%dp
  %%live = call i64 @scute_dict_put(i64 %%dict, i64 %%key, i64 %%value)
  store i64 %%live, ptr %%dp
  ret void
type_set:
  %%tdp = getelementptr i64, ptr %%ptr, i64 3
  %%tdict = load i64, ptr %%tdp
  %%tlive = call i64 @scute_dict_put(i64 %%tdict, i64 %%key, i64 %%value)
  store i64 %%tlive, ptr %%tdp
  ret void
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal void @scute_attr_delete(i64 %%obj, i64 %%key) {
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
  br i1 %%istype, label %%type_delete, label %%bad
instance:
  %%dp = getelementptr i64, ptr %%ptr, i64 2
  %%dict = load i64, ptr %%dp
  %%idx = call i64 @scute_dict_find_index(i64 %%dict, i64 %%key)
  %%missing = icmp slt i64 %%idx, 0
  br i1 %%missing, label %%missing_delete, label %%do_instance_delete
do_instance_delete:
  call void @scute_dict_delete(i64 %%dict, i64 %%key)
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
  call void @scute_rt_error(ptr %s)
  unreachable
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_class_call allocates an instance and runs __init__. The __init__ binder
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
  call void @scute_rt_error(ptr %s)
  unreachable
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
  call void @scute_rt_error(ptr %s)
  unreachable
ok:
  ret i64 %%inst
no_init:
  %%hasargs = icmp sgt i32 %%argc, 0
  br i1 %%hasargs, label %%too_many, label %%ok
too_many:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_type_of implements the one-argument type() builtin for user objects.
; type(C) is the singleton "type" object; type(instance) is the instance's class.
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
  br i1 %%istype, label %%class, label %%unsupported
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
`, containerKindModule,
		containerKindModule, e.str("TypeError: module attribute target is not a module"),
		containerKindModule, tagNone, m.attrMissing,
		containerKindType, containerKindInstance,
		containerKindType, tagNone, m.notAType,
		containerKindInstance, containerKindType, containerKindGenerator, containerKindException, containerKindModule,
		e.str(exceptionArgsName), tagStr, containerKindFunc, m.attrMissing, m.genAttr, m.attrMissing,
		containerKindInstance, containerKindType, m.attrTarget,
		containerKindInstance, containerKindType, m.attrMissing, m.attrTarget,
		initKey, tagStr, containerKindFunc, m.notCallable, tagNone, m.classInitValue, m.classArgs,
		containerKindInstance, containerKindType, typeName, tagStr, m.typeUnsupported)
}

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
