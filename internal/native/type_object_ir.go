package native

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

// Built-in type objects and the type predicates emitted as target-independent
// LLVM IR.
//
// P7.11 adds first-class type objects for int, float, bool, str, list, tuple,
// dict, set, range, function, type and NoneType. The user-class object model is
// still the own-class model (inheritance is P7.08), so:
//
//   - a built-in type object is an ordinary kind-15 object whose bases list is
//     empty and whose dictionary carries __name__ and __qualname__;
//   - isinstance compares the value's type value against the requested type,
//     with the single built-in subclass relation bool -> int;
//   - issubclass compares two type values the same way;
//   - built-in exception classes are ordinary type objects since P7.14, so an
//     exception instance's class participates in the same MRO walk and user
//     exception subclasses need no special case.
//
// Every type object is created lazily through one accessor per built-in type so
// the identities are stable no matter where the first use occurs. Exception
// class accessors live in exception_ir.go.
//
// Calling a built-in type object indirectly (t = int; t(3)) is refused
// explicitly instead of fabricating an instance of a built-in type; the
// conversion call forms stay statically lowered.

// builtinTypeSpec names one built-in type object. global holds the lazily
// assigned tagged value, accessor is the nullary function that creates or
// returns it, and name is the exported __name__.
type builtinTypeSpec struct {
	global   string
	accessor string
	name     string
}

// builtinTypeSpecs is the fixed, deterministic set of built-in type objects.
// Slice order is the emission order, never map order.
var builtinTypeSpecs = []builtinTypeSpec{
	{global: "@.scute_type_int", accessor: "scute_type_int_value", name: "int"},
	{global: "@.scute_type_float", accessor: "scute_type_float_value", name: "float"},
	{global: "@.scute_type_bool", accessor: "scute_type_bool_value", name: "bool"},
	{global: "@.scute_type_str", accessor: "scute_type_str_value", name: "str"},
	{global: "@.scute_type_bytes", accessor: "scute_type_bytes_value", name: "bytes"},
	{global: "@.scute_type_bytearray", accessor: "scute_type_bytearray_value", name: "bytearray"},
	{global: "@.scute_type_list", accessor: "scute_type_list_value", name: "list"},
	{global: "@.scute_type_tuple", accessor: "scute_type_tuple_value", name: "tuple"},
	{global: "@.scute_type_dict", accessor: "scute_type_dict_value", name: "dict"},
	{global: "@.scute_type_set", accessor: "scute_type_set_value", name: "set"},
	{global: "@.scute_type_range", accessor: "scute_type_range_value", name: "range"},
	{global: "@.scute_type_function", accessor: "scute_type_function_value", name: "function"},
	{global: "@.scute_type_property", accessor: "scute_type_property_value", name: "property"},
	{global: "@.scute_type_member_descriptor", accessor: "scute_type_member_descriptor_value", name: "member_descriptor"},
	{global: "@.scute_type_object", accessor: "scute_type_type_value", name: "type"},
	{global: "@.scute_type_none", accessor: "scute_type_none_value", name: "NoneType"},
	{global: "@.scute_type_native_pointer", accessor: "scute_type_native_pointer_value", name: "native_pointer"},
}

// builtinTypeAccessor maps a language builtin that denotes a type to the
// accessor returning its type object. NoneType, function and member_descriptor
// are reachable only through type(), exactly as in CPython, and therefore have
// no name binding. property doubles as the callable builtin: a value context
// yields the type object while a direct call still lowers to the property
// constructor.
func builtinTypeAccessor(name string) (string, bool) {
	switch name {
	case "int", "float", "bool", "str", "bytes", "bytearray", "list", "tuple", "dict", "set", "range", "type", "property":
	default:
		return "", false
	}
	for _, spec := range builtinTypeSpecs {
		if spec.name == name {
			return spec.accessor, true
		}
	}
	return "", false
}

func (e *emitter) emitBuiltinTypeAccessors() {
	nameKey := e.str("__name__")
	qualnameKey := e.str("__qualname__")
	for _, spec := range builtinTypeSpecs {
		name := e.str(spec.name)
		extras := ""
		if spec.name == "type" {
			// type exposes the class-creation protocol so user metaclasses can
			// chain through super(): __new__ is a staticmethod, __init__ a plain
			// function and __prepare__ a classmethod, matching CPython.
			extras = fmt.Sprintf(`  %%newcodep = ptrtoint ptr @scute_type_new_entry to i64
  %%newfn = call i64 @scute_function_new(i64 %%newcodep, i64 4, i64 1, i64 0, i64 4)
  %%newwrapped = call i64 @scute_staticmethod_new(i64 %%newfn)
  %%initcodep = ptrtoint ptr @scute_type_init_entry to i64
  %%initfn = call i64 @scute_function_new(i64 %%initcodep, i64 4, i64 1, i64 0, i64 4)
  %%prepcodep = ptrtoint ptr @scute_type_prepare_entry to i64
  %%prepfn = call i64 @scute_function_new(i64 %%prepcodep, i64 3, i64 1, i64 0, i64 3)
  %%prepwrapped = call i64 @scute_classmethod_new(i64 %%prepfn)
  %%newkeyp = ptrtoint ptr %s to i64
  %%newkey = or i64 %%newkeyp, %d
  %%dict3 = call i64 @scute_dict_put(i64 %%dict2, i64 %%newkey, i64 %%newwrapped)
  %%initkeyp = ptrtoint ptr %s to i64
  %%initkey = or i64 %%initkeyp, %d
  %%dict4 = call i64 @scute_dict_put(i64 %%dict3, i64 %%initkey, i64 %%initfn)
  %%prepkeyp = ptrtoint ptr %s to i64
  %%prepkey = or i64 %%prepkeyp, %d
  %%dict5 = call i64 @scute_dict_put(i64 %%dict4, i64 %%prepkey, i64 %%prepwrapped)
`, e.str("__new__"), tagStr, e.str("__init__"), tagStr, e.str("__prepare__"), tagStr)
			fmt.Fprintf(&e.out, `; %s returns the interned type object for %s.
; The accessor creates it on first use so type() results are always identical.
define internal i64 @%s() {
entry:
  %%current = load i64, ptr %s
  %%exists = icmp ne i64 %%current, 0
  br i1 %%exists, label %%have, label %%create
create:
  %%namep = ptrtoint ptr %s to i64
  %%name = or i64 %%namep, %d
  %%bases = call i64 @scute_list_new(i64 0)
  %%dict0 = call i64 @scute_dict_new(i64 0)
  %%namekeyp = ptrtoint ptr %s to i64
  %%namekey = or i64 %%namekeyp, %d
  %%dict1 = call i64 @scute_dict_put(i64 %%dict0, i64 %%namekey, i64 %%name)
  %%qualkeyp = ptrtoint ptr %s to i64
  %%qualkey = or i64 %%qualkeyp, %d
  %%dict2 = call i64 @scute_dict_put(i64 %%dict1, i64 %%qualkey, i64 %%name)
%s  %%made = call i64 @scute_type_new(i64 %%name, i64 %%bases, i64 %%dict5)
  store i64 %%made, ptr %s
  br label %%have
have:
  %%result = phi i64 [ %%current, %%entry ], [ %%made, %%create ]
  ret i64 %%result
}
`, spec.name, spec.name, spec.accessor, spec.global, name, tagStr,
				nameKey, tagStr, qualnameKey, tagStr, extras, spec.global)
			continue
		}
		fmt.Fprintf(&e.out, `; %s returns the interned type object for %s.
; The accessor creates it on first use so type() results are always identical.
define internal i64 @%s() {
entry:
  %%current = load i64, ptr %s
  %%exists = icmp ne i64 %%current, 0
  br i1 %%exists, label %%have, label %%create
create:
  %%namep = ptrtoint ptr %s to i64
  %%name = or i64 %%namep, %d
  %%bases = call i64 @scute_list_new(i64 0)
  %%dict0 = call i64 @scute_dict_new(i64 0)
  %%namekeyp = ptrtoint ptr %s to i64
  %%namekey = or i64 %%namekeyp, %d
  %%dict1 = call i64 @scute_dict_put(i64 %%dict0, i64 %%namekey, i64 %%name)
  %%qualkeyp = ptrtoint ptr %s to i64
  %%qualkey = or i64 %%qualkeyp, %d
  %%dict2 = call i64 @scute_dict_put(i64 %%dict1, i64 %%qualkey, i64 %%name)
  %%made = call i64 @scute_type_new(i64 %%name, i64 %%bases, i64 %%dict2)
  store i64 %%made, ptr %s
  br label %%have
have:
  %%result = phi i64 [ %%current, %%entry ], [ %%made, %%create ]
  ret i64 %%result
}
`, spec.name, spec.name, spec.accessor, spec.global, name, tagStr,
			nameKey, tagStr, qualnameKey, tagStr, spec.global)
	}
	e.line("")
}

// emitTypeObjectSupport emits the built-in type objects and the predicates
// that use them.
func (e *emitter) emitTypeObjectSupport(m containerMessages) {
	e.emitBuiltinTypeAccessors()
	e.emitTypePredicates(m)
}

func (e *emitter) emitTypePredicates(m containerMessages) {
	text := `; scute_type_of_optional returns the type value for a runtime value, or 0 for
; a value kind that has no built-in type object yet. isinstance treats 0 as no
; match and type() turns it into the explicit unsupported diagnostic.
;
; A dict or set that grew leaves a kind-13 superseded record at the old address,
; and every name or container that still holds the old tagged pointer keeps
; referring to the live object through that record (see container_ir.go). Type
; identity is a property of the live object, so the boxed arm resolves the chain
; before reading the kind; otherwise type(), isinstance(), class patterns and
; their type names would fall into the "unknown" arm for a plain dict or set.
define internal i64 @scute_type_of_optional(i64 %value) {
entry:
  %tag = and i64 %value, 7
  switch i64 %tag, label %object [
    i64 1, label %int
    i64 2, label %bool
    i64 3, label %none
    i64 4, label %str
    i64 5, label %float
    i64 6, label %list
    i64 7, label %tuple
  ]
int:
  %intv = call i64 @scute_type_int_value()
  ret i64 %intv
bool:
  %boolv = call i64 @scute_type_bool_value()
  ret i64 %boolv
none:
  %nonev = call i64 @scute_type_none_value()
  ret i64 %nonev
str:
  %strv = call i64 @scute_type_str_value()
  ret i64 %strv
float:
  %floatv = call i64 @scute_type_float_value()
  ret i64 %floatv
list:
  %listv = call i64 @scute_type_list_value()
  ret i64 %listv
tuple:
  %tuplev = call i64 @scute_type_tuple_value()
  ret i64 %tuplev
object:
  %resolved = call i64 @scute_resolve_boxed(i64 %value)
  %addr = and i64 %resolved, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  switch i64 %kind, label %unknown [
    i64 @@KIND_RANGE@@, label %range
    i64 @@KIND_DICT@@, label %dict
    i64 @@KIND_SET@@, label %set
    i64 @@KIND_FUNC@@, label %function
    i64 @@KIND_TYPE@@, label %type
    i64 @@KIND_INSTANCE@@, label %instance
    i64 @@KIND_EXCEPTION@@, label %exception
    i64 @@KIND_BIGINT@@, label %int
    i64 @@KIND_PROPERTY@@, label %property
    i64 @@KIND_SLOTDESC@@, label %member_descriptor
    i64 @@KIND_BYTES@@, label %bytes
    i64 @@KIND_BYTEARRAY@@, label %bytearray
    i64 @@KIND_NATIVEPTR@@, label %native_pointer
  ]
bytes:
  %bytesv = call i64 @scute_type_bytes_value()
  ret i64 %bytesv
bytearray:
  %bytearrayv = call i64 @scute_type_bytearray_value()
  ret i64 %bytearrayv
native_pointer:
  %nativepointerv = call i64 @scute_type_native_pointer_value()
  ret i64 %nativepointerv
range:
  %rangev = call i64 @scute_type_range_value()
  ret i64 %rangev
dict:
  %dictv = call i64 @scute_type_dict_value()
  ret i64 %dictv
set:
  %setv = call i64 @scute_type_set_value()
  ret i64 %setv
function:
  %functionv = call i64 @scute_type_function_value()
  ret i64 %functionv
property:
  %propertyv = call i64 @scute_type_property_value()
  ret i64 %propertyv
member_descriptor:
  %memberv = call i64 @scute_type_member_descriptor_value()
  ret i64 %memberv
type:
  %typev = call i64 @scute_type_metaclass(i64 %value)
  ret i64 %typev
instance:
  %tp = getelementptr i64, ptr %ptr, i64 1
  %instance_type = load i64, ptr %tp
  ret i64 %instance_type
exception:
  ; P7.14: an exception instance stores its class value directly, so type()
  ; returns the interned built-in class or the user exception subclass.
  %excclassp = getelementptr i64, ptr %ptr, i64 2
  %excclass = load i64, ptr %excclassp
  ret i64 %excclass
unknown:
  ret i64 0
}

; scute_type_of implements the type() builtin. Values without a type object are
; an explicit diagnostic, never a guessed answer.
define internal i64 @scute_type_of(i64 %value) {
entry:
  %type = call i64 @scute_type_of_optional(i64 %value)
  %known = icmp ne i64 %type, 0
  br i1 %known, label %have, label %unsupported
have:
  ret i64 %type
unsupported:
  call void @scute_rt_error(ptr @@MSG_TYPE_UNSUPPORTED@@)
  unreachable
}

; scute_type_is_builtin_exception reports whether a type object is one of the
; built-in exception classes, which are immutable like the other built-in
; types. User exception subclasses do not carry the marker.
define internal i64 @scute_type_is_builtin_exception(i64 %type) {
entry:
  %tag = and i64 %type, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %check, label %no
check:
  %addr = and i64 %type, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %istype = icmp eq i64 %kind, @@KIND_TYPE@@
  br i1 %istype, label %flags, label %no
flags:
  %fp = getelementptr i64, ptr %ptr, i64 6
  %value = load i64, ptr %fp
  %bit = and i64 %value, 2
  %set = icmp ne i64 %bit, 0
  br i1 %set, label %yes, label %no
yes:
  ret i64 1
no:
  ret i64 0
}

; scute_type_repr_into renders repr(type): <class 'Name'> for built-in types
; and <class 'module.Name'> for classes with a non-builtins __module__, which is
; CPython's spelling.
define internal i64 @scute_type_repr_into(i64 %type, ptr %buf, i64 %pos) {
entry:
  %addr = and i64 %type, -8
  %ptr = inttoptr i64 %addr to ptr
  %openpos = call i64 @scute_repr_cstr(ptr @@CLASSOPEN@@, ptr %buf, i64 %pos)
  %namep = getelementptr i64, ptr %ptr, i64 1
  %name = load i64, ptr %namep
  %dictp = getelementptr i64, ptr %ptr, i64 3
  %dict = load i64, ptr %dictp
  %live = call i64 @scute_resolve_boxed(i64 %dict)
  %modkeyp = ptrtoint ptr @@MODNAME@@ to i64
  %modkey = or i64 %modkeyp, 4
  %idx = call i64 @scute_dict_find_index(i64 %live, i64 %modkey)
  %missing = icmp slt i64 %idx, 0
  br i1 %missing, label %plain, label %module
module:
  %mod = call i64 @scute_dict_get(i64 %live, i64 %modkey)
  %bip = ptrtoint ptr @@BUILTINS@@ to i64
  %bi = or i64 %bip, 4
  %same = call i64 @scute_equal_value(i64 %mod, i64 %bi)
  %isbi = icmp ne i64 %same, 0
  br i1 %isbi, label %plain, label %qualified
qualified:
  %modaddr = and i64 %mod, -8
  %modptr = inttoptr i64 %modaddr to ptr
  %mpos = call i64 @scute_repr_cstr(ptr %modptr, ptr %buf, i64 %openpos)
  %dotpos = call i64 @scute_repr_putc(ptr %buf, i64 %mpos, i8 46)
  br label %writename
plain:
  br label %writename
writename:
  %start = phi i64 [ %openpos, %plain ], [ %dotpos, %qualified ]
  %nameaddr = and i64 %name, -8
  %nameptr = inttoptr i64 %nameaddr to ptr
  %npos = call i64 @scute_repr_cstr(ptr %nameptr, ptr %buf, i64 %start)
  %closepos = call i64 @scute_repr_cstr(ptr @@CLASSCLOSE@@, ptr %buf, i64 %npos)
  ret i64 %closepos
}

; scute_is_builtin_type reports whether a type object is one of the interned
; built-in type objects. Calling one indirectly is not supported yet, so
; scute_class_call refuses instead of fabricating an instance of a built-in
; type. The slot loads avoid creating type objects that have not been used yet.
define internal i64 @scute_is_builtin_type(i64 %type) {
entry:
  %intv = load i64, ptr @.scute_type_int
  %isint = icmp eq i64 %type, %intv
  br i1 %isint, label %yes, label %check_float
check_float:
  %floatv = load i64, ptr @.scute_type_float
  %isfloat = icmp eq i64 %type, %floatv
  br i1 %isfloat, label %yes, label %check_bool
check_bool:
  %boolv = load i64, ptr @.scute_type_bool
  %isbool = icmp eq i64 %type, %boolv
  br i1 %isbool, label %yes, label %check_str
check_str:
  %strv = load i64, ptr @.scute_type_str
  %isstr = icmp eq i64 %type, %strv
  br i1 %isstr, label %yes, label %check_bytes
check_bytes:
  %bytesv = load i64, ptr @.scute_type_bytes
  %isbytes = icmp eq i64 %type, %bytesv
  br i1 %isbytes, label %yes, label %check_bytearray
check_bytearray:
  %bytearrayv = load i64, ptr @.scute_type_bytearray
  %isbytearray = icmp eq i64 %type, %bytearrayv
  br i1 %isbytearray, label %yes, label %check_list
check_list:
  %listv = load i64, ptr @.scute_type_list
  %islist = icmp eq i64 %type, %listv
  br i1 %islist, label %yes, label %check_tuple
check_tuple:
  %tuplev = load i64, ptr @.scute_type_tuple
  %istuple = icmp eq i64 %type, %tuplev
  br i1 %istuple, label %yes, label %check_dict
check_dict:
  %dictv = load i64, ptr @.scute_type_dict
  %isdict = icmp eq i64 %type, %dictv
  br i1 %isdict, label %yes, label %check_set
check_set:
  %setv = load i64, ptr @.scute_type_set
  %isset = icmp eq i64 %type, %setv
  br i1 %isset, label %yes, label %check_range
check_range:
  %rangev = load i64, ptr @.scute_type_range
  %isrange = icmp eq i64 %type, %rangev
  br i1 %isrange, label %yes, label %check_function
check_function:
  %functionv = load i64, ptr @.scute_type_function
  %isfunction = icmp eq i64 %type, %functionv
  br i1 %isfunction, label %yes, label %check_type
check_type:
  %typev = load i64, ptr @.scute_type_object
  %istype = icmp eq i64 %type, %typev
  br i1 %istype, label %yes, label %check_none
check_none:
  %nonev = load i64, ptr @.scute_type_none
  %isnone = icmp eq i64 %type, %nonev
  br i1 %isnone, label %yes, label %check_property
check_property:
  %propertyv = load i64, ptr @.scute_type_property
  %isproperty = icmp eq i64 %type, %propertyv
  br i1 %isproperty, label %yes, label %check_member_descriptor
check_member_descriptor:
  %memberv = load i64, ptr @.scute_type_member_descriptor
  %ismember = icmp eq i64 %type, %memberv
  br i1 %ismember, label %yes, label %check_exception
check_exception:
  %builtinexc = call i64 @scute_type_is_builtin_exception(i64 %type)
  %isexception = icmp ne i64 %builtinexc, 0
  br i1 %isexception, label %yes, label %no
yes:
  ret i64 1
no:
  ret i64 0
}

; scute_type_operand reports whether a value may be used as a class operand:
; a type object (kind 15). Built-in exception classes are type objects since
; P7.14, so they need no separate arm.
define internal i64 @scute_type_operand(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %object, label %no
object:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %istype = icmp eq i64 %kind, @@KIND_TYPE@@
  br i1 %istype, label %yes, label %no
yes:
  ret i64 1
no:
  ret i64 0
}

; scute_type_matches reports the isinstance/issubclass relation for two class
; operands: the synthetic object root, exception-instance subjects, own-class
; equality and the C3 MRO walk (plus bool -> int).
define internal i64 @scute_type_matches(i64 %type, i64 %cls) {
entry:
  ; Every Python class derives from object, including the built-in type
  ; objects whose internal MRO list has no bases. Class patterns and
  ; isinstance/issubclass therefore treat object as the universal root.
  %objectv = call i64 @scute_object_type()
  %isobject = icmp eq i64 %cls, %objectv
  br i1 %isobject, label %yes, label %type_subject
type_subject:
  ; The first operand is usually a type, but an exception instance stands for
  ; its class so isinstance(exc, BaseException) shares the MRO walk.
  %tag = and i64 %type, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %check_exception_instance, label %plain
check_exception_instance:
  %addr = and i64 %type, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isexc = icmp eq i64 %kind, @@KIND_EXCEPTION@@
  br i1 %isexc, label %from_exception, label %plain
from_exception:
  %classp = getelementptr i64, ptr %ptr, i64 2
  %class = load i64, ptr %classp
  br label %plain
plain:
  %subject = phi i64 [ %type, %type_subject ], [ %type, %check_exception_instance ], [ %class, %from_exception ]
  %same = icmp eq i64 %subject, %cls
  br i1 %same, label %yes, label %mro_check
mro_check:
  %mro_hit = call i64 @scute_mro_contains(i64 %subject, i64 %cls)
  %mro_yes = icmp ne i64 %mro_hit, 0
  br i1 %mro_yes, label %yes, label %builtin_relation
builtin_relation:
  %boolv = call i64 @scute_type_bool_value()
  %intv = call i64 @scute_type_int_value()
  %isbool = icmp eq i64 %subject, %boolv
  %isint = icmp eq i64 %cls, %intv
  %bool_is_int = and i1 %isbool, %isint
  br i1 %bool_is_int, label %yes, label %no
yes:
  ret i64 1
no:
  ret i64 0
}

; scute_isinstance_value implements isinstance(obj, cls). A tuple (including a
; nested tuple) tests each element in order; an invalid element is the same
; explicit TypeError CPython raises.
define internal i64 @scute_isinstance_value(i64 %obj, i64 %cls) {
entry:
  %tag = and i64 %cls, 7
  %istuple = icmp eq i64 %tag, 7
  br i1 %istuple, label %tuple, label %single
single:
  %ok = call i64 @scute_type_operand(i64 %cls)
  %valid = icmp ne i64 %ok, 0
  br i1 %valid, label %check, label %bad
bad:
  call void @scute_raise(ptr @@MSG_ISINSTANCE@@)
  ret i64 2
check:
  %type = call i64 @scute_type_of_optional(i64 %obj)
  %known = icmp ne i64 %type, 0
  br i1 %known, label %match, label %no
match:
  %hit = call i64 @scute_type_matches(i64 %type, i64 %cls)
  %truth = icmp ne i64 %hit, 0
  br i1 %truth, label %yes, label %no
tuple:
  %taddr = and i64 %cls, -8
  %tptr = inttoptr i64 %taddr to ptr
  %tlenp = getelementptr i64, ptr %tptr, i64 0
  %tlen = load i64, ptr %tlenp
  br label %loop
loop:
  %i = phi i64 [ 0, %tuple ], [ %next, %advance ]
  %done = icmp sge i64 %i, %tlen
  br i1 %done, label %no, label %body
body:
  %off = add i64 %i, 1
  %ep = getelementptr i64, ptr %tptr, i64 %off
  %elem = load i64, ptr %ep
  %hit2 = call i64 @scute_isinstance_value(i64 %obj, i64 %elem)
  %truth2 = icmp eq i64 %hit2, 10
  br i1 %truth2, label %yes, label %cont
cont:
  %pending = load i64, ptr @.scute_pending_exception
  %failed = icmp ne i64 %pending, 0
  br i1 %failed, label %no, label %advance
advance:
  %next = add i64 %i, 1
  br label %loop
yes:
  ret i64 10
no:
  ret i64 2
}

; scute_issubclass_value implements issubclass(cls, other). The first argument
; must be a class; the second may be a class or a tuple of classes.
define internal i64 @scute_issubclass_value(i64 %cls, i64 %other) {
entry:
  %first = call i64 @scute_type_operand(i64 %cls)
  %firstok = icmp ne i64 %first, 0
  br i1 %firstok, label %check_other, label %bad_first
bad_first:
  call void @scute_raise(ptr @@MSG_ISSCLASS1@@)
  ret i64 2
check_other:
  %tag = and i64 %other, 7
  %istuple = icmp eq i64 %tag, 7
  br i1 %istuple, label %tuple, label %single
single:
  %ok = call i64 @scute_type_operand(i64 %other)
  %valid = icmp ne i64 %ok, 0
  br i1 %valid, label %match, label %bad_other
bad_other:
  call void @scute_raise(ptr @@MSG_ISSCLASS2@@)
  ret i64 2
match:
  %hit = call i64 @scute_type_matches(i64 %cls, i64 %other)
  %truth = icmp ne i64 %hit, 0
  br i1 %truth, label %yes, label %no
tuple:
  %taddr = and i64 %other, -8
  %tptr = inttoptr i64 %taddr to ptr
  %tlen = load i64, ptr %tptr
  br label %loop
loop:
  %i = phi i64 [ 0, %tuple ], [ %next, %advance ]
  %done = icmp sge i64 %i, %tlen
  br i1 %done, label %no, label %body
body:
  %off = add i64 %i, 1
  %ep = getelementptr i64, ptr %tptr, i64 %off
  %elem = load i64, ptr %ep
  %hit2 = call i64 @scute_issubclass_value(i64 %cls, i64 %elem)
  %truth2 = icmp eq i64 %hit2, 10
  br i1 %truth2, label %yes, label %cont
cont:
  %pending = load i64, ptr @.scute_pending_exception
  %failed = icmp ne i64 %pending, 0
  br i1 %failed, label %no, label %advance
advance:
  %next = add i64 %i, 1
  br label %loop
yes:
  ret i64 10
no:
  ret i64 2
}

`
	replacer := strings.NewReplacer(
		"@@KIND_RANGE@@", fmt.Sprintf("%d", containerKindRange),
		"@@KIND_DICT@@", fmt.Sprintf("%d", containerKindDict),
		"@@KIND_SET@@", fmt.Sprintf("%d", containerKindSet),
		"@@KIND_FUNC@@", fmt.Sprintf("%d", containerKindFunc),
		"@@KIND_TYPE@@", fmt.Sprintf("%d", containerKindType),
		"@@KIND_INSTANCE@@", fmt.Sprintf("%d", containerKindInstance),
		"@@KIND_EXCEPTION@@", fmt.Sprintf("%d", containerKindException),
		"@@KIND_BIGINT@@", fmt.Sprintf("%d", containerKindBigInt),
		"@@KIND_PROPERTY@@", fmt.Sprintf("%d", containerKindProperty),
		"@@KIND_SLOTDESC@@", fmt.Sprintf("%d", containerKindSlotDescriptor),
		"@@KIND_BYTES@@", fmt.Sprintf("%d", containerKindBytes),
		"@@KIND_BYTEARRAY@@", fmt.Sprintf("%d", containerKindByteArray),
		"@@KIND_NATIVEPTR@@", fmt.Sprintf("%d", containerKindNativePtr),
		"@@CLASSOPEN@@", e.str("<class '"),
		"@@CLASSCLOSE@@", e.str("'>"),
		"@@MODNAME@@", e.str("__module__"),
		"@@BUILTINS@@", e.str("builtins"),
		"@@MSG_TYPE_UNSUPPORTED@@", m.typeUnsupported,
		"@@MSG_ISINSTANCE@@", m.isinstanceArgument,
		"@@MSG_ISSCLASS1@@", m.issubclassArgument,
		"@@MSG_ISSCLASS2@@", m.issubclassTuple,
	)
	e.out.WriteString(replacer.Replace(text))
}

// emitTypeBuiltin lowers type(). With one argument it returns the value's type;
// with three it creates a class through the metaclass protocol and forwards
// any keyword arguments to the class hooks, matching type(name, bases, ns,
// **kwds).
func (e *emitter) emitTypeBuiltin(fn *ir.Function, instr *ir.Instruction) error {
	positional := 0
	var forwarded []ir.CallArg
	for _, arg := range instr.Call {
		switch arg.Kind {
		case ir.PositionalArg:
			positional++
		case ir.KeywordArg, ir.DoubleStarArg:
			forwarded = append(forwarded, arg)
		}
	}
	switch positional {
	case 1:
		if len(forwarded) > 0 {
			return fmt.Errorf("native: type() with one argument does not accept keyword arguments")
		}
		value, err := e.value(instr.Call[0].Value)
		if err != nil {
			return err
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_type_of(i64 %s)", value))
		return nil
	case 3:
		name, err := e.value(instr.Call[0].Value)
		if err != nil {
			return err
		}
		bases, err := e.value(instr.Call[1].Value)
		if err != nil {
			return err
		}
		namespace, err := e.value(instr.Call[2].Value)
		if err != nil {
			return err
		}
		moduleName := e.moduleNameOf(fn)
		if moduleName == "" {
			moduleName = "__main__"
		}
		module := e.taggedString(moduleName)
		kwdict, err := e.keywordArgs(forwarded)
		if err != nil {
			return err
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_type_dynamic(i64 %s, i64 %s, i64 %s, i64 %s, i64 %s)",
			name, bases, namespace, module, kwdict))
		return nil
	default:
		return fmt.Errorf("native: type() with %d arguments is not supported yet", positional)
	}
}

// emitIsInstanceBuiltin lowers isinstance() and issubclass(). Both take exactly
// two positional arguments; tuples of classes are handled at run time.
func (e *emitter) emitIsInstanceBuiltin(instr *ir.Instruction, subclass bool) error {
	name, helper, arity := "isinstance", "scute_isinstance_value", 2
	if subclass {
		name, helper = "issubclass", "scute_issubclass_value"
	}
	if err := e.checkPositional(name, instr); err != nil {
		return err
	}
	if len(instr.Call) != arity {
		return fmt.Errorf("native: %s() with %d arguments is not supported yet", name, len(instr.Call))
	}
	first, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	second, err := e.value(instr.Call[1].Value)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @%s(i64 %s, i64 %s)", helper, first, second))
	return nil
}
