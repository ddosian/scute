package native

import (
	"fmt"
	"strings"
)

// emitMatchSupport emits the target-independent helpers behind MATCH_PATTERN.
func (e *emitter) emitMatchSupport() {
	typePrefix := e.str("TypeError: ")
	notClass := e.str("TypeError: called match pattern must be a class")
	accepts := e.str("() accepts ")
	singular := e.str(" positional sub-pattern (")
	plural := e.str(" positional sub-patterns (")
	given := e.str(" given)")
	argsType := e.str(".__match_args__ must be a tuple (got ")
	argsElement := e.str("TypeError: __match_args__ elements must be strings (got ")
	objectName := e.str("object")
	closeParen := e.str(")")

	text := `define internal i64 @scute_match_seq_len(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %islist = icmp eq i64 %tag, 6
  %istuple = icmp eq i64 %tag, 7
  %isseq = or i1 %islist, %istuple
  br i1 %isseq, label %seq, label %obj
seq:
  %live = call i64 @scute_list_resolve(i64 %value)
  %addr = and i64 %live, -8
  %ptr = inttoptr i64 %addr to ptr
  %len = load i64, ptr %ptr
  ret i64 %len
obj:
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %boxed, label %none
boxed:
  %oaddr = and i64 %value, -8
  %optr = inttoptr i64 %oaddr to ptr
  %kind = load i64, ptr %optr
  %isrange = icmp eq i64 %kind, @@KIND_RANGE@@
  br i1 %isrange, label %range, label %none
range:
  %rlen = call i64 @scute_range_length(i64 %value)
  ret i64 %rlen
none:
  ret i64 -1
}

define internal i64 @scute_match_item(i64 %value, i64 %index) {
entry:
  %tag = and i64 %value, 7
  %islist = icmp eq i64 %tag, 6
  %istuple = icmp eq i64 %tag, 7
  %isseq = or i1 %islist, %istuple
  br i1 %isseq, label %seq, label %obj
seq:
  %live = call i64 @scute_list_resolve(i64 %value)
  %base = select i1 %islist, i64 2, i64 1
  %offset = add i64 %index, %base
  %addr = and i64 %live, -8
  %ptr = inttoptr i64 %addr to ptr
  %p = getelementptr i64, ptr %ptr, i64 %offset
  %element = load i64, ptr %p
  ret i64 %element
obj:
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %boxed, label %bad
boxed:
  %oaddr = and i64 %value, -8
  %optr = inttoptr i64 %oaddr to ptr
  %kind = load i64, ptr %optr
  %isrange = icmp eq i64 %kind, @@KIND_RANGE@@
  br i1 %isrange, label %range, label %bad
range:
  %startp = getelementptr i64, ptr %optr, i64 1
  %startt = load i64, ptr %startp
  %start = ashr i64 %startt, 3
  %stepp = getelementptr i64, ptr %optr, i64 3
  %stept = load i64, ptr %stepp
  %step = ashr i64 %stept, 3
  %prod = mul i64 %step, %index
  %raw = add i64 %start, %prod
  %tagged = call i64 @scute_tag_int(i64 %raw)
  ret i64 %tagged
bad:
  ret i64 3
}

define internal i64 @scute_match_seq_rest(i64 %value, i64 %start, i64 %count) {
entry:
  %list = call i64 @scute_list_new(i64 %count)
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %body ]
  %done = icmp sge i64 %i, %count
  br i1 %done, label %exit, label %body
body:
  %src = add i64 %start, %i
  %element = call i64 @scute_match_item(i64 %value, i64 %src)
  call void @scute_list_init(i64 %list, i64 %i, i64 %element)
  %next = add i64 %i, 1
  br label %loop
exit:
  ret i64 %list
}

define internal i64 @scute_match_is_mapping(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %object, label %no
object:
  %resolved = call i64 @scute_resolve_boxed(i64 %value)
  %addr = and i64 %resolved, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isdict = icmp eq i64 %kind, @@KIND_DICT@@
  %raw = zext i1 %isdict to i64
  ret i64 %raw
no:
  ret i64 0
}

define internal { i64, i64 } @scute_match_dict_get(i64 %value, i64 %key) {
entry:
  %index = call i64 @scute_dict_find_index(i64 %value, i64 %key)
  %missing = icmp slt i64 %index, 0
  br i1 %missing, label %absent, label %found
found:
  %result = call i64 @scute_dict_get(i64 %value, i64 %key)
  %p0 = insertvalue { i64, i64 } undef, i64 1, 0
  %p1 = insertvalue { i64, i64 } %p0, i64 %result, 1
  ret { i64, i64 } %p1
absent:
  %a0 = insertvalue { i64, i64 } undef, i64 0, 0
  %a1 = insertvalue { i64, i64 } %a0, i64 3, 1
  ret { i64, i64 } %a1
}

define internal i64 @scute_match_dict_rest(i64 %value, ptr %keys, i64 %count) {
entry:
  %live = call i64 @scute_resolve_boxed(i64 %value)
  %len = call i64 @scute_dict_len_raw(i64 %live)
  %empty = call i64 @scute_dict_new(i64 0)
  br label %copy_loop
copy_loop:
  %acc = phi i64 [ %empty, %entry ], [ %nextacc, %copy_body ]
  %i = phi i64 [ 0, %entry ], [ %inext, %copy_body ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %delete_start, label %copy_body
copy_body:
  %key = call i64 @scute_dict_key_at(i64 %live, i64 %i)
  %item = call i64 @scute_dict_value_at(i64 %live, i64 %i)
  %nextacc = call i64 @scute_dict_put(i64 %acc, i64 %key, i64 %item)
  %inext = add i64 %i, 1
  br label %copy_loop
delete_start:
  br label %delete_loop
delete_loop:
  %j = phi i64 [ 0, %delete_start ], [ %jnext, %delete_body ]
  %jdone = icmp sge i64 %j, %count
  br i1 %jdone, label %finished, label %delete_body
delete_body:
  %kp = getelementptr i64, ptr %keys, i64 %j
  %key2 = load i64, ptr %kp
  call void @scute_dict_delete(i64 %acc, i64 %key2)
  %jnext = add i64 %j, 1
  br label %delete_loop
finished:
  ret i64 %acc
}

define internal { i64, i64 } @scute_match_attr(i64 %obj, i64 %key) {
entry:
  %value = call i64 @scute_attr_get(i64 %obj, i64 %key)
  %pending = load i64, ptr @.scute_pending_exception
  %failed = icmp ne i64 %pending, 0
  br i1 %failed, label %check, label %ok
check:
  %namep = ptrtoint ptr @@ATTRIBUTEERROR@@ to i64
  %attrname = or i64 %namep, 4
  %hit = call i64 @scute_pending_is_named(i64 %attrname)
  %isattr = icmp ne i64 %hit, 0
  br i1 %isattr, label %missing, label %error
missing:
  store i64 0, ptr @.scute_pending_exception
  %m0 = insertvalue { i64, i64 } undef, i64 0, 0
  %m1 = insertvalue { i64, i64 } %m0, i64 3, 1
  ret { i64, i64 } %m1
error:
  %e0 = insertvalue { i64, i64 } undef, i64 2, 0
  %e1 = insertvalue { i64, i64 } %e0, i64 3, 1
  ret { i64, i64 } %e1
ok:
  %o0 = insertvalue { i64, i64 } undef, i64 1, 0
  %o1 = insertvalue { i64, i64 } %o0, i64 %value, 1
  ret { i64, i64 } %o1
}

define internal i64 @scute_match_self(i64 %cls) {
entry:
  %intv = load i64, ptr @.scute_type_int
  %isint = icmp eq i64 %cls, %intv
  br i1 %isint, label %yes, label %check_float
check_float:
  %floatv = load i64, ptr @.scute_type_float
  %isfloat = icmp eq i64 %cls, %floatv
  br i1 %isfloat, label %yes, label %check_bool
check_bool:
  %boolv = load i64, ptr @.scute_type_bool
  %isbool = icmp eq i64 %cls, %boolv
  br i1 %isbool, label %yes, label %check_str
check_str:
  %strv = load i64, ptr @.scute_type_str
  %isstr = icmp eq i64 %cls, %strv
  br i1 %isstr, label %yes, label %check_list
check_list:
  %listv = load i64, ptr @.scute_type_list
  %islist = icmp eq i64 %cls, %listv
  br i1 %islist, label %yes, label %check_tuple
check_tuple:
  %tuplev = load i64, ptr @.scute_type_tuple
  %istuple = icmp eq i64 %cls, %tuplev
  br i1 %istuple, label %yes, label %check_dict
check_dict:
  %dictv = load i64, ptr @.scute_type_dict
  %isdict = icmp eq i64 %cls, %dictv
  br i1 %isdict, label %yes, label %check_set
check_set:
  %setv = load i64, ptr @.scute_type_set
  %isset = icmp eq i64 %cls, %setv
  br i1 %isset, label %yes, label %no
yes:
  ret i64 1
no:
  ret i64 0
}

define internal i64 @scute_match_class_name(i64 %cls) {
entry:
  %tag = and i64 %cls, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %object, label %fallback
object:
  %addr = and i64 %cls, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %istype = icmp eq i64 %kind, @@KIND_TYPE@@
  br i1 %istype, label %typename, label %check_exception
typename:
  %namep = getelementptr i64, ptr %ptr, i64 1
  %name = load i64, ptr %namep
  ret i64 %name
check_exception:
  %isexc = icmp eq i64 %kind, @@KIND_EXCEPTION@@
  br i1 %isexc, label %exception, label %fallback
exception:
  %enamep = getelementptr i64, ptr %ptr, i64 2
  %ename = load i64, ptr %enamep
  ret i64 %ename
fallback:
  %fallbackp = ptrtoint ptr @@OBJECT@@ to i64
  %fallbackname = or i64 %fallbackp, 4
  ret i64 %fallbackname
}

define internal i64 @scute_match_value_type_name(i64 %value) {
entry:
  %type = call i64 @scute_type_of_optional(i64 %value)
  %known = icmp ne i64 %type, 0
  br i1 %known, label %have, label %fallback
have:
  %addr = and i64 %type, -8
  %ptr = inttoptr i64 %addr to ptr
  %namep = getelementptr i64, ptr %ptr, i64 1
  %name = load i64, ptr %namep
  ret i64 %name
fallback:
  %fallbackp = ptrtoint ptr @@OBJECT@@ to i64
  %fallbackname = or i64 %fallbackp, 4
  ret i64 %fallbackname
}

define internal i64 @scute_match_name_into(i64 %value, ptr %buf, i64 %pos) {
entry:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %next = call i64 @scute_repr_cstr(ptr %ptr, ptr %buf, i64 %pos)
  ret i64 %next
}

define internal i64 @scute_match_int_into(i64 %raw, ptr %buf, i64 %pos) {
entry:
  %tagged = call i64 @scute_tag_int(i64 %raw)
  %text = call ptr @scute_rt_str(i64 %tagged)
  %next = call i64 @scute_repr_cstr(ptr %text, ptr %buf, i64 %pos)
  ret i64 %next
}

define internal void @scute_match_error_not_class() {
entry:
  call void @scute_raise(ptr @@NOTCLASS@@)
  ret void
}

define internal void @scute_match_error_arity(i64 %cls, i64 %accepted, i64 %given) {
entry:
  %name = call i64 @scute_match_class_name(i64 %cls)
  %pos0 = call i64 @scute_repr_cstr(ptr @@TYPEPREFIX@@, ptr @.scute_repr_buf, i64 0)
  %pos1 = call i64 @scute_match_name_into(i64 %name, ptr @.scute_repr_buf, i64 %pos0)
  %pos2 = call i64 @scute_repr_cstr(ptr @@ACCEPTS@@, ptr @.scute_repr_buf, i64 %pos1)
  %pos3 = call i64 @scute_match_int_into(i64 %accepted, ptr @.scute_repr_buf, i64 %pos2)
  %one = icmp eq i64 %accepted, 1
  br i1 %one, label %singular, label %plural
singular:
  %spos = call i64 @scute_repr_cstr(ptr @@SINGULAR@@, ptr @.scute_repr_buf, i64 %pos3)
  br label %given_part
plural:
  %ppos = call i64 @scute_repr_cstr(ptr @@PLURAL@@, ptr @.scute_repr_buf, i64 %pos3)
  br label %given_part
given_part:
  %pos4 = phi i64 [ %spos, %singular ], [ %ppos, %plural ]
  %pos5 = call i64 @scute_match_int_into(i64 %given, ptr @.scute_repr_buf, i64 %pos4)
  %pos6 = call i64 @scute_repr_cstr(ptr @@GIVEN@@, ptr @.scute_repr_buf, i64 %pos5)
  %endp = getelementptr i8, ptr @.scute_repr_buf, i64 %pos6
  store i8 0, ptr %endp
  %base = getelementptr [@@REPRBYTES@@ x i8], ptr @.scute_repr_buf, i64 0, i64 0
  call void @scute_raise(ptr %base)
  ret void
}

define internal void @scute_match_error_match_args_type(i64 %cls, i64 %value) {
entry:
  %name = call i64 @scute_match_class_name(i64 %cls)
  %typename = call i64 @scute_match_value_type_name(i64 %value)
  %pos0 = call i64 @scute_repr_cstr(ptr @@TYPEPREFIX@@, ptr @.scute_repr_buf, i64 0)
  %pos1 = call i64 @scute_match_name_into(i64 %name, ptr @.scute_repr_buf, i64 %pos0)
  %pos2 = call i64 @scute_repr_cstr(ptr @@ARGS_TYPE@@, ptr @.scute_repr_buf, i64 %pos1)
  %pos3 = call i64 @scute_match_name_into(i64 %typename, ptr @.scute_repr_buf, i64 %pos2)
  %pos4 = call i64 @scute_repr_cstr(ptr @@CLOSE@@, ptr @.scute_repr_buf, i64 %pos3)
  %endp = getelementptr i8, ptr @.scute_repr_buf, i64 %pos4
  store i8 0, ptr %endp
  %base = getelementptr [@@REPRBYTES@@ x i8], ptr @.scute_repr_buf, i64 0, i64 0
  call void @scute_raise(ptr %base)
  ret void
}

define internal void @scute_match_error_match_args_element(i64 %value) {
entry:
  %typename = call i64 @scute_match_value_type_name(i64 %value)
  %pos0 = call i64 @scute_repr_cstr(ptr @@ARGS_ELEMENT@@, ptr @.scute_repr_buf, i64 0)
  %pos1 = call i64 @scute_match_name_into(i64 %typename, ptr @.scute_repr_buf, i64 %pos0)
  %pos2 = call i64 @scute_repr_cstr(ptr @@CLOSE@@, ptr @.scute_repr_buf, i64 %pos1)
  %endp = getelementptr i8, ptr @.scute_repr_buf, i64 %pos2
  store i8 0, ptr %endp
  %base = getelementptr [@@REPRBYTES@@ x i8], ptr @.scute_repr_buf, i64 0, i64 0
  call void @scute_raise(ptr %base)
  ret void
}
`
	replacer := strings.NewReplacer(
		"@@KIND_RANGE@@", fmt.Sprintf("%d", containerKindRange),
		"@@KIND_DICT@@", fmt.Sprintf("%d", containerKindDict),
		"@@KIND_TYPE@@", fmt.Sprintf("%d", containerKindType),
		"@@KIND_EXCEPTION@@", fmt.Sprintf("%d", containerKindException),
		"@@ATTRIBUTEERROR@@", e.str("AttributeError"),
		"@@OBJECT@@", objectName,
		"@@TYPEPREFIX@@", typePrefix,
		"@@NOTCLASS@@", notClass,
		"@@ACCEPTS@@", accepts,
		"@@SINGULAR@@", singular,
		"@@PLURAL@@", plural,
		"@@GIVEN@@", given,
		"@@ARGS_TYPE@@", argsType,
		"@@ARGS_ELEMENT@@", argsElement,
		"@@CLOSE@@", closeParen,
		"@@REPRBYTES@@", fmt.Sprintf("%d", containerReprBytes),
	)
	e.out.WriteString(replacer.Replace(text))
}
