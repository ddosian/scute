package native

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/literal"
	"github.com/ddosian/scute/internal/stdlib"
)

// Tagged value layout. Tag 5 is a pointer to an 8-byte heap cell holding a
// double; the assembly runtimes allocate those cells from a fixed pool.
// Tags 6 and 7 are list and tuple pointers. Boxed objects (iterators, ranges
// and slices) use tag 0 with a kind word in the payload; see container_ir.go
// for why the requested logical tags 8, 9 and 10 cannot occupy the three tag
// bits.
const (
	tagInt   = 1
	tagBool  = 2
	tagNone  = 3
	tagStr   = 4
	tagFloat = 5
)

type emitter struct {
	program      *ir.Program
	target       Target
	usesPlatform bool
	usesFFI      bool
	usesMath     bool
	// suppressPlatform avoids marking the program as needing real platform
	// bindings while emitting dynamic-import resolvers for every built-in
	// module: those functions exist in the module but may never execute.
	suppressPlatform bool
	out              strings.Builder
	strings          map[string]string
	stringList       []string
	bigints          map[string]string
	bigintList       []bigIntConst
	bytesConsts      map[string]int
	bytesList        [][]byte
	globals          map[string]string
	globalList       []string
	nextTemp         int
	nextLabel        int
	valueFunc        map[int]*ir.Function
	globalFunc       map[string]*ir.Function
	defaults         map[*ir.Function]*functionDefaults
	builtin          map[int]string
	shadowed         map[string]bool
	appendCells      map[int]string
	unpackNames      map[unpackShape]string
	unpackList       []unpackShape
	zipNames         map[int]string
	zipList          []int
	methods          map[int]methodBinding
	superValues      map[int]bool
	uses             map[int]*valueUse
	classAttrs       map[string]bool
	msgs             containerMessages
	moduleNames      map[*ir.Function]string
	modules          map[string]*ir.ModuleInfo
	moduleValues     map[int]string
	moduleSlots      map[*ir.Slot]string
	moduleGlobals    map[string]string
	moduleIndex      map[*ir.Function]int
	icCount          int
	icSlots          []string

	// genFrame and genSpill switch value storage to the generator heap frame
	// while a generator resume body is being emitted. genAsync selects the
	// async-generator protocol, where a pending exception is propagated to the
	// awaiting driver instead of being reported at the resume boundary.
	genFrame *generatorFrame
	genSpill bool
	genAsync bool

	// frameReg is the current function's frame-stack record, a ptr SSA value
	// defined before the entry block and updated before each possibly-raising
	// instruction. Generator resumes push a frame for the duration of the
	// resume, so an exception raised inside a generator reports its frame.
	// frameLines is the current module's source line table (nil when the
	// program carries no metadata, as in emitter unit tests).
	frameReg   string
	frameLines []int

	// unwind is the label of the current function's unwind edge (see
	// docs/decisions/0012-cooperative-error-channel.md). A converted raising
	// instruction whose block has no exception region branches there.
	unwind string
}

// emitNeeds reports which optional runtime bridges the emitted module
// references. Simple programs need neither, keeping SDK-free cross builds and
// linking unchanged.
type emitNeeds struct {
	platform bool
	ffi      bool
	math     bool
}

func emit(program *ir.Program) (string, error) {
	text, _, err := emitForTarget(program, HostTarget())
	return text, err
}

func emitForTarget(program *ir.Program, target Target) (string, emitNeeds, error) {
	if program == nil || program.Module == nil {
		return "", emitNeeds{}, fmt.Errorf("native: program has no module")
	}
	if err := validateFFIBindings(ffiBindings()); err != nil {
		return "", emitNeeds{}, &UnsupportedError{Err: err}
	}
	e := &emitter{
		program:       program,
		target:        target,
		strings:       make(map[string]string),
		bigints:       make(map[string]string),
		bytesConsts:   make(map[string]int),
		globals:       make(map[string]string),
		valueFunc:     make(map[int]*ir.Function),
		globalFunc:    make(map[string]*ir.Function),
		defaults:      make(map[*ir.Function]*functionDefaults),
		builtin:       make(map[int]string),
		shadowed:      make(map[string]bool),
		appendCells:   make(map[int]string),
		unpackNames:   make(map[unpackShape]string),
		zipNames:      make(map[int]string),
		methods:       make(map[int]methodBinding),
		superValues:   make(map[int]bool),
		uses:          make(map[int]*valueUse),
		classAttrs:    make(map[string]bool),
		moduleNames:   make(map[*ir.Function]string),
		modules:       make(map[string]*ir.ModuleInfo),
		moduleValues:  make(map[int]string),
		moduleSlots:   make(map[*ir.Slot]string),
		moduleGlobals: make(map[string]string),
		moduleIndex:   make(map[*ir.Function]int),
	}
	for _, name := range program.NativeBindings {
		if mod, ok := stdlib.Lookup(name); ok && mod.RequiresFFI {
			e.usesFFI = true
		}
	}
	for i := range program.Modules {
		info := &program.Modules[i]
		e.modules[info.Name] = info
		e.moduleNames[info.Function] = info.Name
		e.moduleIndex[info.Function] = i
	}
	e.scanMathUsage()
	e.scan()
	e.scanModuleValues()
	m := e.containerMessages()
	e.msgs = m
	for index, fn := range program.Functions {
		if fn == nil {
			return "", emitNeeds{}, fmt.Errorf("native: nil function")
		}
		if err := e.function(index, fn, m); err != nil {
			if strings.Contains(err.Error(), "not supported") {
				return "", emitNeeds{}, &UnsupportedError{Err: err}
			}
			return "", emitNeeds{}, err
		}
		layout, err := e.layoutOf(fn)
		if err != nil {
			return "", emitNeeds{}, err
		}
		if err := e.functionBinder(index, fn, layout); err != nil {
			return "", emitNeeds{}, err
		}
	}
	e.main()
	e.floatHelpers()
	e.emitFreestandingRuntime()
	e.containerHelpers(m)
	return e.finish(), emitNeeds{platform: e.usesPlatform, ffi: e.usesFFI, math: e.usesMath}, nil
}

func (e *emitter) markPlatform() {
	if !e.suppressPlatform {
		e.usesPlatform = true
	}
}

func (e *emitter) scan() {
	e.scanUses()
	getattrHook := false
	patternGlobals := make(map[string]bool)
	for _, fn := range e.program.Functions {
		module := e.moduleNameOf(fn)
		for _, block := range fn.Blocks {
			for _, instr := range block.Instructions {
				if instr.Op == ir.OpImport {
					for _, spec := range instr.Imports {
						if mod, ok := stdlib.Lookup(spec.Module); ok && mod.RequiresFFI {
							e.usesFFI = true
						}
					}
				}
				if instr.Op == ir.OpMatchPattern {
					for _, name := range patternGlobalCaptures(instr.Pattern) {
						key := ir.ModuleGlobalName(module, name)
						patternGlobals[key] = true
						if nativeBuiltin(name) {
							e.shadowed[key] = true
						}
					}
				}
				if fn.Kind == ir.ClassBodyUnit && instr.Op == ir.OpStoreName && instr.Name != "" {
					e.classAttrs[instr.Name] = true
					if instr.Name == "__getattr__" || instr.Name == "__getattribute__" {
						getattrHook = true
					}
				}
				if instr.Op == ir.OpMakeFunction && instr.Func != nil {
					e.recordDefaults(instr)
					for _, result := range instr.Results {
						if result != nil {
							e.valueFunc[result.ID] = instr.Func
						}
					}
				}
				// Only module/global stores shadow a builtin. A class-body
				// STORE_NAME writes the class namespace and must not affect
				// builtin lookups outside that class.
				if instr.Op == ir.OpStoreGlobal && nativeBuiltin(instr.Name) {
					e.shadowed[instr.Name] = true
				}
				if instr.Op == ir.OpImportStar {
					e.scanStarShadow(fn, instr)
				}
			}
		}
	}
	// A class that defines __getattr__ or __getattribute__ can supply any
	// missing attribute or intercept any read, including names that are also
	// built-in container methods. Route those reads through the run-time object
	// protocol so the hook is reachable; a built-in receiver still keeps its
	// helper path.
	if getattrHook {
		for _, spec := range methodSpecList {
			e.classAttrs[spec.name] = true
		}
	}
	type globalStore struct {
		count int
		fn    *ir.Function
	}
	stores := make(map[string]*globalStore)
	for _, fn := range e.program.Functions {
		for _, block := range fn.Blocks {
			for _, instr := range block.Instructions {
				if instr.Op == ir.OpStoreGlobal && len(instr.Args) == 1 && instr.Args[0] != nil {
					info := stores[instr.Name]
					if info == nil {
						info = &globalStore{}
						stores[instr.Name] = info
					}
					info.count++
					if target, ok := e.valueFunc[instr.Args[0].ID]; ok {
						info.fn = target
					}
				}
			}
		}
	}
	for name, info := range stores {
		// A pattern capture can overwrite a global more than once without a
		// STORE_GLOBAL instruction, so it must not keep the direct-call
		// optimisation even when the visible store count is one.
		if patternGlobals[name] {
			continue
		}
		if info.count == 1 && info.fn != nil {
			e.globalFunc[name] = info.fn
		}
	}
}

// scanModuleValues marks values that are statically known to be module
// objects. Attribute reads on those values must go through the module
// dictionary even when the attribute name is also a built-in method name such
// as add or pop.
func (e *emitter) scanModuleValues() {
	for _, fn := range e.program.Functions {
		for _, block := range fn.Blocks {
			for _, instr := range block.Instructions {
				if instr.Op != ir.OpImport || len(instr.Imports) != 1 {
					continue
				}
				spec := instr.Imports[0]
				if len(instr.Results) == 0 || instr.Results[0] == nil {
					continue
				}
				if spec.Name == "" {
					name := spec.Module
					if dot := strings.IndexByte(name, '.'); dot >= 0 {
						name = name[:dot]
					}
					e.moduleValues[instr.Results[0].ID] = name
					continue
				}
				if e.isSubmoduleImport(spec) {
					e.moduleValues[instr.Results[0].ID] = spec.Module + "." + spec.Name
				}
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, fn := range e.program.Functions {
			for _, block := range fn.Blocks {
				for _, instr := range block.Instructions {
					switch instr.Op {
					case ir.OpStoreGlobal:
						if name, ok := e.valueIsModule(instr, 0); ok && e.moduleGlobals[instr.Name] == "" {
							e.moduleGlobals[instr.Name] = name
							changed = true
						}
					case ir.OpLoadGlobal:
						if name := e.moduleGlobals[instr.Name]; name != "" {
							changed = e.markResultModule(instr, name) || changed
						}
					case ir.OpStoreLocal, ir.OpStoreCell, ir.OpStoreFree:
						if name, ok := e.valueIsModule(instr, 0); ok && instr.Slot != nil && e.moduleSlots[instr.Slot] == "" {
							e.moduleSlots[instr.Slot] = name
							changed = true
						}
					case ir.OpLoadLocal, ir.OpLoadCell, ir.OpLoadFree:
						if name := e.moduleSlots[instr.Slot]; name != "" {
							changed = e.markResultModule(instr, name) || changed
						}
					case ir.OpLoadAttr:
						if base, ok := e.valueIsModule(instr, 0); ok {
							sub := base + "." + instr.Name
							if e.modules[sub] != nil || e.moduleExists(sub) {
								changed = e.markResultModule(instr, sub) || changed
							}
						}
					}
				}
			}
		}
	}
}

func (e *emitter) valueIsModule(instr *ir.Instruction, index int) (string, bool) {
	if index >= len(instr.Args) || instr.Args[index] == nil {
		return "", false
	}
	name := e.moduleValues[instr.Args[index].ID]
	return name, name != ""
}

func (e *emitter) markResultModule(instr *ir.Instruction, name string) bool {
	if len(instr.Results) == 0 || instr.Results[0] == nil || e.moduleValues[instr.Results[0].ID] != "" {
		return false
	}
	e.moduleValues[instr.Results[0].ID] = name
	return true
}

// moduleExists reports whether name is a compiled module in this program or a
// built-in native module. It is used to propagate module identity through
// attribute loads such as pygame.display.
func (e *emitter) moduleExists(name string) bool {
	if e.modules[name] != nil {
		return true
	}
	if mod, ok := stdlib.Lookup(name); ok && !mod.PurePython {
		return true
	}
	return false
}

// scanStarShadow records builtins that a from-import * rebinds at module
// level, so later global loads consult the imported slot instead of the
// builtin.
func (e *emitter) scanStarShadow(fn *ir.Function, instr *ir.Instruction) {
	info := e.modules[instr.Name]
	if info == nil {
		return
	}
	module := e.moduleNameOf(fn)
	for _, name := range info.Exports {
		if name == "" || name[0] == '_' || !nativeBuiltin(name) {
			continue
		}
		e.shadowed[ir.ModuleGlobalName(module, name)] = true
	}
}

func (e *emitter) moduleNameOf(fn *ir.Function) string {
	for fn != nil && fn.Kind != ir.ModuleUnit {
		fn = fn.Parent
	}
	if fn == nil {
		return ""
	}
	if name, ok := e.moduleNames[fn]; ok {
		return name
	}
	if fn == e.program.Module {
		return "__main__"
	}
	return ""
}

func (e *emitter) line(format string, args ...any) {
	fmt.Fprintf(&e.out, format, args...)
	e.out.WriteByte('\n')
}

func (e *emitter) str(value string) string {
	if name, ok := e.strings[value]; ok {
		return name
	}
	name := fmt.Sprintf("@.str%d", len(e.stringList))
	e.strings[value] = name
	e.stringList = append(e.stringList, value)
	return name
}

func (e *emitter) global(name string) string {
	if label, ok := e.globals[name]; ok {
		return label
	}
	label := fmt.Sprintf("@.g%d", len(e.globalList))
	e.globals[name] = label
	e.globalList = append(e.globalList, name)
	return label
}

func (e *emitter) function(index int, fn *ir.Function, m containerMessages) error {
	if fn.IsAsyncGenerator {
		return e.asyncGeneratorFunction(index, fn)
	}
	if fn.IsCoroutine {
		return e.coroutineFunction(index, fn)
	}
	if fn.IsGenerator {
		return e.generatorFunction(index, fn)
	}
	if fn.IsAsync {
		return fmt.Errorf("native: async units are not supported yet (P7.23)")
	}
	e.beginPlainFunction()
	unwind := e.label("unwind")
	e.unwind = unwind
	e.line("define i64 @scute_fn_%d(i32 %%argc, ptr %%argv, i64 %%closure) {", index)
	e.line("entry:")
	for i, slot := range fn.Slots {
		switch slot.Kind {
		case ir.CellSlot:
			e.line("  %%cell%d = alloca i64", i)
			if fn.Kind == ir.ClassBodyUnit && slot.Name == "__class__" {
				// BUILD_CLASS owns the implicit class cell and passes it as
				// argv[1], so methods created by the body capture the same cell.
				address := e.temp()
				e.line("  %s = getelementptr i64, ptr %%argv, i64 1", address)
				cell := e.temp()
				e.line("  %s = load i64, ptr %s", cell, address)
				e.line("  store i64 %s, ptr %%cell%d", cell, i)
				continue
			}
			cell := e.temp()
			e.line("  %s = call i64 @scute_cell_new()", cell)
			e.line("  store i64 %s, ptr %%cell%d", cell, i)
		case ir.FreeSlot:
			e.line("  %%cell%d = alloca i64", i)
		default:
			e.line("  %%slot%d = alloca i64", i)
			e.line("  store i64 %d, ptr %%slot%d", localUnbound, i)
		}
	}
	if err := e.bindClosure(fn); err != nil {
		return err
	}
	if err := e.bindParameters(fn); err != nil {
		return err
	}
	e.prepareAppendCells(fn)
	e.beginFrame(fn)
	e.line("  br label %%b%d", fn.Entry.ID)
	for _, block := range fn.Blocks {
		if err := e.block(fn, block); err != nil {
			return err
		}
	}
	e.line("%s:", unwind)
	e.endFrame()
	e.line("  ret i64 %d", tagNone)
	e.line("}")
	e.line("")
	return nil
}

func (e *emitter) block(fn *ir.Function, block *ir.Block) error {
	e.line("b%d:", block.ID)
	if len(block.Instructions) == 0 {
		return fmt.Errorf("native: empty block b%d", block.ID)
	}
	for _, instr := range block.Instructions {
		if tracebackLineUpdate(instr) {
			e.setFrameLine(instr)
		}
		if err := e.instruction(fn, block, instr); err != nil {
			return err
		}
		if checksPending(instr) {
			e.pendingCheck(block)
		}
	}
	return nil
}

// checksPending reports whether the emitter must test the pending-exception
// slot after instr. It is the single source of truth for the emitter rule
// required by ADR-0012: every instruction in a converted raising family is
// followed by a pending check, so a helper that raises can never escape a
// protected block. Instructions whose helpers still call scute_rt_error are
// deliberately absent; see docs and the helper comments.
//
// BUILD_CLASS and IMPORT execute generated module or class-body code that uses
// the channel, so an exception escaping either one must reach the enclosing
// handler or unwind edge immediately instead of letting the caller continue
// with a pending exception. Their helpers themselves do not raise.
func checksPending(instr *ir.Instruction) bool {
	if instr == nil {
		return false
	}
	switch instr.Op {
	case ir.OpCall,
		ir.OpBuildSet, ir.OpBuildMap,
		ir.OpLoadItem, ir.OpStoreItem, ir.OpDeleteItem,
		ir.OpLoadAttr, ir.OpStoreAttr, ir.OpDeleteAttr,
		ir.OpWithEnter, ir.OpWithExit,
		ir.OpBuildClass, ir.OpImport,
		ir.OpBinary, ir.OpInPlaceBinary, ir.OpUnary, ir.OpCompare,
		ir.OpUnpack, ir.OpGetIter, ir.OpIterNext,
		ir.OpAwait,
		ir.OpSplitExceptionGroup, ir.OpMergeExceptionGroup:
		return true
	}
	return false
}

// pendingCheck branches to the innermost exception handler protecting block,
// or to the function's unwind edge when the block is unprotected. The
// continuation keeps emitting the rest of the block, so the non-raising path
// pays one load, one compare and one branch.
func (e *emitter) pendingCheck(block *ir.Block) {
	target := e.pendingTarget(block)
	pending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
	set := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", set, pending)
	cont := e.label("pending")
	e.line("  br i1 %s, label %%%s, label %%%s", set, target, cont)
	e.line("%s:", cont)
}

// localUnbound marks a local slot whose name is currently unbound. Locals start
// in this state, `del x` restores it, and LOAD_LOCAL raises UnboundLocalError
// instead of returning a stale value.
const localUnbound = -1

// loadLocal implements LOAD_LOCAL with CPython's unbound-local check. The
// check costs one compare and one branch on the bound path.
func (e *emitter) loadLocal(block *ir.Block, fn *ir.Function, instr *ir.Instruction) error {
	slot, ok := slotIndex(fn, instr.Slot)
	if !ok {
		return fmt.Errorf("native: unknown slot %q", instr.Slot.Name)
	}
	value := e.temp()
	e.line("  %s = load i64, ptr %%slot%d", value, slot)
	unbound := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", unbound, value, localUnbound)
	fail := e.label("local_unbound")
	bound := e.label("local_bound")
	e.line("  br i1 %s, label %%%s, label %%%s", unbound, fail, bound)
	e.line("%s:", fail)
	e.line("  call void @scute_raise(ptr %s)", e.str(localUnboundMessage(instr.Slot.Name)))
	if e.genSpill && len(block.ExceptionRegions) == 0 {
		// An async generator hands a pending exception to its awaiting driver,
		// while a synchronous generator reports immediately instead of
		// branching to a function unwind label that generator resumption does
		// not emit.
		if !e.generatorExitOnPending() {
			pending := e.temp()
			e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
			e.emitUncaughtReport(pending)
		}
	} else {
		e.line("  br label %%%s", e.pendingTarget(block))
	}
	e.line("%s:", bound)
	e.assign(instr, "i64 "+value)
	return nil
}

// localUnboundMessage renders CPython 3.12's UnboundLocalError text for a slot
// name. Internal temporaries keep a generic message because they never reach a
// user-visible load.
func localUnboundMessage(name string) string {
	if name == "" || name[0] == '.' {
		return "UnboundLocalError: local variable referenced before assignment"
	}
	return fmt.Sprintf("UnboundLocalError: cannot access local variable '%s' where it is not associated with a value", name)
}

func (e *emitter) instruction(fn *ir.Function, block *ir.Block, instr *ir.Instruction) error {
	switch instr.Op {
	case ir.OpNop:
		return nil
	case ir.OpConst:
		return e.constValue(instr)
	case ir.OpLoadLocal:
		return e.loadLocal(block, fn, instr)
	case ir.OpStoreLocal:
		slot, ok := slotIndex(fn, instr.Slot)
		if !ok {
			return fmt.Errorf("native: unknown slot %q", instr.Slot.Name)
		}
		value, err := e.arg(instr, 0)
		if err != nil {
			return err
		}
		e.line("  store i64 %s, ptr %%slot%d", value, slot)
		return nil
	case ir.OpDeleteLocal:
		slot, ok := slotIndex(fn, instr.Slot)
		if !ok {
			return fmt.Errorf("native: unknown slot %q", instr.Slot.Name)
		}
		e.line("  store i64 %d, ptr %%slot%d", localUnbound, slot)
		return nil
	case ir.OpLoadCell, ir.OpLoadFree:
		return e.loadCell(fn, instr)
	case ir.OpStoreCell, ir.OpStoreFree:
		return e.storeCell(fn, instr)
	case ir.OpDeleteCell, ir.OpDeleteFree:
		return e.deleteCell(fn, instr)
	case ir.OpLoadGlobal:
		return e.loadGlobal(block, fn, instr)
	case ir.OpLoadName:
		if fn.Kind == ir.ClassBodyUnit {
			return e.classLoadName(block, fn, instr)
		}
		return e.loadGlobal(block, fn, instr)
	case ir.OpStoreGlobal:
		return e.storeGlobal(fn, instr)
	case ir.OpStoreName:
		if fn.Kind == ir.ClassBodyUnit {
			return e.classStoreName(instr)
		}
		return e.storeGlobal(fn, instr)
	case ir.OpDeleteName:
		if fn.Kind == ir.ClassBodyUnit {
			return e.classDeleteName(instr)
		}
		return e.deleteGlobal(instr)
	case ir.OpDeleteGlobal:
		return e.deleteGlobal(instr)
	case ir.OpUnary:
		if instr.Int == int(ir.UnaryNot) {
			return e.containerNot(instr)
		}
		value, err := e.arg(instr, 0)
		if err != nil {
			return err
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_unary_value(i64 %d, i64 %s)", instr.Int, value))
		return nil
	case ir.OpBinary:
		return e.containerBinary(instr)
	case ir.OpInPlaceBinary:
		return e.containerInPlaceBinary(instr)
	case ir.OpCompare:
		return e.containerCompare(instr)
	case ir.OpTruth:
		return e.containerTruth(instr)
	case ir.OpBuildList:
		return e.buildList(instr)
	case ir.OpBuildTuple:
		return e.buildTuple(instr)
	case ir.OpBuildSet:
		return e.buildSet(instr)
	case ir.OpBuildMap:
		return e.buildMap(instr)
	case ir.OpBuildSlice:
		return e.buildSlice(instr)
	case ir.OpBuildString:
		return e.buildString(instr)
	case ir.OpFormattedValue:
		return e.formattedValue(instr)
	case ir.OpUnpack:
		return e.unpack(instr)
	case ir.OpListAppend:
		return e.listAppend(instr)
	case ir.OpSetAdd:
		return e.setAdd(instr)
	case ir.OpMapSet:
		return e.mapSet(instr)
	case ir.OpLoadItem:
		return e.loadItem(instr)
	case ir.OpStoreItem:
		return e.storeItem(instr)
	case ir.OpDeleteItem:
		return e.deleteItem(instr)
	case ir.OpGetIter:
		return e.getIter(instr)
	case ir.OpIterNext:
		return e.iterNext(instr)
	case ir.OpAwait:
		if len(instr.Args) != 1 || instr.Args[0] == nil {
			return fmt.Errorf("native: AWAIT needs one awaitable")
		}
		value, err := e.value(instr.Args[0])
		if err != nil {
			return err
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_await_value(i64 %s)", value))
		return nil
	case ir.OpImport:
		return e.importValue(block, instr)
	case ir.OpImportStar:
		return e.importStar(block, fn, instr)
	case ir.OpCall:
		return e.call(fn, instr)
	case ir.OpLoadAttr:
		return e.loadAttr(instr)
	case ir.OpStoreAttr:
		return e.storeAttr(instr)
	case ir.OpDeleteAttr:
		return e.deleteAttr(instr)
	case ir.OpBuildClass:
		return e.buildClass(fn, instr)
	case ir.OpRaise:
		return e.raise(block, instr)
	case ir.OpReraise:
		return e.reraise(block, instr)
	case ir.OpCatch:
		return e.catch(instr)
	case ir.OpPushExcept:
		return e.pushExcept(instr)
	case ir.OpPopExcept:
		e.popExcept()
		return nil
	case ir.OpSplitExceptionGroup:
		return e.splitExceptionGroup(instr)
	case ir.OpMergeExceptionGroup:
		return e.mergeExceptionGroup(instr)
	case ir.OpMatchException:
		return e.matchException(block, instr)
	case ir.OpMatchPattern:
		return e.matchPattern(fn, block, instr)
	case ir.OpWithEnter:
		return e.withEnter(instr)
	case ir.OpWithExit:
		return e.withExit(instr)
	case ir.OpMakeFunction:
		if instr.Func == nil {
			return fmt.Errorf("native: MAKE_FUNCTION has no function")
		}
		if err := e.storeFunctionDefaults(instr); err != nil {
			return err
		}
		layout, err := e.layoutOf(instr.Func)
		if err != nil {
			return err
		}
		defaults := len(instr.Defaults)
		required := len(layout.positional) - defaults
		simple := 0
		if layout.varArg == nil && len(layout.keywordOnly) == 0 && layout.kwArg == nil {
			simple = 1
		}
		if len(instr.Results) > 0 && instr.Results[0] != nil {
			e.valueFunc[instr.Results[0].ID] = instr.Func
		}
		code := e.temp()
		e.line("  %s = ptrtoint ptr @scute_bind_%d to i64", code, e.functionIndex(instr.Func))
		fnval := e.temp()
		e.line("  %s = call i64 @scute_function_new(i64 %s, i64 %d, i64 %d, i64 %d, i64 %d)",
			fnval, code, len(layout.positional), simple, len(instr.Cells), required)
		if defaults > 0 || len(instr.Cells) > 0 {
			fnaddr := e.temp()
			e.line("  %s = and i64 %s, -8", fnaddr, fnval)
			fnptr := e.temp()
			e.line("  %s = inttoptr i64 %s to ptr", fnptr, fnaddr)
			for index, def := range instr.Defaults {
				value := fmt.Sprintf("%d", tagNone)
				if def != nil {
					value, err = e.value(def)
					if err != nil {
						return err
					}
				}
				target := e.temp()
				e.line("  %s = getelementptr i64, ptr %s, i64 %d", target, fnptr, 6+index)
				e.line("  store i64 %s, ptr %s", value, target)
			}
			for capture, cell := range instr.Cells {
				slot, ok := slotIndex(fn, cell.Slot)
				if !ok {
					return fmt.Errorf("native: closure slot %q has no cell", cell.Name)
				}
				cellValue := e.temp()
				e.line("  %s = load i64, ptr %%cell%d", cellValue, slot)
				target := e.temp()
				e.line("  %s = getelementptr i64, ptr %s, i64 %d", target, fnptr, 6+defaults+capture)
				e.line("  store i64 %s, ptr %s", cellValue, target)
			}
		}
		e.assign(instr, "i64 "+fnval)
		return nil
	case ir.OpJump:
		e.line("  br label %%b%d", instr.Blocks[0].ID)
		return nil
	case ir.OpBranch:
		value, err := e.arg(instr, 0)
		if err != nil {
			return err
		}
		raw := e.temp()
		e.line("  %s = call i64 @scute_rt_truth(i64 %s)", raw, value)
		cond := e.temp()
		e.line("  %s = icmp ne i64 %s, 0", cond, raw)
		e.line("  br i1 %s, label %%b%d, label %%b%d", cond, instr.Blocks[0].ID, instr.Blocks[1].ID)
		return nil
	case ir.OpReturn:
		if len(instr.Args) > 0 && instr.Args[0] != nil {
			value, err := e.arg(instr, 0)
			if err != nil {
				return err
			}
			e.endFrame()
			e.line("  ret i64 %s", value)
			return nil
		}
		e.endFrame()
		e.line("  ret i64 %d", tagNone)
		return nil
	default:
		return fmt.Errorf("native: IR op %s is not supported by the native backend yet", instr.Op)
	}
}

func (e *emitter) constValue(instr *ir.Instruction) error {
	lit := instr.Literal
	switch lit.Type {
	case ir.NoneType:
		e.assign(instr, fmt.Sprintf("i64 %d", tagNone))
	case ir.BoolType:
		value := int64(0)
		if lit.Bool {
			value = 1
		}
		e.assign(instr, fmt.Sprintf("i64 %d", (value<<3)|tagBool))
	case ir.IntType:
		text := lit.Raw
		if lit.Int != nil {
			text = lit.Int.String()
		}
		n, ok := parseIntegerLiteral(text)
		if !ok {
			return fmt.Errorf("native: invalid integer literal %q", lit.Raw)
		}
		minInt := big.NewInt(containerMinIntValue)
		maxInt := big.NewInt(containerMaxIntValue)
		if n.Cmp(minInt) >= 0 && n.Cmp(maxInt) <= 0 {
			e.assign(instr, fmt.Sprintf("i64 %d", (n.Int64()<<3)|tagInt))
		} else {
			e.assign(instr, e.bigIntValue(n))
		}
	case ir.StrType:
		text := lit.Str
		if lit.Raw != "" {
			text = literal.DecodeString(lit.Raw)
		}
		pointer := e.temp()
		e.line("  %s = ptrtoint ptr %s to i64", pointer, e.str(text))
		e.assign(instr, fmt.Sprintf("or i64 %s, %d", pointer, tagStr))
	case ir.FloatType:
		text := lit.Raw
		if text == "" {
			text = strconv.FormatFloat(lit.Float, 'g', -1, 64)
		}
		value, err := strconv.ParseFloat(strings.ReplaceAll(text, "_", ""), 64)
		if err != nil && !isFloatRangeError(err) {
			return fmt.Errorf("native: invalid float literal %q", lit.Raw)
		}
		bits := math.Float64bits(value)
		e.assign(instr, fmt.Sprintf("call i64 @scute_rt_float_from_bits(i64 %d)", int64(bits)))
	case ir.BytesType:
		var data []byte
		if lit.Raw != "" {
			data = []byte(literal.DecodeString(lit.Raw))
		} else if lit.Bytes != nil {
			data = lit.Bytes
		}
		name := e.bytesConst(data)
		e.assign(instr, fmt.Sprintf("call i64 @scute_bytes_new(ptr %s, i64 %d)", name, len(data)))
	case ir.EllipsisType:
		return fmt.Errorf("native: Ellipsis is not supported yet")
	default:
		return fmt.Errorf("native: literal type %s is not supported yet", lit.Type)
	}
	return nil
}

func (e *emitter) call(fn *ir.Function, instr *ir.Instruction) error {
	callee := instr.Args[0]
	if callee == nil {
		return fmt.Errorf("native: CALL has no callee")
	}
	if fn, ok := e.valueFunc[callee.ID]; ok {
		return e.directCall(instr, fn)
	}
	if binding, ok := e.methods[callee.ID]; ok {
		return e.methodCall(instr, binding)
	}
	if name, ok := e.builtin[callee.ID]; ok {
		if nativeException(name) {
			return e.exceptionConstruct(instr, name)
		}
		switch name {
		case "print":
			return e.emitPrint(instr)
		case "len":
			return e.emitLen(instr)
		case "range":
			return e.emitRange(instr)
		case "dict":
			return e.emitDict(instr)
		case "set":
			return e.emitSet(instr)
		case "str":
			return e.emitStrBuiltin(instr)
		case "repr":
			return e.emitReprBuiltin(instr)
		case "bool":
			return e.emitBoolBuiltin(instr)
		case "int":
			return e.emitIntBuiltin(instr)
		case "float":
			return e.emitFloatBuiltin(instr)
		case "open":
			return e.emitOpenBuiltin(instr)
		case "bytes":
			return e.emitBytesBuiltin(instr, false)
		case "bytearray":
			return e.emitBytesBuiltin(instr, true)
		case "type":
			return e.emitTypeBuiltin(fn, instr)
		case "isinstance":
			return e.emitIsInstanceBuiltin(instr, false)
		case "issubclass":
			return e.emitIsInstanceBuiltin(instr, true)
		case "getattr":
			return e.emitGetAttrBuiltin(instr)
		case "setattr":
			return e.emitSetAttrBuiltin(instr)
		case "delattr":
			return e.emitDelAttrBuiltin(instr)
		case "vars":
			return e.emitVarsBuiltin(instr)
		case "dir":
			return e.emitDirBuiltin(instr)
		case "property":
			return e.emitPropertyBuiltin(instr)
		case "classmethod":
			return e.emitWrapperBuiltin(instr, "scute_classmethod_new")
		case "staticmethod":
			return e.emitWrapperBuiltin(instr, "scute_staticmethod_new")
		case "list":
			return e.emitListBuiltin(instr)
		case "tuple":
			return e.emitTupleBuiltin(instr)
		case "sorted":
			return e.emitSortedBuiltin(instr)
		case "sum":
			return e.emitSumBuiltin(instr)
		case "min":
			return e.emitMinMaxBuiltin(instr, "min", 0, e.str(minEmptyMessage))
		case "max":
			return e.emitMinMaxBuiltin(instr, "max", 1, e.str(maxEmptyMessage))
		case "enumerate":
			return e.emitEnumerateBuiltin(instr)
		case "zip":
			return e.emitZipBuiltin(instr)
		case "reversed":
			return e.emitReversedBuiltin(instr)
		case "abs":
			return e.emitAbsBuiltin(instr)
		case "all":
			return e.emitAllAnyBuiltin(instr, "all", 1)
		case "any":
			return e.emitAllAnyBuiltin(instr, "any", 0)
		case "next":
			return e.emitNextBuiltin(instr)
		case "super":
			return e.emitSuperCall(fn, instr)
		case "object":
			return fmt.Errorf("native: calling object() is not supported yet")
		}
	}
	return e.indirectCall(instr)
}

// indirectCall lowers a call whose callee is a runtime function value. The call
// passes positional arguments and a keyword dictionary to the callee's binder,
// which performs the binding with the callee's compile-time signature. Star
// expansion is still rejected (P7.03c).
func (e *emitter) indirectCall(instr *ir.Instruction) error {
	callee, err := e.value(instr.Args[0])
	if err != nil {
		return err
	}
	argv, argc, err := e.positionalArgs(instr.Call)
	if err != nil {
		return err
	}
	kwdict, err := e.keywordArgs(instr.Call)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_call_value(i64 %s, i32 %s, ptr %s, i64 %s)",
		callee, argc, argv, kwdict))
	return nil
}

// keywordName returns the tagged string used as a keyword dictionary key.
func (e *emitter) keywordName(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("native: keyword argument has no name")
	}
	pointer := e.temp()
	e.line("  %s = ptrtoint ptr %s to i64", pointer, e.str(name))
	tagged := e.temp()
	e.line("  %s = or i64 %s, %d", tagged, pointer, tagStr)
	return tagged, nil
}

func (e *emitter) assign(instr *ir.Instruction, expression string) {
	if len(instr.Results) == 0 || instr.Results[0] == nil {
		e.line("  %s = add i64 0, 0", e.temp())
		return
	}
	e.defineResult(instr.Results[0].ID, expression)
}

// defineResult defines an SSA result and, inside a generator resume body,
// spills it to the generator's heap frame so a later resume can reload it.
func (e *emitter) defineResult(id int, expression string) {
	if strings.HasPrefix(expression, "i64 ") {
		e.line("  %%v%d = add i64 0, %s", id, strings.TrimPrefix(expression, "i64 "))
	} else {
		e.line("  %%v%d = %s", id, expression)
	}
	if !e.genSpill || e.genFrame == nil {
		return
	}
	offset, ok := e.genFrame.values[id]
	if !ok {
		return
	}
	target := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 %d", target, e.genFrame.frameReg, offset)
	e.line("  store i64 %%v%d, ptr %s", id, target)
}

func (e *emitter) arg(instr *ir.Instruction, index int) (string, error) {
	if index >= len(instr.Args) || instr.Args[index] == nil {
		return "", fmt.Errorf("native: %s missing operand %d", instr.Op, index)
	}
	return e.value(instr.Args[index])
}

func (e *emitter) value(value *ir.Value) (string, error) {
	if value == nil {
		return "", fmt.Errorf("native: nil value")
	}
	if cell, ok := e.appendCells[value.ID]; ok {
		name := e.temp()
		e.line("  %s = load i64, ptr %s", name, cell)
		return name, nil
	}
	if e.genSpill && e.genFrame != nil {
		if offset, ok := e.genFrame.values[value.ID]; ok {
			target := e.temp()
			e.line("  %s = getelementptr i64, ptr %s, i64 %d", target, e.genFrame.frameReg, offset)
			name := e.temp()
			e.line("  %s = load i64, ptr %s", name, target)
			return name, nil
		}
	}
	return fmt.Sprintf("%%v%d", value.ID), nil
}

func (e *emitter) temp() string {
	name := fmt.Sprintf("%%t%d", e.nextTemp)
	e.nextTemp++
	return name
}

func (e *emitter) functionIndex(fn *ir.Function) int {
	for i, candidate := range e.program.Functions {
		if candidate == fn {
			return i
		}
	}
	return 0
}

func (e *emitter) main() {
	mainModule := e.program.Module
	index := e.functionIndex(mainModule)
	e.line("define i32 @main() {")
	e.line("entry:")
	name := e.taggedString("__main__")
	e.line("  store i64 %s, ptr %s", name, e.global("__name__"))
	e.emitImportPrelude()
	e.line("  %%result = call i64 @scute_fn_%d(i32 0, ptr null, i64 0)", index)
	e.emitImportEpilogue()
	e.line("  %%pending = load i64, ptr @.scute_pending_exception")
	e.line("  %%raised = icmp ne i64 %%pending, 0")
	e.line("  br i1 %%raised, label %%uncaught, label %%done")
	e.line("uncaught:")
	e.emitUncaughtReport("%pending")
	e.line("done:")
	e.line("  ret i32 0")
	e.line("}")
	e.line("")
}

// emitUncaughtReport renders and reports the exception in the given register
// through scute_rt_uncaught, which writes the report and exits 1. main uses it
// when a pending exception reaches the module boundary.
func (e *emitter) emitUncaughtReport(value string) {
	report := e.temp()
	e.line("  %s = call i64 @scute_uncaught_report(i64 %s, ptr %s, ptr %s, ptr %s)",
		report, value, e.str(uncaughtReportHeader), e.str(uncaughtCauseSeparator), e.str(uncaughtContextSep))
	reportAddr := e.temp()
	e.line("  %s = and i64 %s, -8", reportAddr, report)
	reportPtr := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", reportPtr, reportAddr)
	e.line("  call void @scute_rt_uncaught(ptr %s)", reportPtr)
	e.line("  unreachable")
}

func (e *emitter) finish() string {
	var out strings.Builder
	out.WriteString("; Scute native module\n\n")
	names := make([]string, 0, len(e.stringList))
	for i := range e.stringList {
		names = append(names, fmt.Sprintf("@.str%d", i))
	}
	_ = names
	for i, value := range e.stringList {
		bytes := append([]byte(value), 0)
		out.WriteString(fmt.Sprintf("@.str%d = private unnamed_addr constant [%d x i8] c\"%s\", align 8\n", i, len(bytes), llvmString(bytes)))
	}
	for i, data := range e.bytesList {
		if len(data) == 0 {
			out.WriteString(fmt.Sprintf("@.bytes%d = private unnamed_addr constant [1 x i8] zeroinitializer, align 1\n", i))
			continue
		}
		out.WriteString(fmt.Sprintf("@.bytes%d = private unnamed_addr constant [%d x i8] c\"%s\", align 1\n",
			i, len(data), llvmString(data)))
	}
	for i, constant := range e.bigintList {
		if len(constant.limbs) == 0 {
			out.WriteString(fmt.Sprintf("@.big%d = private unnamed_addr constant [0 x i64] zeroinitializer, align 8\n", i))
			continue
		}
		out.WriteString(fmt.Sprintf("@.big%d = private unnamed_addr constant [%d x i64] [", i, len(constant.limbs)))
		for j, limb := range constant.limbs {
			if j > 0 {
				out.WriteString(", ")
			}
			out.WriteString(fmt.Sprintf("i64 %d", limb))
		}
		out.WriteString("], align 8\n")
	}
	for i, name := range e.globalList {
		// User globals start unbound so reading one before assignment raises
		// NameError; internal cache slots keep None as their "not built" mark.
		initial := localUnbound
		if strings.HasPrefix(name, ".") {
			initial = tagNone
		}
		out.WriteString(fmt.Sprintf("@.g%d = global i64 %d\n", i, initial))
	}
	for _, name := range e.icSlots {
		out.WriteString(fmt.Sprintf("%s = internal global [6 x i64] zeroinitializer, align 8\n", name))
	}
	for i := range e.program.Modules {
		out.WriteString(fmt.Sprintf("@.mstate%d = internal global i64 0\n", i))
		out.WriteString(fmt.Sprintf("@.mobj%d = internal global i64 0\n", i))
	}
	out.WriteString(`
declare void @scute_rt_print(i64)
declare i64 @scute_rt_truth(i64)
declare i64 @scute_rt_unary(i64, i64)
declare i64 @scute_rt_binary(i64, i64, i64)
declare i64 @scute_rt_compare(i64, i64, i64)
declare void @scute_rt_error(ptr)
declare void @scute_rt_uncaught(ptr)
declare ptr @scute_rt_str(i64)
declare void @scute_rt_write_raw(ptr)
declare ptr @scute_rt_map(i64)
`)
	out.WriteString(strings.TrimPrefix(e.out.String(), "; Scute native module\n"))
	return out.String()
}

func llvmString(data []byte) string {
	var b strings.Builder
	for _, c := range data {
		switch {
		case c == '\\':
			b.WriteString("\\5C")
		case c == '"':
			b.WriteString("\\22")
		case c >= 0x20 && c < 0x7f:
			b.WriteByte(c)
		default:
			b.WriteString(fmt.Sprintf("\\%02X", c))
		}
	}
	return b.String()
}

func slotIndex(fn *ir.Function, slot *ir.Slot) (int, bool) {
	for i, candidate := range fn.Slots {
		if candidate == slot {
			return i, true
		}
	}
	return 0, false
}

// isFloatRangeError reports whether strconv.ParseFloat rejected a literal only
// because it is outside the finite double range. Python accepts such literals
// and yields an infinity, so the emitter does the same.
func isFloatRangeError(err error) bool {
	var numberError *strconv.NumError
	return errors.As(err, &numberError) && errors.Is(numberError.Err, strconv.ErrRange)
}
