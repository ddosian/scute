package compiler

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/semantic"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/internal/stdlib"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// Import diagnostic codes. They are part of Scute's user-facing interface.
const (
	// CodeModuleNotFound reports an import of a module that is not a local .py
	// file on the configured search path.
	CodeModuleNotFound diagnostics.Code = "IMP001"
	// CodeCircularImport reports a static import cycle.
	CodeCircularImport diagnostics.Code = "IMP002"
	// CodeImportUnsupported reports an import form reserved for P7.29.
	CodeImportUnsupported diagnostics.Code = "IMP003"
	// CodeImportNameNotFound reports a from-import of a name the local module
	// does not define.
	CodeImportNameNotFound diagnostics.Code = "IMP004"
)

// moduleUnit is a module in the import graph. Built-in modules have no source
// file or AST and are not lowered into IR; the native emitter provides their
// objects and functions.
type moduleUnit struct {
	name    string
	file    *source.File
	mod     *ast.Module
	info    *semantic.Info
	builtin bool
	stars   []string
	globals map[string]bool
	exports []string
}

func (u *moduleUnit) finish() {
	u.globals = moduleGlobalsForAST(u.info, u.mod, u.stars)
	u.exports = moduleExports(u.globals)
}

func (u *moduleUnit) hasExport(name string) bool {
	if name == "__name__" || name == "__file__" || name == "__doc__" {
		return true
	}
	for _, exported := range u.exports {
		if exported == name {
			return true
		}
	}
	return false
}

// moduleLoader resolves local imports, compiles every reachable module once and
// records module-resolution diagnostics.
type moduleLoader struct {
	ctx    context.Context
	driver *Driver
	dirs   []string

	units  []*moduleUnit
	byName map[string]*moduleUnit

	state map[string]importState
	stack []string

	diags []diagnostics.Diagnostic
}

type importState uint8

const (
	importUnseen importState = iota
	importLoading
	importDone
)

// loadModuleGraph compiles the entry module's local import graph. The entry
// module is first in the returned slice. Diagnostics are user-facing errors;
// the returned error is reserved for operational failures such as a cancelled
// context.
func (d *Driver) loadModuleGraph(ctx context.Context, opts Options, res Result) ([]*moduleUnit, []diagnostics.Diagnostic, error) {
	loader := &moduleLoader{
		ctx:    ctx,
		driver: d,
		dirs:   moduleSearchPath(opts),
		byName: make(map[string]*moduleUnit),
		state:  make(map[string]importState),
	}
	main := &moduleUnit{name: "__main__", file: res.File, mod: res.AST, info: res.Semantic}
	loader.units = append(loader.units, main)
	loader.byName[main.name] = main
	loader.state[main.name] = importLoading
	loader.stack = append(loader.stack, main.name)
	loader.walk(main)
	main.finish()
	loader.state[main.name] = importDone
	loader.stack = loader.stack[:0]
	if err := ctx.Err(); err != nil {
		return nil, loader.diags, err
	}
	return loader.units, loader.diags, nil
}

// moduleSearchPath returns the local module directories: the entry source's
// directory first, then the explicit Options.SearchPaths entries.
func moduleSearchPath(opts Options) []string {
	var dirs []string
	dir := filepath.Dir(opts.Filename)
	if opts.Filename == "" || opts.Filename == "<stdin>" {
		dir = "."
	}
	dirs = append(dirs, dir)
	dirs = append(dirs, opts.SearchPaths...)
	seen := make(map[string]bool, len(dirs))
	unique := dirs[:0]
	for _, candidate := range dirs {
		if candidate == "" {
			continue
		}
		clean := filepath.Clean(candidate)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		unique = append(unique, clean)
	}
	return unique
}

func (l *moduleLoader) addDiag(unit *moduleUnit, r source.Range, code diagnostics.Code, format string, args ...any) {
	l.diags = append(l.diags, diagnostics.Diagnostic{
		Filename: unit.file.Name(),
		Severity: diagnostics.SeverityError,
		Code:     code,
		Message:  fmt.Sprintf(format, args...),
		Span:     unit.file.DiagnosticSpan(r),
	})
}

// walk visits every import statement in unit, including imports nested inside
// functions, and loads each simple local module once.
func (l *moduleLoader) walk(unit *moduleUnit) {
	ast.Walk(unit.mod, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Import:
			for _, alias := range n.Names {
				if strings.Contains(alias.Name, ".") {
					l.addDiag(unit, alias.Span(), CodeImportUnsupported,
						"importing submodule %q is not supported yet (P7.29)", alias.Name)
					continue
				}
				l.load(unit, alias.Name, alias.Span())
			}
		case *ast.ImportFrom:
			if n.Level > 0 {
				l.addDiag(unit, n.Span(), CodeImportUnsupported,
					"relative imports are not supported yet (P7.29)")
				return true
			}
			if n.Module == "" {
				l.addDiag(unit, n.Span(), CodeImportUnsupported,
					"relative imports are not supported yet (P7.29)")
				return true
			}
			if strings.Contains(n.Module, ".") {
				l.addDiag(unit, n.Span(), CodeImportUnsupported,
					"importing from package %q is not supported yet (P7.29)", n.Module)
				return true
			}
			target := l.load(unit, n.Module, n.Span())
			if target == nil {
				return true
			}
			for _, alias := range n.Names {
				if alias.Name == "*" {
					if target.builtin {
						l.addDiag(unit, alias.Span(), CodeImportUnsupported,
							"star import from built-in module %q is not supported yet", n.Module)
						continue
					}
					for _, name := range target.exports {
						if !strings.HasPrefix(name, "_") {
							unit.stars = append(unit.stars, name)
						}
					}
					continue
				}
				if !target.hasExport(alias.Name) {
					kind := "local module"
					if target.builtin {
						kind = "built-in module"
					}
					l.addDiag(unit, alias.Span(), CodeImportNameNotFound,
						"cannot import name %q from %s %q", alias.Name, kind, n.Module)
				}
			}
		}
		return true
	})
}

// load resolves one module name. It returns nil when resolution failed and a
// diagnostic was recorded.
func (l *moduleLoader) load(from *moduleUnit, name string, span source.Range) *moduleUnit {
	switch l.state[name] {
	case importLoading:
		chain := append(append([]string{}, l.stack...), name)
		l.addDiag(from, span, CodeCircularImport,
			"circular import detected: %s", strings.Join(chain, " -> "))
		return nil
	case importDone:
		return l.byName[name]
	}

	if mod, ok := stdlib.Lookup(name); ok {
		unit := &moduleUnit{
			name:    mod.Name,
			builtin: true,
			exports: mod.Exports(),
		}
		l.byName[name] = unit
		l.state[name] = importDone
		return unit
	}

	path, ok := l.find(name)
	if !ok {
		dirs := strings.Join(l.dirs, ", ")
		l.addDiag(from, span, CodeModuleNotFound,
			"cannot find module %q (searched: %s); it is not in the documented standard-library subset (P7.30)",
			name, dirs)
		l.state[name] = importDone
		return nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		l.addDiag(from, span, CodeModuleNotFound, "cannot read local module %q: %v", name, err)
		l.state[name] = importDone
		return nil
	}

	l.state[name] = importLoading
	l.stack = append(l.stack, name)
	res, err := l.driver.frontend(l.ctx, Options{Filename: path, Source: data})
	if err != nil {
		l.stack = l.stack[:len(l.stack)-1]
		l.state[name] = importDone
		return nil
	}
	l.diags = append(l.diags, res.Diagnostics...)
	if res.HasErrors() || res.AST == nil || res.Semantic == nil {
		l.stack = l.stack[:len(l.stack)-1]
		l.state[name] = importDone
		return nil
	}

	unit := &moduleUnit{
		name: name,
		file: res.File,
		mod:  res.AST,
		info: res.Semantic,
	}
	l.units = append(l.units, unit)
	l.byName[name] = unit
	l.walk(unit)
	unit.finish()
	l.stack = l.stack[:len(l.stack)-1]
	l.state[name] = importDone
	return unit
}

// find locates name.py on the local search path.
func (l *moduleLoader) find(name string) (string, bool) {
	for _, dir := range l.dirs {
		path := filepath.Join(dir, name+".py")
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		return path, true
	}
	return "", false
}

// moduleSources converts the loaded graph into lowering inputs. The entry
// module comes first.
func moduleSources(units []*moduleUnit) []moduleSource {
	sources := make([]moduleSource, len(units))
	for i, unit := range units {
		sources[i] = moduleSource{
			name:    unit.name,
			file:    unit.file,
			mod:     unit.mod,
			info:    unit.info,
			globals: unit.globals,
			exports: unit.exports,
		}
	}
	return sources
}
