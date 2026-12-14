package ir_test

import (
	"bytes"
	"math/big"
	"runtime/debug"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

// Reproducible command:
//
//	go test ./internal/ir -run='^$' -fuzz='^FuzzVerify$' -fuzztime=10s

const verifyFuzzMaxInputBytes = 2048

// fuzzBaseProgram builds a small valid IR program used as the mutation seed.
func fuzzBaseProgram() *ir.Program {
	v1 := &ir.Value{ID: 1, Type: ir.IntType}
	v2 := &ir.Value{ID: 2, Type: ir.IntType}
	slot := &ir.Slot{ID: 1, Name: "x", Kind: ir.LocalSlot, Type: ir.IntType}

	constInstr := &ir.Instruction{Op: ir.OpConst, Results: []*ir.Value{v1}, Literal: ir.Literal{Type: ir.IntType, Raw: "1"}}
	storeInstr := &ir.Instruction{Op: ir.OpStoreLocal, Args: []*ir.Value{v1}, Slot: slot}
	loadInstr := &ir.Instruction{Op: ir.OpLoadLocal, Results: []*ir.Value{v2}, Slot: slot}
	jumpInstr := &ir.Instruction{Op: ir.OpJump}
	retInstr := &ir.Instruction{Op: ir.OpReturn, Args: []*ir.Value{v2}}
	v1.Def = constInstr
	v2.Def = loadInstr

	exit := &ir.Block{ID: 2, Name: "exit", Instructions: []*ir.Instruction{retInstr}}
	entry := &ir.Block{ID: 1, Name: "entry", Instructions: []*ir.Instruction{constInstr, storeInstr, loadInstr, jumpInstr}}
	jumpInstr.Blocks = []*ir.Block{exit}

	fn := &ir.Function{
		ID:       1,
		Name:     "<module>",
		Qualname: "<module>",
		Kind:     ir.ModuleUnit,
		Slots:    []*ir.Slot{slot},
		Blocks:   []*ir.Block{entry, exit},
		Entry:    entry,
	}
	entry.Function = fn
	exit.Function = fn
	v3 := &ir.Value{ID: 3, Type: ir.BoolType}
	_ = v3
	return &ir.Program{
		Module:    fn,
		Modules:   []ir.ModuleInfo{{Name: "__main__", Function: fn, Exports: []string{"x"}}},
		Functions: []*ir.Function{fn},
	}
}

type fuzzRNG struct{ state uint64 }

func newFuzzRNG(data []byte) *fuzzRNG {
	state := uint64(1469598103934665603)
	for _, b := range data {
		state ^= uint64(b)
		state *= 1099511628211
	}
	if state == 0 {
		state = 1
	}
	return &fuzzRNG{state: state}
}

func (r *fuzzRNG) next() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *fuzzRNG) intn(n int) int {
	if n <= 0 {
		return 0
	}
	return int(r.next() % uint64(n))
}

func (r *fuzzRNG) pick(n int) int { return r.intn(n) }

// mutateProgram applies up to 32 deterministic byte-driven mutations to a
// fresh valid program. Mutations target every field the verifier and dumper
// read, including nil pointers, duplicate IDs, bad operator codes, malformed
// patterns and broken control flow.
func mutateProgram(p *ir.Program, data []byte) *ir.Program {
	rng := newFuzzRNG(data)
	count := 1 + len(data)%32
	for step := 0; step < count; step++ {
		switch rng.pick(24) {
		case 0:
			p.Module = nil
		case 1:
			if len(p.Modules) > 0 && rng.pick(2) == 0 {
				info := &p.Modules[rng.pick(len(p.Modules))]
				switch rng.pick(4) {
				case 0:
					info.Name = ""
				case 1:
					info.Function = nil
				case 2:
					info.Exports = []string{"b", "a"}
				case 3:
					info.IsPackage = true
				}
			} else if rng.pick(2) == 0 {
				p.Modules = append(p.Modules, ir.ModuleInfo{})
			} else {
				p.Modules = nil
			}
		case 2:
			if rng.pick(2) == 0 {
				p.Functions = append(p.Functions, nil)
			} else if len(p.Functions) > 0 {
				idx := rng.pick(len(p.Functions))
				p.Functions[idx] = nil
			}
		case 3:
			if len(p.Functions) == 0 {
				continue
			}
			fn := p.Functions[rng.pick(len(p.Functions))]
			if fn == nil {
				continue
			}
			switch rng.pick(6) {
			case 0:
				fn.Entry = nil
			case 1:
				fn.Blocks = append(fn.Blocks, nil)
			case 2:
				fn.Slots = append(fn.Slots, nil)
			case 3:
				fn.Regions = append(fn.Regions, nil)
			case 4:
				fn.Parent = nil
			case 5:
				fn.Kind = ir.FunctionKind(rng.intn(8))
			}
		case 4:
			if len(p.Functions) == 0 {
				continue
			}
			fn := p.Functions[rng.pick(len(p.Functions))]
			if fn == nil {
				continue
			}
			fn.IsAsync = rng.pick(2) == 0
			fn.IsGenerator = rng.pick(2) == 0
			fn.IsCoroutine = rng.pick(2) == 0
			fn.IsAsyncGenerator = rng.pick(2) == 0
		case 5:
			fn, block := pickBlock(rng, p)
			if block == nil {
				continue
			}
			switch rng.pick(6) {
			case 0:
				block.Function = nil
			case 1:
				block.Instructions = nil
			case 2:
				block.Instructions = append(block.Instructions, nil)
			case 3:
				block.ID = fn.Blocks[0].ID
			case 4:
				fn.Blocks = append(fn.Blocks, block)
			case 5:
				block.ExceptionRegions = append(block.ExceptionRegions, nil)
			}
		case 6:
			_, instr := pickInstruction(rng, p)
			if instr == nil {
				continue
			}
			instr.Op = ir.Op(rng.intn(256))
		case 7:
			_, instr := pickInstruction(rng, p)
			if instr == nil {
				continue
			}
			switch rng.pick(4) {
			case 0:
				instr.Args = append(instr.Args, nil)
			case 1:
				if len(instr.Args) > 0 {
					instr.Args[rng.pick(len(instr.Args))] = nil
				}
			case 2:
				instr.Args = append(instr.Args, &ir.Value{ID: rng.pick(5), Type: ir.Type(rng.intn(16))})
			case 3:
				instr.Args = instr.Args[:rng.pick(len(instr.Args)+1)]
			}
		case 8:
			_, instr := pickInstruction(rng, p)
			if instr == nil {
				continue
			}
			switch rng.pick(4) {
			case 0:
				instr.Results = append(instr.Results, nil)
			case 1:
				if len(instr.Results) > 0 {
					instr.Results[rng.pick(len(instr.Results))] = nil
				}
			case 2:
				instr.Results = append(instr.Results, &ir.Value{ID: rng.pick(5), Type: ir.Type(rng.intn(16))})
			case 3:
				instr.Results = nil
			}
		case 9:
			fn, instr := pickInstruction(rng, p)
			if instr == nil || fn == nil || len(fn.Slots) == 0 {
				continue
			}
			if rng.pick(2) == 0 {
				instr.Slot = nil
			} else {
				slot := fn.Slots[rng.pick(len(fn.Slots))]
				instr.Slot = slot
				if slot != nil {
					slot.Kind = ir.SlotKind(rng.intn(4))
				}
			}
		case 10:
			fn, instr := pickInstruction(rng, p)
			if instr == nil || fn == nil || len(fn.Blocks) == 0 {
				continue
			}
			switch rng.pick(4) {
			case 0:
				instr.Blocks = append(instr.Blocks, nil)
			case 1:
				instr.Blocks = nil
			case 2:
				instr.Blocks = append(instr.Blocks, fn.Blocks[rng.pick(len(fn.Blocks))])
			case 3:
				instr.Blocks = append(instr.Blocks, &ir.Block{ID: rng.pick(4)})
			}
		case 11:
			if len(p.Functions) == 0 {
				continue
			}
			fn, instr := pickInstruction(rng, p)
			if instr == nil {
				continue
			}
			switch rng.pick(3) {
			case 0:
				instr.Func = nil
			case 1:
				instr.Func = p.Module
			case 2:
				instr.Func = fn
			}
		case 12:
			_, instr := pickInstruction(rng, p)
			if instr == nil {
				continue
			}
			switch rng.pick(5) {
			case 0:
				instr.Literal = ir.Literal{Type: ir.Type(rng.intn(16)), Raw: "garbage"}
			case 1:
				instr.Literal = ir.Literal{Type: ir.IntType, Int: big.NewInt(int64(rng.intn(100) - 50))}
			case 2:
				instr.Literal = ir.Literal{Type: ir.IntType}
			case 3:
				instr.Literal = ir.Literal{Type: ir.StrType, Str: "s"}
			case 4:
				instr.Literal = ir.Literal{Type: ir.BoolType, Bool: rng.pick(2) == 0}
			}
		case 13:
			_, instr := pickInstruction(rng, p)
			if instr == nil {
				continue
			}
			instr.Int = rng.intn(32) - 8
			instr.Async = rng.pick(2) == 0
			instr.NoChain = rng.pick(2) == 0
			if rng.pick(2) == 0 {
				instr.Ints = []int{rng.intn(4), rng.intn(4), rng.intn(4)}
			} else {
				instr.Ints = nil
			}
		case 14:
			_, instr := pickInstruction(rng, p)
			if instr == nil {
				continue
			}
			instr.Name = []string{"", "x", "weird\nname"}[rng.pick(3)]
			if rng.pick(2) == 0 {
				instr.Imports = []ir.ImportSpec{{Module: "m", Name: "n", Level: rng.intn(3)}}
			} else {
				instr.Imports = nil
			}
		case 15:
			_, instr := pickInstruction(rng, p)
			if instr == nil {
				continue
			}
			switch rng.pick(3) {
			case 0:
				instr.Call = append(instr.Call, ir.CallArg{})
			case 1:
				instr.Items = append(instr.Items, ir.Item{})
			case 2:
				instr.Map = append(instr.Map, ir.MapItem{})
			}
		case 16:
			fn, instr := pickInstruction(rng, p)
			if instr == nil {
				continue
			}
			if fn != nil && len(fn.Slots) > 0 {
				instr.Cells = append(instr.Cells, ir.ClosureCell{Name: "c", Slot: fn.Slots[rng.pick(len(fn.Slots))]})
			} else {
				instr.Cells = append(instr.Cells, ir.ClosureCell{Name: "c"})
			}
		case 17:
			_, instr := pickInstruction(rng, p)
			if instr == nil {
				continue
			}
			if rng.pick(2) == 0 {
				instr.Pattern = nil
			} else {
				instr.Pattern = &ir.Pattern{Kind: ir.PatternKind(rng.intn(10))}
			}
		case 18:
			_, block := pickBlock(rng, p)
			if block == nil || len(block.Instructions) == 0 {
				continue
			}
			last := block.Instructions[len(block.Instructions)-1]
			if rng.pick(2) == 0 {
				block.Instructions = append(block.Instructions, &ir.Instruction{Op: ir.OpNop})
			} else {
				block.Instructions[len(block.Instructions)-1] = &ir.Instruction{Op: ir.OpNop}
				_ = last
			}
		case 19:
			if len(p.Functions) == 0 {
				continue
			}
			fn := p.Functions[rng.pick(len(p.Functions))]
			if fn == nil || len(fn.Blocks) == 0 {
				continue
			}
			handler := fn.Blocks[rng.pick(len(fn.Blocks))]
			fn.Regions = append(fn.Regions, &ir.ExceptionRegion{ID: rng.pick(4), Handler: handler})
			if rng.pick(2) == 0 {
				fn.Regions[len(fn.Regions)-1].Handler = nil
			}
		case 20:
			fn, block := pickBlock(rng, p)
			if block == nil {
				continue
			}
			if rng.pick(2) == 0 {
				block.Function = nil
			} else {
				block.Function = fn
				block.ID = 1
			}
		case 21:
			fn, instr := pickInstruction(rng, p)
			if instr == nil || fn == nil || len(fn.Slots) == 0 {
				continue
			}
			if rng.pick(2) == 0 {
				instr.Slot = &ir.Slot{ID: 1, Name: "fake", Kind: ir.LocalSlot, Type: ir.DynType}
			} else {
				fn.Slots[0].ID = 0
				fn.Slots[0].Param = ir.ParamKind(rng.intn(8))
				fn.Params = append(fn.Params, nil)
			}
		case 22:
			if len(p.Functions) == 0 {
				continue
			}
			fn := p.Functions[rng.pick(len(p.Functions))]
			if fn == nil {
				continue
			}
			child := &ir.Function{ID: rng.pick(4), Kind: ir.FunctionKind(rng.intn(7))}
			if rng.pick(2) == 0 {
				child.Parent = fn
			}
			p.Functions = append(p.Functions, child)
		case 23:
			_, instr := pickInstruction(rng, p)
			if instr == nil {
				continue
			}
			if rng.pick(2) == 0 {
				instr.Defaults = append(instr.Defaults, nil)
			} else {
				instr.KwDefaults = append(instr.KwDefaults, nil)
				instr.Annotations = append(instr.Annotations, nil)
			}
		}
	}
	return p
}

func pickBlock(rng *fuzzRNG, p *ir.Program) (*ir.Function, *ir.Block) {
	if len(p.Functions) == 0 {
		return nil, nil
	}
	fn := p.Functions[rng.pick(len(p.Functions))]
	if fn == nil || len(fn.Blocks) == 0 {
		return fn, nil
	}
	return fn, fn.Blocks[rng.pick(len(fn.Blocks))]
}

func pickInstruction(rng *fuzzRNG, p *ir.Program) (*ir.Function, *ir.Instruction) {
	fn, block := pickBlock(rng, p)
	if block == nil || len(block.Instructions) == 0 {
		return fn, nil
	}
	return fn, block.Instructions[rng.pick(len(block.Instructions))]
}

func verifyWithoutPanic(prog *ir.Program) (err error, panicValue any, stack []byte) {
	defer func() {
		if recovered := recover(); recovered != nil {
			panicValue = recovered
			stack = debug.Stack()
		}
	}()
	return ir.Verify(prog), nil, nil
}

func sprintWithoutPanic(prog *ir.Program) (text string, panicValue any, stack []byte) {
	defer func() {
		if recovered := recover(); recovered != nil {
			panicValue = recovered
			stack = debug.Stack()
		}
	}()
	return ir.Sprint(prog), nil, nil
}

func checkVerifyMutation(tb testing.TB, data []byte) {
	tb.Helper()
	prog := mutateProgram(fuzzBaseProgram(), data)
	err, panicValue, stack := verifyWithoutPanic(prog)
	if panicValue != nil {
		tb.Fatalf("ir.Verify panicked on mutated program: %v\ninput=%x\n%s", panicValue, data, stack)
	}
	if err == nil {
		first, panicValue, stack := sprintWithoutPanic(prog)
		if panicValue != nil {
			tb.Fatalf("ir.Sprint panicked on verified program: %v\ninput=%x\n%s", panicValue, data, stack)
		}
		second, panicValue, stack := sprintWithoutPanic(prog)
		if panicValue != nil {
			tb.Fatalf("second ir.Sprint panicked on verified program: %v\ninput=%x\n%s", panicValue, data, stack)
		}
		if first != second {
			tb.Fatalf("ir.Sprint is not deterministic\ninput=%x\n--- first ---\n%s\n--- second ---\n%s", data, first, second)
		}
		if err2, panicValue, stack := verifyWithoutPanic(prog); panicValue != nil || err2 != nil {
			tb.Fatalf("verified program changed on re-verification: err=%v panic=%v\ninput=%x\n%s", err2, panicValue, data, stack)
		}
	}
}

func verifyFuzzSeeds() [][]byte {
	return [][]byte{
		nil, {}, {0}, {1}, {2}, {3}, {4}, {5}, {7}, {0xff},
		bytes.Repeat([]byte{0xff}, 16),
		[]byte("verify"),
		{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
		{31, 30, 29, 28, 27, 26, 25, 24, 23, 22, 21, 20, 19, 18, 17, 16},
	}
}

func FuzzVerify(f *testing.F) {
	for _, seed := range verifyFuzzSeeds() {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > verifyFuzzMaxInputBytes {
			return
		}
		checkVerifyMutation(t, data)
	})
}

func TestFuzzBaseProgramIsValid(t *testing.T) {
	t.Parallel()
	if err := ir.Verify(fuzzBaseProgram()); err != nil {
		t.Fatalf("base fuzz program does not verify: %v", err)
	}
}

// TestVerifyRejectsNilOperand is the regression test for operands that are nil
// rather than merely undefined: the verifier must report an invariant error
// instead of dereferencing the operand.
func TestVerifyRejectsNilOperand(t *testing.T) {
	t.Parallel()
	prog := fuzzBaseProgram()
	store := prog.Module.Entry.Instructions[1]
	store.Args[0] = nil
	err := ir.Verify(prog)
	if err == nil {
		t.Fatal("Verify accepted a nil operand")
	}
	if !bytes.Contains([]byte(err.Error()), []byte("value operand is nil")) {
		t.Fatalf("Verify error = %v, want a nil-operand invariant error", err)
	}
}

func TestVerifyMutationsSmoke(t *testing.T) {
	t.Parallel()
	inputs := verifyFuzzSeeds()
	for i := 0; i < 96; i++ {
		buf := make([]byte, 16+i%17)
		state := uint32(i*2654435761 + 1)
		for j := range buf {
			state = state*1664525 + 1013904223
			buf[j] = byte(state >> 24)
		}
		inputs = append(inputs, buf)
	}
	for _, data := range inputs {
		checkVerifyMutation(t, data)
	}
}
