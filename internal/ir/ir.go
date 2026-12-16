// Package ir defines Scute's typed, target-independent intermediate
// representation.
//
// The IR is a control-flow graph of basic blocks. Values are SSA temporaries;
// mutable Python storage (locals, cells, free variables) uses explicit frame
// slots, while module globals and class namespaces use named operations. Every
// instruction and terminator carries a source range.
//
// The package is intentionally standalone: it does not import the AST, the
// parser or semantic analysis. Lowering lives in the compiler package and
// produces IR; code generation consumes verified IR only. See docs/IR.md.
package ir

import (
	"math/big"
	"sort"

	"github.com/ddosian/scute/internal/source"
)

// Type is an IR value type. Dyn is the default dynamic Python value.
type Type uint8

// IR types.
const (
	DynType Type = iota
	NoneType
	BoolType
	IntType
	FloatType
	ComplexType
	StrType
	BytesType
	TupleType
	CellType
	UnboundType
	EllipsisType
)

var typeNames = [...]string{
	DynType:      "Dyn",
	NoneType:     "None",
	BoolType:     "Bool",
	IntType:      "Int",
	FloatType:    "Float",
	ComplexType:  "Complex",
	StrType:      "Str",
	BytesType:    "Bytes",
	TupleType:    "Tuple",
	CellType:     "Cell",
	UnboundType:  "Unbound",
	EllipsisType: "Ellipsis",
}

// String returns the type name used by dumps and diagnostics.
func (t Type) String() string {
	if int(t) < len(typeNames) {
		return typeNames[t]
	}
	return "Type"
}

// AssignableTo reports whether a value of type t may be stored in a location
// declared as want. Dyn accepts every type.
func (t Type) AssignableTo(want Type) bool {
	return t == want || t == DynType || want == DynType
}

// FunctionKind identifies the execution shape of a function unit.
type FunctionKind uint8

// Function kinds.
const (
	ModuleUnit FunctionKind = iota
	FunctionUnit
	LambdaUnit
	ComprehensionUnit
	ClassBodyUnit
	TypeAliasUnit
)

var functionKindNames = [...]string{
	ModuleUnit:        "module",
	FunctionUnit:      "function",
	LambdaUnit:        "lambda",
	ComprehensionUnit: "comprehension",
	ClassBodyUnit:     "class-body",
	TypeAliasUnit:     "type-alias",
}

// String returns the function kind name.
func (k FunctionKind) String() string {
	if int(k) < len(functionKindNames) {
		return functionKindNames[k]
	}
	return "unit"
}

// SlotKind identifies frame storage.
type SlotKind uint8

// Slot kinds.
const (
	LocalSlot SlotKind = iota
	CellSlot
	FreeSlot
)

var slotKindNames = [...]string{LocalSlot: "local", CellSlot: "cell", FreeSlot: "free"}

// String returns the slot kind name.
func (k SlotKind) String() string {
	if int(k) < len(slotKindNames) {
		return slotKindNames[k]
	}
	return "slot"
}

// ParamKind identifies a parameter's position in the signature.
type ParamKind uint8

// Parameter kinds. NoParam marks a non-parameter slot.
const (
	NoParam ParamKind = iota
	PositionalOnlyParam
	PositionalParam
	VarArgParam
	KeywordOnlyParam
	KwArgParam
)

var paramKindNames = [...]string{
	NoParam:             "none",
	PositionalOnlyParam: "positional-only",
	PositionalParam:     "positional",
	VarArgParam:         "vararg",
	KeywordOnlyParam:    "keyword-only",
	KwArgParam:          "kwarg",
}

// String returns the parameter kind name.
func (k ParamKind) String() string {
	if int(k) < len(paramKindNames) {
		return paramKindNames[k]
	}
	return "param"
}

// Slot is one frame slot.
type Slot struct {
	ID    int
	Name  string
	Kind  SlotKind
	Type  Type
	Param ParamKind
	// Hidden marks compiler-created parameters such as the first iterable of a
	// comprehension.
	Hidden bool
	Span   source.Range
}

// Value is one SSA temporary.
type Value struct {
	ID   int
	Type Type
	Def  *Instruction
}

// Block is one basic block. The last instruction, when present, is a
// terminator.
type Block struct {
	ID           int
	Name         string
	Function     *Function
	Instructions []*Instruction
	// ExceptionRegions lists the handlers protecting this block, innermost
	// last.
	ExceptionRegions []*ExceptionRegion
	Span             source.Range
}

// Terminator returns the block's terminator, or nil.
func (b *Block) Terminator() *Instruction {
	if b == nil || len(b.Instructions) == 0 {
		return nil
	}
	last := b.Instructions[len(b.Instructions)-1]
	if last.Op.IsTerminator() {
		return last
	}
	return nil
}

// ExceptionRegion is a protected region with one handler entry block.
type ExceptionRegion struct {
	ID      int
	Handler *Block
	Span    source.Range
}

// Function is one IR unit: the module, a function, lambda, comprehension, class
// body or type alias.
type Function struct {
	ID       int
	Name     string
	Qualname string
	Kind     FunctionKind
	Span     source.Range
	Parent   *Function
	Children []*Function

	Slots  []*Slot
	Params []*Slot
	Blocks []*Block
	Entry  *Block

	Regions []*ExceptionRegion

	IsAsync          bool
	IsGenerator      bool
	IsCoroutine      bool
	IsAsyncGenerator bool
	TypeParams       []string
}

// BlockByID returns the block with id, or nil.
func (f *Function) BlockByID(id int) *Block {
	for _, block := range f.Blocks {
		if block.ID == id {
			return block
		}
	}
	return nil
}

// SlotByID returns the slot with id, or nil.
func (f *Function) SlotByID(id int) *Slot {
	for _, slot := range f.Slots {
		if slot.ID == id {
			return slot
		}
	}
	return nil
}

// Program is one verified compilation unit.
//
// Module is the entry module (the script named __main__ at runtime). Modules
// lists every compiled module in the artifact, including the entry module, and
// carries the metadata the backend needs to build module objects for imports.
type Program struct {
	Module    *Function
	Modules   []ModuleInfo
	Functions []*Function
	// SearchPaths is the effective module search path in resolution order:
	// the entry source directory followed by the configured search roots,
	// cleaned and deduplicated by the compiler. The native backend exposes it
	// as the runtime sys.path list. Runtime mutation of sys.path does not
	// affect compile-time module resolution.
	SearchPaths []string
	// LibraryPaths lists the explicit shared-library search roots configured
	// for native FFI bindings, cleaned and deduplicated in precedence order
	// (CLI flags before SCUTE_LIBRARY_PATH). When non-empty, the runtime loader
	// searches only these roots; when empty it uses the documented platform
	// default roots plus the plain candidate library name. No library is opened
	// at compile time.
	LibraryPaths []string
	// NativeBindings lists the FFI-backed built-in binding modules reachable
	// from the program (statically or through a literal/dynamic import). The
	// native backend links the platform loader only when this list is
	// non-empty, keeping simple programs and SDK-free cross builds unchanged.
	NativeBindings []string
	// NativeModules lists the non-pure-Python built-in modules reachable from
	// the program (statically or through a literal/dynamic import), in registry
	// order. The native backend uses it to link libm only when math is
	// reachable and to keep simple programs and SDK-free cross builds
	// unchanged.
	NativeModules []string
}

// ModuleInfo describes one Python module compiled into a program.
type ModuleInfo struct {
	// Name is the import name. The entry module is "__main__".
	Name string
	// Function is the module-top-level unit that executes the module body.
	Function *Function
	// Exports lists the module-level names in deterministic order. The backend
	// uses it to populate module objects and to expand from-import *.
	Exports []string
	// File is the display name of the module's source file, as passed to the
	// compiler. Native tracebacks render it in "File ..." lines. It is empty
	// for a namespace package, which has no source file.
	File string
	// LineStarts holds the byte offset of each source line start, so a backend
	// can map an instruction's source range to a one-based line number without
	// depending on the source package. Element i starts line i+1. It is empty
	// for a namespace package.
	LineStarts []int
	// IsPackage marks a package: a module backed by __init__.py or by a
	// directory portion (a namespace package). Package module objects expose
	// __path__, the directories searched for submodules.
	IsPackage bool
	// PackagePath is the primary directory searched for a package's
	// submodules. It is empty for plain modules. PackagePaths is the complete
	// list in search-path order, so multi-portion PEP 420 namespace packages
	// expose every portion through __path__; regular packages have one entry.
	PackagePath  string
	PackagePaths []string
	// HasAll records whether the module statically assigns __all__ to a
	// list or tuple of string literals. When set, All holds those names in
	// source order and from-import * uses them verbatim (including underscore
	// names and imported names) instead of filtering public exports.
	HasAll bool
	All    []string
}

// LineFor returns the one-based source line containing the byte offset, using
// the module's recorded line table. Offsets outside the source are clamped to
// the first or last line. A module without a line table reports line 1.
func (m *ModuleInfo) LineFor(offset int) int {
	if len(m.LineStarts) == 0 {
		return 1
	}
	// LineStarts is ascending, so the number of starts at or below offset is
	// the one-based line number.
	line := sort.Search(len(m.LineStarts), func(i int) bool {
		return m.LineStarts[i] > offset
	})
	if line == 0 {
		return 1
	}
	return line
}

// ModuleGlobalName returns the IR global name that holds name in module.
//
// Global slots are flat in the native backend, so imported modules namespace
// their globals to avoid collisions. The entry module keeps bare names, which
// preserves the IR shape of single-file programs and keeps diagnostics and
// dumps familiar.
func ModuleGlobalName(module, name string) string {
	if module == "" || module == "__main__" {
		return name
	}
	return module + "." + name
}

// Literal is a typed constant payload. Raw keeps the source spelling until
// literal decoding lands; typed fields are filled only for compiler-created
// control values.
type Literal struct {
	Type    Type
	Raw     string
	Int     *big.Int
	Float   float64
	Complex complex128
	Str     string
	Bytes   []byte
	Bool    bool
}

// Item is one element of a display. Starred expands an iterable.
type Item struct {
	Value   *Value
	Starred bool
}

// MapItem is one dictionary entry. Unpack entries have a nil Key and expand
// the mapping in Value.
type MapItem struct {
	Key    *Value
	Value  *Value
	Unpack bool
}

// CallArgKind identifies a call argument form.
type CallArgKind uint8

// Call argument kinds.
const (
	PositionalArg CallArgKind = iota
	StarArg
	KeywordArg
	DoubleStarArg
)

// CallArg is one call argument in evaluation order.
type CallArg struct {
	Value *Value
	Kind  CallArgKind
	Name  string
}

// ImportSpec is one imported binding.
type ImportSpec struct {
	Module string
	Name   string
	AsName string
	Level  int
}

// ClosureCell supplies a cell from the creating frame to a nested function.
type ClosureCell struct {
	Name string
	Slot *Slot
}

// Instruction is one IR operation. Which fields are meaningful depends on Op;
// see docs/IR.md and the verifier.
type Instruction struct {
	Op   Op
	Span source.Range

	Results []*Value
	Args    []*Value
	Blocks  []*Block

	Slot  *Slot
	Slots []*Slot

	Name  string
	Names []string
	Int   int
	Ints  []int

	Literal Literal
	Items   []Item
	Map     []MapItem
	Call    []CallArg
	Imports []ImportSpec

	Func    *Function
	Cells   []ClosureCell
	Pattern *Pattern

	// Defaults, KwDefaults and Annotations carry function-definition values.
	// Defaults holds the trailing positional defaults. KwDefaults is parallel
	// to the keyword-only parameters; a nil entry marks a parameter that has
	// no default and keeps the remaining entries aligned.
	Defaults    []*Value
	KwDefaults  []*Value
	Annotations []*Value

	// NoChain suppresses implicit exception chaining for an OpRaise. The
	// except* residual machinery raises derived groups that already carry the
	// handled-exception metadata; CPython's RERAISE does not record new
	// context for them, so neither does Scute.
	NoChain bool

	Async bool
}

// Frame is a helper interface used by the verifier and dumper.
type Frame interface {
	Block() *Block
}
