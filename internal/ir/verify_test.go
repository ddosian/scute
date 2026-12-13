package ir_test

import (
	"math/big"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

func validProgram() *ir.Program {
	module := &ir.Function{
		ID:       1,
		Name:     "<module>",
		Qualname: "<module>",
		Kind:     ir.ModuleUnit,
	}
	entry := &ir.Block{ID: 1, Name: "entry", Function: module}
	module.Blocks = []*ir.Block{entry}
	module.Entry = entry

	constInstr := &ir.Instruction{Op: ir.OpConst, Literal: ir.Literal{Type: ir.IntType, Int: big.NewInt(1)}}
	value := &ir.Value{ID: 1, Type: ir.IntType, Def: constInstr}
	constInstr.Results = []*ir.Value{value}
	ret := &ir.Instruction{Op: ir.OpReturn, Args: []*ir.Value{value}}
	entry.Instructions = []*ir.Instruction{constInstr, ret}

	return &ir.Program{Module: module, Functions: []*ir.Function{module}}
}

func TestVerifyAcceptsValidProgram(t *testing.T) {
	t.Parallel()
	if err := ir.Verify(validProgram()); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

func TestVerifyRejectsMalformedPrograms(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want string
		make func() *ir.Program
	}{
		{
			"missing_terminator",
			"does not end with a terminator",
			func() *ir.Program {
				p := validProgram()
				p.Module.Entry.Instructions = p.Module.Entry.Instructions[:1]
				return p
			},
		},
		{
			"terminator_not_last",
			"terminator is not the last instruction",
			func() *ir.Program {
				p := validProgram()
				entry := p.Module.Entry
				entry.Instructions = append(entry.Instructions, &ir.Instruction{Op: ir.OpNop})
				return p
			},
		},
		{
			"empty_block",
			"empty block",
			func() *ir.Program {
				p := validProgram()
				empty := &ir.Block{ID: 2, Name: "empty", Function: p.Module}
				p.Module.Blocks = append(p.Module.Blocks, empty)
				return p
			},
		},
		{
			"duplicate_block_id",
			"duplicate block id",
			func() *ir.Program {
				p := validProgram()
				dup := &ir.Block{ID: 1, Name: "dup", Function: p.Module}
				dup.Instructions = []*ir.Instruction{{Op: ir.OpReturn}}
				p.Module.Blocks = append(p.Module.Blocks, dup)
				return p
			},
		},
		{
			"use_before_definition",
			"used before definition",
			func() *ir.Program {
				p := validProgram()
				entry := p.Module.Entry
				value := &ir.Value{ID: 2, Type: ir.IntType}
				store := &ir.Instruction{Op: ir.OpStoreGlobal, Name: "x", Args: []*ir.Value{value}}
				later := &ir.Instruction{Op: ir.OpConst, Literal: ir.Literal{Type: ir.IntType, Int: big.NewInt(2)}}
				value.Def = later
				later.Results = []*ir.Value{value}
				entry.Instructions = []*ir.Instruction{store, later, {Op: ir.OpReturn, Args: []*ir.Value{value}}}
				return p
			},
		},
		{
			"non_dominating_operand",
			"does not dominate",
			func() *ir.Program {
				p := validProgram()
				module := p.Module
				entry := module.Entry
				entry.Instructions = nil
				thenBlock := &ir.Block{ID: 2, Name: "then", Function: module}
				elseBlock := &ir.Block{ID: 3, Name: "else", Function: module}
				merge := &ir.Block{ID: 4, Name: "merge", Function: module}
				module.Blocks = append(module.Blocks, thenBlock, elseBlock, merge)

				condInstr := &ir.Instruction{Op: ir.OpConst, Literal: ir.Literal{Type: ir.BoolType, Bool: true}}
				cond := &ir.Value{ID: 1, Type: ir.BoolType, Def: condInstr}
				condInstr.Results = []*ir.Value{cond}
				entry.Instructions = []*ir.Instruction{condInstr, {Op: ir.OpBranch, Args: []*ir.Value{cond}, Blocks: []*ir.Block{thenBlock, elseBlock}}}

				thenInstr := &ir.Instruction{Op: ir.OpConst, Literal: ir.Literal{Type: ir.IntType, Int: big.NewInt(1)}}
				thenValue := &ir.Value{ID: 2, Type: ir.IntType, Def: thenInstr}
				thenInstr.Results = []*ir.Value{thenValue}
				thenBlock.Instructions = []*ir.Instruction{thenInstr, {Op: ir.OpJump, Blocks: []*ir.Block{merge}}}
				elseBlock.Instructions = []*ir.Instruction{{Op: ir.OpJump, Blocks: []*ir.Block{merge}}}
				merge.Instructions = []*ir.Instruction{{Op: ir.OpReturn, Args: []*ir.Value{thenValue}}}
				return p
			},
		},
		{
			"wrong_slot_kind",
			"not cell",
			func() *ir.Program {
				p := validProgram()
				module := p.Module
				slot := &ir.Slot{ID: 1, Name: "x", Kind: ir.LocalSlot, Type: ir.DynType}
				module.Slots = []*ir.Slot{slot}
				orig := p.Module.Entry.Instructions
				instr := &ir.Instruction{Op: ir.OpStoreCell, Slot: slot, Args: []*ir.Value{orig[0].Results[0]}}
				p.Module.Entry.Instructions = []*ir.Instruction{orig[0], instr, orig[1]}
				return p
			},
		},
		{
			"yield_outside_generator",
			"yield outside a generator",
			func() *ir.Program {
				p := validProgram()
				yield := &ir.Instruction{Op: ir.OpYield}
				value := &ir.Value{ID: 2, Type: ir.DynType, Def: yield}
				yield.Results = []*ir.Value{value}
				p.Module.Entry.Instructions = []*ir.Instruction{yield, {Op: ir.OpReturn}}
				return p
			},
		},
		{
			"await_outside_async",
			"await outside an async",
			func() *ir.Program {
				p := validProgram()
				value := p.Module.Entry.Instructions[0].Results[0]
				await := &ir.Instruction{Op: ir.OpAwait, Args: []*ir.Value{value}}
				result := &ir.Value{ID: 2, Type: ir.DynType, Def: await}
				await.Results = []*ir.Value{result}
				p.Module.Entry.Instructions = []*ir.Instruction{p.Module.Entry.Instructions[0], await, {Op: ir.OpReturn}}
				return p
			},
		},
		{
			"bad_closure_cell",
			"refers to a local slot",
			func() *ir.Program {
				p := validProgram()
				module := p.Module
				slot := &ir.Slot{ID: 1, Name: "x", Kind: ir.LocalSlot, Type: ir.DynType}
				module.Slots = []*ir.Slot{slot}
				child := &ir.Function{ID: 2, Name: "child", Kind: ir.FunctionUnit, Parent: module}
				childEntry := &ir.Block{ID: 5, Name: "entry", Function: child}
				childEntry.Instructions = []*ir.Instruction{{Op: ir.OpReturn}}
				child.Blocks = []*ir.Block{childEntry}
				child.Entry = childEntry
				module.Children = append(module.Children, child)
				p.Functions = append(p.Functions, child)

				makeFn := &ir.Instruction{Op: ir.OpMakeFunction, Func: child, Cells: []ir.ClosureCell{{Name: "x", Slot: slot}}}
				value := &ir.Value{ID: 2, Type: ir.DynType, Def: makeFn}
				makeFn.Results = []*ir.Value{value}
				p.Module.Entry.Instructions = []*ir.Instruction{makeFn, {Op: ir.OpReturn}}
				return p
			},
		},
		{
			"bad_exception_handler",
			"handler is not a function block",
			func() *ir.Program {
				p := validProgram()
				p.Module.Regions = []*ir.ExceptionRegion{{ID: 1, Handler: &ir.Block{ID: 99}}}
				return p
			},
		},
		{
			"missing_branch_target",
			"block target",
			func() *ir.Program {
				p := validProgram()
				cond := p.Module.Entry.Instructions[0].Results[0]
				p.Module.Entry.Instructions = []*ir.Instruction{p.Module.Entry.Instructions[0], {Op: ir.OpBranch, Args: []*ir.Value{cond}, Blocks: []*ir.Block{nil, nil}}}
				return p
			},
		},
		{
			"constant_type_mismatch",
			"does not match literal",
			func() *ir.Program {
				p := validProgram()
				p.Module.Entry.Instructions[0].Results[0].Type = ir.StrType
				return p
			},
		},
		{
			"duplicate_value_id",
			"duplicate value id",
			func() *ir.Program {
				p := validProgram()
				entry := p.Module.Entry
				constInstr := &ir.Instruction{Op: ir.OpConst, Literal: ir.Literal{Type: ir.IntType, Int: big.NewInt(2)}}
				value := &ir.Value{ID: 1, Type: ir.IntType, Def: constInstr}
				constInstr.Results = []*ir.Value{value}
				entry.Instructions = []*ir.Instruction{entry.Instructions[0], constInstr, entry.Instructions[1]}
				return p
			},
		},
		{
			"unknown_opcode",
			"unknown opcode",
			func() *ir.Program {
				p := validProgram()
				p.Module.Entry.Instructions = []*ir.Instruction{{Op: ir.Op(255)}, {Op: ir.OpReturn}}
				return p
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ir.Verify(tt.make())
			if err == nil {
				t.Fatalf("Verify accepted malformed IR")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %q does not contain %q", err, tt.want)
			}
		})
	}
}
