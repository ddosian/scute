package native

import "fmt"

// Inheritance, C3 linearisation and super proxies emitted as target-independent
// LLVM IR.
//
// P7.08 extends the type object with the layout documented in object_ir.go:
//
//	type: [kind=15][name][bases][dict][total slots][mro][flags][slot base][layout root][metaclass]
//
// The MRO is an internal tagged list of type values. CPython exposes a tuple
// through __mro__; scute_type_mro_tuple copies the list on read so user code
// observes the documented immutable sequence without the internal list leaking.
//
// scute_type_build validates the bases (types only, no duplicates), substitutes
// the synthetic object type for an empty base list, merges the bases' MROs with
// the C3 algorithm and records the slot layout inherited from the bases. Slots
// are addressed as fixed trailing instance words, so a subclass's own slots
// start after the inherited ones; two bases that carry different non-empty slot
// layouts are an explicit layout conflict, matching CPython's
// "multiple bases have instance lay-out conflict" error.
//
// super values are boxed objects (kind 26) laid out as
//
//	[kind = 26][start type][object or class]
//
// Attribute lookup starts after the start type in type(obj).__mro__ and binds
// descriptors to obj, which is what makes zero-argument super() and explicit
// super(C, obj) walk the diamond correctly. The implicit __class__ cell is
// filled by BUILD_CLASS after type creation and read by a zero-argument
// super() call (see class_emit.go).
func (e *emitter) emitInheritanceSupport(m containerMessages) {
	e.line("@.scute_object_type = internal global i64 0, align 8")
	e.line("")
	e.emitMROHelpers(m)
	e.emitTypeBuild(m)
	e.emitSuperSupport(m)
}

func (e *emitter) emitMROHelpers(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_mro_one(i64 %%type) {
entry:
  %%list = call i64 @scute_list_new(i64 1)
  call void @scute_list_init(i64 %%list, i64 0, i64 %%type)
  ret i64 %%list
}

; scute_mro_in_tails reports whether candidate appears after the head of any
; remaining sequence. C3 only accepts a head that is absent from every tail.
define internal i64 @scute_mro_in_tails(i64 %%seqs, ptr %%idxs, i64 %%count, i64 %%cand) {
entry:
  br label %%outer
outer:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%no, label %%body
body:
  %%seq = call i64 @scute_list_get_raw(i64 %%seqs, i64 %%i)
  %%len = call i64 @scute_list_len_raw(i64 %%seq)
  %%ip = getelementptr i64, ptr %%idxs, i64 %%i
  %%idx = load i64, ptr %%ip
  %%start = add i64 %%idx, 1
  br label %%inner
inner:
  %%j = phi i64 [ %%start, %%body ], [ %%jnext, %%nextelt ]
  %%jdone = icmp sge i64 %%j, %%len
  br i1 %%jdone, label %%next, label %%check
check:
  %%elt = call i64 @scute_list_get_raw(i64 %%seq, i64 %%j)
  %%same = icmp eq i64 %%elt, %%cand
  br i1 %%same, label %%yes, label %%nextelt
nextelt:
  %%jnext = add i64 %%j, 1
  br label %%inner
next:
  %%inext = add i64 %%i, 1
  br label %%outer
yes:
  ret i64 1
no:
  ret i64 0
}

; scute_mro_pick returns {found, candidate}: the first sequence head that is not
; present in any tail.
define internal { i64, i64 } @scute_mro_pick(i64 %%seqs, ptr %%idxs, i64 %%count) {
entry:
  br label %%outer
outer:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%none, label %%body
body:
  %%seq = call i64 @scute_list_get_raw(i64 %%seqs, i64 %%i)
  %%len = call i64 @scute_list_len_raw(i64 %%seq)
  %%ip = getelementptr i64, ptr %%idxs, i64 %%i
  %%idx = load i64, ptr %%ip
  %%empty = icmp sge i64 %%idx, %%len
  br i1 %%empty, label %%next, label %%head
head:
  %%cand = call i64 @scute_list_get_raw(i64 %%seq, i64 %%idx)
  %%intail = call i64 @scute_mro_in_tails(i64 %%seqs, ptr %%idxs, i64 %%count, i64 %%cand)
  %%blocked = icmp ne i64 %%intail, 0
  br i1 %%blocked, label %%next, label %%found
next:
  %%inext = add i64 %%i, 1
  br label %%outer
found:
  %%p0 = insertvalue { i64, i64 } undef, i64 1, 0
  %%p1 = insertvalue { i64, i64 } %%p0, i64 %%cand, 1
  ret { i64, i64 } %%p1
none:
  %%z0 = insertvalue { i64, i64 } undef, i64 0, 0
  %%z1 = insertvalue { i64, i64 } %%z0, i64 0, 1
  ret { i64, i64 } %%z1
}

define internal i64 @scute_mro_all_done(i64 %%seqs, ptr %%idxs, i64 %%count) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%cont ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%yes, label %%body
body:
  %%seq = call i64 @scute_list_get_raw(i64 %%seqs, i64 %%i)
  %%len = call i64 @scute_list_len_raw(i64 %%seq)
  %%ip = getelementptr i64, ptr %%idxs, i64 %%i
  %%idx = load i64, ptr %%ip
  %%nonempty = icmp slt i64 %%idx, %%len
  br i1 %%nonempty, label %%no, label %%cont
cont:
  %%next = add i64 %%i, 1
  br label %%loop
yes:
  ret i64 1
no:
  ret i64 0
}

; scute_mro_advance drops candidate from the head of every sequence.
define internal void @scute_mro_advance(i64 %%seqs, ptr %%idxs, i64 %%count, i64 %%cand) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%cont ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%exit, label %%body
body:
  %%seq = call i64 @scute_list_get_raw(i64 %%seqs, i64 %%i)
  %%len = call i64 @scute_list_len_raw(i64 %%seq)
  %%ip = getelementptr i64, ptr %%idxs, i64 %%i
  %%idx = load i64, ptr %%ip
  %%has = icmp slt i64 %%idx, %%len
  br i1 %%has, label %%head, label %%cont
head:
  %%elt = call i64 @scute_list_get_raw(i64 %%seq, i64 %%idx)
  %%same = icmp eq i64 %%elt, %%cand
  br i1 %%same, label %%advance, label %%cont
advance:
  %%one = add i64 %%idx, 1
  store i64 %%one, ptr %%ip
  br label %%cont
cont:
  %%next = add i64 %%i, 1
  br label %%loop
exit:
  ret void
}

; scute_c3_mro merges [mro(base0) ... mro(baseN), bases] and prepends the new
; type, producing the full C3 linearisation.
define internal i64 @scute_c3_mro(i64 %%type, i64 %%bases) {
entry:
  %%rescell = alloca i64
  %%count = call i64 @scute_list_len_raw(i64 %%bases)
  %%seqcount = add i64 %%count, 1
  %%seqs = call i64 @scute_list_new(i64 %%seqcount)
  br label %%fill
fill:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%fillcont ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%addbases, label %%fillbody
fillbody:
  %%base = call i64 @scute_list_get_raw(i64 %%bases, i64 %%i)
  %%baddr = and i64 %%base, -8
  %%bptr = inttoptr i64 %%baddr to ptr
  %%mp = getelementptr i64, ptr %%bptr, i64 5
  %%mro = load i64, ptr %%mp
  call void @scute_list_init(i64 %%seqs, i64 %%i, i64 %%mro)
  %%inext = add i64 %%i, 1
  br label %%fillcont
fillcont:
  br label %%fill
addbases:
  call void @scute_list_init(i64 %%seqs, i64 %%count, i64 %%bases)
  %%idxs = call ptr @scute_alloc_words(i64 %%seqcount)
  br label %%zeroinit
zeroinit:
  %%zi = phi i64 [ 0, %%addbases ], [ %%zinext, %%zerobody ]
  %%zdone = icmp sge i64 %%zi, %%seqcount
  br i1 %%zdone, label %%start, label %%zerobody
zerobody:
  %%zp = getelementptr i64, ptr %%idxs, i64 %%zi
  store i64 0, ptr %%zp
  %%zinext = add i64 %%zi, 1
  br label %%zeroinit
start:
  %%initial = call i64 @scute_list_new(i64 0)
  store i64 %%initial, ptr %%rescell
  call void @scute_list_append(ptr %%rescell, i64 %%type)
  br label %%merge
merge:
  %%alldone = call i64 @scute_mro_all_done(i64 %%seqs, ptr %%idxs, i64 %%seqcount)
  %%finished = icmp ne i64 %%alldone, 0
  br i1 %%finished, label %%finish, label %%pick
pick:
  %%packed = call { i64, i64 } @scute_mro_pick(i64 %%seqs, ptr %%idxs, i64 %%seqcount)
  %%found = extractvalue { i64, i64 } %%packed, 0
  %%cand = extractvalue { i64, i64 } %%packed, 1
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%take, label %%conflict
take:
  call void @scute_list_append(ptr %%rescell, i64 %%cand)
  call void @scute_mro_advance(i64 %%seqs, ptr %%idxs, i64 %%seqcount, i64 %%cand)
  br label %%merge
finish:
  %%result = load i64, ptr %%rescell
  ret i64 %%result
conflict:
  call void @scute_rt_error(ptr %s)
  unreachable
}

; scute_mro_contains reports whether target is one of type's MRO entries.
define internal i64 @scute_mro_contains(i64 %%type, i64 %%target) {
entry:
  %%addr = and i64 %%type, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%mrop = getelementptr i64, ptr %%ptr, i64 5
  %%mro = load i64, ptr %%mrop
  %%len = call i64 @scute_list_len_raw(i64 %%mro)
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%cont ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%no, label %%body
body:
  %%item = call i64 @scute_list_get_raw(i64 %%mro, i64 %%i)
  %%same = icmp eq i64 %%item, %%target
  br i1 %%same, label %%yes, label %%cont
cont:
  %%next = add i64 %%i, 1
  br label %%loop
yes:
  ret i64 1
no:
  ret i64 0
}

; scute_type_mro_tuple copies the internal MRO list into the tuple CPython
; exposes as __mro__.
define internal i64 @scute_type_mro_tuple(i64 %%type) {
entry:
  %%addr = and i64 %%type, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%mrop = getelementptr i64, ptr %%ptr, i64 5
  %%mro = load i64, ptr %%mrop
  %%len = call i64 @scute_list_len_raw(i64 %%mro)
  %%tuple = call i64 @scute_tuple_new(i64 %%len)
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%body ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%exit, label %%body
body:
  %%item = call i64 @scute_list_get_raw(i64 %%mro, i64 %%i)
  call void @scute_tuple_init(i64 %%tuple, i64 %%i, i64 %%item)
  %%next = add i64 %%i, 1
  br label %%loop
exit:
  ret i64 %%tuple
}

; scute_bases_has_duplicate compares item against the earlier entries of bases.
define internal i64 @scute_bases_has_duplicate(i64 %%bases, i64 %%limit, i64 %%item) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%cont ]
  %%done = icmp sge i64 %%i, %%limit
  br i1 %%done, label %%no, label %%body
body:
  %%other = call i64 @scute_list_get_raw(i64 %%bases, i64 %%i)
  %%same = icmp eq i64 %%other, %%item
  br i1 %%same, label %%yes, label %%cont
cont:
  %%next = add i64 %%i, 1
  br label %%loop
yes:
  ret i64 1
no:
  ret i64 0
}
`, m.mroConflict)
}

func (e *emitter) emitTypeBuild(m containerMessages) {
	fmt.Fprintf(&e.out, `; scute_object_init_binder is the function value behind object.__init__. It accepts
; only the instance, so inheriting classes that do not define __init__ reject
; constructor arguments exactly like CPython's object.__init__.
define internal i64 @scute_object_init_binder(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {
entry:
  %%extra = icmp sgt i32 %%argc, 1
  %%kwcount = call i64 @scute_dict_len_raw(i64 %%kwdict)
  %%haskw = icmp ne i64 %%kwcount, 0
  %%bad = or i1 %%extra, %%haskw
  br i1 %%bad, label %%reject, label %%ok
reject:
  call void @scute_raise(ptr %s)
  ret i64 3
ok:
  ret i64 3
}

; scute_object_type lazily creates the synthetic object type used as the root of
; every user class. Its namespace carries __name__ so __mro__ walks render and
; __init__ so super().__init__() resolves even when no user base defines one.
define internal i64 @scute_object_type() {
entry:
  %%existing = load i64, ptr @.scute_object_type
  %%has = icmp ne i64 %%existing, 0
  br i1 %%has, label %%done, label %%create
create:
  %%nameptr = ptrtoint ptr %s to i64
  %%name = or i64 %%nameptr, %d
  %%bases = call i64 @scute_list_new(i64 0)
  %%dictone = call i64 @scute_dict_new(i64 0)
  %%namekeyptr = ptrtoint ptr %s to i64
  %%namekey = or i64 %%namekeyptr, %d
  %%dicttwo = call i64 @scute_dict_put(i64 %%dictone, i64 %%namekey, i64 %%name)
  %%qualkeyptr = ptrtoint ptr %s to i64
  %%qualkey = or i64 %%qualkeyptr, %d
  %%dictthree = call i64 @scute_dict_put(i64 %%dicttwo, i64 %%qualkey, i64 %%name)
  %%modptr = ptrtoint ptr %s to i64
  %%modkey = or i64 %%modptr, %d
  %%modnameptr = ptrtoint ptr %s to i64
  %%modname = or i64 %%modnameptr, %d
  %%dictfour = call i64 @scute_dict_put(i64 %%dictthree, i64 %%modkey, i64 %%modname)
  %%initkeyptr = ptrtoint ptr %s to i64
  %%initkey = or i64 %%initkeyptr, %d
  %%initcode = ptrtoint ptr @scute_object_init_binder to i64
  %%initfn = call i64 @scute_function_new(i64 %%initcode, i64 1, i64 1, i64 0, i64 1)
  %%dictfive = call i64 @scute_dict_put(i64 %%dictfour, i64 %%initkey, i64 %%initfn)
  %%iscptr = ptrtoint ptr %s to i64
  %%isckey = or i64 %%iscptr, %d
  %%isccode = ptrtoint ptr @scute_object_init_subclass_entry to i64
  %%iscfn = call i64 @scute_function_new(i64 %%isccode, i64 0, i64 1, i64 0, i64 0)
  %%iscwrapped = call i64 @scute_classmethod_new(i64 %%iscfn)
  %%dictsix = call i64 @scute_dict_put(i64 %%dictfive, i64 %%isckey, i64 %%iscwrapped)
  %%made = call i64 @scute_type_new(i64 %%name, i64 %%bases, i64 %%dictsix)
  store i64 %%made, ptr @.scute_object_type
  ret i64 %%made
done:
  ret i64 %%existing
}

; scute_type_build validates bases, substitutes object for an empty base list,
; records the metaclass, computes the C3 MRO and records the inherited slot
; layout. The caller applies own __slots__, __set_name__ and __init_subclass__
; afterwards (scute_type_new_entry does so for every class).
define internal i64 @scute_type_build(i64 %%meta, i64 %%name, i64 %%bases, i64 %%dict) {
entry:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%bases)
  %%count = call i64 @scute_list_len_raw(i64 %%resolved)
  %%empty = icmp eq i64 %%count, 0
  br i1 %%empty, label %%useobject, label %%validate
useobject:
  %%object = call i64 @scute_object_type()
  %%newbases = call i64 @scute_list_new(i64 1)
  call void @scute_list_init(i64 %%newbases, i64 0, i64 %%object)
  br label %%validatewith
validate:
  br label %%validatewith
validatewith:
  %%bases2 = phi i64 [ %%newbases, %%useobject ], [ %%resolved, %%validate ]
  %%count2 = phi i64 [ 1, %%useobject ], [ %%count, %%validate ]
  br label %%vloop
vloop:
  %%i = phi i64 [ 0, %%validatewith ], [ %%inext, %%vnext ]
  %%done = icmp sge i64 %%i, %%count2
  br i1 %%done, label %%layout, label %%vbody
vbody:
  %%item = call i64 @scute_list_get_raw(i64 %%bases2, i64 %%i)
  %%tag = and i64 %%item, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%kindcheck, label %%notatype
kindcheck:
  %%vaddr = and i64 %%item, -8
  %%vptr = inttoptr i64 %%vaddr to ptr
  %%kind = load i64, ptr %%vptr
  %%istype = icmp eq i64 %%kind, %d
  br i1 %%istype, label %%dupcheck, label %%wrongkind
dupcheck:
  %%dup = call i64 @scute_bases_has_duplicate(i64 %%bases2, i64 %%i, i64 %%item)
  %%isdup = icmp ne i64 %%dup, 0
  br i1 %%isdup, label %%duplicate, label %%vnext
vnext:
  %%inext = add i64 %%i, 1
  br label %%vloop
wrongkind:
  %%isexception = icmp eq i64 %%kind, %d
  br i1 %%isexception, label %%exceptionbase, label %%notatype
duplicate:
  call void @scute_rt_error(ptr %s)
  unreachable
exceptionbase:
  call void @scute_rt_error(ptr %s)
  unreachable
notatype:
  call void @scute_rt_error(ptr %s)
  unreachable

layout:
  %%inherited = alloca i64
  %%root = alloca i64
  %%seen = alloca i64
  store i64 0, ptr %%inherited
  store i64 0, ptr %%root
  store i64 0, ptr %%seen
  br label %%lloop
lloop:
  %%li = phi i64 [ 0, %%layout ], [ %%linext, %%lnext ]
  %%ldone = icmp sge i64 %%li, %%count2
  br i1 %%ldone, label %%allocate, label %%lbody
lbody:
  %%lbase = call i64 @scute_list_get_raw(i64 %%bases2, i64 %%li)
  %%laddr = and i64 %%lbase, -8
  %%lptr = inttoptr i64 %%laddr to ptr
  %%loslots = getelementptr i64, ptr %%lptr, i64 4
  %%btotal = load i64, ptr %%loslots
  %%zero = icmp eq i64 %%btotal, 0
  br i1 %%zero, label %%lnext, label %%lcheckroot
lcheckroot:
  %%lrootp = getelementptr i64, ptr %%lptr, i64 8
  %%broot = load i64, ptr %%lrootp
  %%seenval = load i64, ptr %%seen
  %%notseen = icmp eq i64 %%seenval, 0
  br i1 %%notseen, label %%lfirst, label %%lcompare
lfirst:
  store i64 1, ptr %%seen
  store i64 %%broot, ptr %%root
  store i64 %%btotal, ptr %%inherited
  br label %%lnext
lcompare:
  %%curroot = load i64, ptr %%root
  %%sameroom = icmp eq i64 %%curroot, %%broot
  br i1 %%sameroom, label %%lmerge, label %%lconflict
lmerge:
  %%cur = load i64, ptr %%inherited
  %%bigger = icmp sgt i64 %%btotal, %%cur
  %%use = select i1 %%bigger, i64 %%btotal, i64 %%cur
  store i64 %%use, ptr %%inherited
  br label %%lnext
lnext:
  %%linext = add i64 %%li, 1
  br label %%lloop

allocate:
  %%ptr = call ptr @scute_alloc_words(i64 10)
  store i64 %d, ptr %%ptr
  %%namep = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%name, ptr %%namep
  %%basesp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%bases2, ptr %%basesp
  %%dictp = getelementptr i64, ptr %%ptr, i64 3
  store i64 %%dict, ptr %%dictp
  %%inherited2 = load i64, ptr %%inherited
  %%slotsp = getelementptr i64, ptr %%ptr, i64 4
  store i64 %%inherited2, ptr %%slotsp
  %%flagsp = getelementptr i64, ptr %%ptr, i64 6
  store i64 1, ptr %%flagsp
  %%basep = getelementptr i64, ptr %%ptr, i64 7
  store i64 %%inherited2, ptr %%basep
  %%rootval = load i64, ptr %%root
  %%rootp = getelementptr i64, ptr %%ptr, i64 8
  store i64 %%rootval, ptr %%rootp
  %%metap = getelementptr i64, ptr %%ptr, i64 9
  store i64 %%meta, ptr %%metap
  %%tagged = ptrtoint ptr %%ptr to i64
  %%mro = call i64 @scute_c3_mro(i64 %%tagged, i64 %%bases2)
  %%mrop = getelementptr i64, ptr %%ptr, i64 5
  store i64 %%mro, ptr %%mrop
  ret i64 %%tagged

lconflict:
  call void @scute_rt_error(ptr %s)
  unreachable
}
`,
		m.classArgs,
		e.str("object"), tagStr,
		e.str("__name__"), tagStr,
		e.str("__qualname__"), tagStr,
		e.str("__module__"), tagStr,
		e.str("builtins"), tagStr,
		e.str("__init__"), tagStr,
		e.str("__init_subclass__"), tagStr,
		containerKindType,
		containerKindException,
		e.str("TypeError: duplicate base class"),
		e.str("TypeError: inheriting from built-in exception classes is not supported yet"),
		m.notAType,
		containerKindType,
		m.layoutConflict)
}
