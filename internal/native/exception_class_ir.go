package native

import (
	"fmt"
	"strings"
)

// Built-in exception classes and exception value construction (P7.14).
//
// Every built-in exception name gets one lazily built type object. The MRO is
// the built-in hierarchy from builtinExceptions followed by object, so user
// subclasses inherit through the ordinary P7.08 C3 core and except clauses,
// isinstance and issubclass all use one type walk. The type dictionary carries
// __name__, __qualname__ and __module__ = "builtins"; BaseException installs the
// built-in __init__ binder that accepts positional arguments and rejects
// keywords.
//
// Exception instances (kind 18) are allocated by scute_exception_new with an
// empty attribute dictionary. scute_exception_construct is the class-call entry
// point: it fills args from the constructor's positional arguments before
// running a resolved __init__, matching BaseException.__new__ followed by
// __init__ in CPython.

func (e *emitter) emitExceptionConstruction(m containerMessages) {
	text := `; scute_exception_new allocates an exception instance with an empty
; attribute dictionary. args and class are stored verbatim. The last four words
; are the P7.17 state: implicit __context__, __suppress_context__, __notes__ and
; the normalized exception-group children (None for a non-group instance).
define internal i64 @scute_exception_new(i64 %class, i64 %args, i64 %cause) {
entry:
  %ptr = call ptr @scute_alloc_words(i64 @@WORDS@@)
  store i64 @@KIND@@, ptr %ptr
  %rolep = getelementptr i64, ptr %ptr, i64 1
  store i64 1, ptr %rolep
  %classp = getelementptr i64, ptr %ptr, i64 2
  store i64 %class, ptr %classp
  %argsp = getelementptr i64, ptr %ptr, i64 3
  store i64 %args, ptr %argsp
  %causep = getelementptr i64, ptr %ptr, i64 4
  store i64 %cause, ptr %causep
  %tbp = getelementptr i64, ptr %ptr, i64 5
  store i64 3, ptr %tbp
  %dict = call i64 @scute_dict_new(i64 0)
  %dictp = getelementptr i64, ptr %ptr, i64 6
  store i64 %dict, ptr %dictp
  %contextp = getelementptr i64, ptr %ptr, i64 @@CONTEXT@@
  store i64 0, ptr %contextp
  %suppressp = getelementptr i64, ptr %ptr, i64 @@SUPPRESS@@
  store i64 0, ptr %suppressp
  %notesp = getelementptr i64, ptr %ptr, i64 @@NOTES@@
  store i64 3, ptr %notesp
  %exceptionp = getelementptr i64, ptr %ptr, i64 @@EXCEPTIONS@@
  store i64 3, ptr %exceptionp
  %addr = ptrtoint ptr %ptr to i64
  ret i64 %addr
}

; scute_exception_new_named builds an instance from an interned class name, as
; the runtime error helpers do. Unknown names fall back to RuntimeError.
define internal i64 @scute_exception_new_named(i64 %name, i64 %args, i64 %cause) {
entry:
  %class = call i64 @scute_exception_type_named(i64 %name)
  %known = icmp ne i64 %class, 0
  br i1 %known, label %build, label %fallback
fallback:
  %runtime = call i64 @scute_exception_type_RuntimeError()
  br label %build
build:
  %cls = phi i64 [ %class, %entry ], [ %runtime, %fallback ]
  %made = call i64 @scute_exception_new(i64 %cls, i64 %args, i64 %cause)
  ret i64 %made
}

; scute_is_exception_class reports whether a type object derives from
; BaseException. It rejects every non-type value, so except clauses and raise
; operands can validate without guessing.
define internal i64 @scute_is_exception_class(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %check, label %no
check:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %istype = icmp eq i64 %kind, @@KIND_TYPE@@
  br i1 %istype, label %walk, label %no
walk:
  %base = call i64 @scute_exception_type_BaseException()
  %hit = call i64 @scute_mro_contains(i64 %value, i64 %base)
  ret i64 %hit
no:
  ret i64 0
}

; scute_exception_resolve_raw returns the value unchanged when it is an
; exception instance, constructs a fresh instance for an exception class (its
; __init__ runs with no arguments, as CPython's raise does), and returns 0 for
; every other value.
define internal i64 @scute_exception_resolve_raw(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %check, label %bad
check:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isexc = icmp eq i64 %kind, @@KIND@@
  br i1 %isexc, label %instance, label %checkclass
checkclass:
  %istype = icmp eq i64 %kind, @@KIND_TYPE@@
  br i1 %istype, label %class, label %bad
instance:
  ret i64 %value
class:
  %isexception = call i64 @scute_is_exception_class(i64 %value)
  %yes = icmp ne i64 %isexception, 0
  br i1 %yes, label %make, label %bad
make:
  %made = call i64 @scute_exception_construct(i64 %value, i32 0, ptr null, i64 0)
  ret i64 %made
bad:
  ret i64 0
}

; scute_exception_resolve always returns an exception instance. A non-exception
; operand becomes TypeError(message), matching CPython's raise diagnostics.
define internal i64 @scute_exception_resolve(i64 %value, i64 %typeClass, ptr %message) {
entry:
  %resolved = call i64 @scute_exception_resolve_raw(i64 %value)
  %bad = icmp eq i64 %resolved, 0
  br i1 %bad, label %invalid, label %ok
invalid:
  %msgp = ptrtoint ptr %message to i64
  %msg = or i64 %msgp, 4
  %args = call i64 @scute_tuple_new(i64 1)
  call void @scute_tuple_init(i64 %args, i64 0, i64 %msg)
  %err = call i64 @scute_exception_new(i64 %typeClass, i64 %args, i64 3)
  ret i64 %err
ok:
  ret i64 %resolved
}

; scute_exception_construct builds an exception subclass instance the way a
; class call does: the positional arguments become args before __init__ runs,
; exactly like BaseException.__new__. Exception groups take their own path,
; because BaseExceptionGroup validates its arguments in __new__. Every other
; class follows BaseException.__new__ + __init__.
define internal i64 @scute_exception_construct(i64 %class, i32 %argc, ptr %argv, i64 %kwdict) {
entry:
  %isgroup = call i64 @scute_exception_is_group_class(i64 %class)
  %groupb = icmp ne i64 %isgroup, 0
  br i1 %groupb, label %group_path, label %plain_path
group_path:
  %groupinst = call i64 @scute_exception_group_construct(i64 %class, i32 %argc, ptr %argv, i64 %kwdict)
  ret i64 %groupinst
plain_path:
  %count = sext i32 %argc to i64
  %args = call i64 @scute_tuple_new(i64 %count)
  br label %copy_args
copy_args:
  %i = phi i64 [ 0, %plain_path ], [ %next, %copy_body ]
  %copydone = icmp sge i64 %i, %count
  br i1 %copydone, label %args_built, label %copy_body
copy_body:
  %srcp = getelementptr i64, ptr %argv, i64 %i
  %value = load i64, ptr %srcp
  call void @scute_tuple_init(i64 %args, i64 %i, i64 %value)
  %next = add i64 %i, 1
  br label %copy_args
args_built:
  %inst = call i64 @scute_exception_new(i64 %class, i64 %args, i64 3)
  %ignored = call i64 @scute_exception_call_init(i64 %inst, i64 %class, i32 %argc, ptr %argv, i64 %kwdict)
  ret i64 %inst
}

; scute_exception_call_init runs the class's resolved __init__ on an already
; allocated instance with the original constructor arguments. A missing or
; non-function __init__ leaves the instance complete.
define internal i64 @scute_exception_call_init(i64 %inst, i64 %class, i32 %argc, ptr %argv, i64 %kwdict) {
entry:
  %count = sext i32 %argc to i64
  %initptr = ptrtoint ptr @@INITNAME@@ to i64
  %initkey = or i64 %initptr, 4
  %pair = call { i64, i64 } @scute_type_lookup_optional(i64 %class, i64 %initkey)
  %found = extractvalue { i64, i64 } %pair, 0
  %init = extractvalue { i64, i64 } %pair, 1
  %has = icmp ne i64 %found, 0
  br i1 %has, label %check_init, label %construct_done
check_init:
  %iaddr = and i64 %init, -8
  %iptr = inttoptr i64 %iaddr to ptr
  %ikind = load i64, ptr %iptr
  %isfunc = icmp eq i64 %ikind, @@KIND_FUNC@@
  br i1 %isfunc, label %invoke, label %construct_done
invoke:
  %n32 = add i32 %argc, 1
  %n64 = sext i32 %n32 to i64
  %newargv = alloca i64, i64 %n64
  store i64 %inst, ptr %newargv
  br label %copy2
copy2:
  %j = phi i64 [ 0, %invoke ], [ %jnext, %jbody ]
  %jdone = icmp sge i64 %j, %count
  br i1 %jdone, label %call_init, label %jbody
jbody:
  %jsrcp = getelementptr i64, ptr %argv, i64 %j
  %jarg = load i64, ptr %jsrcp
  %jdst = add i64 %j, 1
  %jdstp = getelementptr i64, ptr %newargv, i64 %jdst
  store i64 %jarg, ptr %jdstp
  %jnext = add i64 %j, 1
  br label %copy2
call_init:
  %codep = getelementptr i64, ptr %iptr, i64 1
  %code = load i64, ptr %codep
  %codeptr = inttoptr i64 %code to ptr
  %result = call i64 %codeptr(i32 %n32, ptr %newargv, i64 %kwdict, i64 %init)
  %isnone = icmp eq i64 %result, 3
  br i1 %isnone, label %construct_done, label %bad_return
bad_return:
  call void @scute_raise(ptr @@MSG_INITRETURN@@)
  br label %construct_done
construct_done:
  ret i64 %inst
}

; scute_exception_init_binder is BaseException.__init__: it replaces args with
; the positional arguments it receives and rejects keywords, which is CPython's
; BaseException contract and what super().__init__(...) relies on. The keyword
; diagnostic names the concrete class, like CPython does.
define internal i64 @scute_exception_init_binder(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure) {
entry:
  %kwcount = call i64 @scute_dict_len_raw(i64 %kwdict)
  %haskw = icmp ne i64 %kwcount, 0
  br i1 %haskw, label %reject, label %accept
reject:
  %instp0 = getelementptr i64, ptr %argv, i64 0
  %inst0 = load i64, ptr %instp0
  %classname = call i64 @scute_exception_class_name(i64 %inst0)
  %prefixp = ptrtoint ptr @@NOKWPREFIX@@ to i64
  %prefix = or i64 %prefixp, 4
  %named = call i64 @scute_str_concat(i64 %prefix, i64 %classname)
  %suffixp = ptrtoint ptr @@NOKWSUFFIX@@ to i64
  %suffix = or i64 %suffixp, 4
  %message = call i64 @scute_str_concat(i64 %named, i64 %suffix)
  %msgtag = and i64 %message, -8
  %msgptr = inttoptr i64 %msgtag to ptr
  call void @scute_raise(ptr %msgptr)
  ret i64 3
accept:
  %instp = getelementptr i64, ptr %argv, i64 0
  %inst = load i64, ptr %instp
  %argc64 = sext i32 %argc to i64
  %n = sub i64 %argc64, 1
  %args = call i64 @scute_tuple_new(i64 %n)
  br label %loop
loop:
  %i = phi i64 [ 0, %accept ], [ %next, %body ]
  %done = icmp sge i64 %i, %n
  br i1 %done, label %store, label %body
body:
  %srcindex = add i64 %i, 1
  %srcp = getelementptr i64, ptr %argv, i64 %srcindex
  %value = load i64, ptr %srcp
  call void @scute_tuple_init(i64 %args, i64 %i, i64 %value)
  %next = add i64 %i, 1
  br label %loop
store:
  %addr = and i64 %inst, -8
  %ptr = inttoptr i64 %addr to ptr
  %argsp = getelementptr i64, ptr %ptr, i64 3
  store i64 %args, ptr %argsp
  ret i64 3
}

; scute_exception_cause returns None for None, an exception instance for a
; class or instance, and 0 for an invalid explicit cause.
define internal i64 @scute_exception_cause(i64 %value) {
entry:
  %isnone = icmp eq i64 %value, 3
  br i1 %isnone, label %none, label %resolve
none:
  ret i64 3
resolve:
  %resolved = call i64 @scute_exception_resolve_raw(i64 %value)
  ret i64 %resolved
}

define internal void @scute_exception_set_cause(i64 %exc, i64 %cause) {
entry:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %causep = getelementptr i64, ptr %ptr, i64 4
  store i64 %cause, ptr %causep
  ret void
}

; scute_exception_class_name returns the class's __name__ string for an
; exception instance.
define internal i64 @scute_exception_class_name(i64 %exc) {
entry:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %classp = getelementptr i64, ptr %ptr, i64 2
  %class = load i64, ptr %classp
  %caddr = and i64 %class, -8
  %cptr = inttoptr i64 %caddr to ptr
  %namep = getelementptr i64, ptr %cptr, i64 1
  %name = load i64, ptr %namep
  ret i64 %name
}

; scute_exception_matches tests one except clause (a class or a flat tuple of
; classes) against an instance's class MRO. A non-exception operand raises
; CPython's TypeError.
define internal i64 @scute_exception_matches(i64 %exc, i64 %type) {
entry:
  %addr = and i64 %exc, -8
  %ptr = inttoptr i64 %addr to ptr
  %classp = getelementptr i64, ptr %ptr, i64 2
  %class = load i64, ptr %classp
  %tag = and i64 %type, 7
  %istuple = icmp eq i64 %tag, 7
  br i1 %istuple, label %tuple, label %single
single:
  %ok = call i64 @scute_is_exception_class(i64 %type)
  %valid = icmp ne i64 %ok, 0
  br i1 %valid, label %single_match, label %bad
bad:
  call void @scute_raise(ptr @@MSG_CATCHTYPE@@)
  ret i64 0
single_match:
  %hit = call i64 @scute_type_matches(i64 %class, i64 %type)
  ret i64 %hit
tuple:
  %taddr = and i64 %type, -8
  %tptr = inttoptr i64 %taddr to ptr
  %tlen = load i64, ptr %tptr
  ; CPython validates every element of the tuple before matching any of them,
  ; so a tuple like (ValueError, 42) raises TypeError even when ValueError
  ; would match.
  br label %validate
validate:
  %vi = phi i64 [ 0, %tuple ], [ %vinext, %vnext ]
  %vdone = icmp sge i64 %vi, %tlen
  br i1 %vdone, label %matchstart, label %vbody
vbody:
  %voff = add i64 %vi, 1
  %vep = getelementptr i64, ptr %tptr, i64 %voff
  %velem = load i64, ptr %vep
  %vok = call i64 @scute_is_exception_class(i64 %velem)
  %vvalid = icmp ne i64 %vok, 0
  br i1 %vvalid, label %vnext, label %bad
vnext:
  %vinext = add i64 %vi, 1
  br label %validate
matchstart:
  br label %loop
loop:
  %i = phi i64 [ 0, %matchstart ], [ %inext, %cont ]
  %done = icmp sge i64 %i, %tlen
  br i1 %done, label %no, label %body
body:
  %off = add i64 %i, 1
  %ep = getelementptr i64, ptr %tptr, i64 %off
  %elem = load i64, ptr %ep
  %elemhit = call i64 @scute_type_matches(i64 %class, i64 %elem)
  %yes = icmp ne i64 %elemhit, 0
  br i1 %yes, label %matched, label %cont
cont:
  %inext = add i64 %i, 1
  br label %loop
matched:
  ret i64 1
no:
  ret i64 0
}

`
	replacer := strings.NewReplacer(
		"@@KIND@@", fmt.Sprintf("%d", containerKindException),
		"@@KIND_TYPE@@", fmt.Sprintf("%d", containerKindType),
		"@@KIND_FUNC@@", fmt.Sprintf("%d", containerKindFunc),
		"@@WORDS@@", fmt.Sprintf("%d", exceptionWords),
		"@@CONTEXT@@", fmt.Sprintf("%d", exceptionWordContext),
		"@@SUPPRESS@@", fmt.Sprintf("%d", exceptionWordSuppress),
		"@@NOTES@@", fmt.Sprintf("%d", exceptionWordNotes),
		"@@EXCEPTIONS@@", fmt.Sprintf("%d", exceptionWordExceptions),
		"@@INITNAME@@", e.str("__init__"),
		"@@NOKWPREFIX@@", e.str("TypeError: "),
		"@@NOKWSUFFIX@@", e.str("() takes no keyword arguments"),
		"@@MSG_INITRETURN@@", m.classInitValue,
		"@@MSG_CATCHTYPE@@", m.exceptionCatchType,
	)
	e.out.WriteString(replacer.Replace(text))
}

func (e *emitter) emitExceptionClassAccessors() {
	for _, entry := range builtinExceptions {
		accessor := exceptionClassAccessor(entry.name)
		global := ".scute_exception_type_" + entry.name
		e.line("@%s = internal global i64 0, align 8", global)
		e.line("")
		e.line("define internal i64 @%s() {", accessor)
		e.line("entry:")
		current := e.temp()
		e.line("  %s = load i64, ptr @%s", current, global)
		exists := e.temp()
		e.line("  %s = icmp ne i64 %s, 0", exists, current)
		have := e.label("exception_class_have")
		e.line("  br i1 %s, label %%%s, label %%create", exists, have)
		e.line("create:")
		className := e.taggedString(entry.name)
		moduleName := e.taggedString("builtins")
		extra := exceptionExtraBases(entry.name)
		bases := e.temp()
		e.line("  %s = call i64 @scute_list_new(i64 %d)", bases, 1+len(extra))
		base := e.temp()
		if entry.base == "" {
			e.line("  %s = call i64 @scute_object_type()", base)
		} else {
			e.line("  %s = call i64 @%s()", base, exceptionClassAccessor(entry.base))
		}
		e.line("  call void @scute_list_init(i64 %s, i64 0, i64 %s)", bases, base)
		for index, name := range extra {
			extraBase := e.temp()
			e.line("  %s = call i64 @%s()", extraBase, exceptionClassAccessor(name))
			e.line("  call void @scute_list_init(i64 %s, i64 %d, i64 %s)", bases, index+1, extraBase)
		}
		dict := e.temp()
		e.line("  %s = call i64 @scute_dict_new(i64 0)", dict)
		for _, key := range []struct {
			name  string
			value string
		}{
			{"__name__", className},
			{"__qualname__", className},
			{"__module__", moduleName},
		} {
			keyValue := e.taggedString(key.name)
			next := e.temp()
			e.line("  %s = call i64 @scute_dict_put(i64 %s, i64 %s, i64 %s)", next, dict, keyValue, key.value)
			dict = next
		}
		if entry.name == "BaseException" {
			for _, method := range []struct {
				name  string
				code  string
				arity int
			}{
				{"__init__", "@scute_exception_init_binder", 0},
				{"add_note", "@scute_exception_add_note", 1},
			} {
				methodKey := e.taggedString(method.name)
				methodCode := e.temp()
				e.line("  %s = ptrtoint ptr %s to i64", methodCode, method.code)
				methodFn := e.temp()
				e.line("  %s = call i64 @scute_function_new(i64 %s, i64 %d, i64 1, i64 0, i64 %d)",
					methodFn, methodCode, method.arity, method.arity)
				next := e.temp()
				e.line("  %s = call i64 @scute_dict_put(i64 %s, i64 %s, i64 %s)", next, dict, methodKey, methodFn)
				dict = next
			}
		}
		meta := e.temp()
		e.line("  %s = call i64 @scute_type_type_value()", meta)
		made := e.temp()
		e.line("  %s = call i64 @scute_type_build(i64 %s, i64 %s, i64 %s, i64 %s)", made, meta, className, bases, dict)
		addr := e.temp()
		e.line("  %s = and i64 %s, -8", addr, made)
		ptr := e.temp()
		e.line("  %s = inttoptr i64 %s to ptr", ptr, addr)
		flagsp := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i64 6", flagsp, ptr)
		flags := e.temp()
		e.line("  %s = load i64, ptr %s", flags, flagsp)
		marked := e.temp()
		e.line("  %s = or i64 %s, 2", marked, flags)
		e.line("  store i64 %s, ptr %s", marked, flagsp)
		e.line("  store i64 %s, ptr @%s", made, global)
		e.line("  br label %%%s", have)
		e.line("%s:", have)
		result := e.temp()
		e.line("  %s = phi i64 [ %s, %%entry ], [ %s, %%create ]", result, current, made)
		e.line("  ret i64 %s", result)
		e.line("}")
		e.line("")
	}
}

// emitExceptionNameLookup emits scute_exception_type_named: the mapping from an
// interned class name to the interned class value, used by scute_raise and the
// dictionary-key helper. Unknown names return 0.
func (e *emitter) emitExceptionNameLookup() {
	e.line("define internal i64 @scute_exception_type_named(i64 %%name) {")
	e.line("entry:")
	for _, entry := range builtinExceptions {
		name := e.taggedString(entry.name)
		eq := e.temp()
		e.line("  %s = call i64 @scute_equal_value(i64 %%name, i64 %s)", eq, name)
		hit := e.temp()
		e.line("  %s = icmp ne i64 %s, 0", hit, eq)
		match := e.label("named_match")
		next := e.label("named_next")
		e.line("  br i1 %s, label %%%s, label %%%s", hit, match, next)
		e.line("%s:", match)
		class := e.temp()
		e.line("  %s = call i64 @%s()", class, exceptionClassAccessor(entry.name))
		e.line("  ret i64 %s", class)
		e.line("%s:", next)
	}
	e.line("  ret i64 0")
	e.line("}")
	e.line("")
}
