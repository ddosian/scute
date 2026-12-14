package native

import (
	"fmt"
	"sort"

	"github.com/ddosian/scute/internal/ir"
)

// Structural pattern matching (P7.19).
//
// MATCH_PATTERN is a terminator with a success and a failure block. The
// emitter evaluates the pattern data attached to the instruction and branches
// to exactly one successor. Pattern captures are collected during the match and
// written to their frame locations only when the whole pattern succeeds, which
// is CPython's rule: a partially matched pattern never binds a name, while a
// successful pattern binds before the case guard runs (see docs/IR.md §6).
//
// Supported subjects and forms:
//
//   - value patterns compare with ==, so 1 matches 1.0, exactly as CPython;
//   - singleton patterns use identity, so True does not match 1;
//   - sequence patterns accept list, tuple and range. Strings and other values
//     do not match a sequence pattern; custom sequence protocols are out of
//     scope (see docs/LANGUAGE_SUPPORT.md);
//   - mapping patterns accept dict subjects; custom mapping protocols are out
//     of scope;
//   - class patterns use the type/MRO core, the built-in MATCH_SELF types
//     (int, float, bool, str, list, tuple, dict, set) and a user
//     __match_args__ tuple. A class pattern with a non-class operand, invalid
//     __match_args__ or too many positional sub-patterns raises TypeError with
//     CPython's message;
//   - OR and AS patterns, wildcards and guards compose the above.
//
// Missing attributes during a class pattern make the pattern fail rather than
// raise, matching CPython; any other pending exception propagates through the
// cooperative error channel. Star and mapping-rest captures materialise fresh
// lists and dictionaries.

const matchArgsName = "__match_args__"

// patternCaptures owns one stack cell per capture name for a MATCH_PATTERN.
// Allocating every cell before matching keeps the cells in a block that
// dominates the commit point, including OR alternatives.
type patternCaptures struct {
	order  []string
	byName map[string]*ir.Capture
	cells  map[string]string
}

func newPatternCaptures() *patternCaptures {
	return &patternCaptures{
		byName: make(map[string]*ir.Capture),
		cells:  make(map[string]string),
	}
}

// collectCaptures records every named capture in deterministic traversal order.
func collectCaptures(pattern *ir.Pattern, caps *patternCaptures) {
	if pattern == nil {
		return
	}
	record := func(capture *ir.Capture) {
		if capture == nil || capture.Name == "" {
			return
		}
		if _, ok := caps.byName[capture.Name]; ok {
			return
		}
		caps.byName[capture.Name] = capture
		caps.order = append(caps.order, capture.Name)
	}
	switch pattern.Kind {
	case ir.PatternMapping:
		for _, sub := range pattern.Patterns {
			collectCaptures(sub, caps)
		}
		record(pattern.Rest)
	case ir.PatternStar:
		record(pattern.Capture)
	case ir.PatternAs:
		for _, sub := range pattern.Patterns {
			collectCaptures(sub, caps)
		}
		record(pattern.Capture)
	case ir.PatternSequence, ir.PatternOr:
		for _, sub := range pattern.Patterns {
			collectCaptures(sub, caps)
		}
	case ir.PatternClass:
		for _, sub := range pattern.Patterns {
			collectCaptures(sub, caps)
		}
		for _, sub := range pattern.KwdPatterns {
			collectCaptures(sub, caps)
		}
	}
}

// patternGlobalCaptures returns the Python names a pattern stores in module
// globals. The scan uses it to keep builtin shadowing and direct-call
// optimisation correct for pattern captures, which are not STORE_GLOBAL
// instructions.
func patternGlobalCaptures(pattern *ir.Pattern) []string {
	names := make(map[string]bool)
	var walk func(*ir.Pattern)
	walk = func(p *ir.Pattern) {
		if p == nil {
			return
		}
		record := func(capture *ir.Capture) {
			if capture != nil && capture.Store == ir.StoreGlobal && capture.Name != "" {
				names[capture.Name] = true
			}
		}
		switch p.Kind {
		case ir.PatternMapping:
			for _, sub := range p.Patterns {
				walk(sub)
			}
			record(p.Rest)
		case ir.PatternStar:
			record(p.Capture)
		case ir.PatternAs:
			for _, sub := range p.Patterns {
				walk(sub)
			}
			record(p.Capture)
		case ir.PatternSequence, ir.PatternOr:
			for _, sub := range p.Patterns {
				walk(sub)
			}
		case ir.PatternClass:
			for _, sub := range p.Patterns {
				walk(sub)
			}
			for _, sub := range p.KwdPatterns {
				walk(sub)
			}
		}
	}
	walk(pattern)
	result := make([]string, 0, len(names))
	for name := range names {
		result = append(result, name)
	}
	sort.Strings(result)
	return result
}

// matchContext carries the state one MATCH_PATTERN needs while it is emitted.
type matchContext struct {
	fn    *ir.Function
	block *ir.Block
	fail  string
	caps  *patternCaptures
}

// matchPattern lowers OpMatchPattern.
func (e *emitter) matchPattern(fn *ir.Function, block *ir.Block, instr *ir.Instruction) error {
	if instr.Pattern == nil {
		return fmt.Errorf("native: MATCH_PATTERN has no pattern")
	}
	if len(instr.Args) != 1 || len(instr.Blocks) != 2 {
		return fmt.Errorf("native: MATCH_PATTERN needs a subject and two blocks")
	}
	subject, err := e.arg(instr, 0)
	if err != nil {
		return err
	}
	caps := newPatternCaptures()
	collectCaptures(instr.Pattern, caps)
	for _, name := range caps.order {
		cell := e.temp()
		e.line("  %s = alloca i64", cell)
		e.line("  store i64 %d, ptr %s", tagNone, cell)
		caps.cells[name] = cell
	}
	ctx := &matchContext{fn: fn, block: block, fail: e.label("match_fail"), caps: caps}
	if err := e.matchPatternValue(ctx, instr.Pattern, subject); err != nil {
		return err
	}
	if err := e.commitPatternCaptures(ctx); err != nil {
		return err
	}
	e.line("  br label %%b%d", instr.Blocks[0].ID)
	e.line("%s:", ctx.fail)
	e.line("  br label %%b%d", instr.Blocks[1].ID)
	return nil
}

// commitPatternCaptures writes the collected values to their frame locations.
func (e *emitter) commitPatternCaptures(ctx *matchContext) error {
	for _, name := range ctx.caps.order {
		capture := ctx.caps.byName[name]
		cell := ctx.caps.cells[name]
		value := e.temp()
		e.line("  %s = load i64, ptr %s", value, cell)
		switch capture.Store {
		case ir.StoreLocal:
			slot, ok := slotIndex(ctx.fn, capture.Slot)
			if !ok {
				return fmt.Errorf("native: pattern capture %q has no slot", name)
			}
			e.line("  store i64 %s, ptr %%slot%d", value, slot)
		case ir.StoreCell, ir.StoreFree:
			slot, ok := slotIndex(ctx.fn, capture.Slot)
			if !ok {
				return fmt.Errorf("native: pattern capture %q has no cell", name)
			}
			pointer := e.temp()
			e.line("  %s = load i64, ptr %%cell%d", pointer, slot)
			address := e.temp()
			e.line("  %s = and i64 %s, -8", address, pointer)
			target := e.temp()
			e.line("  %s = inttoptr i64 %s to ptr", target, address)
			e.line("  store i64 %s, ptr %s", value, target)
		case ir.StoreGlobal:
			// Pattern captures keep the Python name; the native backend
			// namespaces imported modules' globals exactly like STORE_GLOBAL.
			key := ir.ModuleGlobalName(e.moduleNameOf(ctx.fn), capture.Name)
			label := e.global(key)
			e.line("  store i64 %s, ptr %s", value, label)
			e.syncModuleGlobal(ctx.fn, key, value)
		case ir.StoreName:
			if ctx.fn.Kind != ir.ClassBodyUnit {
				return fmt.Errorf("native: pattern capture %q cannot store a class name", name)
			}
			namespace := e.classNamespace()
			key := e.taggedString(name)
			live := e.temp()
			e.line("  %s = call i64 @scute_dict_put(i64 %s, i64 %s, i64 %s)", live, namespace, key, value)
		default:
			return fmt.Errorf("native: pattern capture %q has an invalid store kind", name)
		}
	}
	return nil
}

// matchPatternValue emits the checks for one pattern. Success falls through;
// failure branches to ctx.fail.
func (e *emitter) matchPatternValue(ctx *matchContext, pattern *ir.Pattern, subject string) error {
	switch pattern.Kind {
	case ir.PatternValue:
		if pattern.Value == nil {
			return fmt.Errorf("native: value pattern has no value")
		}
		value, err := e.value(pattern.Value)
		if err != nil {
			return err
		}
		result := e.temp()
		e.line("  %s = call i64 @scute_equal_value(i64 %s, i64 %s)", result, subject, value)
		e.matchPendingCheck(ctx)
		hit := e.temp()
		e.line("  %s = icmp ne i64 %s, 0", hit, result)
		ok := e.label("match_value")
		e.line("  br i1 %s, label %%%s, label %%%s", hit, ok, ctx.fail)
		e.line("%s:", ok)
		return nil
	case ir.PatternSingleton:
		want := int64(tagNone)
		if pattern.Type == ir.BoolType {
			truth := int64(0)
			if pattern.Bool {
				truth = 1
			}
			want = (truth << 3) | tagBool
		}
		hit := e.temp()
		e.line("  %s = icmp eq i64 %s, %d", hit, subject, want)
		ok := e.label("match_singleton")
		e.line("  br i1 %s, label %%%s, label %%%s", hit, ok, ctx.fail)
		e.line("%s:", ok)
		return nil
	case ir.PatternSequence:
		return e.matchSequence(ctx, pattern, subject)
	case ir.PatternMapping:
		return e.matchMapping(ctx, pattern, subject)
	case ir.PatternClass:
		return e.matchClass(ctx, pattern, subject)
	case ir.PatternStar:
		return fmt.Errorf("native: star pattern is only valid inside a sequence pattern")
	case ir.PatternAs:
		if len(pattern.Patterns) > 0 {
			if err := e.matchPatternValue(ctx, pattern.Patterns[0], subject); err != nil {
				return err
			}
		}
		if pattern.Capture != nil && pattern.Capture.Name != "" {
			cell := ctx.caps.cells[pattern.Capture.Name]
			if cell == "" {
				return fmt.Errorf("native: pattern capture %q has no cell", pattern.Capture.Name)
			}
			e.line("  store i64 %s, ptr %s", subject, cell)
		}
		return nil
	case ir.PatternOr:
		return e.matchOr(ctx, pattern, subject)
	default:
		return fmt.Errorf("native: unknown pattern kind %s", pattern.Kind)
	}
}

func (e *emitter) matchOr(ctx *matchContext, pattern *ir.Pattern, subject string) error {
	merged := e.label("match_or")
	for index, alternative := range pattern.Patterns {
		nextFail := ctx.fail
		if index < len(pattern.Patterns)-1 {
			nextFail = e.label("match_or_next")
		}
		sub := &matchContext{fn: ctx.fn, block: ctx.block, fail: nextFail, caps: ctx.caps}
		if err := e.matchPatternValue(sub, alternative, subject); err != nil {
			return err
		}
		e.line("  br label %%%s", merged)
		if nextFail != ctx.fail {
			e.line("%s:", nextFail)
		}
	}
	e.line("%s:", merged)
	return nil
}

func (e *emitter) matchSequence(ctx *matchContext, pattern *ir.Pattern, subject string) error {
	length := e.temp()
	e.line("  %s = call i64 @scute_match_seq_len(i64 %s)", length, subject)
	notSequence := e.temp()
	e.line("  %s = icmp slt i64 %s, 0", notSequence, length)
	ready := e.label("match_seq")
	e.line("  br i1 %s, label %%%s, label %%%s", notSequence, ctx.fail, ready)
	e.line("%s:", ready)

	count := len(pattern.Patterns)
	star := -1
	for index, sub := range pattern.Patterns {
		if sub.Kind == ir.PatternStar {
			star = index
			break
		}
	}
	if star < 0 {
		ok := e.temp()
		e.line("  %s = icmp eq i64 %s, %d", ok, length, count)
		body := e.label("match_seq_len")
		e.line("  br i1 %s, label %%%s, label %%%s", ok, body, ctx.fail)
		e.line("%s:", body)
	} else {
		minimum := count - 1
		ok := e.temp()
		e.line("  %s = icmp sge i64 %s, %d", ok, length, minimum)
		body := e.label("match_seq_len")
		e.line("  br i1 %s, label %%%s, label %%%s", ok, body, ctx.fail)
		e.line("%s:", body)
	}

	for index, sub := range pattern.Patterns {
		if index == star {
			cell := ""
			if sub.Capture != nil && sub.Capture.Name != "" {
				cell = ctx.caps.cells[sub.Capture.Name]
				if cell == "" {
					return fmt.Errorf("native: star capture %q has no cell", sub.Capture.Name)
				}
			}
			if cell != "" {
				minimum := count - 1
				middle := e.temp()
				e.line("  %s = sub i64 %s, %d", middle, length, minimum)
				rest := e.temp()
				e.line("  %s = call i64 @scute_match_seq_rest(i64 %s, i64 %d, i64 %s)",
					rest, subject, star, middle)
				e.line("  store i64 %s, ptr %s", rest, cell)
			}
			continue
		}
		var element string
		if star >= 0 && index > star {
			offset := count - index
			element = e.temp()
			e.line("  %s = sub i64 %s, %d", element, length, offset)
		} else {
			element = fmt.Sprintf("%d", index)
		}
		value := e.temp()
		e.line("  %s = call i64 @scute_match_item(i64 %s, i64 %s)", value, subject, element)
		if err := e.matchPatternValue(ctx, sub, value); err != nil {
			return err
		}
	}
	return nil
}

func (e *emitter) matchMapping(ctx *matchContext, pattern *ir.Pattern, subject string) error {
	if len(pattern.Keys) != len(pattern.Patterns) {
		return fmt.Errorf("native: mapping pattern keys and patterns differ in length")
	}
	mapping := e.temp()
	e.line("  %s = call i64 @scute_match_is_mapping(i64 %s)", mapping, subject)
	hit := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", hit, mapping)
	ready := e.label("match_map")
	e.line("  br i1 %s, label %%%s, label %%%s", hit, ready, ctx.fail)
	e.line("%s:", ready)

	var keysPtr string
	if pattern.Rest != nil && pattern.Rest.Name != "" {
		if len(pattern.Keys) > 0 {
			keysPtr = e.temp()
			e.line("  %s = alloca i64, i64 %d", keysPtr, len(pattern.Keys))
		} else {
			keysPtr = "null"
		}
	}

	for index, key := range pattern.Keys {
		value, err := e.value(key)
		if err != nil {
			return err
		}
		if keysPtr != "" && keysPtr != "null" {
			target := e.temp()
			e.line("  %s = getelementptr i64, ptr %s, i64 %d", target, keysPtr, index)
			e.line("  store i64 %s, ptr %s", value, target)
		}
		pair := e.temp()
		e.line("  %s = call { i64, i64 } @scute_match_dict_get(i64 %s, i64 %s)", pair, subject, value)
		found := e.temp()
		e.line("  %s = extractvalue { i64, i64 } %s, 0", found, pair)
		entry := e.temp()
		e.line("  %s = extractvalue { i64, i64 } %s, 1", entry, pair)
		e.matchPendingCheck(ctx)
		ok := e.temp()
		e.line("  %s = icmp ne i64 %s, 0", ok, found)
		next := e.label("match_map_key")
		e.line("  br i1 %s, label %%%s, label %%%s", ok, next, ctx.fail)
		e.line("%s:", next)
		if err := e.matchPatternValue(ctx, pattern.Patterns[index], entry); err != nil {
			return err
		}
	}

	if pattern.Rest != nil && pattern.Rest.Name != "" {
		cell := ctx.caps.cells[pattern.Rest.Name]
		if cell == "" {
			return fmt.Errorf("native: mapping rest capture %q has no cell", pattern.Rest.Name)
		}
		rest := e.temp()
		e.line("  %s = call i64 @scute_match_dict_rest(i64 %s, ptr %s, i64 %d)",
			rest, subject, keysPtr, len(pattern.Keys))
		e.matchPendingCheck(ctx)
		e.line("  store i64 %s, ptr %s", rest, cell)
	}
	return nil
}

// matchAttrStatus propagates a pending error reported by scute_match_attr.
// Status 1 (present) and 0 (missing) continue; status 2 leaves the pending
// exception to the cooperative channel.
func (e *emitter) matchAttrStatus(ctx *matchContext, status string) error {
	failed := e.temp()
	e.line("  %s = icmp eq i64 %s, 2", failed, status)
	ready := e.label("match_attr_ok")
	errorPath := e.label("match_attr_error")
	e.line("  br i1 %s, label %%%s, label %%%s", failed, errorPath, ready)
	e.line("%s:", errorPath)
	e.matchPropagate(ctx)
	e.line("%s:", ready)
	return nil
}

// matchPendingCheck branches to the cooperative error path when a helper set the
// pending exception, then continues.
func (e *emitter) matchPendingCheck(ctx *matchContext) {
	pending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
	set := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", set, pending)
	errorPath := e.label("match_pending")
	ready := e.label("match_ready")
	e.line("  br i1 %s, label %%%s, label %%%s", set, errorPath, ready)
	e.line("%s:", errorPath)
	e.matchPropagate(ctx)
	e.line("%s:", ready)
}

// matchPropagate ends an error path. Ordinary functions branch to the innermost
// handler or the function unwind edge; generator bodies report immediately,
// matching the rest of the generator bootstrap (P7.21).
func (e *emitter) matchPropagate(ctx *matchContext) {
	if e.genSpill {
		pending := e.temp()
		e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
		e.emitUncaughtReport(pending)
		return
	}
	if n := len(ctx.block.ExceptionRegions); n > 0 {
		e.line("  br label %%b%d", ctx.block.ExceptionRegions[n-1].Handler.ID)
		return
	}
	e.line("  br label %%%s", e.unwind)
}

// matchRaiseNotClass reports a non-class class-pattern operand.
func (e *emitter) matchRaiseNotClass(ctx *matchContext) {
	e.line("  call void @scute_match_error_not_class()")
	e.matchPropagate(ctx)
}

// matchRaiseArity reports too many positional class sub-patterns.
func (e *emitter) matchRaiseArity(ctx *matchContext, class string, accepted string, given int64) {
	e.line("  call void @scute_match_error_arity(i64 %s, i64 %s, i64 %d)", class, accepted, given)
	e.matchPropagate(ctx)
}

// matchRaiseMatchArgsType reports a non-tuple __match_args__.
func (e *emitter) matchRaiseMatchArgsType(ctx *matchContext, class, value string) {
	e.line("  call void @scute_match_error_match_args_type(i64 %s, i64 %s)", class, value)
	e.matchPropagate(ctx)
}

// matchRaiseMatchArgsElement reports a non-string __match_args__ element.
func (e *emitter) matchRaiseMatchArgsElement(ctx *matchContext, value string) {
	e.line("  call void @scute_match_error_match_args_element(i64 %s)", value)
	e.matchPropagate(ctx)
}

// matchDeadBlock opens an unreachable block so the caller can emit a branch
// after an unconditional pattern error.
func (e *emitter) matchDeadBlock() {
	e.line("%s:", e.label("match_dead"))
}
