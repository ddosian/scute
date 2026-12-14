package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// Class patterns for MATCH_PATTERN (P7.19): isinstance through the type/MRO
// core, positional __match_args__ binding, keyword attribute patterns and the
// explicit TypeErrors CPython reports for invalid class patterns.

func (e *emitter) matchClass(ctx *matchContext, pattern *ir.Pattern, subject string) error {
	if pattern.Class == nil {
		return fmt.Errorf("native: class pattern has no class value")
	}
	class, err := e.value(pattern.Class)
	if err != nil {
		return err
	}
	operand := e.temp()
	e.line("  %s = call i64 @scute_type_operand(i64 %s)", operand, class)
	valid := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", valid, operand)
	ready := e.label("match_class")
	bad := e.label("match_class_bad")
	e.line("  br i1 %s, label %%%s, label %%%s", valid, ready, bad)
	e.line("%s:", bad)
	e.matchRaiseNotClass(ctx)
	e.line("%s:", ready)

	typeValue := e.temp()
	e.line("  %s = call i64 @scute_type_of_optional(i64 %s)", typeValue, subject)
	known := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", known, typeValue)
	instance := e.label("match_class_instance")
	e.line("  br i1 %s, label %%%s, label %%%s", known, instance, ctx.fail)
	e.line("%s:", instance)

	matched := e.temp()
	e.line("  %s = call i64 @scute_type_matches(i64 %s, i64 %s)", matched, typeValue, class)
	isInstance := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", isInstance, matched)
	fields := e.label("match_class_fields")
	e.line("  br i1 %s, label %%%s, label %%%s", isInstance, fields, ctx.fail)
	e.line("%s:", fields)

	if len(pattern.Patterns) > 0 {
		if err := e.matchClassPositional(ctx, pattern, subject, class); err != nil {
			return err
		}
	}
	for index, attr := range pattern.KwdAttrs {
		if index >= len(pattern.KwdPatterns) {
			return fmt.Errorf("native: class pattern keyword lists differ in length")
		}
		key := e.taggedString(attr)
		pair := e.temp()
		e.line("  %s = call { i64, i64 } @scute_match_attr(i64 %s, i64 %s)", pair, subject, key)
		status := e.temp()
		e.line("  %s = extractvalue { i64, i64 } %s, 0", status, pair)
		value := e.temp()
		e.line("  %s = extractvalue { i64, i64 } %s, 1", value, pair)
		if err := e.matchAttrStatus(ctx, status); err != nil {
			return err
		}
		ok := e.temp()
		e.line("  %s = icmp eq i64 %s, 1", ok, status)
		next := e.label("match_class_kw")
		e.line("  br i1 %s, label %%%s, label %%%s", ok, next, ctx.fail)
		e.line("%s:", next)
		if err := e.matchPatternValue(ctx, pattern.KwdPatterns[index], value); err != nil {
			return err
		}
	}
	return nil
}

// matchClassPositional handles the positional sub-patterns of a class pattern.
func (e *emitter) matchClassPositional(ctx *matchContext, pattern *ir.Pattern, subject, class string) error {
	count := len(pattern.Patterns)
	after := e.label("match_class_after")
	self := e.temp()
	e.line("  %s = call i64 @scute_match_self(i64 %s)", self, class)
	isSelf := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", isSelf, self)
	selfPath := e.label("match_class_self")
	regular := e.label("match_class_regular")
	e.line("  br i1 %s, label %%%s, label %%%s", isSelf, selfPath, regular)
	e.line("%s:", selfPath)
	if count > 1 {
		e.matchRaiseArity(ctx, class, "1", int64(count))
		e.matchDeadBlock()
	} else {
		if err := e.matchPatternValue(ctx, pattern.Patterns[0], subject); err != nil {
			return err
		}
	}
	e.line("  br label %%%s", after)
	e.line("%s:", regular)

	kind := e.temp()
	address := e.temp()
	pointer := e.temp()
	e.line("  %s = and i64 %s, -8", address, class)
	e.line("  %s = inttoptr i64 %s to ptr", pointer, address)
	e.line("  %s = load i64, ptr %s", kind, pointer)
	isType := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", isType, kind, containerKindType)
	typePath := e.label("match_class_type")
	exceptionPath := e.label("match_class_exception")
	e.line("  br i1 %s, label %%%s, label %%%s", isType, typePath, exceptionPath)
	e.line("%s:", exceptionPath)
	e.matchRaiseArity(ctx, class, "0", int64(count))
	e.matchDeadBlock()
	e.line("  br label %%%s", after)
	e.line("%s:", typePath)

	key := e.taggedString(matchArgsName)
	pair := e.temp()
	e.line("  %s = call { i64, i64 } @scute_type_lookup_optional(i64 %s, i64 %s)", pair, class, key)
	found := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 0", found, pair)
	hasArgs := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", hasArgs, found)
	have := e.label("match_class_args")
	missing := e.label("match_class_noargs")
	e.line("  br i1 %s, label %%%s, label %%%s", hasArgs, have, missing)
	e.line("%s:", missing)
	e.matchRaiseArity(ctx, class, "0", int64(count))
	e.matchDeadBlock()
	e.line("  br label %%%s", after)
	e.line("%s:", have)

	args := e.temp()
	e.line("  %s = extractvalue { i64, i64 } %s, 1", args, pair)
	argsTag := e.temp()
	e.line("  %s = and i64 %s, 7", argsTag, args)
	isTuple := e.temp()
	e.line("  %s = icmp eq i64 %s, 7", isTuple, argsTag)
	tuplePath := e.label("match_class_tuple")
	badType := e.label("match_class_badargs")
	e.line("  br i1 %s, label %%%s, label %%%s", isTuple, tuplePath, badType)
	e.line("%s:", badType)
	e.matchRaiseMatchArgsType(ctx, class, args)
	e.matchDeadBlock()
	e.line("  br label %%%s", after)
	e.line("%s:", tuplePath)

	argsAddress := e.temp()
	argsPointer := e.temp()
	accepted := e.temp()
	e.line("  %s = and i64 %s, -8", argsAddress, args)
	e.line("  %s = inttoptr i64 %s to ptr", argsPointer, argsAddress)
	e.line("  %s = load i64, ptr %s", accepted, argsPointer)
	enough := e.temp()
	e.line("  %s = icmp sle i64 %d, %s", enough, count, accepted)
	ready := e.label("match_class_arity")
	tooMany := e.label("match_class_toomany")
	e.line("  br i1 %s, label %%%s, label %%%s", enough, ready, tooMany)
	e.line("%s:", tooMany)
	e.matchRaiseArity(ctx, class, accepted, int64(count))
	e.matchDeadBlock()
	e.line("  br label %%%s", after)
	e.line("%s:", ready)

	for index := 0; index < count; index++ {
		target := e.temp()
		attr := e.temp()
		e.line("  %s = getelementptr i64, ptr %s, i64 %d", target, argsPointer, index+1)
		e.line("  %s = load i64, ptr %s", attr, target)
		attrTag := e.temp()
		e.line("  %s = and i64 %s, 7", attrTag, attr)
		isString := e.temp()
		e.line("  %s = icmp eq i64 %s, 4", isString, attrTag)
		attrOK := e.label("match_class_attr")
		badAttr := e.label("match_class_badattr")
		e.line("  br i1 %s, label %%%s, label %%%s", isString, attrOK, badAttr)
		e.line("%s:", badAttr)
		e.matchRaiseMatchArgsElement(ctx, attr)
		e.matchDeadBlock()
		e.line("  br label %%%s", after)
		e.line("%s:", attrOK)

		pair := e.temp()
		e.line("  %s = call { i64, i64 } @scute_match_attr(i64 %s, i64 %s)", pair, subject, attr)
		status := e.temp()
		e.line("  %s = extractvalue { i64, i64 } %s, 0", status, pair)
		value := e.temp()
		e.line("  %s = extractvalue { i64, i64 } %s, 1", value, pair)
		if err := e.matchAttrStatus(ctx, status); err != nil {
			return err
		}
		present := e.temp()
		e.line("  %s = icmp eq i64 %s, 1", present, status)
		next := e.label("match_class_pos")
		e.line("  br i1 %s, label %%%s, label %%%s", present, next, ctx.fail)
		e.line("%s:", next)
		if err := e.matchPatternValue(ctx, pattern.Patterns[index], value); err != nil {
			return err
		}
	}
	e.line("  br label %%%s", after)
	e.line("%s:", after)
	return nil
}
