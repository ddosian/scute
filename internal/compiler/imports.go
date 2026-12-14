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
}

func (u *moduleUnit) finish() {
	u.globals = moduleGlobalsForAST(u.info, u.mod, u.stars)
	u.exports = moduleExports(u.globals)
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
	main.finish()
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
		}
		return true
	})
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
				if _, ok := l.resolve(module + "." + alias.Name); ok {
					l.load(unit, module+"."+alias.Name, alias.Span())
				}
			}
			continue
		}
		// A from-import may name a submodule of a package:
		// `from pkg import mod` imports pkg.mod when pkg has no `mod` global.
		submodule := module + "." + alias.Name
		if target.isPackage {
			if _, ok := l.resolve(submodule); ok {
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

	if dot := strings.LastIndexByte(name, '.'); dot >= 0 {
		parent := l.load(from, name[:dot], span)
		if parent == nil {
			l.state[name] = importDone
			return nil
		}
		if !parent.isPackage {
			l.addDiag(from, span, CodeModuleNotFound,
				"cannot import module %q: %q is not a package", name, parent.name)
			l.state[name] = importDone
			return nil
		}
	}

	loc, ok := l.resolve(name)
	if !ok {
		if mod, ok := stdlib.Lookup(name); ok {
			if data, pure := stdlib.Source(name); pure {
				return l.loadPureModule(mod, data)
			}
			unit := &moduleUnit{
				name:    mod.Name,
				builtin: true,
				exports: mod.Exports(),
			}
			l.byName[name] = unit
			l.state[name] = importDone
			return unit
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
			"cannot import module %q: found native extension module %q; native extension modules are not supported yet (Phase 11 P11.04)",
			name, loc.path)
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
	unit := &moduleUnit{
		name:    name,
		builtin: true,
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
		Filename: "<stdlib>/" + name + ".py",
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
			name:       unit.name,
			file:       unit.file,
			mod:        unit.mod,
			info:       unit.info,
			isPackage:  unit.isPackage,
			packageDir: unit.packageDir,
			globals:    unit.globals,
			exports:    unit.exports,
		}
	}
	return sources
}
