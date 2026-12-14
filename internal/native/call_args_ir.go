package native

import (
	"strconv"

	"github.com/ddosian/scute/internal/ir"
)

// Call-site star expansion for indirect calls.
//
// positionalArgs materialises `f(*xs, 1, *ys)` into a list, then copies it into
// a raw argv array sized at run time. keywordArgs builds the keyword dict from
// explicit keywords and `f(**d)` mappings, rejecting duplicate keys, non-string
// keys and non-mapping values. The resulting argv/kwdict feed
// scute_call_value and the callee's binder.

// positionalArgs returns a raw argv pointer and its i32 length. When no starred
// argument is present it uses the simple stack-array path.
func (e *emitter) positionalArgs(call []ir.CallArg) (argv, argc32 string, err error) {
	starred := false
	for _, arg := range call {
		if arg.Kind == ir.StarArg {
			starred = true
			break
		}
	}
	if !starred {
		var positional []ir.CallArg
		for _, arg := range call {
			if arg.Kind == ir.PositionalArg {
				positional = append(positional, arg)
			}
		}
		if len(positional) == 0 {
			return "null", "0", nil
		}
		array := e.temp()
		e.line("  %s = alloca i64, i32 %d", array, len(positional))
		for index, arg := range positional {
			value, err := e.value(arg.Value)
			if err != nil {
				return "", "", err
			}
			slot := e.temp()
			e.line("  %s = getelementptr i64, ptr %s, i32 %d", slot, array, index)
			e.line("  store i64 %s, ptr %s", value, slot)
		}
		return array, strconv.Itoa(len(positional)), nil
	}

	cell := e.temp()
	e.line("  %s = alloca i64", cell)
	initial := e.temp()
	e.line("  %s = call i64 @scute_list_new(i64 0)", initial)
	e.line("  store i64 %s, ptr %s", initial, cell)
	for _, arg := range call {
		switch arg.Kind {
		case ir.PositionalArg:
			value, err := e.value(arg.Value)
			if err != nil {
				return "", "", err
			}
			e.line("  call void @scute_list_append(ptr %s, i64 %s)", cell, value)
		case ir.StarArg:
			source, err := e.value(arg.Value)
			if err != nil {
				return "", "", err
			}
			live := e.temp()
			e.line("  %s = call i64 @scute_materialize_list(i64 %s)", live, source)
			length := e.temp()
			e.line("  %s = call i64 @scute_list_len_raw(i64 %s)", length, live)
			pre := e.label("star_pre")
			loop := e.label("star_loop")
			body := e.label("star_body")
			done := e.label("star_done")
			e.line("  br label %%%s", pre)
			e.line("%s:", pre)
			e.line("  br label %%%s", loop)
			e.line("%s:", loop)
			next := e.temp()
			cursor := e.temp()
			e.line("  %s = phi i64 [ 0, %%%s ], [ %s, %%%s ]", cursor, pre, next, body)
			finished := e.temp()
			e.line("  %s = icmp sge i64 %s, %s", finished, cursor, length)
			e.line("  br i1 %s, label %%%s, label %%%s", finished, done, body)
			e.line("%s:", body)
			item := e.temp()
			e.line("  %s = call i64 @scute_list_get_raw(i64 %s, i64 %s)", item, live, cursor)
			e.line("  call void @scute_list_append(ptr %s, i64 %s)", cell, item)
			e.line("  %s = add i64 %s, 1", next, cursor)
			e.line("  br label %%%s", loop)
			e.line("%s:", done)
		}
	}
	final := e.temp()
	e.line("  %s = load i64, ptr %s", final, cell)
	count := e.temp()
	e.line("  %s = call i64 @scute_list_len_raw(i64 %s)", count, final)
	array := e.temp()
	e.line("  %s = alloca i64, i64 %s", array, count)
	pre := e.label("args_pre")
	loop := e.label("args_loop")
	body := e.label("args_body")
	done := e.label("args_done")
	e.line("  br label %%%s", pre)
	e.line("%s:", pre)
	e.line("  br label %%%s", loop)
	e.line("%s:", loop)
	next := e.temp()
	cursor := e.temp()
	e.line("  %s = phi i64 [ 0, %%%s ], [ %s, %%%s ]", cursor, pre, next, body)
	finished := e.temp()
	e.line("  %s = icmp sge i64 %s, %s", finished, cursor, count)
	e.line("  br i1 %s, label %%%s, label %%%s", finished, done, body)
	e.line("%s:", body)
	value := e.temp()
	e.line("  %s = call i64 @scute_list_get_raw(i64 %s, i64 %s)", value, final, cursor)
	target := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %s", target, array, cursor)
	e.line("  store i64 %s, ptr %s", value, target)
	e.line("  %s = add i64 %s, 1", next, cursor)
	e.line("  br label %%%s", loop)
	e.line("%s:", done)
	argc := e.temp()
	e.line("  %s = trunc i64 %s to i32", argc, count)
	return array, argc, nil
}

// keywordArgs returns the keyword dictionary for an indirect call, or "0" when
// there are no keyword arguments. Explicit keywords and ** mappings are merged
// in source order with duplicate detection.
func (e *emitter) keywordArgs(call []ir.CallArg) (string, error) {
	hasKeywords := false
	for _, arg := range call {
		if arg.Kind == ir.KeywordArg || arg.Kind == ir.DoubleStarArg {
			hasKeywords = true
			break
		}
	}
	if !hasKeywords {
		return "0", nil
	}
	dict := e.temp()
	e.line("  %s = call i64 @scute_dict_new(i64 0)", dict)
	for _, arg := range call {
		switch arg.Kind {
		case ir.KeywordArg:
			name, err := e.keywordName(arg.Name)
			if err != nil {
				return "", err
			}
			e.line("  call void @scute_kw_check_dup(i64 %s, i64 %s)", dict, name)
			value, err := e.value(arg.Value)
			if err != nil {
				return "", err
			}
			next := e.temp()
			e.line("  %s = call i64 @scute_dict_put(i64 %s, i64 %s, i64 %s)", next, dict, name, value)
			dict = next
		case ir.DoubleStarArg:
			value, err := e.value(arg.Value)
			if err != nil {
				return "", err
			}
			next, err := e.mergeMapping(dict, value)
			if err != nil {
				return "", err
			}
			dict = next
		}
	}
	return dict, nil
}

// mergeMapping merges one **mapping into dict. Keys must be strings and
// duplicates are rejected.
func (e *emitter) mergeMapping(dict, source string) (string, error) {
	tag := e.temp()
	e.line("  %s = and i64 %s, 7", tag, source)
	isObject := e.temp()
	e.line("  %s = icmp eq i64 %s, 0", isObject, tag)
	bad := e.label("mapping_bad")
	check := e.label("mapping_check")
	e.line("  br i1 %s, label %%%s, label %%%s", isObject, check, bad)
	e.line("%s:", check)
	resolved := e.temp()
	e.line("  %s = call i64 @scute_resolve_boxed(i64 %s)", resolved, source)
	addr := e.temp()
	e.line("  %s = and i64 %s, -8", addr, resolved)
	ptr := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", ptr, addr)
	kind := e.temp()
	e.line("  %s = load i64, ptr %s", kind, ptr)
	isDict := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", isDict, kind, containerKindDict)
	ok := e.label("mapping_ok")
	e.line("  br i1 %s, label %%%s, label %%%s", isDict, ok, bad)
	e.line("%s:", bad)
	e.line("  call void @scute_rt_error(ptr %s)", e.msgs.mappingArg)
	e.line("  unreachable")
	e.line("%s:", ok)
	length := e.temp()
	e.line("  %s = call i64 @scute_dict_len_raw(i64 %s)", length, resolved)

	cell := e.temp()
	e.line("  %s = alloca i64", cell)
	e.line("  store i64 %s, ptr %s", dict, cell)
	pre := e.label("merge_pre")
	loop := e.label("merge_loop")
	body := e.label("merge_body")
	done := e.label("merge_done")
	keyBad := e.label("merge_key_bad")
	keyOk := e.label("merge_key_ok")
	e.line("  br label %%%s", pre)
	e.line("%s:", pre)
	e.line("  br label %%%s", loop)
	e.line("%s:", loop)
	next := e.temp()
	cursor := e.temp()
	e.line("  %s = phi i64 [ 0, %%%s ], [ %s, %%%s ]", cursor, pre, next, keyOk)
	finished := e.temp()
	e.line("  %s = icmp sge i64 %s, %s", finished, cursor, length)
	e.line("  br i1 %s, label %%%s, label %%%s", finished, done, body)
	e.line("%s:", body)
	pair := e.temp()
	e.line("  %s = mul i64 %s, 2", pair, cursor)
	keyOff := e.temp()
	e.line("  %s = add i64 %s, 3", keyOff, pair)
	keyPtr := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %s", keyPtr, ptr, keyOff)
	key := e.temp()
	e.line("  %s = load i64, ptr %s", key, keyPtr)
	valOff := e.temp()
	e.line("  %s = add i64 %s, 4", valOff, pair)
	valPtr := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %s", valPtr, ptr, valOff)
	value := e.temp()
	e.line("  %s = load i64, ptr %s", value, valPtr)
	keyTag := e.temp()
	e.line("  %s = and i64 %s, 7", keyTag, key)
	isString := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", isString, keyTag, tagStr)
	e.line("  br i1 %s, label %%%s, label %%%s", isString, keyOk, keyBad)
	e.line("%s:", keyBad)
	e.line("  call void @scute_rt_error(ptr %s)", e.msgs.keywordString)
	e.line("  unreachable")
	e.line("%s:", keyOk)
	current := e.temp()
	e.line("  %s = load i64, ptr %s", current, cell)
	e.line("  call void @scute_kw_check_dup(i64 %s, i64 %s)", current, key)
	updated := e.temp()
	e.line("  %s = call i64 @scute_dict_put(i64 %s, i64 %s, i64 %s)", updated, current, key, value)
	e.line("  store i64 %s, ptr %s", updated, cell)
	e.line("  %s = add i64 %s, 1", next, cursor)
	e.line("  br label %%%s", loop)
	e.line("%s:", done)
	out := e.temp()
	e.line("  %s = load i64, ptr %s", out, cell)
	return out, nil
}
