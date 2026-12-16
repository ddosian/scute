package compiler

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/literal"
	"github.com/ddosian/scute/internal/native"
	"github.com/ddosian/scute/internal/semantic"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/internal/stdlib"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// Import diagnostic codes. They are part of Scute's user-facing interface.
const (
	// CodeModuleNotFound reports an import of a module or package that is not
	// on the configured search path.
	CodeModuleNotFound diagnostics.Code = "IMP001"
	// CodeCircularImport reports a static import cycle.
	CodeCircularImport diagnostics.Code = "IMP002"
	// CodeImportUnsupported reports an import form Scute does not implement.
	CodeImportUnsupported diagnostics.Code = "IMP003"
	// CodeImportNameNotFound reports a from-import of a name the local module or
	// package does not define.
	CodeImportNameNotFound diagnostics.Code = "IMP004"
	// CodeRelativeImport reports a relative import that cannot be resolved from
	// the importing module's package.
	CodeRelativeImport diagnostics.Code = "IMP005"
	// CodeNativeExtensionUnsupported reports an import that resolves only to a
	// native extension module (.so/.pyd/.dylib). Scute has no native extension
	// boundary yet (Phase 11 P11.04), so the module is reported as present but
	// unsupported rather than missing.
	CodeNativeExtensionUnsupported diagnostics.Code = "IMP006"
	// CodeImportAllNotFound reports a star import from a module whose static
	// __all__ names an export the module does not define.
	CodeImportAllNotFound diagnostics.Code = "IMP007"
)

// moduleUnit is a module or package in the import graph. Native built-in
// modules have no source file or AST and are not lowered; the native emitter
// provides their objects and functions. Pure-Python built-in modules are
// compiled from embedded source but stay marked builtin so they keep the
// built-in-module import rules. A namespace package is a directory without
// __init__.py: it has no source or AST either, but it is a real module object
// with an empty body and a __path__.
type moduleUnit struct {
	name      string
	file      *source.File
	mod       *ast.Module
	info      *semantic.Info
	builtin   bool
	isPackage bool
	// packageDir is the primary directory searched for submodules. It is the
	// only entry of a regular package's __path__; for a multi-portion PEP 420
	// namespace package it is the first portion in search-path order. The
	// native backend currently renders only this primary directory in
	// __path__; compiler-side resolution uses packageDirs to search every
	// portion.
	packageDir string
	// packageDirs lists every directory that may contain a package's
	// submodules, in search-path order. Regular packages have one entry;
	// multi-portion namespace packages have one entry per portion.
	packageDirs []string
	namespace   bool
	stars       []string
	globals     map[string]bool
	exports     []string
	// hasAll and all record a module-level __all__ statically assigned to a
	// list or tuple of string literals. allSpans gives each name's source
	// range so a missing __all__ name can be diagnosed at its definition.
	hasAll   bool
	all      []string
	allSpans []source.Range
}

func (u *moduleUnit) finish() {
	u.globals = moduleGlobalsForAST(u.info, u.mod, u.stars)
	u.exports = moduleExports(u.globals)
	u.all, u.allSpans, u.hasAll = staticModuleAll(u.mod)
}

// staticModuleAll returns the names in a module-level __all__ assignment when
// every top-level assignment to __all__ is a list or tuple of string literals.
// A later dynamic assignment invalidates the static view so the module falls
// back to the default public-name star-import behavior.
func staticModuleAll(mod *ast.Module) ([]string, []source.Range, bool) {
	if mod == nil {
		return nil, nil, false
	}
	var names []string
	var spans []source.Range
	found := false
	record := func(value ast.Expr) {
		parsed, parsedSpans, ok := staticStringSequence(value)
		if !ok {
			names, spans, found = nil, nil, false
			return
		}
		names, spans, found = parsed, parsedSpans, true
	}
	for _, stmt := range mod.Body {
		switch s := stmt.(type) {
		case *ast.Assign:
			for _, target := range s.Targets {
				if name, ok := target.(*ast.Name); ok && name.ID == "__all__" {
					record(s.Value)
				}
			}
		case *ast.AnnAssign:
			if name, ok := s.Target.(*ast.Name); ok && name.ID == "__all__" && s.Value != nil {
				record(s.Value)
			}
		}
	}
	if !found {
		return nil, nil, false
	}
	return names, spans, true
}

// staticStringSequence extracts a list or tuple of string literals. Values are
// decoded through the shared literal decoder so prefixes and escapes match
// runtime string construction.
func staticStringSequence(expr ast.Expr) ([]string, []source.Range, bool) {
	var elts []ast.Expr
	switch value := expr.(type) {
	case *ast.List:
		elts = value.Elts
	case *ast.Tuple:
		elts = value.Elts
	default:
		return nil, nil, false
	}
	names := make([]string, 0, len(elts))
	spans := make([]source.Range, 0, len(elts))
	for _, elt := range elts {
		constant, ok := elt.(*ast.Constant)
		if !ok || constant.Kind != ast.Str {
			return nil, nil, false
		}
		names = append(names, literal.DecodeString(constant.Text))
		spans = append(spans, constant.Span())
	}
	return names, spans, true
}

func (u *moduleUnit) hasExport(name string) bool {
	if name == "__name__" || name == "__file__" || name == "__doc__" || name == "__path__" {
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

	// dynamicImports records that some __import__ or importlib.import_module
	// call has a non-literal module name. After the static graph is walked,
	// all embedded pure-Python built-in modules are compiled into the artifact
	// so the runtime dispatcher can resolve any built-in module name.
	dynamicImports bool

	// target is the canonical executable target name used in diagnostics such
	// as IMP006. Empty means the host target.
	target string

	// nativeBindings records FFI-backed built-in modules reachable from the
	// program so the backend links loader support only when needed.
	nativeBindings map[string]bool

	// nativeModules records non-pure-Python built-in modules reachable from
	// the program (including through dynamic imports) so the backend can gate
	// target support such as libm linking.
	nativeModules map[string]bool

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
func (d *Driver) loadModuleGraph(ctx context.Context, opts Options, res Result) ([]*moduleUnit, []string, []string, []diagnostics.Diagnostic, error) {
	targetName := opts.Target
	if targetName == "" {
		targetName = native.HostTarget().String()
	}
	loader := &moduleLoader{
		ctx:            ctx,
		driver:         d,
		dirs:           moduleSearchPath(opts),
		byName:         make(map[string]*moduleUnit),
		state:          make(map[string]importState),
		target:         targetName,
		nativeBindings: make(map[string]bool),
		nativeModules:  make(map[string]bool),
	}
	main := &moduleUnit{name: "__main__", file: res.File, mod: res.AST, info: res.Semantic}
	loader.units = append(loader.units, main)
	loader.byName[main.name] = main
	loader.state[main.name] = importLoading
	loader.stack = append(loader.stack, main.name)
	main.finish()
	loader.walk(main)
	if loader.dynamicImports {
		loader.loadDynamicBuiltinModules(main)
		// A runtime dynamic import may name any FFI-backed built-in binding or
		// native built-in module, so include them whenever the artifact has a
		// dynamic import dispatcher that could reach one.
		for _, mod := range stdlib.Modules() {
			if mod.RequiresFFI {
				loader.nativeBindings[mod.Name] = true
			}
			if !mod.PurePython {
				loader.nativeModules[mod.Name] = true
			}
		}
	}
	main.finish()
	loader.state[main.name] = importDone
	loader.stack = loader.stack[:0]
	if err := ctx.Err(); err != nil {
		return nil, nil, nil, loader.diags, err
	}
	var bindings []string
	var nativeModules []string
	for _, mod := range stdlib.Modules() {
		if mod.RequiresFFI && loader.nativeBindings[mod.Name] {
			bindings = append(bindings, mod.Name)
		}
		if !mod.PurePython && loader.nativeModules[mod.Name] {
			nativeModules = append(nativeModules, mod.Name)
		}
	}
	return loader.units, bindings, nativeModules, loader.diags, nil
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

// librarySearchPaths cleans and deduplicates the explicit native FFI library
// roots. Order is preserved so CLI flags take precedence over environment
// entries; non-existent roots are kept so the runtime loader can report them
// in a catchable ImportError rather than silently ignoring them.
func librarySearchPaths(opts Options) []string {
	seen := make(map[string]bool, len(opts.LibraryPaths))
	out := make([]string, 0, len(opts.LibraryPaths))
	for _, root := range opts.LibraryPaths {
		if root == "" {
			continue
		}
		clean := filepath.Clean(root)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	return out
}

func (l *moduleLoader) addDiag(unit *moduleUnit, r source.Range, code diagnostics.Code, format string, args ...any) {
	l.addDiagNotes(unit, r, code, fmt.Sprintf(format, args...), nil)
}

func (l *moduleLoader) addDiagNotes(unit *moduleUnit, r source.Range, code diagnostics.Code, message string, notes []diagnostics.Note) {
	l.diags = append(l.diags, diagnostics.Diagnostic{
		Filename: unit.file.Name(),
		Severity: diagnostics.SeverityError,
		Code:     code,
		Message:  message,
		Span:     unit.file.DiagnosticSpan(r),
		Notes:    notes,
	})
}

// walk visits every import statement in unit, including imports nested inside
// functions, and loads each reachable local module and package once. Relative
// imports are resolved against the unit's package and rewritten to absolute
// names so lowering and code generation never need source paths.
func (l *moduleLoader) walk(unit *moduleUnit) {
	ast.Walk(unit.mod, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Import:
			for _, alias := range n.Names {
				l.load(unit, alias.Name, alias.Span())
			}
		case *ast.ImportFrom:
			l.walkImportFrom(unit, n)
		case *ast.Call:
			l.walkDynamicImportCall(unit, n)
		}
		return true
	})
}

// walkDynamicImportCall statically discovers literal targets of
// __import__("name") and importlib.import_module("name", package) calls so the
// native artifact contains their modules. Runtime dynamic names still go
// through the generated import dispatcher, which only resolves modules compiled
// into the artifact plus built-in modules and raises ModuleNotFoundError for
// anything else.
func (l *moduleLoader) walkDynamicImportCall(unit *moduleUnit, call *ast.Call) {
	// Embedded pure-Python modules (notably importlib itself) delegate to
	// __import__ with a runtime name internally. Their private helper call is
	// not user dynamic-import demand and must not pull every pure built-in
	// module into every artifact that merely imports importlib.
	if unit.builtin {
		return
	}
	span := call.Span()
	switch fn := call.Func.(type) {
	case *ast.Name:
		if fn.ID != "__import__" {
			return
		}
		name, ok := l.dynamicImportNameArgument(call, 0, "name")
		if !ok {
			l.dynamicImports = true
			return
		}
		if level, ok := dynamicImportIntArgument(call, 4, "level"); ok && level != 0 {
			// Non-zero relative levels are explicitly rejected at run time;
			// discover nothing rather than pretending they are absolute.
			return
		}
		l.loadDynamicTarget(unit, name, span)
		// Literal fromlist entries may name submodules of a package. Import
		// them when they resolve; entries that are plain attributes are not
		// diagnosed here because only the runtime module contents can say.
		for _, member := range dynamicImportFromList(call) {
			if _, ok := l.resolve(name + "." + member); ok {
				l.load(unit, name+"."+member, span)
			}
		}
	case *ast.Attribute:
		base, ok := fn.Value.(*ast.Name)
		if !ok || base.ID != "importlib" || fn.Attr != "import_module" {
			return
		}
		name, ok := l.dynamicImportNameArgument(call, 0, "name")
		if !ok {
			l.dynamicImports = true
			return
		}
		if strings.HasPrefix(name, ".") {
			packageName, ok := dynamicImportPackageArgument(unit, call)
			if !ok {
				l.dynamicImports = true
				return
			}
			absolute, ok := resolveRelativeDynamicName(name, packageName)
			if !ok {
				return
			}
			name = absolute
		}
		l.loadDynamicTarget(unit, name, span)
	}
}

// loadDynamicTarget loads a statically discovered literal dynamic-import
// target when it exists locally or in the built-in registry. A valid but
// unknown name is intentionally not a compile diagnostic: the runtime
// dispatcher checks sys.modules overrides first and then raises a catchable
// ModuleNotFoundError when the call executes. Malformed names with traversal
// or path separators are rejected at compile time before any path is built.
func (l *moduleLoader) loadDynamicTarget(unit *moduleUnit, name string, span source.Range) {
	if !validModuleName(name) {
		dirs := strings.Join(l.dirs, ", ")
		l.addDiag(unit, span, CodeModuleNotFound,
			"cannot find module %q (searched: %s); it is not in the documented standard-library subset",
			name, dirs)
		return
	}
	if _, ok := l.resolve(name); !ok {
		if _, builtin := stdlib.Lookup(name); !builtin {
			return
		}
	}
	l.load(unit, name, span)
}

// loadDynamicBuiltinModules compiles every embedded pure-Python built-in
// module into the artifact so a runtime dynamic import name can resolve any
// built-in module, not just the ones mentioned statically.
func (l *moduleLoader) loadDynamicBuiltinModules(main *moduleUnit) {
	for _, mod := range stdlib.Modules() {
		if !mod.PurePython {
			continue
		}
		if _, ok := l.byName[mod.Name]; ok {
			continue
		}
		l.load(main, mod.Name, main.mod.Span())
	}
}

// dynamicImportNameArgument returns a literal string first argument (or a
// name= keyword argument) of a dynamic import call.
func (l *moduleLoader) dynamicImportNameArgument(call *ast.Call, index int, keyword string) (string, bool) {
	if len(call.Args) > index {
		if value, ok := dynamicImportLiteral(call.Args[index]); ok {
			return value, true
		}
	}
	for _, kw := range call.Keywords {
		if kw.Arg == keyword {
			return dynamicImportLiteral(kw.Value)
		}
	}
	return "", false
}

func dynamicImportLiteral(expr ast.Expr) (string, bool) {
	constant, ok := expr.(*ast.Constant)
	if !ok || constant.Kind != ast.Str {
		return "", false
	}
	return literal.DecodeString(constant.Text), true
}

func dynamicImportIntArgument(call *ast.Call, index int, keyword string) (int, bool) {
	var expr ast.Expr
	if len(call.Args) > index {
		expr = call.Args[index]
	} else {
		for _, kw := range call.Keywords {
			if kw.Arg == keyword {
				expr = kw.Value
				break
			}
		}
	}
	constant, ok := expr.(*ast.Constant)
	if !ok || constant.Kind != ast.Int {
		return 0, false
	}
	value, err := strconv.Atoi(strings.ReplaceAll(constant.Text, "_", ""))
	if err != nil {
		return 0, false
	}
	return value, true
}

func dynamicImportFromList(call *ast.Call) []string {
	var expr ast.Expr
	if len(call.Args) > 3 {
		expr = call.Args[3]
	} else {
		for _, kw := range call.Keywords {
			if kw.Arg == "fromlist" {
				expr = kw.Value
				break
			}
		}
	}
	if expr == nil {
		return nil
	}
	names, _, ok := staticStringSequence(expr)
	if !ok {
		return nil
	}
	return names
}

func dynamicImportPackageArgument(unit *moduleUnit, call *ast.Call) (string, bool) {
	var expr ast.Expr
	if len(call.Args) > 1 {
		expr = call.Args[1]
	} else {
		for _, kw := range call.Keywords {
			if kw.Arg == "package" {
				expr = kw.Value
				break
			}
		}
	}
	if expr == nil {
		return "", false
	}
	if name, ok := expr.(*ast.Name); ok && name.ID == "__package__" {
		pkg := packageOf(unit)
		return pkg, pkg != ""
	}
	return dynamicImportLiteral(expr)
}

// resolveRelativeDynamicName turns importlib's relative name and package
// argument into an absolute module name.
func resolveRelativeDynamicName(name, packageName string) (string, bool) {
	level := 0
	for level < len(name) && name[level] == '.' {
		level++
	}
	if level == 0 || packageName == "" {
		return "", false
	}
	parts := strings.Split(packageName, ".")
	drop := level - 1
	if drop >= len(parts) {
		return "", false
	}
	base := strings.Join(parts[:len(parts)-drop], ".")
	if tail := name[level:]; tail != "" {
		base += "." + tail
	}
	return base, true
}

func (l *moduleLoader) walkImportFrom(unit *moduleUnit, n *ast.ImportFrom) {
	span := n.Span()
	module := n.Module
	if n.Level > 0 {
		absolute, ok := l.relativeModule(unit, n, span)
		if !ok {
			return
		}
		module = absolute
		n.Module = absolute
		n.Level = 0
	}
	if module == "" {
		return
	}
	target := l.load(unit, module, span)
	if target == nil {
		return
	}
	for _, alias := range n.Names {
		if alias.Name == "*" {
			if target.builtin {
				l.addDiag(unit, alias.Span(), CodeImportUnsupported,
					"star import from built-in module %q is not supported yet", module)
				continue
			}
			if target.hasAll {
				for index, name := range target.all {
					if !target.hasExport(name) {
						r := alias.Span()
						if index < len(target.allSpans) {
							r = target.allSpans[index]
						}
						diagUnit := target
						if target.file == nil {
							diagUnit = unit
							r = alias.Span()
						}
						l.addDiag(diagUnit, r, CodeImportAllNotFound,
							"module %q lists %q in __all__ but does not define it", module, name)
						continue
					}
					unit.stars = append(unit.stars, name)
				}
				continue
			}
			for _, name := range target.exports {
				if !strings.HasPrefix(name, "_") {
					unit.stars = append(unit.stars, name)
				}
			}
			continue
		}
		if target.hasExport(alias.Name) {
			if target.isPackage && l.state[module] == importLoading {
				// The package is initializing and the name is bound by this
				// very from-import (or another still-running statement).
				// Compile the submodule so the backend can fall back to it if
				// the attribute is not present yet.
				submodule := module + "." + alias.Name
				if l.submoduleExists(target, submodule) {
					l.load(unit, submodule, alias.Span())
				}
			}
			continue
		}
		// A from-import may name a submodule of a package:
		// `from pkg import mod` imports pkg.mod when pkg has no `mod` global.
		submodule := module + "." + alias.Name
		if target.isPackage {
			if l.submoduleExists(target, submodule) {
				l.load(unit, submodule, alias.Span())
				continue
			}
		}
		kind := "local module"
		switch {
		case target.builtin:
			kind = "built-in module"
		case target.isPackage:
			kind = "package"
		}
		var notes []diagnostics.Note
		if suggestion, ok := diagnostics.Suggest(alias.Name, target.exports); ok {
			notes = append(notes, diagnostics.Note{Message: fmt.Sprintf("did you mean %q?", suggestion)})
		}
		l.addDiagNotes(unit, alias.Span(), CodeImportNameNotFound,
			fmt.Sprintf("cannot import name %q from %s %q", alias.Name, kind, module), notes)
	}
}

// relativeModule resolves the absolute module named by a relative import. A
// relative import level of one means the importing module's own package, two
// means its parent, and so on. The rewritten module name is the package prefix
// joined with the source module.
func (l *moduleLoader) relativeModule(unit *moduleUnit, n *ast.ImportFrom, span source.Range) (string, bool) {
	pkg := packageOf(unit)
	if pkg == "" {
		l.addDiag(unit, span, CodeRelativeImport,
			"attempted relative import with no known parent package")
		return "", false
	}
	parts := strings.Split(pkg, ".")
	drop := n.Level - 1
	if drop >= len(parts) {
		l.addDiag(unit, span, CodeRelativeImport,
			"attempted relative import beyond top-level package")
		return "", false
	}
	base := strings.Join(parts[:len(parts)-drop], ".")
	if n.Module != "" {
		base += "." + n.Module
	}
	return base, true
}

// packageOf returns the package a unit belongs to. The entry module belongs to
// no package: relative imports in a script are an error, matching CPython.
func packageOf(unit *moduleUnit) string {
	if unit == nil || unit.name == "__main__" {
		return ""
	}
	if unit.isPackage {
		return unit.name
	}
	if dot := strings.LastIndexByte(unit.name, '.'); dot >= 0 {
		return unit.name[:dot]
	}
	return ""
}

// load resolves one module or package name. It returns nil when resolution
// failed and a diagnostic was recorded.
//
// Parent packages are loaded first, so `import pkg.mod` always runs
// pkg/__init__.py before pkg/mod.py. Imports of a package that is still
// initializing are legal when that package is the importing module's ancestor
// (for example `import pkg.mod` inside pkg/__init__.py); any other re-entry is
// a static import cycle.
func (l *moduleLoader) load(from *moduleUnit, name string, span source.Range) *moduleUnit {
	switch l.state[name] {
	case importLoading:
		if unit := l.byName[name]; unit != nil && isAncestorModule(name, from) {
			return unit
		}
		chain := append(append([]string{}, l.stack...), name)
		l.addDiag(from, span, CodeCircularImport,
			"circular import detected: %s", strings.Join(chain, " -> "))
		return nil
	case importDone:
		return l.byName[name]
	}

	if !validModuleName(name) {
		dirs := strings.Join(l.dirs, ", ")
		l.addDiag(from, span, CodeModuleNotFound,
			"cannot find module %q (searched: %s); it is not in the documented standard-library subset",
			name, dirs)
		l.state[name] = importDone
		return nil
	}

	var parentUnit *moduleUnit
	if dot := strings.LastIndexByte(name, '.'); dot >= 0 {
		parentUnit = l.load(from, name[:dot], span)
		if parentUnit == nil {
			l.state[name] = importDone
			return nil
		}
		if !parentUnit.isPackage {
			l.addDiag(from, span, CodeModuleNotFound,
				"cannot import module %q: %q is not a package", name, parentUnit.name)
			l.state[name] = importDone
			return nil
		}
		// Loading the parent may have imported this submodule already (for
		// example a package __init__ doing `from . import mod`). Return the
		// already-loaded unit instead of compiling it twice.
		if l.state[name] == importDone {
			return l.byName[name]
		}
	}

	// An embedded package owns its submodules: once the parent resolved to a
	// built-in package, local files cannot contribute children. Conversely a
	// local package shadows the built-in package entirely, so a missing local
	// child never falls back to an embedded submodule.
	var loc moduleLocation
	var ok bool
	if parentUnit == nil || !parentUnit.builtin {
		loc, ok = l.resolve(name)
	}
	if !ok {
		if parentUnit == nil || parentUnit.builtin {
			if mod, found := stdlib.Lookup(name); found {
				if mod.RequiresFFI {
					if l.nativeBindings == nil {
						l.nativeBindings = make(map[string]bool)
					}
					l.nativeBindings[mod.Name] = true
				}
				if !mod.PurePython {
					if l.nativeModules == nil {
						l.nativeModules = make(map[string]bool)
					}
					l.nativeModules[mod.Name] = true
				}
				if data, pure := stdlib.Source(name); pure {
					return l.loadPureModule(mod, data)
				}
				if parentUnit == nil {
					unit := &moduleUnit{
						name:      mod.Name,
						builtin:   true,
						isPackage: mod.IsPackage,
						exports:   mod.Exports(),
					}
					if mod.IsPackage {
						unit.packageDir = mod.PackagePath()
						unit.packageDirs = []string{unit.packageDir}
					}
					l.byName[name] = unit
					l.state[name] = importDone
					if mod.Name == "os" {
						// os is a native package whose path attribute is the
						// embedded pure-Python posixpath module. Pull it into
						// the artifact whenever os is imported so `os.path`
						// and `import os.path` share one compiled module.
						l.load(unit, "os.path", span)
					}
					return unit
				}
			}
		}
		dirs := strings.Join(l.dirs, ", ")
		l.addDiag(from, span, CodeModuleNotFound,
			"cannot find module %q (searched: %s); it is not in the documented standard-library subset",
			name, dirs)
		l.state[name] = importDone
		return nil
	}

	if loc.extension {
		l.addDiag(from, span, CodeNativeExtensionUnsupported,
			"cannot import module %q: found native extension module %q; native extension modules are not supported yet on target %s (IMP006): Scute does not implement the CPython C-API/ABI; use a Scute-native binding such as the pygame compatibility package or pure Python sources",
			name, loc.path, l.target)
		l.state[name] = importDone
		return nil
	}

	unit := &moduleUnit{
		name:        name,
		isPackage:   loc.isPackage,
		packageDir:  loc.packageDir,
		packageDirs: append([]string(nil), loc.packageDirs...),
		namespace:   loc.namespace,
	}
	// Register the unit before reading or analysing its source so imports of
	// the package being initialized can find it (a legal package self-import).
	l.units = append(l.units, unit)
	l.byName[name] = unit
	l.state[name] = importLoading
	l.stack = append(l.stack, name)
	defer func() {
		l.stack = l.stack[:len(l.stack)-1]
		l.state[name] = importDone
	}()

	if loc.namespace {
		unit.finish()
		return unit
	}

	data, err := os.ReadFile(loc.path)
	if err != nil {
		l.addDiag(from, span, CodeModuleNotFound, "cannot read local module %q: %v", name, err)
		l.byName[name] = nil
		return nil
	}
	res, err := l.driver.frontend(l.ctx, Options{Filename: loc.path, Source: data})
	if err != nil {
		l.byName[name] = nil
		return nil
	}
	l.diags = append(l.diags, res.Diagnostics...)
	if res.HasErrors() || res.AST == nil || res.Semantic == nil {
		l.byName[name] = nil
		return nil
	}
	unit.file = res.File
	unit.mod = res.AST
	unit.info = res.Semantic
	unit.finish()
	l.walk(unit)
	unit.finish()
	return unit
}

// loadPureModule compiles one pinned pure-Python built-in module through the
// same frontend and import walk as a local module. The module keeps its import
// name and is lowered into the artifact like any other unit; only its source
// comes from the embedded library rather than the filesystem.
func (l *moduleLoader) loadPureModule(mod *stdlib.Module, data []byte) *moduleUnit {
	name := mod.Name
	filename, ok := stdlib.SourceFile(name)
	if !ok {
		filename = "<stdlib>/" + name + ".py"
	}
	unit := &moduleUnit{
		name:      name,
		builtin:   true,
		isPackage: mod.IsPackage,
	}
	if mod.IsPackage {
		unit.packageDir = mod.PackagePath()
		unit.packageDirs = []string{unit.packageDir}
	}
	l.units = append(l.units, unit)
	l.byName[name] = unit
	l.state[name] = importLoading
	l.stack = append(l.stack, name)
	defer func() {
		l.stack = l.stack[:len(l.stack)-1]
		l.state[name] = importDone
	}()

	res, err := l.driver.frontend(l.ctx, Options{
		Filename: filename,
		Source:   data,
	})
	if err != nil {
		l.byName[name] = nil
		return nil
	}
	l.diags = append(l.diags, res.Diagnostics...)
	if res.HasErrors() || res.AST == nil || res.Semantic == nil {
		l.byName[name] = nil
		return nil
	}
	unit.file = res.File
	unit.mod = res.AST
	unit.info = res.Semantic
	unit.finish()
	l.walk(unit)
	unit.finish()
	return unit
}

// submoduleExists reports whether full names a submodule of target. Embedded
// packages resolve only against the embedded registry; local packages resolve
// only against the local search path.
func (l *moduleLoader) submoduleExists(target *moduleUnit, full string) bool {
	if target == nil || !target.isPackage {
		return false
	}
	if target.builtin {
		mod, ok := stdlib.Lookup(full)
		return ok && mod.PurePython
	}
	_, ok := l.resolve(full)
	return ok
}

// isAncestorModule reports whether name is the importing unit itself or one of
// its parent packages. Re-entering such a package is a partial initialization,
// not a cycle.
func isAncestorModule(name string, from *moduleUnit) bool {
	if from == nil {
		return false
	}
	return from.name == name || strings.HasPrefix(from.name, name+".")
}

// moduleLocation is where a dotted import name was found.
type moduleLocation struct {
	path      string
	isPackage bool
	// packageDir is the primary directory searched for submodules: the first
	// namespace portion in search-path order, or the regular package dir.
	packageDir string
	// packageDirs lists every directory searched for submodules in
	// search-path order. It has one entry for a regular package and one entry
	// per portion for a multi-portion PEP 420 namespace package.
	packageDirs []string
	namespace   bool
	// extension marks a location that resolved to a native extension file
	// rather than Python source. load reports IMP006 for it.
	extension bool
}

// searchDirs returns the directories that can contain submodules of the
// resolved package.
func (loc moduleLocation) searchDirs() []string {
	if len(loc.packageDirs) > 0 {
		return loc.packageDirs
	}
	if loc.packageDir != "" {
		return []string{loc.packageDir}
	}
	return nil
}

// resolve locates a dotted module or package name on the local search path
// without recording diagnostics.
func (l *moduleLoader) resolve(name string) (moduleLocation, bool) {
	if name == "" {
		return moduleLocation{}, false
	}
	parts := strings.Split(name, ".")
	roots := l.dirs
	var loc moduleLocation
	for index, part := range parts {
		if !validModulePart(part) {
			return moduleLocation{}, false
		}
		wantPackage := index < len(parts)-1
		found, ok := l.resolveComponent(roots, part, wantPackage)
		if !ok {
			return moduleLocation{}, false
		}
		if found.extension {
			// A native extension cannot be an intermediate package component.
			// load diagnoses the extension parent before resolving its child;
			// rejecting here also keeps direct resolve calls conservative.
			if wantPackage {
				return moduleLocation{}, false
			}
			return found, true
		}
		if wantPackage && !found.isPackage {
			return moduleLocation{}, false
		}
		loc = found
		roots = found.searchDirs()
	}
	return loc, true
}

// validModuleName reports whether name is a dotted sequence of local module
// path components. It rejects traversal, separators and volume syntax before
// any filesystem path is assembled, including for dynamic import literals that
// bypass the parser's identifier restriction.
func validModuleName(name string) bool {
	if name == "" {
		return false
	}
	for _, part := range strings.Split(name, ".") {
		if !validModulePart(part) {
			return false
		}
	}
	return true
}

// validModulePart reports whether a dotted import component is a single local
// path element. The parser only produces identifier components, but resolve is
// also a reusable boundary: rejecting separators, volume names and traversal
// here keeps every resolved path confined under the configured search root.
func validModulePart(part string) bool {
	if part == "" || part == "." || part == ".." {
		return false
	}
	if strings.ContainsAny(part, "/\\") {
		return false
	}
	return filepath.IsLocal(part)
}

// resolveComponent finds one dotted component under roots. Resolution follows
// Python's path-entry order: a regular package (a directory with __init__.py)
// or an extension/module file found in an earlier root stops the search, while
// namespace package portions (directories without __init__.py) are collected
// across every root and only win when no regular package or module file is
// found anywhere on the search path. Within one root the precedence is regular
// package, extension file, source module, namespace portion; path order decides
// between roots. All namespace portions are returned in search-path order so a
// dotted import can search every portion.
func (l *moduleLoader) resolveComponent(roots []string, part string, wantPackage bool) (moduleLocation, bool) {
	var namespaceDirs []string
	for _, root := range roots {
		dir := filepath.Join(root, part)
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			initPath := filepath.Join(dir, "__init__.py")
			if init, err := os.Stat(initPath); err == nil && !init.IsDir() {
				return moduleLocation{
					path:        initPath,
					isPackage:   true,
					packageDir:  dir,
					packageDirs: []string{dir},
				}, true
			}
			namespaceDirs = append(namespaceDirs, dir)
		}
		if extPath, ok := nativeExtensionPath(root, part); ok {
			return moduleLocation{path: extPath, extension: true}, true
		}
		if wantPackage {
			continue
		}
		filePath := filepath.Join(root, part+".py")
		if info, err := os.Stat(filePath); err == nil && !info.IsDir() {
			return moduleLocation{path: filePath}, true
		}
	}
	if len(namespaceDirs) > 0 {
		return moduleLocation{
			path:        "",
			isPackage:   true,
			packageDir:  namespaceDirs[0],
			packageDirs: namespaceDirs,
			namespace:   true,
		}, true
	}
	return moduleLocation{}, false
}

// nativeExtensionPath reports whether root contains a native extension module
// file named after part. Recognised forms are part.so, part.pyd, part.dylib,
// part.abi3.so and CPython's part.cpython-*.so. Candidate suffixes are ranked
// (CPython-tagged .so, .abi3.so, .so, .pyd, .dylib) and ties prefer the
// lexicographically first name, so the result is deterministic. Only files
// directly under root are inspected, so a match remains confined to the search
// root.
func nativeExtensionPath(root, part string) (string, bool) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", false
	}
	prefix := part + "."
	bestRank := 0
	bestName := ""
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		suffix := name[len(prefix):]
		rank := 0
		switch {
		case strings.HasPrefix(suffix, "cpython-") && strings.HasSuffix(suffix, ".so") && len(suffix) > len("cpython-.so"):
			rank = 1
		case suffix == "abi3.so":
			rank = 2
		case suffix == "so":
			rank = 3
		case suffix == "pyd":
			rank = 4
		case suffix == "dylib":
			rank = 5
		default:
			continue
		}
		path := filepath.Join(root, name)
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			continue
		}
		if bestName == "" || rank < bestRank || (rank == bestRank && name < bestName) {
			bestName = name
			bestRank = rank
		}
	}
	if bestName == "" {
		return "", false
	}
	return filepath.Join(root, bestName), true
}

// moduleSources converts the loaded graph into lowering inputs. The entry
// module comes first.
func moduleSources(units []*moduleUnit) []moduleSource {
	sources := make([]moduleSource, len(units))
	for i, unit := range units {
		sources[i] = moduleSource{
			name:        unit.name,
			file:        unit.file,
			mod:         unit.mod,
			info:        unit.info,
			isPackage:   unit.isPackage,
			packageDir:  unit.packageDir,
			packageDirs: append([]string(nil), unit.packageDirs...),
			globals:     unit.globals,
			exports:     unit.exports,
			hasAll:      unit.hasAll,
			all:         append([]string(nil), unit.all...),
		}
	}
	return sources
}
