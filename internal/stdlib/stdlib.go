// Package stdlib describes the pinned standard-library surface that Scute
// exposes as built-in modules.
//
// The registry is metadata plus the embedded pure-Python sources. The compiler
// uses it to resolve imports and validate from-import names, and the native
// emitter uses it to build native module objects. Pure-Python modules are
// compiled from their pinned source through the normal import graph. A module
// not listed here is not available; the compiler reports an explicit
// missing-module diagnostic instead of falling back to a host Python
// installation.
//
// The policy for growing this list is documented in docs/STDLIB.md. New
// pure-Python modules must be pinned to CPython 3.12 behaviour; native modules
// are reserved for primitives that cannot be expressed in pure Python without
// a host runtime.
package stdlib

import (
	"embed"
	"fmt"
)

// EntryKind distinguishes a module constant from a callable.
type EntryKind uint8

const (
	// Constant is a module attribute whose value is materialised at runtime.
	Constant EntryKind = iota
	// Function is a callable that the emitter lowers directly.
	Function
)

// Entry is one exported name in a built-in module.
type Entry struct {
	Name string
	Kind EntryKind
}

// Module is one built-in module descriptor.
type Module struct {
	Name string
	// PurePython marks a module compiled from the pinned pure-Python sources
	// embedded in this package. Its exported names are the module's compiled
	// globals, so Entries stays empty for these modules.
	PurePython bool
	Entries    []Entry
}

// Entry returns the descriptor for name, if the module exports it.
func (m *Module) Entry(name string) (Entry, bool) {
	for _, entry := range m.Entries {
		if entry.Name == name {
			return entry, true
		}
	}
	return Entry{}, false
}

// Exports returns the module's exported names in declaration order.
func (m *Module) Exports() []string {
	names := make([]string, len(m.Entries))
	for i, entry := range m.Entries {
		names[i] = entry.Name
	}
	return names
}

// modules is the complete built-in module registry. Iteration order is the
// declaration order; nothing user-visible depends on map order.
var modules = []Module{
	{
		Name: "sys",
		Entries: []Entry{
			{Name: "__name__", Kind: Constant},
			{Name: "__doc__", Kind: Constant},
			{Name: "version", Kind: Constant},
			{Name: "version_info", Kind: Constant},
			{Name: "platform", Kind: Constant},
			{Name: "maxsize", Kind: Constant},
			{Name: "byteorder", Kind: Constant},
			{Name: "float_repr_style", Kind: Constant},
		},
	},
	{
		Name: "math",
		Entries: []Entry{
			{Name: "__name__", Kind: Constant},
			{Name: "__doc__", Kind: Constant},
			{Name: "pi", Kind: Constant},
			{Name: "e", Kind: Constant},
			{Name: "tau", Kind: Constant},
			{Name: "inf", Kind: Constant},
			{Name: "nan", Kind: Constant},
			{Name: "sqrt", Kind: Function},
			{Name: "fabs", Kind: Function},
			{Name: "floor", Kind: Function},
			{Name: "ceil", Kind: Function},
			{Name: "trunc", Kind: Function},
			{Name: "isnan", Kind: Function},
			{Name: "isinf", Kind: Function},
			{Name: "copysign", Kind: Function},
		},
	},
	{
		Name: "time",
		Entries: []Entry{
			{Name: "__name__", Kind: Constant},
			{Name: "__doc__", Kind: Constant},
			{Name: "time", Kind: Function},
			{Name: "perf_counter", Kind: Function},
			{Name: "monotonic", Kind: Function},
		},
	},
	{
		Name: "os",
		Entries: []Entry{
			{Name: "__name__", Kind: Constant},
			{Name: "__doc__", Kind: Constant},
			{Name: "name", Kind: Constant},
			{Name: "sep", Kind: Constant},
			{Name: "linesep", Kind: Constant},
			{Name: "pathsep", Kind: Constant},
			{Name: "curdir", Kind: Constant},
			{Name: "pardir", Kind: Constant},
		},
	},
	{
		Name: "builtins",
		Entries: []Entry{
			{Name: "__name__", Kind: Constant},
			{Name: "__doc__", Kind: Constant},
			{Name: "print", Kind: Function},
			{Name: "len", Kind: Function},
			{Name: "range", Kind: Function},
			{Name: "dict", Kind: Function},
			{Name: "set", Kind: Function},
			{Name: "str", Kind: Function},
			{Name: "repr", Kind: Function},
			{Name: "bool", Kind: Function},
			{Name: "int", Kind: Function},
			{Name: "float", Kind: Function},
			{Name: "type", Kind: Function},
			{Name: "list", Kind: Function},
			{Name: "tuple", Kind: Function},
			{Name: "sorted", Kind: Function},
			{Name: "sum", Kind: Function},
			{Name: "min", Kind: Function},
			{Name: "max", Kind: Function},
			{Name: "enumerate", Kind: Function},
			{Name: "zip", Kind: Function},
			{Name: "reversed", Kind: Function},
			{Name: "abs", Kind: Function},
			{Name: "all", Kind: Function},
			{Name: "any", Kind: Function},
			{Name: "next", Kind: Function},
			{Name: "isinstance", Kind: Function},
			{Name: "issubclass", Kind: Function},
			{Name: "getattr", Kind: Function},
			{Name: "setattr", Kind: Function},
			{Name: "delattr", Kind: Function},
			{Name: "vars", Kind: Function},
			{Name: "dir", Kind: Function},
		},
	},
	// Pure-Python batch 1 (P7.31), batch 2 (P7.32) and batch 3 (P11.03). Their
	// exported names are compiled from the embedded sources, so Entries is
	// empty and the compiler validates from-imports against the compiled
	// module's globals.
	{Name: "collections", PurePython: true},
	{Name: "itertools", PurePython: true},
	{Name: "functools", PurePython: true},
	{Name: "json", PurePython: true},
	{Name: "re", PurePython: true},
	{Name: "pathlib", PurePython: true},
	{Name: "dataclasses", PurePython: true},
	{Name: "bisect", PurePython: true},
	{Name: "heapq", PurePython: true},
	{Name: "string", PurePython: true},
	{Name: "textwrap", PurePython: true},
	{Name: "statistics", PurePython: true},
}

// pureSources maps a pure-Python built-in module name to its embedded file.
// Every entry must also exist in modules with PurePython set.
var pureSources = map[string]string{
	"collections": "lib/collections.py",
	"itertools":   "lib/itertools.py",
	"functools":   "lib/functools.py",
	"json":        "lib/json.py",
	"re":          "lib/re.py",
	"pathlib":     "lib/pathlib.py",
	"dataclasses": "lib/dataclasses.py",
	"bisect":      "lib/bisect.py",
	"heapq":       "lib/heapq.py",
	"string":      "lib/string.py",
	"textwrap":    "lib/textwrap.py",
	"statistics":  "lib/statistics.py",
}

//go:embed lib/collections.py lib/itertools.py lib/functools.py lib/json.py lib/re.py lib/pathlib.py lib/dataclasses.py lib/bisect.py lib/heapq.py lib/string.py lib/textwrap.py lib/statistics.py
var pureLib embed.FS

// Source returns the pinned pure-Python source for a built-in module. The
// second result is false for native built-in modules and unknown names.
func Source(name string) ([]byte, bool) {
	file, ok := pureSources[name]
	if !ok {
		return nil, false
	}
	data, err := pureLib.ReadFile(file)
	if err != nil {
		panic(fmt.Sprintf("stdlib: embedded source %s is missing: %v", file, err))
	}
	return data, true
}

// Lookup returns the built-in module descriptor for name.
func Lookup(name string) (*Module, bool) {
	for i := range modules {
		if modules[i].Name == name {
			return &modules[i], true
		}
	}
	return nil, false
}

// IsBuiltin reports whether name is a built-in module.
func IsBuiltin(name string) bool {
	_, ok := Lookup(name)
	return ok
}

// BuiltinFunctions returns the callable names exposed by the builtins module.
// The native emitter keeps its own lowering table; this list is the compiler's
// validation view and must stay in sync with it.
func BuiltinFunctions() []string {
	module, ok := Lookup("builtins")
	if !ok {
		return nil
	}
	var names []string
	for _, entry := range module.Entries {
		if entry.Kind == Function {
			names = append(names, entry.Name)
		}
	}
	return names
}
