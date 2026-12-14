package native

import (
	"fmt"
	"strconv"

	"github.com/ddosian/scute/internal/ir"
)

// Per-function indirect-call binder.
//
// Direct calls already know the callee at compile time and use the compile-time
// argument plan. An indirect call does not, so each function gets a generated
// binder with signature
//
//	i64 @scute_bind_N(i32 argc, ptr argv, i64 kwdict, i64 closure)
//
// where argv holds the caller's positional arguments and kwdict maps keyword
// names (tagged strings) to values. The binder:
//
//   - binds each positional parameter from the keyword dict, the positional
//     argv, or its default;
//   - binds keyword-only parameters from the keyword dict or their defaults;
//   - collects extra positionals for *args;
//   - passes leftover keywords as **kwargs, or rejects them;
//   - builds the same fixed argv layout bindParameters expects and calls the
//     raw function body.
//
// Because the binder is generated per function, parameter names and default
// locations are compile-time constants. Keyword lookup uses the runtime dict,
// so the binder stays small and no signature metadata has to live on the
// function object.
func (e *emitter) functionBinder(index int, fn *ir.Function, layout paramLayout) error {
	unwind := e.label("binder_unwind")
	e.line("define internal i64 @scute_bind_%d(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {", index)
	e.line("entry:")
	argc := e.temp()
	e.line("  %s = sext i32 %%argc to i64", argc)

	names := make(map[string]string)
	nameValue := func(name string) string {
		if value, ok := names[name]; ok {
			return value
		}
		pointer := e.temp()
		e.line("  %s = ptrtoint ptr %s to i64", pointer, e.str(name))
		value := e.temp()
		e.line("  %s = or i64 %s, %d", value, pointer, tagStr)
		names[name] = value
		return value
	}

	positional := len(layout.positional)
	keywordOnly := len(layout.keywordOnly)
	info := e.defaults[fn]
	defaulted := 0
	if info != nil {
		defaulted = info.positional
	}
	if defaulted > positional {
		defaulted = positional
	}

	var posArray string
	if positional > 0 {
		posArray = e.temp()
		e.line("  %s = alloca i64, i32 %d", posArray, positional)
	}
	for i, param := range layout.positional {
		hasPos := e.temp()
		e.line("  %s = icmp sgt i64 %s, %d", hasPos, argc, i)
		hasPos64 := e.temp()
		e.line("  %s = zext i1 %s to i64", hasPos64, hasPos)
		defaultValue := "0"
		hasDefault := "0"
		if i >= positional-defaulted {
			defaultValue = e.temp()
			e.line("  %s = load i64, ptr %s", defaultValue, e.defaultGlobal(fn, i))
			hasDefault = "1"
		}
		out := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i64 %d", out, posArray, i)
		// A positional-only parameter never consumes a keyword. When the
		// function has **kwargs the keyword stays in the dict for the kwargs
		// slot; otherwise it is a TypeError, matching the direct-call plan.
		switch {
		case i < layout.positionalOnly && layout.kwArg == nil:
			message := fmt.Sprintf("TypeError: %s() got some positional-only arguments passed as keyword arguments: '%s'",
				functionLabel(fn), param.Name)
			e.line("  call void @scute_bind_pos_only(i64 %%kwdict, i64 %s, ptr %s, i64 %s, ptr %%argv, i64 %d, i64 %s, i64 %s, ptr %s)",
				nameValue(param.Name), e.str(message), hasPos64, i, defaultValue, hasDefault, out)
		case i < layout.positionalOnly:
			e.line("  call void @scute_bind_pos(i64 0, i64 %s, i64 %s, ptr %%argv, i64 %d, i64 %s, i64 %s, ptr %s)",
				nameValue(param.Name), hasPos64, i, defaultValue, hasDefault, out)
		default:
			e.line("  call void @scute_bind_pos(i64 %%kwdict, i64 %s, i64 %s, ptr %%argv, i64 %d, i64 %s, i64 %s, ptr %s)",
				nameValue(param.Name), hasPos64, i, defaultValue, hasDefault, out)
		}
	}

	var kwArray string
	if keywordOnly > 0 {
		kwArray = e.temp()
		e.line("  %s = alloca i64, i32 %d", kwArray, keywordOnly)
	}
	keywordStart := positional + layout.varArgFlag()
	for k, param := range layout.keywordOnly {
		defaultValue := "0"
		hasDefault := "0"
		if info != nil && k < len(info.keywordOnly) && info.keywordOnly[k] {
			defaultValue = e.temp()
			e.line("  %s = load i64, ptr %s", defaultValue, e.defaultGlobal(fn, keywordStart+k))
			hasDefault = "1"
		}
		out := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i64 %d", out, kwArray, k)
		e.line("  call void @scute_bind_kwonly(i64 %%kwdict, i64 %s, i64 %s, i64 %s, ptr %s)",
			nameValue(param.Name), defaultValue, hasDefault, out)
	}

	// A duplicate keyword detected by a binding helper sets the pending
	// exception without writing its output slot. Stop before any slot is read
	// so a malformed binding cannot reach the function body.
	pending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
	raised := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", raised, pending)
	bindOK := e.label("binder_bind_ok")
	e.line("  br i1 %s, label %%%s, label %%%s", raised, unwind, bindOK)
	e.line("%s:", bindOK)

	tooMany := e.temp()
	e.line("  %s = icmp sgt i64 %s, %d", tooMany, argc, positional)
	if layout.varArg == nil {
		fail := e.label("binder_arity_bad")
		ok := e.label("binder_arity_ok")
		e.line("  br i1 %s, label %%%s, label %%%s", tooMany, fail, ok)
		e.line("%s:", fail)
		e.line("  call void @scute_raise(ptr %s)", e.msgs.indirectArity)
		e.line("  ret i64 3")
		e.line("%s:", ok)
	}

	extras := "0"
	if layout.varArg != nil {
		raw := e.temp()
		e.line("  %s = sub i64 %s, %d", raw, argc, positional)
		extras = e.temp()
		e.line("  %s = select i1 %s, i64 %s, i64 0", extras, tooMany, raw)
	}

	size := strconv.Itoa(positional)
	if layout.varArg != nil {
		added := e.temp()
		e.line("  %s = add i64 %d, %s", added, positional, extras)
		size = added
	}
	if keywordOnly > 0 {
		added := e.temp()
		e.line("  %s = add i64 %s, %d", added, size, keywordOnly)
		size = added
	}
	if layout.kwArg != nil {
		added := e.temp()
		e.line("  %s = add i64 %s, 1", added, size)
		size = added
	}
	layoutPtr := e.temp()
	e.line("  %s = alloca i64, i64 %s", layoutPtr, size)

	for i := 0; i < positional; i++ {
		source := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i64 %d", source, posArray, i)
		value := e.temp()
		e.line("  %s = load i64, ptr %s", value, source)
		target := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i64 %d", target, layoutPtr, i)
		e.line("  store i64 %s, ptr %s", value, target)
	}

	if layout.varArg != nil {
		pre := e.label("binder_var_pre")
		loop := e.label("binder_var_loop")
		body := e.label("binder_var_body")
		done := e.label("binder_var_done")
		e.line("  br label %%%s", pre)
		e.line("%s:", pre)
		e.line("  br label %%%s", loop)
		e.line("%s:", loop)
		next := e.temp()
		cursor := e.temp()
		e.line("  %s = phi i64 [ 0, %%%s ], [ %s, %%%s ]", cursor, pre, next, body)
		finished := e.temp()
		e.line("  %s = icmp sge i64 %s, %s", finished, cursor, extras)
		e.line("  br i1 %s, label %%%s, label %%%s", finished, done, body)
		e.line("%s:", body)
		sourceIndex := e.temp()
		e.line("  %s = add i64 %d, %s", sourceIndex, positional, cursor)
		sourceAddress := e.temp()
		e.line("  %s = getelementptr i64, ptr %%argv, i64 %s", sourceAddress, sourceIndex)
		value := e.temp()
		e.line("  %s = load i64, ptr %s", value, sourceAddress)
		target := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i64 %s", target, layoutPtr, sourceIndex)
		e.line("  store i64 %s, ptr %s", value, target)
		e.line("  %s = add i64 %s, 1", next, cursor)
		e.line("  br label %%%s", loop)
		e.line("%s:", done)
	}

	for k := 0; k < keywordOnly; k++ {
		source := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i64 %d", source, kwArray, k)
		value := e.temp()
		e.line("  %s = load i64, ptr %s", value, source)
		base := e.temp()
		e.line("  %s = add i64 %d, %s", base, positional, extras)
		index := e.temp()
		e.line("  %s = add i64 %s, %d", index, base, k)
		target := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i64 %s", target, layoutPtr, index)
		e.line("  store i64 %s, ptr %s", value, target)
	}

	if layout.kwArg != nil {
		dict := e.temp()
		e.line("  %s = call i64 @scute_kwargs_or_empty(i64 %%kwdict)", dict)
		base := e.temp()
		e.line("  %s = add i64 %d, %s", base, positional, extras)
		index := e.temp()
		e.line("  %s = add i64 %s, %d", index, base, keywordOnly)
		target := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i64 %s", target, layoutPtr, index)
		e.line("  store i64 %s, ptr %s", dict, target)
	} else {
		left := e.temp()
		e.line("  %s = call i64 @scute_dict_len_raw(i64 %%kwdict)", left)
		extra := e.temp()
		e.line("  %s = icmp ne i64 %s, 0", extra, left)
		fail := e.label("binder_kw_bad")
		ok := e.label("binder_kw_ok")
		e.line("  br i1 %s, label %%%s, label %%%s", extra, fail, ok)
		e.line("%s:", fail)
		e.line("  call void @scute_raise(ptr %s)", e.msgs.unexpectedKeyword)
		e.line("  ret i64 3")
		e.line("%s:", ok)
	}

	// Missing required parameters are checked after keyword leftovers so an
	// unexpected keyword is reported in preference to a missing parameter, as
	// CPython does.
	positionalMissing := ""
	for i := 0; i < positional-defaulted; i++ {
		at := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i64 %d", at, posArray, i)
		value := e.temp()
		e.line("  %s = load i64, ptr %s", value, at)
		missing := e.temp()
		e.line("  %s = icmp eq i64 %s, -1", missing, value)
		if positionalMissing == "" {
			positionalMissing = missing
		} else {
			combined := e.temp()
			e.line("  %s = or i1 %s, %s", combined, positionalMissing, missing)
			positionalMissing = combined
		}
	}
	if positionalMissing != "" {
		fail := e.label("binder_pos_missing")
		ok := e.label("binder_pos_ok")
		e.line("  br i1 %s, label %%%s, label %%%s", positionalMissing, fail, ok)
		e.line("%s:", fail)
		e.line("  call void @scute_raise(ptr %s)", e.msgs.missingArgs)
		e.line("  ret i64 3")
		e.line("%s:", ok)
	}
	var requiredKeywords []int
	for k := 0; k < keywordOnly; k++ {
		hasDefault := info != nil && k < len(info.keywordOnly) && info.keywordOnly[k]
		if !hasDefault {
			requiredKeywords = append(requiredKeywords, k)
		}
	}
	if len(requiredKeywords) > 0 {
		var condition string
		for _, k := range requiredKeywords {
			at := e.temp()
			e.line("  %s = getelementptr i64, ptr %s, i64 %d", at, kwArray, k)
			value := e.temp()
			e.line("  %s = load i64, ptr %s", value, at)
			missing := e.temp()
			e.line("  %s = icmp eq i64 %s, -1", missing, value)
			if condition == "" {
				condition = missing
			} else {
				combined := e.temp()
				e.line("  %s = or i1 %s, %s", combined, condition, missing)
				condition = combined
			}
		}
		fail := e.label("binder_kw_missing")
		ok := e.label("binder_kw_ok")
		e.line("  br i1 %s, label %%%s, label %%%s", condition, fail, ok)
		e.line("%s:", fail)
		e.line("  call void @scute_raise(ptr %s)", e.msgs.missingKeywordOnly)
		e.line("  ret i64 3")
		e.line("%s:", ok)
	}

	size32 := e.temp()
	e.line("  %s = trunc i64 %s to i32", size32, size)
	e.assignFunctionResult(fn, size32, layoutPtr)
	e.line("%s:", unwind)
	e.line("  ret i64 3")
	e.line("}")
	e.line("")
	return nil
}

// assignFunctionResult emits the call to the raw function body. Kept as a small
// helper so the binder's tail is easy to audit.
func (e *emitter) assignFunctionResult(fn *ir.Function, size32, layoutPtr string) {
	e.line("  %%binder_result = call i64 @scute_fn_%d(i32 %s, ptr %s, i64 %%closure)",
		e.functionIndex(fn), size32, layoutPtr)
	e.line("  ret i64 %%binder_result")
}
