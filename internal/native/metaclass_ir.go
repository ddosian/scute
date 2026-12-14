package native

import "fmt"

// Metaclasses and class hooks emitted as target-independent LLVM IR (P7.09).
//
// Every type object records the class that created it in its tenth word:
//
//	type: [.. ][layout root][metaclass]
//
// A zero metaclass means "the built-in type object", which keeps the built-in
// type objects and the synthetic object type lazily created without a cycle.
// scute_type_metaclass resolves that default and is also what type() and
// __class__ read.
//
// Class creation follows CPython's type_call protocol:
//
//  1. scute_metaclass_select computes the most derived metaclass from the
//     bases and validates an explicit metaclass= keyword.
//  2. BUILD_CLASS asks the metaclass for __prepare__ (a plain dictionary when
//     the metaclass does not define it) and executes the class body into the
//     returned namespace.
//  3. scute_type_create calls metaclass.__new__(metaclass, name, bases, ns,
//     **kwds) and then metaclass.__init__(cls, name, bases, ns, **kwds) when
//     __new__ returned an instance of the metaclass. Unlike CPython, the
//     keyword dictionary is copied for every hook so a consuming **kwargs
//     binder cannot silently starve the next hook.
//
// type.__new__ itself is implemented by scute_type_new_entry: it builds the
// type, installs __slots__, calls __set_name__ and finally __init_subclass__ on
// the new class. Exposing it (with type.__init__ and type.__prepare__) in the
// built-in type object's dictionary is what makes the canonical metaclass idiom
//
//	class Meta(type):
//	    def __new__(mcs, name, bases, ns, **kwds):
//	        return super().__new__(mcs, name, bases, ns, **kwds)
//
// work through the ordinary attribute and super protocols.
//
// classmethod and staticmethod are small non-data descriptors (kinds 27 and
// 28) so class hooks can use the documented decorator forms and so
// __init_subclass__, which is an implicit classmethod, chains through super().
func (e *emitter) emitMetaclassSupport(m containerMessages) {
	e.emitMetaclassHelpers(m)
	e.emitTypeEntries(m)
	e.emitClassMethodSupport(m)
}

func (e *emitter) emitMetaclassHelpers(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_type_metaclass resolves the class that created a type. The built-in
; type objects and the synthetic object type leave the field zero, which means
; the interned type object.
define internal i64 @scute_type_metaclass(i64 %%type) {
entry:
  %%addr = and i64 %%type, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%mp = getelementptr i64, ptr %%ptr, i64 9
  %%meta = load i64, ptr %%mp
  %%unset = icmp eq i64 %%meta, 0
  br i1 %%unset, label %%default, label %%have
default:
  %%typev = call i64 @scute_type_type_value()
  ret i64 %%typev
have:
  ret i64 %%meta
}

; scute_is_type_value reports whether a value is a kind-15 type object.
define internal i64 @scute_is_type_value(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%object, label %%no
object:
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%istype = icmp eq i64 %%kind, %d
  br i1 %%istype, label %%yes, label %%no
yes:
  ret i64 1
no:
  ret i64 0
}

; scute_metaclass_select computes the most derived metaclass for a base list.
; A non-zero has_explicit selects the explicit metaclass when it is compatible;
; otherwise the bases' metaclasses must form a single subclass chain.
define internal i64 @scute_metaclass_select(i64 %%bases, i64 %%explicit, i64 %%has_explicit) {
entry:
  %%winnercell = alloca i64
  %%typeobj = call i64 @scute_type_type_value()
  store i64 %%typeobj, ptr %%winnercell
  %%count = call i64 @scute_list_len_raw(i64 %%bases)
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%explicit_check, label %%body
body:
  %%base = call i64 @scute_list_get_raw(i64 %%bases, i64 %%i)
  %%base_ok = call i64 @scute_is_type_value(i64 %%base)
  %%is_base = icmp ne i64 %%base_ok, 0
  br i1 %%is_base, label %%base_type, label %%bad_base
base_type:
  %%base_meta = call i64 @scute_type_metaclass(i64 %%base)
  %%winner = load i64, ptr %%winnercell
  %%winner_sub = call i64 @scute_type_matches(i64 %%winner, i64 %%base_meta)
  %%winner_ok = icmp ne i64 %%winner_sub, 0
  br i1 %%winner_ok, label %%next, label %%reverse
reverse:
  %%base_sub = call i64 @scute_type_matches(i64 %%base_meta, i64 %%winner)
  %%base_ok2 = icmp ne i64 %%base_sub, 0
  br i1 %%base_ok2, label %%take, label %%conflict
take:
  store i64 %%base_meta, ptr %%winnercell
  br label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%loop
explicit_check:
  %%has = icmp ne i64 %%has_explicit, 0
  br i1 %%has, label %%validate, label %%finish
validate:
  %%is_type = call i64 @scute_is_type_value(i64 %%explicit)
  %%valid = icmp ne i64 %%is_type, 0
  br i1 %%valid, label %%compare, label %%bad_type
compare:
  %%winner2 = load i64, ptr %%winnercell
  %%explicit_sub = call i64 @scute_type_matches(i64 %%explicit, i64 %%winner2)
  %%explicit_ok = icmp ne i64 %%explicit_sub, 0
  br i1 %%explicit_ok, label %%use_explicit, label %%compare_reverse
compare_reverse:
  %%winner_sub2 = call i64 @scute_type_matches(i64 %%winner2, i64 %%explicit)
  %%winner_ok2 = icmp ne i64 %%winner_sub2, 0
  br i1 %%winner_ok2, label %%use_explicit, label %%conflict
use_explicit:
  ret i64 %%explicit
finish:
  %%winner3 = load i64, ptr %%winnercell
  ret i64 %%winner3
conflict:
  call void @scute_raise(ptr %s)
  ret i64 3
bad_type:
  call void @scute_raise(ptr %s)
  ret i64 3
bad_base:
  call void @scute_raise(ptr %s)
  ret i64 3
}

; scute_type_bases_list normalises the bases tuple accepted by type.__new__ to
; the internal tagged list. Only a tuple is accepted, matching CPython's
; "argument 2 must be tuple" contract; the tuple is copied so slot layout
; computation and dynamic type() share one representation.
define internal i64 @scute_type_bases_list(i64 %%raw) {
entry:
  %%tag = and i64 %%raw, 7
  %%istuple = icmp eq i64 %%tag, 7
  br i1 %%istuple, label %%tuple, label %%bad
tuple:
  %%taddr = and i64 %%raw, -8
  %%tptr = inttoptr i64 %%taddr to ptr
  %%countp = getelementptr i64, ptr %%tptr, i64 0
  %%count = load i64, ptr %%countp
  %%out = call i64 @scute_list_new(i64 %%count)
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%tuple ], [ %%next, %%copy ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%finish, label %%copy
copy:
  %%off = add i64 %%i, 1
  %%src = getelementptr i64, ptr %%tptr, i64 %%off
  %%item = load i64, ptr %%src
  call void @scute_list_init(i64 %%out, i64 %%i, i64 %%item)
  %%next = add i64 %%i, 1
  br label %%loop
finish:
  ret i64 %%out
bad:
  call void @scute_raise(ptr %s)
  ret i64 3
}

; scute_type_bases_tuple converts the internal base list to the tuple exposed
; to __prepare__ and metaclass hooks, matching CPython's bases argument.
define internal i64 @scute_type_bases_tuple(i64 %%bases) {
entry:
  %%len = call i64 @scute_list_len_raw(i64 %%bases)
  %%tuple = call i64 @scute_tuple_new(i64 %%len)
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%body ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%exit, label %%body
body:
  %%item = call i64 @scute_list_get_raw(i64 %%bases, i64 %%i)
  call void @scute_tuple_init(i64 %%tuple, i64 %%i, i64 %%item)
  %%next = add i64 %%i, 1
  br label %%loop
exit:
  ret i64 %%tuple
}

; scute_dict_copy returns a shallow copy. Class hooks each receive their own
; keyword dictionary because the argument binder consumes entries with
; scute_kw_take; CPython passes a fresh **kwargs mapping to every hook.
define internal i64 @scute_dict_copy(i64 %%dict) {
entry:
  %%isnull = icmp eq i64 %%dict, 0
  br i1 %%isnull, label %%empty, label %%copy
empty:
  %%fresh = call i64 @scute_dict_new(i64 0)
  ret i64 %%fresh
copy:
  %%live = call i64 @scute_resolve_boxed(i64 %%dict)
  %%len = call i64 @scute_dict_len_raw(i64 %%live)
  %%out = call i64 @scute_dict_new(i64 %%len)
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%copy ], [ %%next, %%body ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%exit, label %%body
body:
  %%key = call i64 @scute_dict_key_at(i64 %%live, i64 %%i)
  %%value = call i64 @scute_dict_value_at(i64 %%live, i64 %%i)
  %%grown = call i64 @scute_dict_put(i64 %%out, i64 %%key, i64 %%value)
  %%next = add i64 %%i, 1
  br label %%loop
exit:
  ret i64 %%out
}

; scute_init_subclass runs the first __init_subclass__ after the new class in
; its MRO, bound to the new class, with the class-header keywords. It is an
; implicit classmethod, so a plain function is bound to the class exactly like
; super() would bind it.
define internal i64 @scute_init_subclass(i64 %%type, i64 %%kwdict) {
entry:
  %%hookptr = ptrtoint ptr %s to i64
  %%hookkey = or i64 %%hookptr, %d
  %%taddr = and i64 %%type, -8
  %%tptr = inttoptr i64 %%taddr to ptr
  %%mrop = getelementptr i64, ptr %%tptr, i64 5
  %%mro = load i64, ptr %%mrop
  %%len = call i64 @scute_list_len_raw(i64 %%mro)
  br label %%loop
loop:
  %%i = phi i64 [ 1, %%entry ], [ %%next, %%cont ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%missing, label %%body
body:
  %%class = call i64 @scute_list_get_raw(i64 %%mro, i64 %%i)
  %%caddr = and i64 %%class, -8
  %%cptr = inttoptr i64 %%caddr to ptr
  %%dp = getelementptr i64, ptr %%cptr, i64 3
  %%dict = load i64, ptr %%dp
  %%live = call i64 @scute_resolve_boxed(i64 %%dict)
  %%idx = call i64 @scute_dict_find_index(i64 %%live, i64 %%hookkey)
  %%absent = icmp slt i64 %%idx, 0
  br i1 %%absent, label %%cont, label %%found
cont:
  %%next = add i64 %%i, 1
  br label %%loop
found:
  %%value = call i64 @scute_dict_get(i64 %%live, i64 %%hookkey)
  %%hook = call i64 @scute_descriptor_get(i64 %%value, i64 %%type, i64 %%type)
  %%caller = call i64 @scute_dict_copy(i64 %%kwdict)
  %%result = call i64 @scute_call_value(i64 %%hook, i32 0, ptr null, i64 %%caller)
  ret i64 %%result
missing:
  %%kwcount = call i64 @scute_dict_len_raw(i64 %%kwdict)
  %%haskw = icmp ne i64 %%kwcount, 0
  br i1 %%haskw, label %%reject, label %%ok
reject:
  call void @scute_raise(ptr %s)
  ret i64 3
ok:
  ret i64 %d
}

; scute_type_create performs the metaclass call for class creation:
; meta(name, bases, namespace, **kwds). A metaclass that does not derive from
; type is invoked as an ordinary class, exactly like CPython's type_call. When
; __new__ returns an instance of the metaclass, __init__ runs and must return
; None.
define internal i64 @scute_type_create(i64 %%meta, i64 %%name, i64 %%bases, i64 %%ns, i64 %%kwdict) {
entry:
  %%typeobj = call i64 @scute_type_type_value()
  %%is_meta = call i64 @scute_type_matches(i64 %%meta, i64 %%typeobj)
  %%is_metab = icmp ne i64 %%is_meta, 0
  br i1 %%is_metab, label %%make_class, label %%instance_path
instance_path:
  %%iargv = alloca i64, i64 3
  store i64 %%name, ptr %%iargv
  %%ib0 = getelementptr i64, ptr %%iargv, i64 1
  store i64 %%bases, ptr %%ib0
  %%ib1 = getelementptr i64, ptr %%iargv, i64 2
  store i64 %%ns, ptr %%ib1
  %%idict = call i64 @scute_dict_copy(i64 %%kwdict)
  %%inst = call i64 @scute_class_call(i64 %%meta, i32 3, ptr %%iargv, i64 %%idict)
  ret i64 %%inst
make_class:
  %%newptr = ptrtoint ptr %s to i64
  %%newkey = or i64 %%newptr, %d
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%meta, i64 %%newkey)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has_new = icmp ne i64 %%found, 0
  br i1 %%has_new, label %%call_new, label %%default_new
default_new:
  %%dargv = alloca i64, i64 4
  store i64 %%meta, ptr %%dargv
  %%db0 = getelementptr i64, ptr %%dargv, i64 1
  store i64 %%name, ptr %%db0
  %%db1 = getelementptr i64, ptr %%dargv, i64 2
  store i64 %%bases, ptr %%db1
  %%db2 = getelementptr i64, ptr %%dargv, i64 3
  store i64 %%ns, ptr %%db2
  %%ddict = call i64 @scute_dict_copy(i64 %%kwdict)
  %%dcreated = call i64 @scute_type_new_entry(i32 4, ptr %%dargv, i64 %%ddict, i64 0)
  br label %%after_new
call_new:
  %%rawnew = extractvalue { i64, i64 } %%pair, 1
  %%newfn = call i64 @scute_descriptor_get(i64 %%rawnew, i64 %d, i64 %%meta)
  %%nargv = alloca i64, i64 4
  store i64 %%meta, ptr %%nargv
  %%nb0 = getelementptr i64, ptr %%nargv, i64 1
  store i64 %%name, ptr %%nb0
  %%nb1 = getelementptr i64, ptr %%nargv, i64 2
  store i64 %%bases, ptr %%nb1
  %%nb2 = getelementptr i64, ptr %%nargv, i64 3
  store i64 %%ns, ptr %%nb2
  %%ndict = call i64 @scute_dict_copy(i64 %%kwdict)
  %%ncreated = call i64 @scute_call_value(i64 %%newfn, i32 4, ptr %%nargv, i64 %%ndict)
  br label %%after_new
after_new:
  %%created = phi i64 [ %%dcreated, %%default_new ], [ %%ncreated, %%call_new ]
  %%pending = load i64, ptr @.scute_pending_exception
  %%failed = icmp ne i64 %%pending, 0
  br i1 %%failed, label %%abort, label %%check_instance
abort:
  ret i64 3
check_instance:
  %%match = call i64 @scute_isinstance_value(i64 %%created, i64 %%meta)
  %%is_instance = icmp eq i64 %%match, 10
  br i1 %%is_instance, label %%run_init, label %%done
done:
  ret i64 %%created
run_init:
  %%ctype = call i64 @scute_type_of_optional(i64 %%created)
  %%initptr = ptrtoint ptr %s to i64
  %%initkey = or i64 %%initptr, %d
  %%initpair = call { i64, i64 } @scute_type_lookup_optional(i64 %%ctype, i64 %%initkey)
  %%initfound = extractvalue { i64, i64 } %%initpair, 0
  %%has_init = icmp ne i64 %%initfound, 0
  br i1 %%has_init, label %%call_init, label %%done
call_init:
  %%rawinit = extractvalue { i64, i64 } %%initpair, 1
  %%initfn = call i64 @scute_descriptor_get(i64 %%rawinit, i64 %%created, i64 %%ctype)
  %%cargv = alloca i64, i64 3
  store i64 %%name, ptr %%cargv
  %%cb0 = getelementptr i64, ptr %%cargv, i64 1
  store i64 %%bases, ptr %%cb0
  %%cb1 = getelementptr i64, ptr %%cargv, i64 2
  store i64 %%ns, ptr %%cb1
  %%cdict = call i64 @scute_dict_copy(i64 %%kwdict)
  %%initresult = call i64 @scute_call_value(i64 %%initfn, i32 3, ptr %%cargv, i64 %%cdict)
  %%initpending = load i64, ptr @.scute_pending_exception
  %%initfailed = icmp ne i64 %%initpending, 0
  br i1 %%initfailed, label %%init_abort, label %%check_none
check_none:
  %%is_none = icmp eq i64 %%initresult, %d
  br i1 %%is_none, label %%init_ok, label %%bad_return
bad_return:
  call void @scute_raise(ptr %s)
  ret i64 3
init_ok:
  ret i64 %%created
init_abort:
  ret i64 3
}

; scute_class_namespace asks the metaclass for __prepare__ and calls it with the
; class name, bases tuple and class keywords. A metaclass without __prepare__
; (or one whose MRO lacks it) gets a plain dictionary, matching CPython's
; default. Only dictionary namespaces are supported; a custom mapping is an
; explicit TypeError instead of being silently replaced by a dict.
define internal i64 @scute_class_namespace(i64 %%meta, i64 %%name, i64 %%bases, i64 %%kwdict) {
entry:
  %%prepptr = ptrtoint ptr %s to i64
  %%prepkey = or i64 %%prepptr, %d
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%meta, i64 %%prepkey)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%call_prepare, label %%default
default:
  %%plain = call i64 @scute_dict_new(i64 0)
  ret i64 %%plain
call_prepare:
  %%raw = extractvalue { i64, i64 } %%pair, 1
  %%prepare = call i64 @scute_descriptor_get(i64 %%raw, i64 %d, i64 %%meta)
  %%argv = alloca i64, i64 2
  store i64 %%name, ptr %%argv
  %%b0 = getelementptr i64, ptr %%argv, i64 1
  store i64 %%bases, ptr %%b0
  %%caller = call i64 @scute_dict_copy(i64 %%kwdict)
  %%namespace = call i64 @scute_call_value(i64 %%prepare, i32 2, ptr %%argv, i64 %%caller)
  %%pending = load i64, ptr @.scute_pending_exception
  %%failed = icmp ne i64 %%pending, 0
  br i1 %%failed, label %%abort, label %%validate
abort:
  ret i64 3
validate:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%namespace)
  %%tag = and i64 %%resolved, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check_kind, label %%bad
check_kind:
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isdict = icmp eq i64 %%kind, %d
  br i1 %%isdict, label %%ok, label %%bad
ok:
  ret i64 %%namespace
bad:
  call void @scute_raise(ptr %s)
  ret i64 3
}

; scute_type_dynamic implements the three-argument type(name, bases, ns, **kwds)
; form: it selects the metaclass from the bases, fixes the class name defaults
; and runs the same creation protocol as a class statement.
define internal i64 @scute_type_dynamic(i64 %%name, i64 %%bases, i64 %%nsraw, i64 %%module, i64 %%kwdict) {
entry:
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
  br i1 %%isdict, label %%bases_step, label %%bad_ns
bases_step:
  %%baselist = call i64 @scute_type_bases_list(i64 %%bases)
  %%bases_pending = load i64, ptr @.scute_pending_exception
  %%bases_failed = icmp ne i64 %%bases_pending, 0
  br i1 %%bases_failed, label %%bad_bases, label %%bases_select
bases_select:
  %%meta = call i64 @scute_metaclass_select(i64 %%baselist, i64 0, i64 0)
  %%select_pending = load i64, ptr @.scute_pending_exception
  %%select_failed = icmp ne i64 %%select_pending, 0
  br i1 %%select_failed, label %%bad_bases, label %%bases_ready
bases_ready:
  %%bases_tuple = call i64 @scute_type_bases_tuple(i64 %%baselist)
  %%ns = call i64 @scute_resolve_boxed(i64 %%nsraw)
  %%nscopy = call i64 @scute_dict_copy(i64 %%ns)
  %%namekeyptr = ptrtoint ptr %s to i64
  %%namekey = or i64 %%namekeyptr, %d
  %%put1 = call i64 @scute_dict_put(i64 %%nscopy, i64 %%namekey, i64 %%name)
  %%qualkeyptr = ptrtoint ptr %s to i64
  %%qualkey = or i64 %%qualkeyptr, %d
  %%qualidx = call i64 @scute_dict_find_index(i64 %%put1, i64 %%qualkey)
  %%hasqual = icmp sge i64 %%qualidx, 0
  br i1 %%hasqual, label %%module_step, label %%putqual
putqual:
  %%put2 = call i64 @scute_dict_put(i64 %%put1, i64 %%qualkey, i64 %%name)
  br label %%module_step
module_step:
  %%map1 = phi i64 [ %%put1, %%bases_ready ], [ %%put2, %%putqual ]
  %%modkeyptr = ptrtoint ptr %s to i64
  %%modkey = or i64 %%modkeyptr, %d
  %%modidx = call i64 @scute_dict_find_index(i64 %%map1, i64 %%modkey)
  %%hasmod = icmp sge i64 %%modidx, 0
  br i1 %%hasmod, label %%create, label %%putmod
putmod:
  %%put3 = call i64 @scute_dict_put(i64 %%map1, i64 %%modkey, i64 %%module)
  br label %%create
create:
  %%mapping = phi i64 [ %%map1, %%module_step ], [ %%put3, %%putmod ]
  %%created = call i64 @scute_type_create(i64 %%meta, i64 %%name, i64 %%bases_tuple, i64 %%mapping, i64 %%kwdict)
  ret i64 %%created
bad_name:
  call void @scute_raise(ptr %s)
  ret i64 3
bad_ns:
  call void @scute_raise(ptr %s)
  ret i64 3
bad_bases:
  ret i64 3
}
`,
		containerKindType,
		m.metaclassConflict,
		m.metaclassType,
		m.notAType,
		m.basesType,
		e.str("__init_subclass__"), tagStr,
		m.initSubclassKeywords,
		tagNone,
		e.str("__new__"), tagStr,
		tagNone,
		e.str("__init__"), tagStr,
		tagNone,
		m.initReturn,
		e.str("__prepare__"), tagStr,
		tagNone,
		containerKindDict,
		m.prepareMapping,
		tagStr,
		containerKindDict,
		e.str("__name__"), tagStr,
		e.str("__qualname__"), tagStr,
		e.str("__module__"), tagStr,
		m.typeName,
		m.typeNamespace)
}
