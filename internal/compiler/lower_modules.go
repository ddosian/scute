package compiler

import (
	"sort"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/semantic"
	"github.com/ddosian/scute/internal/source"
)

// moduleSource is one analysed module ready for lowering. The entry module is
// named "__main__"; imported local, package and pure-Python built-in modules
// keep their import name.
type moduleSource struct {
	name string
	file *source.File
	mod  *ast.Module
	info *semantic.Info
	// isPackage marks packages. A namespace package has no source file or AST:
	// it is a directory portion with no __init__.py, so its body is empty.
	isPackage   bool
	packageDir  string
	packageDirs []string
	globals     map[string]bool
	exports     []string
	hasAll      bool
	all         []string
}

// lowerProgramModules lowers modules into one IR program. The first module is
// the entry module; the remaining modules are importable from it.
func lowerProgramModules(modules []moduleSource) (prog *ir.Program, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if failure, ok := recovered.(loweringFailure); ok {
				prog = nil
				err = failure
				return
			}
			panic(recovered)
		}
	}()
	if len(modules) == 0 {
		return nil, loweringFailure("no modules to lower")
	}
	l := &lowerer{
		prog:       &ir.Program{},
		units:      make(map[ast.Node]*ir.Function),
		slots:      make(map[*semantic.Scope]*scopeSlots),
		nextValue:  1,
		nextSlot:   1,
		nextBlock:  1,
		nextFunc:   1,
		nextRegion: 1,
	}
	for index, unit := range modules {
		l.file = unit.file
		l.info = unit.info
		l.moduleName = unit.name
		l.moduleGlobals = unit.globals
		if l.moduleGlobals == nil {
			l.moduleGlobals = moduleGlobals(unit.info, nil)
		}
		exports := unit.exports
		if exports == nil {
			exports = moduleExports(l.moduleGlobals)
		}
		var module *ir.Function
		if unit.mod == nil {
			// A namespace package has no __init__.py. It still owns a module
			// unit so the backend can create its module object (with __path__)
			// and keep the once-only initialization contract uniform.
			module = l.emptyModuleUnit(unit.name)
		} else {
			name := "<module>"
			qualname := "<module>"
			if index > 0 {
				qualname = unit.name
			}
			module = l.newUnit(nil, ir.ModuleUnit, name, qualname, unit.mod.Span(), unit.info.Module, nil, false)
			ctx := l.unitContextWithEntry(module, unit.info.Module)
			l.lowerStmts(ctx, unit.mod.Body)
			if ctx.block != nil {
				l.terminateReturn(ctx, nil)
			}
		}
		if index == 0 {
			l.prog.Module = module
		}
		packagePaths := append([]string(nil), unit.packageDirs...)
		if len(packagePaths) == 0 && unit.packageDir != "" {
			packagePaths = append(packagePaths, unit.packageDir)
		}
		info := ir.ModuleInfo{
			Name:         unit.name,
			Function:     module,
			Exports:      exports,
			IsPackage:    unit.isPackage,
			PackagePath:  unit.packageDir,
			PackagePaths: packagePaths,
			HasAll:       unit.hasAll,
			All:          append([]string(nil), unit.all...),
		}
		if unit.file != nil {
			info.File = unit.file.Name()
			info.LineStarts = unit.file.LineStarts()
		}
		l.prog.Modules = append(l.prog.Modules, info)
	}
	return l.prog, nil
}

// emptyModuleUnit builds the module unit for a namespace package: a single
// entry block that returns None. It bypasses newUnit because a namespace
// package has no semantic scope or AST to derive slots from.
func (l *lowerer) emptyModuleUnit(qualname string) *ir.Function {
	fn := &ir.Function{
		ID:       l.nextFunc,
		Name:     "<module>",
		Qualname: qualname,
		Kind:     ir.ModuleUnit,
	}
	l.nextFunc++
	l.prog.Functions = append(l.prog.Functions, fn)
	block := &ir.Block{ID: l.nextBlock, Name: "entry", Function: fn}
	l.nextBlock++
	fn.Blocks = []*ir.Block{block}
	fn.Entry = block
	block.Instructions = []*ir.Instruction{{Op: ir.OpReturn}}
	return fn
}

// moduleGlobals returns the set of names a module keeps in global slots:
// module-level bindings, names declared global anywhere in the module, and
// names brought in by from-import *. Names outside this set stay bare so
// builtin lookups keep working in every module.
func moduleGlobals(info *semantic.Info, extra []string) map[string]bool {
	globals := map[string]bool{"__name__": true}
	if info != nil && info.Module != nil {
		for name := range info.Module.Bindings {
			globals[name] = true
		}
	}
	for _, name := range extra {
		globals[name] = true
	}
	return globals
}

func moduleGlobalsForAST(info *semantic.Info, mod *ast.Module, extra []string) map[string]bool {
	globals := moduleGlobals(info, extra)
	if mod == nil {
		return globals
	}
	ast.Walk(mod, func(node ast.Node) bool {
		if decl, ok := node.(*ast.Global); ok {
			for _, name := range decl.Names {
				globals[name] = true
			}
		}
		return true
	})
	return globals
}

func moduleExports(globals map[string]bool) []string {
	exports := make([]string, 0, len(globals))
	for name := range globals {
		if name != "__name__" {
			exports = append(exports, name)
		}
	}
	sort.Strings(exports)
	return exports
}

// globalKey maps a module-level name to the IR global slot it uses. The entry
// module keeps bare names; imported modules namespace their globals.
func (l *lowerer) globalKey(name string) string {
	if !l.moduleGlobals[name] {
		return name
	}
	return ir.ModuleGlobalName(l.moduleName, name)
}
