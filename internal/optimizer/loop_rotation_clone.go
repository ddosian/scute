package optimizer

import "github.com/ddosian/scute/internal/ir"

func cloneLoopInstruction(instr *ir.Instruction, remap map[*ir.Value]*ir.Value) *ir.Instruction {
	copyInstr := &ir.Instruction{
		Op:      instr.Op,
		Span:    instr.Span,
		Slot:    instr.Slot,
		Name:    instr.Name,
		Names:   append([]string(nil), instr.Names...),
		Int:     instr.Int,
		Ints:    append([]int(nil), instr.Ints...),
		Literal: instr.Literal,
		Slots:   append([]*ir.Slot(nil), instr.Slots...),
		Imports: append([]ir.ImportSpec(nil), instr.Imports...),
		Func:    instr.Func,
		Cells:   append([]ir.ClosureCell(nil), instr.Cells...),
		NoChain: instr.NoChain,
		Async:   instr.Async,
		Pattern: cloneLoopPattern(instr.Pattern, remap),
	}
	copyInstr.Args = remapValues(instr.Args, remap)
	copyInstr.Defaults = remapValues(instr.Defaults, remap)
	copyInstr.KwDefaults = remapValues(instr.KwDefaults, remap)
	copyInstr.Annotations = remapValues(instr.Annotations, remap)
	if instr.Call != nil {
		copyInstr.Call = make([]ir.CallArg, len(instr.Call))
		for i, arg := range instr.Call {
			arg.Value = remapValue(arg.Value, remap)
			copyInstr.Call[i] = arg
		}
	}
	if instr.Items != nil {
		copyInstr.Items = make([]ir.Item, len(instr.Items))
		for i, item := range instr.Items {
			item.Value = remapValue(item.Value, remap)
			copyInstr.Items[i] = item
		}
	}
	if instr.Map != nil {
		copyInstr.Map = make([]ir.MapItem, len(instr.Map))
		for i, entry := range instr.Map {
			entry.Key = remapValue(entry.Key, remap)
			entry.Value = remapValue(entry.Value, remap)
			copyInstr.Map[i] = entry
		}
	}
	if instr.Results != nil {
		copyInstr.Results = make([]*ir.Value, len(instr.Results))
	}
	return copyInstr
}

func remapValues(values []*ir.Value, remap map[*ir.Value]*ir.Value) []*ir.Value {
	if values == nil {
		return nil
	}
	out := make([]*ir.Value, len(values))
	for i, value := range values {
		out[i] = remapValue(value, remap)
	}
	return out
}

func remapValue(value *ir.Value, remap map[*ir.Value]*ir.Value) *ir.Value {
	if value == nil {
		return nil
	}
	if next, ok := remap[value]; ok {
		return next
	}
	return value
}

func cloneLoopPattern(p *ir.Pattern, remap map[*ir.Value]*ir.Value) *ir.Pattern {
	if p == nil {
		return nil
	}
	cp := *p
	cp.Value = remapValue(p.Value, remap)
	cp.Class = remapValue(p.Class, remap)
	cp.Keys = remapValues(p.Keys, remap)
	cp.KwdAttrs = append([]string(nil), p.KwdAttrs...)
	if p.Patterns != nil {
		cp.Patterns = make([]*ir.Pattern, len(p.Patterns))
		for i, sub := range p.Patterns {
			cp.Patterns[i] = cloneLoopPattern(sub, remap)
		}
	}
	if p.KwdPatterns != nil {
		cp.KwdPatterns = make([]*ir.Pattern, len(p.KwdPatterns))
		for i, sub := range p.KwdPatterns {
			cp.KwdPatterns[i] = cloneLoopPattern(sub, remap)
		}
	}
	if p.Capture != nil {
		capture := *p.Capture
		cp.Capture = &capture
	}
	if p.Rest != nil {
		rest := *p.Rest
		cp.Rest = &rest
	}
	return &cp
}

func replaceValueUsesInBlock(block *ir.Block, replacements map[*ir.Value]*ir.Value) {
	if len(replacements) == 0 {
		return
	}
	rewrite := func(value *ir.Value) *ir.Value {
		if value == nil {
			return nil
		}
		if next, ok := replacements[value]; ok {
			return next
		}
		return value
	}
	var rewritePattern func(*ir.Pattern)
	rewritePattern = func(p *ir.Pattern) {
		if p == nil {
			return
		}
		p.Value = rewrite(p.Value)
		p.Class = rewrite(p.Class)
		for i := range p.Keys {
			p.Keys[i] = rewrite(p.Keys[i])
		}
		for _, sub := range p.Patterns {
			rewritePattern(sub)
		}
		for _, sub := range p.KwdPatterns {
			rewritePattern(sub)
		}
	}
	for _, instr := range block.Instructions {
		for i, value := range instr.Args {
			instr.Args[i] = rewrite(value)
		}
		for i, value := range instr.Defaults {
			instr.Defaults[i] = rewrite(value)
		}
		for i, value := range instr.KwDefaults {
			instr.KwDefaults[i] = rewrite(value)
		}
		for i, value := range instr.Annotations {
			instr.Annotations[i] = rewrite(value)
		}
		for i := range instr.Call {
			instr.Call[i].Value = rewrite(instr.Call[i].Value)
		}
		for i := range instr.Items {
			instr.Items[i].Value = rewrite(instr.Items[i].Value)
		}
		for i := range instr.Map {
			instr.Map[i].Key = rewrite(instr.Map[i].Key)
			instr.Map[i].Value = rewrite(instr.Map[i].Value)
		}
		rewritePattern(instr.Pattern)
	}
}

// loopGraph is a small CFG snapshot over normal and exception-handler edges.
