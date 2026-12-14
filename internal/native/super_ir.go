package native

import "fmt"

// Super proxies emitted as target-independent LLVM IR.
//
// A super value is a boxed object (tag 0, kind 26):
//
//	[kind = 26][start type][object]
//
// `start type` is the class whose MRO position starts the search (the C in
// super(C, obj)); `object` is the instance or class the found descriptors bind
// to. Lookup starts after `start type` in type(object).__mro__.
func (e *emitter) emitSuperSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_type_of_receiver returns the class that owns obj for super lookup:
; the instance's type, or the class itself for class-level super.
define internal i64 @scute_super_receiver_type(i64 %%obj) {
entry:
  %%tag = and i64 %%obj, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%bad
check:
  %%addr = and i64 %%obj, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isinst = icmp eq i64 %%kind, %d
  br i1 %%isinst, label %%instance, label %%checktype
checktype:
  %%istype = icmp eq i64 %%kind, %d
  br i1 %%istype, label %%class, label %%checkexc
checkexc:
  %%isexc = icmp eq i64 %%kind, %d
  br i1 %%isexc, label %%exception, label %%bad
instance:
  %%tp = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%tp
  ret i64 %%type
class:
  ret i64 %%obj
exception:
  %%cp = getelementptr i64, ptr %%ptr, i64 2
  %%cls = load i64, ptr %%cp
  ret i64 %%cls
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_super_mro returns the MRO list super(start, obj) searches, or 0 when
; start does not participate in the hierarchy. For a class obj the class's own
; MRO wins (classmethod super); the metaclass MRO is the fallback, which is what
; makes super() work inside metaclass methods where obj is the new class.
define internal i64 @scute_super_mro(i64 %%start, i64 %%obj) {
entry:
  %%tag = and i64 %%obj, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%check, label %%none
check:
  %%addr = and i64 %%obj, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isinst = icmp eq i64 %%kind, %d
  br i1 %%isinst, label %%instance, label %%checktype
checktype:
  %%istype = icmp eq i64 %%kind, %d
  br i1 %%istype, label %%class, label %%checkexc
checkexc:
  %%isexc = icmp eq i64 %%kind, %d
  br i1 %%isexc, label %%exception, label %%none
instance:
  %%tp = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%tp
  %%ihit = call i64 @scute_mro_contains(i64 %%type, i64 %%start)
  %%iok = icmp ne i64 %%ihit, 0
  br i1 %%iok, label %%use_instance, label %%none
use_instance:
  %%taddr = and i64 %%type, -8
  %%tptr = inttoptr i64 %%taddr to ptr
  %%imrop = getelementptr i64, ptr %%tptr, i64 5
  %%imro = load i64, ptr %%imrop
  ret i64 %%imro
exception:
  %%xp = getelementptr i64, ptr %%ptr, i64 2
  %%xcls = load i64, ptr %%xp
  %%xhit = call i64 @scute_mro_contains(i64 %%xcls, i64 %%start)
  %%xok = icmp ne i64 %%xhit, 0
  br i1 %%xok, label %%use_exception, label %%none
use_exception:
  %%xaddr = and i64 %%xcls, -8
  %%xptr = inttoptr i64 %%xaddr to ptr
  %%xmrop = getelementptr i64, ptr %%xptr, i64 5
  %%xmro = load i64, ptr %%xmrop
  ret i64 %%xmro
class:
  %%chit = call i64 @scute_mro_contains(i64 %%obj, i64 %%start)
  %%cok = icmp ne i64 %%chit, 0
  br i1 %%cok, label %%use_class, label %%meta
use_class:
  %%cp = getelementptr i64, ptr %%ptr, i64 5
  %%cmro = load i64, ptr %%cp
  ret i64 %%cmro
meta:
  %%metaof = call i64 @scute_type_metaclass(i64 %%obj)
  %%mhit = call i64 @scute_mro_contains(i64 %%metaof, i64 %%start)
  %%mok = icmp ne i64 %%mhit, 0
  br i1 %%mok, label %%use_meta, label %%none
use_meta:
  %%maddr = and i64 %%metaof, -8
  %%mptr = inttoptr i64 %%maddr to ptr
  %%mmrop = getelementptr i64, ptr %%mptr, i64 5
  %%mmro = load i64, ptr %%mmrop
  ret i64 %%mmro
none:
  ret i64 0
}

; scute_super_new validates super(C, obj) and boxes it.
define internal i64 @scute_super_new(i64 %%start, i64 %%obj) {
entry:
  %%starttag = and i64 %%start, 7
  %%startobj = icmp eq i64 %%starttag, 0
  br i1 %%startobj, label %%checkstart, label %%badstart
checkstart:
  %%saddr = and i64 %%start, -8
  %%sptr = inttoptr i64 %%saddr to ptr
  %%skind = load i64, ptr %%sptr
  %%isstarttype = icmp eq i64 %%skind, %d
  br i1 %%isstarttype, label %%checkobj, label %%badstart
checkobj:
  %%mro = call i64 @scute_super_mro(i64 %%start, i64 %%obj)
  %%ok = icmp ne i64 %%mro, 0
  br i1 %%ok, label %%create, label %%badobject
create:
  %%ptr = call ptr @scute_alloc_words(i64 3)
  store i64 %d, ptr %%ptr
  %%startp = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%start, ptr %%startp
  %%objp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%obj, ptr %%objp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
badstart:
  call void @scute_rt_error(ptr %s)
  unreachable
badobject:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_super_attr resolves an attribute starting after the super start type.
define internal i64 @scute_super_attr(i64 %%super, i64 %%key) {
entry:
  %%saddr = and i64 %%super, -8
  %%sptr = inttoptr i64 %%saddr to ptr
  %%startp = getelementptr i64, ptr %%sptr, i64 1
  %%start = load i64, ptr %%startp
  %%objp = getelementptr i64, ptr %%sptr, i64 2
  %%obj = load i64, ptr %%objp
  %%mro = call i64 @scute_super_mro(i64 %%start, i64 %%obj)
  %%valid = icmp ne i64 %%mro, 0
  br i1 %%valid, label %%mro_ok, label %%badstart
mro_ok:
  %%type = call i64 @scute_super_receiver_type(i64 %%obj)
  %%len = call i64 @scute_list_len_raw(i64 %%mro)
  br label %%findstart
findstart:
  %%fi = phi i64 [ 0, %%mro_ok ], [ %%finext, %%findcont ]
  %%fdone = icmp sge i64 %%fi, %%len
  br i1 %%fdone, label %%badstart, label %%findbody
findbody:
  %%fitem = call i64 @scute_list_get_raw(i64 %%mro, i64 %%fi)
  %%fsame = icmp eq i64 %%fitem, %%start
  br i1 %%fsame, label %%searchsetup, label %%findcont
findcont:
  %%finext = add i64 %%fi, 1
  br label %%findstart
searchsetup:
  %%first = add i64 %%fi, 1
  br label %%search
search:
  %%i = phi i64 [ %%first, %%searchsetup ], [ %%next, %%continue ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%missing, label %%body
body:
  %%class = call i64 @scute_list_get_raw(i64 %%mro, i64 %%i)
  %%caddr = and i64 %%class, -8
  %%cptr = inttoptr i64 %%caddr to ptr
  %%dp = getelementptr i64, ptr %%cptr, i64 3
  %%dict = load i64, ptr %%dp
  %%live = call i64 @scute_resolve_boxed(i64 %%dict)
  %%idx = call i64 @scute_dict_find_index(i64 %%live, i64 %%key)
  %%absent = icmp slt i64 %%idx, 0
  br i1 %%absent, label %%continue, label %%found
continue:
  %%next = add i64 %%i, 1
  br label %%search
found:
  %%value = call i64 @scute_dict_get(i64 %%live, i64 %%key)
  %%resolved = call i64 @scute_descriptor_get(i64 %%value, i64 %%obj, i64 %%type)
  ret i64 %%resolved
missing:
  call void @scute_raise(ptr %s)
  ret i64 3
badstart:
  call void @scute_rt_error(ptr %s)
  unreachable
}
`,
		containerKindInstance, containerKindType, containerKindException, m.superObject,
		containerKindInstance, containerKindType, containerKindException,
		containerKindType, containerKindSuper, m.superType, m.superObject,
		m.attrMissing, m.superObject)
}
