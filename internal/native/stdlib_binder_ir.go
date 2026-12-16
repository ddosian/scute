package native

import (
	"fmt"
	"math"
	"strconv"
)

// Generic parameter binding for native standard-library function values.
//
// Every native stdlib function is a first-class function value backed by a
// generated binder with the ordinary indirect-call binder signature
// (argc, argv, kwdict, closure). Binders reuse scute_bind_pos, so positional
// arguments, positional defaults and keyword arguments behave like user
// function binders. Keywords that were not consumed are rejected explicitly.

type binderParam struct {
	name     string
	required bool
	// def is the LLVM i64 default expression used when the parameter is
	// omitted. It is ignored for required parameters.
	def string
	// defStr, when non-empty, supplies a string default that is materialised
	// as a tagged string in the binder entry block.
	defStr string
	// defFloat, when non-empty, supplies a decimal float default that is
	// materialised as a tagged float in the binder entry block.
	defFloat string
	// keywordOnly marks a parameter that accepts no positional slot. Its
	// keyword is consumed from the dictionary like a function binder's
	// keyword-only parameter.
	keywordOnly bool
}

func (e *emitter) emitStdlibBinder(module, name string, params []binderParam, buildCall func(args []string) string) {
	symbol := fmt.Sprintf("%s.%s", module, name)
	arityMsg := e.str(fmt.Sprintf("TypeError: %s() called with invalid arguments", symbol))
	missingMsg := e.str(fmt.Sprintf("TypeError: %s() missing required argument", symbol))
	unknownMsg := e.str(fmt.Sprintf("TypeError: %s() got an unexpected keyword argument", symbol))
	positional := 0
	for _, p := range params {
		if !p.keywordOnly {
			positional++
		}
	}
	tooManyMsg := e.str(fmt.Sprintf("TypeError: %s() takes at most %d arguments", symbol, positional))

	e.line("define internal i64 @scute_bind_%s_%s(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {", module, name)
	e.line("entry:")
	// Reject excess positional arguments up front.
	tooMany := e.temp()
	e.line("  %s = icmp sgt i32 %%argc, %d", tooMany, positional)
	tooManyLabel := e.label("binder_toomany")
	okArity := e.label("binder_okarity")
	e.line("  br i1 %s, label %%%s, label %%%s", tooMany, tooManyLabel, okArity)
	e.line("%s:", tooManyLabel)
	e.line("  call void @scute_raise(ptr %s)", tooManyMsg)
	e.line("  ret i64 3")
	e.line("%s:", okArity)

	slots := make([]string, len(params))
	keys := make([]string, len(params))
	defaults := make([]string, len(params))
	for i, p := range params {
		slots[i] = e.temp()
		e.line("  %s = alloca i64", slots[i])
		e.line("  store i64 -1, ptr %s", slots[i])
		key := e.temp()
		pointer := e.temp()
		e.line("  %s = ptrtoint ptr %s to i64", pointer, e.str(p.name))
		e.line("  %s = or i64 %s, %d", key, pointer, tagStr)
		keys[i] = key
		if p.defStr != "" {
			strPointer := e.temp()
			e.line("  %s = ptrtoint ptr %s to i64", strPointer, e.str(p.defStr))
			tagged := e.temp()
			e.line("  %s = or i64 %s, %d", tagged, strPointer, tagStr)
			defaults[i] = tagged
		}
		if p.defFloat != "" {
			parsed, err := strconv.ParseFloat(p.defFloat, 64)
			if err != nil {
				panic(fmt.Sprintf("native: invalid float default %q for %s.%s: %v", p.defFloat, module, name, err))
			}
			tagged := e.temp()
			e.line("  %s = call i64 @scute_float_make(double 0x%016X)", tagged, math.Float64bits(parsed))
			defaults[i] = tagged
		}
	}
	posIndex := 0
	for i, p := range params {
		hasDefault := "0"
		def := "3"
		if !p.required {
			hasDefault = "1"
			if p.defStr != "" || p.defFloat != "" {
				def = defaults[i]
			} else {
				def = p.def
				if def == "" {
					def = "3"
				}
			}
		}
		if p.keywordOnly {
			e.line("  call void @scute_bind_kwonly(i64 %%kwdict, i64 %s, i64 %s, i64 %s, ptr %s)",
				keys[i], def, hasDefault, slots[i])
			continue
		}
		hasPos := e.temp()
		e.line("  %s = icmp ugt i32 %%argc, %d", hasPos, posIndex)
		hasPos64 := e.temp()
		e.line("  %s = zext i1 %s to i64", hasPos64, hasPos)
		e.line("  call void @scute_bind_pos(i64 %%kwdict, i64 %s, i64 %s, ptr %%argv, i64 %s, i64 %s, i64 %s, ptr %s)",
			keys[i], hasPos64, strconv.Itoa(posIndex), def, hasDefault, slots[i])
		posIndex++
	}
	// A duplicate keyword sets the pending exception inside scute_bind_pos.
	pending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
	raised := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", raised, pending)
	raisedLabel := e.label("binder_raised")
	checkMissing := e.label("binder_check_missing")
	e.line("  br i1 %s, label %%%s, label %%%s", raised, raisedLabel, checkMissing)
	e.line("%s:", raisedLabel)
	e.line("  ret i64 3")

	values := make([]string, len(params))
	e.line("%s:", checkMissing)
	for i, p := range params {
		value := e.temp()
		e.line("  %s = load i64, ptr %s", value, slots[i])
		values[i] = value
		if p.required {
			missing := e.temp()
			e.line("  %s = icmp eq i64 %s, -1", missing, value)
			missingLabel := e.label("binder_missing")
			nextLabel := e.label("binder_present")
			e.line("  br i1 %s, label %%%s, label %%%s", missing, missingLabel, nextLabel)
			e.line("%s:", missingLabel)
			e.line("  call void @scute_raise(ptr %s)", missingMsg)
			e.line("  ret i64 3")
			e.line("%s:", nextLabel)
		}
	}
	// Reject leftover keywords after known keywords were taken.
	remaining := e.temp()
	e.line("  %s = call i64 @scute_dict_len_raw(i64 %%kwdict)", remaining)
	hasExtra := e.temp()
	e.line("  %s = icmp sgt i64 %s, 0", hasExtra, remaining)
	unknownLabel := e.label("binder_unknown")
	invokeLabel := e.label("binder_invoke")
	e.line("  br i1 %s, label %%%s, label %%%s", hasExtra, unknownLabel, invokeLabel)
	e.line("%s:", unknownLabel)
	e.line("  call void @scute_raise(ptr %s)", unknownMsg)
	e.line("  ret i64 3")
	e.line("%s:", invokeLabel)
	result := e.temp()
	e.line("  %s = %s", result, buildCall(values))
	e.line("  ret i64 %s", result)
	e.line("}")
	e.line("")
	_ = arityMsg
}
