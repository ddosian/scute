package native

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

// Dynamic attributes and introspection emitted as target-independent LLVM IR.
//
// getattr/setattr/delattr go through scute_attr_get/scute_attr_set/
// scute_attr_delete, so descriptors, __getattr__/__setattr__/__delattr__ and
// __getattribute__ behave exactly as they do for attribute syntax. getattr's
// optional default clears only a pending AttributeError, matching CPython;
// every other failure is left pending for the caller.
//
// vars returns the live class or instance dictionary. dir returns a sorted list
// of the names in those dictionaries (or the result of a user __dir__), not the
// inherited object protocol: the subset is documented and deliberately smaller
// than CPython's dir().
//
// The __getattribute__ interception and the __dict__/__class__ attributes live
// in object_ir.go next to the attribute protocol; the type objects and
// isinstance/issubclass live in type_object_ir.go.
//
// A minimal inspect module is deliberately not part of P7.11: every useful
// inspect helper needs frame objects, descriptor introspection or the MRO, none
// of which exist yet, so shipping a stub would only fake compatibility.

// emitIntrospectionSupport emits the type objects, the type predicates and the
// dynamic-attribute helpers.
func (e *emitter) emitIntrospectionSupport(m containerMessages) {
	e.emitTypeObjectSupport(m)
	e.emitDynamicAttributeSupport(m)
}

func (e *emitter) emitDynamicAttributeSupport(m containerMessages) {
	text := `; scute_pending_is_named reports whether the pending exception is an instance
; with exactly this exception-class name. It is how getattr() decides whether
; its default may swallow the failure.
define internal i64 @scute_pending_is_named(i64 %name) {
entry:
  %pending = load i64, ptr @.scute_pending_exception
  %isnull = icmp eq i64 %pending, 0
  br i1 %isnull, label %no, label %check
check:
  %addr = and i64 %pending, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isexc = icmp eq i64 %kind, @@KIND_EXCEPTION@@
  br i1 %isexc, label %role, label %no
role:
  %rp = getelementptr i64, ptr %ptr, i64 1
  %r = load i64, ptr %rp
  %isinst = icmp eq i64 %r, 1
  br i1 %isinst, label %compare, label %no
compare:
  %ename = call i64 @scute_exception_class_name(i64 %pending)
  %same = call i64 @scute_equal_value(i64 %ename, i64 %name)
  ret i64 %same
no:
  ret i64 0
}

; scute_getattr_value implements getattr(obj, name[, default]). The attribute
; protocol runs unchanged; only a pending AttributeError is replaced by the
; default, exactly as CPython's getattr does.
define internal i64 @scute_getattr_value(i64 %obj, i64 %name, i64 %default, i64 %has_default) {
entry:
  %tag = and i64 %name, 7
  %isstr = icmp eq i64 %tag, 4
  br i1 %isstr, label %lookup, label %badname
badname:
  call void @scute_raise(ptr @@MSG_ATTRNAME@@)
  ret i64 3
lookup:
  %result = call i64 @scute_attr_get(i64 %obj, i64 %name)
  %pending = load i64, ptr @.scute_pending_exception
  %failed = icmp ne i64 %pending, 0
  br i1 %failed, label %recover, label %done
recover:
  %use_default = icmp ne i64 %has_default, 0
  br i1 %use_default, label %check_kind, label %done
check_kind:
  %namep = ptrtoint ptr @@ATTRIBUTEERROR@@ to i64
  %attrname = or i64 %namep, 4
  %is_attr = call i64 @scute_pending_is_named(i64 %attrname)
  %swallow = icmp ne i64 %is_attr, 0
  br i1 %swallow, label %use_fallback, label %done
use_fallback:
  store i64 0, ptr @.scute_pending_exception
  ret i64 %default
done:
  ret i64 %result
}

; scute_setattr_value implements setattr(obj, name, value).
define internal void @scute_setattr_value(i64 %obj, i64 %name, i64 %value) {
entry:
  %tag = and i64 %name, 7
  %isstr = icmp eq i64 %tag, 4
  br i1 %isstr, label %store, label %badname
badname:
  call void @scute_raise(ptr @@MSG_ATTRNAME@@)
  ret void
store:
  call void @scute_attr_set(i64 %obj, i64 %name, i64 %value)
  ret void
}

; scute_delattr_value implements delattr(obj, name).
define internal void @scute_delattr_value(i64 %obj, i64 %name) {
entry:
  %tag = and i64 %name, 7
  %isstr = icmp eq i64 %tag, 4
  br i1 %isstr, label %remove, label %badname
badname:
  call void @scute_raise(ptr @@MSG_ATTRNAME@@)
  ret void
remove:
  call void @scute_attr_delete(i64 %obj, i64 %name)
  ret void
}

; scute_vars_value implements vars(obj) through the normal __dict__ attribute
; lookup, so __getattribute__/__getattr__ observe it exactly as in CPython. A
; missing __dict__ (a slotted instance, a scalar, an exception) is converted to
; CPython's TypeError; any other pending failure is left untouched.
define internal i64 @scute_vars_value(i64 %obj) {
entry:
  %namep = ptrtoint ptr @@DICTNAME@@ to i64
  %name = or i64 %namep, 4
  %result = call i64 @scute_attr_get(i64 %obj, i64 %name)
  %pending = load i64, ptr @.scute_pending_exception
  %failed = icmp ne i64 %pending, 0
  br i1 %failed, label %recover, label %done
recover:
  %attrp = ptrtoint ptr @@ATTRIBUTEERROR@@ to i64
  %attrname = or i64 %attrp, 4
  %isattr = call i64 @scute_pending_is_named(i64 %attrname)
  %swallow = icmp ne i64 %isattr, 0
  br i1 %swallow, label %convert, label %done
convert:
  store i64 0, ptr @.scute_pending_exception
  call void @scute_raise(ptr @@MSG_VARS@@)
  ret i64 3
done:
  ret i64 %result
}

; scute_dict_merge_names adds every key of src to dst with a None value. A
; dictionary accumulator is the cheapest way to deduplicate class and instance
; names before dir() sorts them.
define internal i64 @scute_dict_merge_names(i64 %dst, i64 %src) {
entry:
  %resolved = call i64 @scute_resolve_boxed(i64 %src)
  %len = call i64 @scute_dict_len_raw(i64 %resolved)
  br label %loop
loop:
  %dict = phi i64 [ %dst, %entry ], [ %next, %body ]
  %i = phi i64 [ 0, %entry ], [ %inext, %body ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %exit, label %body
body:
  %key = call i64 @scute_dict_key_at(i64 %resolved, i64 %i)
  %next = call i64 @scute_dict_put(i64 %dict, i64 %key, i64 3)
  %inext = add i64 %i, 1
  br label %loop
exit:
  ret i64 %dict
}

; scute_dir_names collects the class and instance namespace names and sorts
; them. Inheritance (P7.08) extends the class side with the MRO; exception
; instances (P7.14) keep their class in word 2 and their attribute dictionary in
; word 5.
define internal i64 @scute_dir_names(i64 %obj) {
entry:
  %addr = and i64 %obj, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %names0 = call i64 @scute_dict_new(i64 0)
  %istype = icmp eq i64 %kind, @@KIND_TYPE@@
  br i1 %istype, label %type_dict, label %value_type
type_dict:
  %cdp = getelementptr i64, ptr %ptr, i64 3
  %classdict = load i64, ptr %cdp
  br label %merge_class
value_type:
  %isinstance = icmp eq i64 %kind, @@KIND_INSTANCE@@
  %isxception = icmp eq i64 %kind, @@KIND_EXCEPTION@@
  %tp = getelementptr i64, ptr %ptr, i64 1
  %t1 = load i64, ptr %tp
  %xp = getelementptr i64, ptr %ptr, i64 2
  %t2 = load i64, ptr %xp
  %valuetype = select i1 %isinstance, i64 %t1, i64 %t2
  %vtaddr = and i64 %valuetype, -8
  %vtptr = inttoptr i64 %vtaddr to ptr
  %tdp = getelementptr i64, ptr %vtptr, i64 3
  %instanceclassdict = load i64, ptr %tdp
  br label %merge_class
merge_class:
  %sourcedict = phi i64 [ %classdict, %type_dict ], [ %instanceclassdict, %value_type ]
  %names1 = call i64 @scute_dict_merge_names(i64 %names0, i64 %sourcedict)
  %isinstance2 = icmp eq i64 %kind, @@KIND_INSTANCE@@
  %isxception2 = icmp eq i64 %kind, @@KIND_EXCEPTION@@
  %hasown = or i1 %isinstance2, %isxception2
  br i1 %hasown, label %own_dict, label %finish
own_dict:
  %ownoff = select i1 %isinstance2, i64 2, i64 6
  %idp = getelementptr i64, ptr %ptr, i64 %ownoff
  %idict = load i64, ptr %idp
  %nodict = icmp eq i64 %idict, 0
  br i1 %nodict, label %finish, label %merge_instance
merge_instance:
  %names2 = call i64 @scute_dict_merge_names(i64 %names1, i64 %idict)
  br label %finish
finish:
  %names = phi i64 [ %names1, %merge_class ], [ %names1, %own_dict ], [ %names2, %merge_instance ]
  %sorted = call i64 @scute_sorted_value(i64 %names)
  ret i64 %sorted
}

; scute_dir_value implements dir(obj). An instance may supply __dir__; its
; result is iterated and sorted, matching CPython's post-processing. Classes and
; instances otherwise expose their own namespaces only: the inherited object
; protocol is not part of the documented subset.
define internal i64 @scute_dir_value(i64 %obj) {
entry:
  %tag = and i64 %obj, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %object, label %bad
object:
  %addr = and i64 %obj, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isinstance = icmp eq i64 %kind, @@KIND_INSTANCE@@
  br i1 %isinstance, label %check_hook, label %check_exception
check_exception:
  %isexc = icmp eq i64 %kind, @@KIND_EXCEPTION@@
  br i1 %isexc, label %check_hook, label %check_type
check_hook:
  %tp = getelementptr i64, ptr %ptr, i64 1
  %t1 = load i64, ptr %tp
  %xp = getelementptr i64, ptr %ptr, i64 2
  %t2 = load i64, ptr %xp
  %isinstance2 = icmp eq i64 %kind, @@KIND_INSTANCE@@
  %type = select i1 %isinstance2, i64 %t1, i64 %t2
  %hookkeyp = ptrtoint ptr @@DIRNAME@@ to i64
  %hookkey = or i64 %hookkeyp, 4
  %pair = call { i64, i64 } @scute_type_lookup_optional(i64 %type, i64 %hookkey)
  %found = extractvalue { i64, i64 } %pair, 0
  %has = icmp ne i64 %found, 0
  br i1 %has, label %custom, label %names
custom:
  %hook = extractvalue { i64, i64 } %pair, 1
  %argv = alloca i64
  store i64 %obj, ptr %argv
  %listed = call i64 @scute_call_hook(i64 %hook, i32 1, ptr %argv)
  %pending = load i64, ptr @.scute_pending_exception
  %failed = icmp ne i64 %pending, 0
  br i1 %failed, label %custom_failed, label %sort_custom
sort_custom:
  %custom_sorted = call i64 @scute_sorted_value(i64 %listed)
  ret i64 %custom_sorted
custom_failed:
  ret i64 3
check_type:
  %istype = icmp eq i64 %kind, @@KIND_TYPE@@
  br i1 %istype, label %names, label %check_module
check_module:
  %ismodule = icmp eq i64 %kind, @@KIND_MODULE@@
  br i1 %ismodule, label %module_names, label %bad
module_names:
  %mdp = getelementptr i64, ptr %ptr, i64 2
  %mdict = load i64, ptr %mdp
  %empty = call i64 @scute_dict_new(i64 0)
  %merged = call i64 @scute_dict_merge_names(i64 %empty, i64 %mdict)
  %module_sorted = call i64 @scute_sorted_value(i64 %merged)
  ret i64 %module_sorted
names:
  %sorted = call i64 @scute_dir_names(i64 %obj)
  ret i64 %sorted
bad:
  call void @scute_raise(ptr @@MSG_DIR@@)
  ret i64 3
}

`
	replacer := strings.NewReplacer(
		"@@KIND_EXCEPTION@@", fmt.Sprintf("%d", containerKindException),
		"@@KIND_INSTANCE@@", fmt.Sprintf("%d", containerKindInstance),
		"@@KIND_TYPE@@", fmt.Sprintf("%d", containerKindType),
		"@@KIND_MODULE@@", fmt.Sprintf("%d", containerKindModule),
		"@@ATTRIBUTEERROR@@", e.str("AttributeError"),
		"@@DICTNAME@@", e.str("__dict__"),
		"@@DIRNAME@@", e.str("__dir__"),
		"@@MSG_ATTRNAME@@", m.attributeName,
		"@@MSG_VARS@@", m.varsArgument,
		"@@MSG_DIR@@", m.dirArgument,
	)
	e.out.WriteString(replacer.Replace(text))
}

// emitGetAttrBuiltin lowers getattr(obj, name[, default]).
func (e *emitter) emitGetAttrBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("getattr", instr); err != nil {
		return err
	}
	if len(instr.Call) != 2 && len(instr.Call) != 3 {
		return fmt.Errorf("native: getattr() with %d arguments is not supported yet", len(instr.Call))
	}
	object, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	name, err := e.value(instr.Call[1].Value)
	if err != nil {
		return err
	}
	defaultValue := fmt.Sprintf("%d", tagNone)
	hasDefault := "0"
	if len(instr.Call) == 3 {
		defaultValue, err = e.value(instr.Call[2].Value)
		if err != nil {
			return err
		}
		hasDefault = "1"
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_getattr_value(i64 %s, i64 %s, i64 %s, i64 %s)",
		object, name, defaultValue, hasDefault))
	return nil
}

// emitSetAttrBuiltin lowers setattr(obj, name, value) and returns None.
func (e *emitter) emitSetAttrBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("setattr", instr); err != nil {
		return err
	}
	if len(instr.Call) != 3 {
		return fmt.Errorf("native: setattr() with %d arguments is not supported yet", len(instr.Call))
	}
	object, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	name, err := e.value(instr.Call[1].Value)
	if err != nil {
		return err
	}
	value, err := e.value(instr.Call[2].Value)
	if err != nil {
		return err
	}
	e.line("  call void @scute_setattr_value(i64 %s, i64 %s, i64 %s)", object, name, value)
	e.assign(instr, fmt.Sprintf("i64 %d", tagNone))
	return nil
}

// emitDelAttrBuiltin lowers delattr(obj, name) and returns None.
func (e *emitter) emitDelAttrBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("delattr", instr); err != nil {
		return err
	}
	if len(instr.Call) != 2 {
		return fmt.Errorf("native: delattr() with %d arguments is not supported yet", len(instr.Call))
	}
	object, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	name, err := e.value(instr.Call[1].Value)
	if err != nil {
		return err
	}
	e.line("  call void @scute_delattr_value(i64 %s, i64 %s)", object, name)
	e.assign(instr, fmt.Sprintf("i64 %d", tagNone))
	return nil
}

// emitVarsBuiltin lowers vars(obj). The no-argument form is locals(), which the
// native backend does not model, so it stays an explicit diagnostic.
func (e *emitter) emitVarsBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("vars", instr); err != nil {
		return err
	}
	if len(instr.Call) == 0 {
		return fmt.Errorf("native: vars() without an argument is not supported yet: locals() is unavailable")
	}
	if len(instr.Call) != 1 {
		return fmt.Errorf("native: vars() with %d arguments is not supported yet", len(instr.Call))
	}
	object, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_vars_value(i64 %s)", object))
	return nil
}

// emitDirBuiltin lowers dir(obj). dir() without an argument is locals(), which
// the native backend does not model, so it stays an explicit diagnostic.
func (e *emitter) emitDirBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("dir", instr); err != nil {
		return err
	}
	if len(instr.Call) == 0 {
		return fmt.Errorf("native: dir() without an argument is not supported yet: locals() is unavailable")
	}
	if len(instr.Call) != 1 {
		return fmt.Errorf("native: dir() with %d arguments is not supported yet", len(instr.Call))
	}
	object, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_dir_value(i64 %s)", object))
	return nil
}
