package ir

import (
	"fmt"
	"strconv"
	"strings"
)

// Sprint returns a deterministic textual dump of p.
func Sprint(p *Program) string {
	var b strings.Builder
	d := dumper{b: &b}
	d.program(p)
	return b.String()
}

type dumper struct {
	b *strings.Builder
}

func (d *dumper) line(format string, args ...any) {
	fmt.Fprintf(d.b, format, args...)
	d.b.WriteByte('\n')
}

func (d *dumper) program(p *Program) {
	if p == nil {
		d.line("<nil>")
		return
	}
	for _, fn := range p.Functions {
		d.function(fn)
	}
}

func (d *dumper) function(fn *Function) {
	if fn == nil {
		d.line("function <nil>")
		return
	}
	parent := ""
	if fn.Parent != nil {
		parent = fmt.Sprintf(" parent=@f%d", fn.Parent.ID)
	}
	flags := ""
	if fn.IsAsync {
		flags += " async"
	}
	if fn.IsGenerator {
		flags += " generator"
	}
	if fn.IsCoroutine {
		flags += " coroutine"
	}
	if fn.IsAsyncGenerator {
		flags += " async-generator"
	}
	typeParams := ""
	if len(fn.TypeParams) > 0 {
		typeParams = " type-params=" + strings.Join(fn.TypeParams, ",")
	}
	d.line("function @f%d kind=%s name=%q qualname=%q%s%s%s span=%s",
		fn.ID, fn.Kind, fn.Name, fn.Qualname, parent, flags, typeParams, fn.Span)

	d.line("  entry=b%d", blockID(fn.Entry))
	for _, slot := range fn.Slots {
		param := ""
		if slot.Param != NoParam {
			param = " param=" + slot.Param.String()
		}
		hidden := ""
		if slot.Hidden {
			hidden = " hidden"
		}
		d.line("  slot %s %s %q %s%s%s span=%s",
			slotName(slot), slot.Kind, slot.Name, slot.Type, param, hidden, slot.Span)
	}
	if len(fn.Params) > 0 {
		names := make([]string, len(fn.Params))
		for i, slot := range fn.Params {
			names[i] = slotName(slot)
		}
		d.line("  params=%s", strings.Join(names, ","))
	}
	for _, region := range fn.Regions {
		d.line("  region r%d handler=b%d span=%s", region.ID, blockID(region.Handler), region.Span)
	}
	for _, block := range fn.Blocks {
		d.block(block)
	}
}

func (d *dumper) block(block *Block) {
	regions := ""
	if len(block.ExceptionRegions) > 0 {
		ids := make([]string, len(block.ExceptionRegions))
		for i, region := range block.ExceptionRegions {
			ids[i] = fmt.Sprintf("r%d", region.ID)
		}
		regions = " regions=" + strings.Join(ids, ",")
	}
	d.line("  block b%d %q span=%s%s", block.ID, block.Name, block.Span, regions)
	for _, instr := range block.Instructions {
		d.instruction(instr)
	}
}

func (d *dumper) instruction(instr *Instruction) {
	prefix := "    "
	if len(instr.Results) > 0 {
		prefix += strings.Join(valueNames(instr.Results), ",") + " = "
	}
	d.line("%s%s", prefix, d.instructionBody(instr))
}

func (d *dumper) instructionBody(instr *Instruction) string {
	op := instr.Op.String()
	switch instr.Op {
	case OpConst:
		return fmt.Sprintf("%s %s", op, literalString(instr.Literal))
	case OpLoadLocal, OpStoreLocal, OpDeleteLocal,
		OpLoadCell, OpStoreCell, OpDeleteCell,
		OpLoadFree, OpStoreFree, OpDeleteFree:
		return fmt.Sprintf("%s %s%s", op, slotName(instr.Slot), argsSuffix(instr.Args))
	case OpLoadGlobal, OpStoreGlobal, OpDeleteGlobal,
		OpLoadName, OpStoreName, OpDeleteName:
		return fmt.Sprintf("%s %q%s", op, instr.Name, argsSuffix(instr.Args))
	case OpLoadAttr, OpDeleteAttr:
		return fmt.Sprintf("%s %s %q", op, valueList(instr.Args), instr.Name)
	case OpStoreAttr:
		return fmt.Sprintf("%s %q %s", op, instr.Name, valueList(instr.Args))
	case OpLoadItem, OpStoreItem, OpDeleteItem:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpBuildSlice:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpBuildList, OpBuildTuple, OpBuildSet:
		return fmt.Sprintf("%s %s", op, itemList(instr.Items))
	case OpBuildMap:
		return fmt.Sprintf("%s %s", op, mapList(instr.Map))
	case OpListAppend, OpSetAdd:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpMapSet:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpUnary:
		return fmt.Sprintf("%s %s %s", op, UnaryOp(instr.Int), valueList(instr.Args))
	case OpBinary, OpInPlaceBinary:
		return fmt.Sprintf("%s %s %s", op, BinaryOp(instr.Int), valueList(instr.Args))
	case OpCompare:
		return fmt.Sprintf("%s %s %s", op, CompareOp(instr.Int), valueList(instr.Args))
	case OpTruth:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpCall:
		callee := "_"
		if len(instr.Args) > 0 && instr.Args[0] != nil {
			callee = valueName(instr.Args[0])
		}
		return fmt.Sprintf("%s callee=%s args=%s", op, callee, callList(instr.Call))
	case OpBuildString:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpFormattedValue:
		return fmt.Sprintf("%s %s conv=%d", op, valueList(instr.Args), instr.Int)
	case OpMakeFunction:
		return fmt.Sprintf("%s @f%d%s defaults=%s kwdefaults=%s annotations=%s",
			op, funcID(instr.Func), closureList(instr.Cells),
			valueList(instr.Defaults), valueList(instr.KwDefaults), valueList(instr.Annotations))
	case OpBuildClass:
		starred := ""
		if len(instr.Ints) > 0 {
			starred = fmt.Sprintf(" starred=%v", instr.Ints)
		}
		return fmt.Sprintf("%s @f%d name=%q%s bases=%s%s keywords=%s",
			op, funcID(instr.Func), instr.Name, closureList(instr.Cells),
			valueList(instr.Args), starred, callList(instr.Call))
	case OpMakeTypeAlias:
		return fmt.Sprintf("%s @f%d name=%q%s", op, funcID(instr.Func), instr.Name, closureList(instr.Cells))
	case OpStoreAnnotation:
		return fmt.Sprintf("%s %q %s", op, instr.Name, valueList(instr.Args))
	case OpGetIter:
		return fmt.Sprintf("%s %s async=%t", op, valueList(instr.Args), instr.Async)
	case OpIterNext:
		return fmt.Sprintf("%s %s async=%t", op, valueList(instr.Args), instr.Async)
	case OpUnpack:
		return fmt.Sprintf("%s %s before=%d after=%d star=%d", op, valueList(instr.Args), intAt(instr.Ints, 0), intAt(instr.Ints, 1), intAt(instr.Ints, 2))
	case OpYield:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpYieldFrom:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpAwait:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpImport:
		return fmt.Sprintf("%s %s", op, importList(instr.Imports))
	case OpImportStar:
		return fmt.Sprintf("%s %q level=%d", op, instr.Name, instr.Int)
	case OpRaise:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpReraise:
		if len(instr.Args) == 0 {
			return op
		}
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpCatch:
		return op
	case OpPushExcept:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpPopExcept:
		return op
	case OpSplitExceptionGroup:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpMergeExceptionGroup:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpMatchException:
		return fmt.Sprintf("%s %s -> %s", op, valueList(instr.Args), blockList(instr.Blocks))
	case OpMatchPattern:
		return fmt.Sprintf("%s %s pattern=%s -> %s",
			op, valueList(instr.Args), patternString(instr.Pattern), blockList(instr.Blocks))
	case OpWithEnter:
		return fmt.Sprintf("%s %s async=%t", op, valueList(instr.Args), instr.Async)
	case OpWithExit:
		return fmt.Sprintf("%s %s async=%t", op, valueList(instr.Args), instr.Async)
	case OpJump:
		return fmt.Sprintf("%s -> %s", op, blockList(instr.Blocks))
	case OpBranch:
		return fmt.Sprintf("%s %s -> %s", op, valueList(instr.Args), blockList(instr.Blocks))
	case OpReturn:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	case OpUnreachable:
		return op
	default:
		return fmt.Sprintf("%s %s", op, valueList(instr.Args))
	}
}

func literalString(lit Literal) string {
	if lit.Raw != "" {
		return lit.Type.String() + " raw=" + strconv.Quote(lit.Raw)
	}
	switch lit.Type {
	case NoneType:
		return "None"
	case BoolType:
		return strconv.FormatBool(lit.Bool)
	case IntType:
		if lit.Int == nil {
			return "Int(<nil>)"
		}
		return "Int " + lit.Int.String()
	case FloatType:
		return "Float " + strconv.FormatFloat(lit.Float, 'g', -1, 64)
	case ComplexType:
		return "Complex " + strconv.FormatComplex(lit.Complex, 'g', -1, 128)
	case StrType:
		return "Str " + strconv.Quote(lit.Str)
	case BytesType:
		return "Bytes " + strconv.Quote(string(lit.Bytes))
	case UnboundType:
		return "Unbound"
	case EllipsisType:
		return "Ellipsis"
	default:
		return lit.Type.String()
	}
}

func argsSuffix(args []*Value) string {
	if len(args) == 0 {
		return ""
	}
	return " " + valueList(args)
}

func valueList(values []*Value) string {
	if len(values) == 0 {
		return "[]"
	}
	names := valueNames(values)
	return "[" + strings.Join(names, ",") + "]"
}

func valueNames(values []*Value) []string {
	out := make([]string, len(values))
	for i, value := range values {
		if value == nil {
			out[i] = "_"
			continue
		}
		out[i] = valueName(value)
	}
	return out
}

func valueName(value *Value) string { return fmt.Sprintf("v%d", value.ID) }
func slotName(slot *Slot) string {
	if slot == nil {
		return "_"
	}
	return fmt.Sprintf("s%d", slot.ID)
}
func blockID(block *Block) int {
	if block == nil {
		return -1
	}
	return block.ID
}
func funcID(fn *Function) int {
	if fn == nil {
		return -1
	}
	return fn.ID
}

func blockList(blocks []*Block) string {
	names := make([]string, len(blocks))
	for i, block := range blocks {
		names[i] = fmt.Sprintf("b%d", blockID(block))
	}
	return strings.Join(names, " ")
}

func itemList(items []Item) string {
	parts := make([]string, len(items))
	for i, item := range items {
		if item.Starred {
			parts[i] = "*" + valueName(item.Value)
		} else {
			parts[i] = valueName(item.Value)
		}
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func mapList(items []MapItem) string {
	parts := make([]string, len(items))
	for i, item := range items {
		if item.Unpack {
			parts[i] = "**" + valueName(item.Value)
		} else {
			parts[i] = valueName(item.Key) + ":" + valueName(item.Value)
		}
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func callList(args []CallArg) string {
	parts := make([]string, len(args))
	for i, arg := range args {
		switch arg.Kind {
		case StarArg:
			parts[i] = "*" + valueName(arg.Value)
		case KeywordArg:
			parts[i] = arg.Name + "=" + valueName(arg.Value)
		case DoubleStarArg:
			parts[i] = "**" + valueName(arg.Value)
		default:
			parts[i] = valueName(arg.Value)
		}
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func importList(specs []ImportSpec) string {
	parts := make([]string, len(specs))
	for i, spec := range specs {
		name := spec.Module
		if spec.Name != "" {
			if name != "" {
				name += "."
			}
			name += spec.Name
		}
		if spec.Level > 0 {
			name = strings.Repeat(".", spec.Level) + name
		}
		parts[i] = name
		if spec.AsName != "" {
			parts[i] += " as " + spec.AsName
		}
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func closureList(cells []ClosureCell) string {
	if len(cells) == 0 {
		return " []"
	}
	parts := make([]string, len(cells))
	for i, cell := range cells {
		parts[i] = cell.Name + "=" + slotName(cell.Slot)
	}
	return " [" + strings.Join(parts, ",") + "]"
}

func patternString(pattern *Pattern) string {
	if pattern == nil {
		return "<nil>"
	}
	switch pattern.Kind {
	case PatternValue:
		return "value(" + valueName(pattern.Value) + ")"
	case PatternSingleton:
		if pattern.Type == BoolType {
			return "singleton(" + strconv.FormatBool(pattern.Bool) + ")"
		}
		return "singleton(None)"
	case PatternSequence:
		return "sequence(" + patternsString(pattern.Patterns) + ")"
	case PatternOr:
		return "or(" + patternsString(pattern.Patterns) + ")"
	case PatternStar:
		return "star(" + captureString(pattern.Capture) + ")"
	case PatternAs:
		if pattern.Capture != nil {
			return "as(" + patternsString(pattern.Patterns) + "->" + captureString(pattern.Capture) + ")"
		}
		return "as()"
	case PatternMapping:
		return "mapping(" + valueList(pattern.Keys) + "," + patternsString(pattern.Patterns) + ",rest=" + captureString(pattern.Rest) + ")"
	case PatternClass:
		return "class(" + valueName(pattern.Class) + "," + patternsString(pattern.Patterns) + ")"
	default:
		return pattern.Kind.String()
	}
}

func patternsString(patterns []*Pattern) string {
	parts := make([]string, len(patterns))
	for i, pattern := range patterns {
		parts[i] = patternString(pattern)
	}
	return strings.Join(parts, ",")
}

func captureString(capture *Capture) string {
	if capture == nil || capture.Name == "" {
		return "_"
	}
	return capture.Store.String() + ":" + capture.Name + "=" + slotName(capture.Slot)
}

func intAt(values []int, i int) int {
	if i < len(values) {
		return values[i]
	}
	return 0
}
