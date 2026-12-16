package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// emitOpenBuiltin lowers open(file, mode="r", buffering=-1, encoding=None,
// errors=None). Keyword and positional forms are accepted for file, mode,
// encoding and errors. Unsupported keyword parameters (newline, closefd,
// opener, or any unknown name) are rejected explicitly at compile time.
func (e *emitter) emitOpenBuiltin(instr *ir.Instruction) error {
	var pathVal, modeVal, encVal, errVal *ir.Value
	seen := map[string]bool{}
	assign := func(name string, value *ir.Value) error {
		if seen[name] {
			return fmt.Errorf("native: open() got multiple values for argument %q", name)
		}
		seen[name] = true
		switch name {
		case "file":
			pathVal = value
		case "mode":
			modeVal = value
		case "encoding":
			encVal = value
		case "errors":
			errVal = value
		}
		return nil
	}
	posIndex := 0
	for _, arg := range instr.Call {
		switch arg.Kind {
		case ir.PositionalArg:
			switch posIndex {
			case 0:
				if err := assign("file", arg.Value); err != nil {
					return err
				}
			case 1:
				if err := assign("mode", arg.Value); err != nil {
					return err
				}
			case 2:
				if !isMinusOneConstant(arg.Value) {
					return fmt.Errorf("native: open() buffering argument is not supported yet")
				}
			case 3:
				if err := assign("encoding", arg.Value); err != nil {
					return err
				}
			case 4:
				if err := assign("errors", arg.Value); err != nil {
					return err
				}
			default:
				return fmt.Errorf("native: open() with %d positional arguments is not supported yet", posIndex+1)
			}
			posIndex++
		case ir.KeywordArg:
			switch arg.Name {
			case "file", "mode", "encoding", "errors":
				if err := assign(arg.Name, arg.Value); err != nil {
					return err
				}
			case "buffering":
				if !isMinusOneConstant(arg.Value) {
					return fmt.Errorf("native: open() buffering argument is not supported yet")
				}
			case "newline", "closefd", "opener":
				return fmt.Errorf("native: open() keyword argument %q is not supported yet", arg.Name)
			default:
				return fmt.Errorf("native: open() keyword argument %q is not supported yet", arg.Name)
			}
		case ir.StarArg, ir.DoubleStarArg:
			return fmt.Errorf("native: open() with starred arguments is not supported yet")
		}
	}
	if pathVal == nil {
		return fmt.Errorf("native: open() missing required argument 'file'")
	}
	e.markPlatform()
	path, err := e.value(pathVal)
	if err != nil {
		return err
	}
	mode := fmt.Sprintf("%d", tagNone)
	if modeVal != nil {
		mode, err = e.value(modeVal)
		if err != nil {
			return err
		}
	} else {
		mode = e.taggedString("r")
	}
	encoding := fmt.Sprintf("%d", tagNone)
	if encVal != nil {
		encoding, err = e.value(encVal)
		if err != nil {
			return err
		}
	}
	errors := fmt.Sprintf("%d", tagNone)
	if errVal != nil {
		errors, err = e.value(errVal)
		if err != nil {
			return err
		}
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_open_file(i64 %s, i64 %s, i64 %s, i64 %s)",
		path, mode, encoding, errors))
	return nil
}

func isMinusOneConstant(value *ir.Value) bool {
	if value == nil || value.Def == nil || value.Def.Op != ir.OpConst {
		return false
	}
	lit := value.Def.Literal
	if lit.Type != ir.IntType {
		return false
	}
	text := lit.Raw
	if lit.Int != nil {
		text = lit.Int.String()
	}
	return text == "-1"
}

// emitPrintEnhanced lowers print(*objects, sep=' ', end='\n', file=None,
// flush=False). Positional behavior is unchanged; sep/end/file/flush are real
// keyword parameters. Default output writes through scute_rt_write_raw, while
// an explicit file object writes through the file system or an arbitrary
// object's write method.
func (e *emitter) emitPrintEnhanced(instr *ir.Instruction) error {
	var positional []*ir.Value
	var sepVal, endVal, fileVal, flushVal *ir.Value
	seen := map[string]bool{}
	for _, arg := range instr.Call {
		switch arg.Kind {
		case ir.PositionalArg:
			positional = append(positional, arg.Value)
		case ir.KeywordArg:
			if seen[arg.Name] {
				return fmt.Errorf("native: print() got multiple values for keyword argument %q", arg.Name)
			}
			seen[arg.Name] = true
			switch arg.Name {
			case "sep":
				sepVal = arg.Value
			case "end":
				endVal = arg.Value
			case "file":
				fileVal = arg.Value
			case "flush":
				flushVal = arg.Value
			default:
				return fmt.Errorf("native: print() keyword argument %q is not supported yet", arg.Name)
			}
		case ir.StarArg, ir.DoubleStarArg:
			return fmt.Errorf("native: print() with starred arguments is not supported yet")
		}
	}
	file := fmt.Sprintf("%d", tagNone)
	var err error
	if fileVal != nil {
		file, err = e.value(fileVal)
		if err != nil {
			return err
		}
	}
	var sep, end string
	if sepVal != nil {
		raw, err := e.value(sepVal)
		if err != nil {
			return err
		}
		sep = e.temp()
		e.line("  %s = call i64 @scute_print_check_str(i64 %s, ptr %s)",
			sep, raw, e.str("TypeError: sep must be None or a string"))
	} else {
		sep = e.taggedString(" ")
	}
	if endVal != nil {
		raw, err := e.value(endVal)
		if err != nil {
			return err
		}
		end = e.temp()
		e.line("  %s = call i64 @scute_print_check_str(i64 %s, ptr %s)",
			end, raw, e.str("TypeError: end must be None or a string"))
	} else {
		end = e.taggedString("\n")
	}
	for i, value := range positional {
		if i > 0 {
			e.line("  %s = call i64 @scute_print_target(i64 %s, i64 %s)",
				e.temp(), file, sep)
		}
		rendered, err := e.value(value)
		if err != nil {
			return err
		}
		str := e.temp()
		e.line("  %s = call i64 @scute_str_value(i64 %s, i64 0)", str, rendered)
		e.line("  %s = call i64 @scute_print_target(i64 %s, i64 %s)",
			e.temp(), file, str)
	}
	e.line("  %s = call i64 @scute_print_target(i64 %s, i64 %s)",
		e.temp(), file, end)
	if flushVal != nil {
		raw, err := e.value(flushVal)
		if err != nil {
			return err
		}
		truth := e.temp()
		e.line("  %s = call i64 @scute_truth_value(i64 %s)", truth, raw)
		cond := e.temp()
		e.line("  %s = icmp ne i64 %s, 0", cond, truth)
		doFlush := e.label("print_flush")
		afterFlush := e.label("print_flushed")
		e.line("  br i1 %s, label %%%s, label %%%s", cond, doFlush, afterFlush)
		e.line("%s:", doFlush)
		e.line("  %s = call i64 @scute_print_flush(i64 %s)", e.temp(), file)
		e.line("  br label %%%s", afterFlush)
		e.line("%s:", afterFlush)
	}
	e.assign(instr, fmt.Sprintf("i64 %d", tagNone))
	return nil
}
