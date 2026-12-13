package ir

import "fmt"

func verifyPattern(fn *Function, slots map[*Slot]bool, values map[*Value]*Instruction, pattern *Pattern) error {
	if pattern == nil {
		return fail(fn, nil, nil, "nil pattern")
	}
	switch pattern.Kind {
	case PatternValue:
		if pattern.Value == nil {
			return fail(fn, nil, nil, "value pattern has no value")
		}
		if _, ok := values[pattern.Value]; !ok {
			return fail(fn, nil, nil, "value pattern operand is not defined")
		}
	case PatternSingleton:
		if pattern.Type != NoneType && pattern.Type != BoolType {
			return fail(fn, nil, nil, "singleton pattern has the wrong type")
		}
	case PatternSequence, PatternOr:
		for _, sub := range pattern.Patterns {
			if err := verifyPattern(fn, slots, values, sub); err != nil {
				return err
			}
		}
	case PatternMapping:
		if len(pattern.Keys) != len(pattern.Patterns) {
			return fail(fn, nil, nil, "mapping pattern keys and patterns differ in length")
		}
		for _, key := range pattern.Keys {
			if key == nil {
				return fail(fn, nil, nil, "nil mapping pattern key")
			}
			if _, ok := values[key]; !ok {
				return fail(fn, nil, nil, "mapping pattern key is not defined")
			}
		}
		for _, sub := range pattern.Patterns {
			if err := verifyPattern(fn, slots, values, sub); err != nil {
				return err
			}
		}
		if err := verifyCapture(fn, slots, pattern.Rest); err != nil {
			return err
		}
	case PatternClass:
		if pattern.Class == nil {
			return fail(fn, nil, nil, "class pattern has no class value")
		}
		if _, ok := values[pattern.Class]; !ok {
			return fail(fn, nil, nil, "class pattern operand is not defined")
		}
		for _, sub := range pattern.Patterns {
			if err := verifyPattern(fn, slots, values, sub); err != nil {
				return err
			}
		}
		if len(pattern.KwdAttrs) != len(pattern.KwdPatterns) {
			return fail(fn, nil, nil, "class pattern keyword lists differ in length")
		}
		for _, sub := range pattern.KwdPatterns {
			if err := verifyPattern(fn, slots, values, sub); err != nil {
				return err
			}
		}
	case PatternStar:
		if err := verifyCapture(fn, slots, pattern.Capture); err != nil {
			return err
		}
	case PatternAs:
		for _, sub := range pattern.Patterns {
			if err := verifyPattern(fn, slots, values, sub); err != nil {
				return err
			}
		}
		if err := verifyCapture(fn, slots, pattern.Capture); err != nil {
			return err
		}
	default:
		return fail(fn, nil, nil, "unknown pattern kind")
	}
	return nil
}

func verifyCapture(fn *Function, slots map[*Slot]bool, capture *Capture) error {
	if capture == nil || capture.Name == "" {
		return nil
	}
	switch capture.Store {
	case StoreLocal, StoreCell, StoreFree:
		if capture.Slot == nil || !slots[capture.Slot] {
			return fail(fn, nil, nil, "%s", fmt.Sprintf("capture %q does not refer to a declared slot", capture.Name))
		}
	case StoreGlobal, StoreName:
		if capture.Slot != nil {
			return fail(fn, nil, nil, "%s", fmt.Sprintf("capture %q should not have a slot", capture.Name))
		}
	default:
		return fail(fn, nil, nil, "%s", fmt.Sprintf("capture %q has an invalid store kind", capture.Name))
	}
	return nil
}

func validLiteral(lit Literal) bool {
	if lit.Raw != "" {
		return true
	}
	switch lit.Type {
	case NoneType, BoolType, FloatType, ComplexType, StrType, BytesType, EllipsisType:
		return true
	case IntType:
		return lit.Int != nil
	case UnboundType:
		return true
	default:
		return false
	}
}
