package optimizer_test

import (
	"math"
	"math/big"

	"github.com/ddosian/scute/internal/ir"
)

// This file contains a deterministic, programmatic IR generator used by the
// optimizer fuzz targets and the bounded generated-program tests.
//
// Input bytes are consumed as a choice tape: the first byte selects the
// program shape, following bytes select slots, literals and instructions, and
// once the tape is exhausted a deterministic PRNG seeded from the input bytes
// supplies further choices. At most maxGeneratorInputBytes are consumed, and
// every stage has a fixed structural bound (functions, slots, blocks and
// instructions per block), so arbitrary or huge inputs always terminate with a
// small, verifier-accepted program. No Go map iteration order is consulted
// anywhere in generation, so the same bytes always produce the same IR.

const (
	// maxGeneratorInputBytes bounds how much of an input drives generation.
	// Bytes beyond this prefix are ignored, which keeps pathological inputs
	// from causing more than bounded work while preserving determinism.
	maxGeneratorInputBytes = 64 << 10

	// maxGeneratedOpsPerBlock bounds straight-line work inside one block.
	maxGeneratedOpsPerBlock = 10
)

// genByteSource is a deterministic byte tape with a PRNG fallback.
type genByteSource struct {
	data  []byte
	pos   int
	state uint64
}

func newGenByteSource(data []byte) *genByteSource {
	const offset64 = 14695981039346656037
	const prime64 = 1099511628211
	state := uint64(offset64)
	limit := len(data)
	if limit > maxGeneratorInputBytes {
		limit = maxGeneratorInputBytes
	}
	for i := 0; i < limit; i++ {
		state ^= uint64(data[i])
		state *= prime64
	}
	// A non-zero state keeps the xorshift fallback alive for any input.
	if state == 0 {
		state = 0x9e3779b97f4a7c15
	}
	return &genByteSource{data: data, state: state}
}

func (s *genByteSource) next() byte {
	if s.pos < len(s.data) && s.pos < maxGeneratorInputBytes {
		b := s.data[s.pos]
		s.pos++
		return b
	}
	// xorshift64* fallback; deterministic from the input hash and stable
	// across architectures.
	x := s.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	s.state = x
	return byte((x * 2685821657736338717) >> 56)
}

func (s *genByteSource) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(s.next()) % n
}

// valuePool tracks SSA values usable inside the current block: values defined
// in the function entry dominate every reachable block, while values defined
// in another block are deliberately not made available unless that block is
// the entry. This keeps dominance valid by construction.
type valuePool struct {
	fn     *ir.Function
	block  *ir.Block
	shared []*ir.Value
	local  []*ir.Value
}

func newValuePool(fn *ir.Function, block *ir.Block, shared []*ir.Value) *valuePool {
	return &valuePool{fn: fn, block: block, shared: shared}
}

func (p *valuePool) add(value *ir.Value) {
	if p.block == p.fn.Entry {
		p.shared = append(p.shared, value)
		return
	}
	p.local = append(p.local, value)
}

func (p *valuePool) values() []*ir.Value {
	if p.block == p.fn.Entry {
		return p.shared
	}
	out := make([]*ir.Value, 0, len(p.shared)+len(p.local))
	out = append(out, p.shared...)
	out = append(out, p.local...)
	return out
}

// irGenerator builds one verified-by-construction IR program from a byte tape.
type irGenerator struct {
	src       *genByteSource
	program   *ir.Program
	nextFunc  int
	nextBlock int
	nextSlot  int
	nextValue int
	nextReg   int
}

func newIRGenerator(data []byte) *irGenerator {
	g := &irGenerator{
		src:       newGenByteSource(data),
		nextFunc:  1,
		nextBlock: 1,
		nextSlot:  1,
		nextValue: 1,
		nextReg:   1,
	}
	module := &ir.Function{
		ID:       1,
		Name:     "<module>",
		Qualname: "<module>",
		Kind:     ir.ModuleUnit,
	}
	g.nextFunc = 2
	g.program = &ir.Program{Module: module, Functions: []*ir.Function{module}}
	return g
}

func (g *irGenerator) newFunction(kind ir.FunctionKind, name, qualname string, parent *ir.Function) *ir.Function {
	fn := &ir.Function{
		ID:       g.nextFunc,
		Name:     name,
		Qualname: qualname,
		Kind:     kind,
		Parent:   parent,
	}
	g.nextFunc++
	if parent != nil {
		parent.Children = append(parent.Children, fn)
	}
	g.program.Functions = append(g.program.Functions, fn)
	return fn
}

func (g *irGenerator) newBlock(fn *ir.Function, name string) *ir.Block {
	block := &ir.Block{ID: g.nextBlock, Name: name, Function: fn}
	g.nextBlock++
	fn.Blocks = append(fn.Blocks, block)
	if fn.Entry == nil {
		fn.Entry = block
	}
	return block
}

func (g *irGenerator) newSlot(fn *ir.Function, name string, kind ir.SlotKind, typ ir.Type) *ir.Slot {
	slot := &ir.Slot{ID: g.nextSlot, Name: name, Kind: kind, Type: typ}
	g.nextSlot++
	fn.Slots = append(fn.Slots, slot)
	return slot
}

func (g *irGenerator) emit(pool *valuePool, op ir.Op) *ir.Instruction {
	instr := &ir.Instruction{Op: op}
	pool.block.Instructions = append(pool.block.Instructions, instr)
	return instr
}

func (g *irGenerator) define(pool *valuePool, instr *ir.Instruction, typ ir.Type) *ir.Value {
	value := &ir.Value{ID: g.nextValue, Type: typ, Def: instr}
	g.nextValue++
	instr.Results = append(instr.Results, value)
	pool.add(value)
	return value
}

func (g *irGenerator) emitLiteral(pool *valuePool, lit ir.Literal) *ir.Value {
	instr := g.emit(pool, ir.OpConst)
	instr.Literal = lit
	return g.define(pool, instr, lit.Type)
}

var (
	rawIntLiterals    = []string{"0x10", "1_000", "42", "-7"}
	rawFloatLiterals  = []string{"1.5", "1e3", "-0.0", "2_5.0"}
	rawStringLiterals = []string{`'a\n'`, `"hi"`, `'caf\u00e9'`, `''`}
	stringValues      = []string{"", "a", "hello", "line1\nline2", "café", "x\ty"}
	floatValues       = []float64{
		0.0, math.Copysign(0, -1), 1.5, -2.25, 0.5, 1e300,
		math.Inf(1), math.Inf(-1), math.NaN(),
	}
)

func (g *irGenerator) randomLiteral() ir.Literal {
	switch g.src.intn(14) {
	case 0, 1, 2:
		return ir.Literal{Type: ir.IntType, Int: big.NewInt(int64(g.src.intn(41) - 20))}
	case 3:
		bits := uint(65 + g.src.intn(96))
		n := new(big.Int).Lsh(big.NewInt(1), bits)
		n.Add(n, big.NewInt(int64(g.src.intn(1000))))
		if g.src.next()&1 == 0 {
			n.Neg(n)
		}
		return ir.Literal{Type: ir.IntType, Int: n}
	case 4:
		return ir.Literal{Type: ir.IntType, Raw: rawIntLiterals[g.src.intn(len(rawIntLiterals))]}
	case 5:
		return ir.Literal{Type: ir.FloatType, Float: floatValues[g.src.intn(len(floatValues))]}
	case 6:
		return ir.Literal{Type: ir.FloatType, Raw: rawFloatLiterals[g.src.intn(len(rawFloatLiterals))]}
	case 7, 8:
		return ir.Literal{Type: ir.StrType, Str: stringValues[g.src.intn(len(stringValues))]}
	case 9:
		return ir.Literal{Type: ir.StrType, Raw: rawStringLiterals[g.src.intn(len(rawStringLiterals))]}
	case 10:
		return ir.Literal{Type: ir.BoolType, Bool: g.src.next()&1 == 1}
	case 11:
		return ir.Literal{Type: ir.NoneType}
	case 12:
		return ir.Literal{Type: ir.EllipsisType}
	default:
		if g.src.next()&1 == 0 {
			values := [][]byte{{}, []byte("ab"), {0, 1, 255}}
			return ir.Literal{Type: ir.BytesType, Bytes: values[g.src.intn(len(values))]}
		}
		return ir.Literal{Type: ir.BytesType, Raw: "b'xy'"}
	}
}

func (g *irGenerator) literalOfType(typ ir.Type) ir.Literal {
	switch typ {
	case ir.IntType:
		return ir.Literal{Type: ir.IntType, Int: big.NewInt(int64(g.src.intn(21) - 10))}
	case ir.FloatType:
		return ir.Literal{Type: ir.FloatType, Float: floatValues[g.src.intn(5)]}
	case ir.StrType:
		return ir.Literal{Type: ir.StrType, Str: stringValues[g.src.intn(len(stringValues))]}
	case ir.BoolType:
		return ir.Literal{Type: ir.BoolType, Bool: g.src.next()&1 == 1}
	case ir.NoneType:
		return ir.Literal{Type: ir.NoneType}
	case ir.EllipsisType:
		return ir.Literal{Type: ir.EllipsisType}
	case ir.BytesType:
		return ir.Literal{Type: ir.BytesType, Bytes: []byte("ab")}
	default:
		return g.randomLiteral()
	}
}

func (g *irGenerator) emitConst(pool *valuePool) *ir.Value {
	return g.emitLiteral(pool, g.randomLiteral())
}

func (g *irGenerator) pick(pool *valuePool) *ir.Value {
	values := pool.values()
	if len(values) == 0 {
		return g.emitConst(pool)
	}
	return values[g.src.intn(len(values))]
}

func (g *irGenerator) pickAssignable(pool *valuePool, slot *ir.Slot) *ir.Value {
	var candidates []*ir.Value
	for _, value := range pool.values() {
		if value.Type.AssignableTo(slot.Type) {
			candidates = append(candidates, value)
		}
	}
	if len(candidates) == 0 {
		return g.emitLiteral(pool, g.literalOfType(slot.Type))
	}
	return candidates[g.src.intn(len(candidates))]
}

func (g *irGenerator) pickSlot(fn *ir.Function, kind ir.SlotKind) *ir.Slot {
	var matches []*ir.Slot
	for _, slot := range fn.Slots {
		if slot.Kind == kind {
			matches = append(matches, slot)
		}
	}
	if len(matches) == 0 {
		return nil
	}
	return matches[g.src.intn(len(matches))]
}

// setupSlots gives every function ordinary locals plus a cell slot; nested
// functions also carry a free slot. The first local is always Dyn so ordinary
// load/store operations are available, while extra slots exercise typed
// narrowing in constant propagation.
func (g *irGenerator) setupSlots(fn *ir.Function) {
	g.newSlot(fn, "x", ir.LocalSlot, ir.DynType)
	extra := g.src.intn(3)
	types := []ir.Type{ir.DynType, ir.IntType, ir.StrType, ir.FloatType, ir.BoolType}
	names := []string{"y", "z"}
	for i := 0; i < extra; i++ {
		g.newSlot(fn, names[i], ir.LocalSlot, types[g.src.intn(len(types))])
	}
	g.newSlot(fn, "cell", ir.CellSlot, ir.DynType)
	if fn.Parent != nil {
		g.newSlot(fn, "free", ir.FreeSlot, ir.DynType)
	}
}

// genOps emits up to maxGeneratedOpsPerBlock random non-terminator
// instructions. Every operand is taken from values already defined in this
// block or dominating entry block, or from a freshly emitted constant.
