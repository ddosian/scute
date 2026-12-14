package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// Class hooks (P7.09) emitted as LLVM IR: the native type.__new__/__init__/
// __prepare__ entries installed on the built-in type object, the implicit
// classmethod that runs __init_subclass__, and the classmethod/staticmethod
// descriptor helpers. Metaclass selection and the creation protocol live in
// metaclass_ir.go.

func (e *emitter) emitTypeEntries(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_type_new_entry implements type.__new__(mcs, name, bases, ns, **kwds):
; it builds the type, installs slots, runs __set_name__ and then
; __init_subclass__. __name__ is always replaced by the name argument;
; __qualname__ defaults to the name.
define internal i64 @scute_type_new_entry(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {
entry:
  %%exact = icmp eq i32 %%argc, 4
  br i1 %%exact, label %%body, label %%bad_args
body:
  %%metap = getelementptr i64, ptr %%argv, i64 0
  %%meta = load i64, ptr %%metap
  %%namep = getelementptr i64, ptr %%argv, i64 1
  %%name = load i64, ptr %%namep
  %%basesp = getelementptr i64, ptr %%argv, i64 2
  %%basesraw = load i64, ptr %%basesp
  %%nsp = getelementptr i64, ptr %%argv, i64 3
  %%nsraw = load i64, ptr %%nsp
  %%meta_ok = call i64 @scute_is_type_value(i64 %%meta)
  %%metavalid = icmp ne i64 %%meta_ok, 0
  br i1 %%metavalid, label %%check_name, label %%bad_meta
check_name:
  %%ntag = and i64 %%name, 7
  %%isstr = icmp eq i64 %%ntag, %d
  br i1 %%isstr, label %%check_ns, label %%bad_name
check_ns:
  %%nsresolved = call i64 @scute_resolve_boxed(i64 %%nsraw)
  %%nstag = and i64 %%nsresolved, 7
  %%nsobj = icmp eq i64 %%nstag, 0
  br i1 %%nsobj, label %%ns_kind, label %%bad_ns
ns_kind:
  %%nsaddr = and i64 %%nsresolved, -8
  %%nsptr = inttoptr i64 %%nsaddr to ptr
  %%nskind = load i64, ptr %%nsptr
  %%isdict = icmp eq i64 %%nskind, %d
  br i1 %%isdict, label %%prepare, label %%bad_ns
prepare:
  %%bases = call i64 @scute_type_bases_list(i64 %%basesraw)
  %%bases_pending = load i64, ptr @.scute_pending_exception
  %%bases_failed = icmp ne i64 %%bases_pending, 0
  br i1 %%bases_failed, label %%bad_bases, label %%names
names:
  %%nslive = call i64 @scute_resolve_boxed(i64 %%nsraw)
  %%mapping0 = call i64 @scute_dict_copy(i64 %%nslive)
  %%namekeyptr = ptrtoint ptr %s to i64
  %%namekey = or i64 %%namekeyptr, %d
  %%put1 = call i64 @scute_dict_put(i64 %%mapping0, i64 %%namekey, i64 %%name)
  %%qualkeyptr = ptrtoint ptr %s to i64
  %%qualkey = or i64 %%qualkeyptr, %d
  %%qualidx = call i64 @scute_dict_find_index(i64 %%put1, i64 %%qualkey)
  %%hasqual = icmp sge i64 %%qualidx, 0
  br i1 %%hasqual, label %%module, label %%putqual
putqual:
  %%put2 = call i64 @scute_dict_put(i64 %%put1, i64 %%qualkey, i64 %%name)
  br label %%module
module:
  %%mapping = phi i64 [ %%put1, %%names ], [ %%put2, %%putqual ]
  %%made = call i64 @scute_type_build(i64 %%meta, i64 %%name, i64 %%bases, i64 %%mapping)
  %%unused_slots = call i64 @scute_type_apply_slots(i64 %%made)
  call void @scute_type_set_names(i64 %%made)
  %%hookdict = call i64 @scute_dict_copy(i64 %%kwdict)
  %%unused_hook = call i64 @scute_init_subclass(i64 %%made, i64 %%hookdict)
  ret i64 %%made
bad_args:
  call void @scute_raise(ptr %s)
  ret i64 3
bad_bases:
  ret i64 3
bad_meta:
  call void @scute_raise(ptr %s)
  ret i64 3
bad_name:
  call void @scute_raise(ptr %s)
  ret i64 3
bad_ns:
  call void @scute_raise(ptr %s)
  ret i64 3
}

; scute_type_init_entry implements type.__init__(cls, name, bases, ns, **kwds),
; which accepts and ignores its arguments.
define internal i64 @scute_type_init_entry(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {
entry:
  ret i64 %d
}

; scute_type_prepare_entry implements type.__prepare__(name, bases, **kwds),
; returning the plain dictionary namespace Scute supports.
define internal i64 @scute_type_prepare_entry(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {
entry:
  %%namespace = call i64 @scute_dict_new(i64 0)
  ret i64 %%namespace
}

; scute_object_init_subclass_entry implements object.__init_subclass__, which
; rejects class-header keywords, matching CPython's TypeError.
define internal i64 @scute_object_init_subclass_entry(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {
entry:
  %%count = call i64 @scute_dict_len_raw(i64 %%kwdict)
  %%has = icmp ne i64 %%count, 0
  br i1 %%has, label %%reject, label %%ok
reject:
  call void @scute_raise(ptr %s)
  ret i64 3
ok:
  ret i64 %d
}
`,
		tagStr,
		containerKindDict,
		e.str("__name__"), tagStr,
		e.str("__qualname__"), tagStr,
		m.typeNewArgs,
		m.metaclassType,
		m.typeName,
		m.typeNamespace,
		tagNone,
		m.initSubclassKeywords,
		tagNone)
}

// emitWrapperBuiltin lowers the classmethod() and staticmethod() decorators.
// They are non-data descriptors, so the descriptor kind classifier treats them
// as ordinary class values for precedence and binding handles them in
// scute_descriptor_get.
func (e *emitter) emitWrapperBuiltin(instr *ir.Instruction, helper string) error {
	if len(instr.Call) != 1 {
		return fmt.Errorf("native: %s() takes exactly one argument", helper)
	}
	if instr.Call[0].Kind != ir.PositionalArg {
		return fmt.Errorf("native: %s() does not accept keyword arguments", helper)
	}
	value, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @%s(i64 %s)", helper, value))
	return nil
}

func (e *emitter) emitClassMethodSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_classmethod_new boxes a classmethod descriptor (kind %d).
define internal i64 @scute_classmethod_new(i64 %%function) {
entry:
  %%ptr = call ptr @scute_alloc_words(i64 2)
  store i64 %d, ptr %%ptr
  %%fp = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%function, ptr %%fp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

; scute_staticmethod_new boxes a staticmethod descriptor (kind %d).
define internal i64 @scute_staticmethod_new(i64 %%function) {
entry:
  %%ptr = call ptr @scute_alloc_words(i64 2)
  store i64 %d, ptr %%ptr
  %%fp = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%function, ptr %%fp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

; scute_classmethod_unwrap reads the wrapped callable of a classmethod or
; staticmethod descriptor.
define internal i64 @scute_descriptor_wrapped(i64 %%value) {
entry:
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%fp = getelementptr i64, ptr %%ptr, i64 1
  %%function = load i64, ptr %%fp
  ret i64 %%function
}
`,
		containerKindClassMethod, containerKindClassMethod,
		containerKindStaticMethod, containerKindStaticMethod)
}
