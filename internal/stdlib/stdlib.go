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
	"strings"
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
	// IsPackage marks an embedded pure-Python package. Packages have an
	// embedded __init__.py source and may have embedded submodules registered
	// under dotted names such as "collections.abc". Package module objects
	// expose __path__ with the deterministic pseudo-path returned by
	// PackagePath.
	IsPackage bool
	// RequiresFFI marks a native built-in module backed by a Scute-native FFI
	// binding declaration. Importing it resolves the binding's shared library
	// and symbols eagerly through the native loader; the compiler records the
	// module so the native backend links loader support only for programs that
	// need it. scute check and builds never open the library.
	RequiresFFI bool
	Entries     []Entry
}

// PackagePath returns the deterministic pseudo-path exposed as __path__ for
// an embedded package. It mirrors the source layout used in diagnostics:
// "<stdlib>/<package>/<subpackage>" with dots replaced by slashes. Plain
// modules have no package path and return the empty string.
func (m *Module) PackagePath() string {
	if !m.IsPackage {
		return ""
	}
	return "<stdlib>/" + strings.ReplaceAll(m.Name, ".", "/")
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
			{Name: "path", Kind: Constant},
			{Name: "modules", Kind: Constant},
			{Name: "argv", Kind: Constant},
			{Name: "stdin", Kind: Constant},
			{Name: "stdout", Kind: Constant},
			{Name: "stderr", Kind: Constant},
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
			{Name: "isfinite", Kind: Function},
			{Name: "sin", Kind: Function},
			{Name: "cos", Kind: Function},
			{Name: "tan", Kind: Function},
			{Name: "asin", Kind: Function},
			{Name: "acos", Kind: Function},
			{Name: "atan", Kind: Function},
			{Name: "atan2", Kind: Function},
			{Name: "sinh", Kind: Function},
			{Name: "cosh", Kind: Function},
			{Name: "tanh", Kind: Function},
			{Name: "asinh", Kind: Function},
			{Name: "acosh", Kind: Function},
			{Name: "atanh", Kind: Function},
			{Name: "exp", Kind: Function},
			{Name: "expm1", Kind: Function},
			{Name: "exp2", Kind: Function},
			{Name: "log", Kind: Function},
			{Name: "log1p", Kind: Function},
			{Name: "log2", Kind: Function},
			{Name: "log10", Kind: Function},
			{Name: "pow", Kind: Function},
			{Name: "cbrt", Kind: Function},
			{Name: "fmod", Kind: Function},
			{Name: "remainder", Kind: Function},
			{Name: "hypot", Kind: Function},
			{Name: "degrees", Kind: Function},
			{Name: "radians", Kind: Function},
			{Name: "erf", Kind: Function},
			{Name: "erfc", Kind: Function},
			{Name: "gamma", Kind: Function},
			{Name: "lgamma", Kind: Function},
			{Name: "fsum", Kind: Function},
			{Name: "prod", Kind: Function},
			{Name: "dist", Kind: Function},
			{Name: "isclose", Kind: Function},
			{Name: "gcd", Kind: Function},
			{Name: "lcm", Kind: Function},
			{Name: "factorial", Kind: Function},
			{Name: "comb", Kind: Function},
			{Name: "perm", Kind: Function},
			{Name: "isqrt", Kind: Function},
			{Name: "modf", Kind: Function},
			{Name: "frexp", Kind: Function},
			{Name: "ldexp", Kind: Function},
			{Name: "nextafter", Kind: Function},
			{Name: "ulp", Kind: Function},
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
			{Name: "sleep", Kind: Function},
			{Name: "time_ns", Kind: Function},
			{Name: "perf_counter_ns", Kind: Function},
			{Name: "monotonic_ns", Kind: Function},
		},
	},
	{
		Name:        "os",
		IsPackage:   true,
		RequiresFFI: false,
		Entries: []Entry{
			{Name: "__name__", Kind: Constant},
			{Name: "__doc__", Kind: Constant},
			{Name: "name", Kind: Constant},
			{Name: "sep", Kind: Constant},
			{Name: "linesep", Kind: Constant},
			{Name: "pathsep", Kind: Constant},
			{Name: "curdir", Kind: Constant},
			{Name: "pardir", Kind: Constant},
			{Name: "environ", Kind: Constant},
			{Name: "getcwd", Kind: Function},
			{Name: "chdir", Kind: Function},
			{Name: "listdir", Kind: Function},
			{Name: "mkdir", Kind: Function},
			{Name: "rmdir", Kind: Function},
			{Name: "remove", Kind: Function},
			{Name: "unlink", Kind: Function},
			{Name: "rename", Kind: Function},
			{Name: "replace", Kind: Function},
			{Name: "stat", Kind: Function},
			{Name: "getenv", Kind: Function},
			{Name: "putenv", Kind: Function},
			{Name: "unsetenv", Kind: Function},
			{Name: "path", Kind: Constant},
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
			{Name: "bytes", Kind: Function},
			{Name: "bytearray", Kind: Function},
			{Name: "open", Kind: Function},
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
			{Name: "__import__", Kind: Function},
		},
	},
	{
		Name:        "_sdl2",
		RequiresFFI: true,
		Entries: []Entry{
			{Name: "__name__", Kind: Constant},
			{Name: "__doc__", Kind: Constant},
			{Name: "SDL_PIXELFORMAT_RGBA32", Kind: Constant},
			{Name: "SDL_Init", Kind: Function},
			{Name: "SDL_InitSubSystem", Kind: Function},
			{Name: "SDL_Quit", Kind: Function},
			{Name: "SDL_QuitSubSystem", Kind: Function},
			{Name: "SDL_WasInit", Kind: Function},
			{Name: "SDL_GetError", Kind: Function},
			{Name: "SDL_ClearError", Kind: Function},
			{Name: "SDL_SetHint", Kind: Function},
			{Name: "SDL_CreateRGBSurfaceWithFormat", Kind: Function},
			{Name: "SDL_FreeSurface", Kind: Function},
			{Name: "SDL_FillRect", Kind: Function},
			{Name: "SDL_BlitSurface", Kind: Function},
			{Name: "SDL_LockSurface", Kind: Function},
			{Name: "SDL_UnlockSurface", Kind: Function},
			{Name: "SDL_ConvertSurfaceFormat", Kind: Function},
			{Name: "SDL_SetSurfaceBlendMode", Kind: Function},
			{Name: "SDL_GetSurfaceBlendMode", Kind: Function},
			{Name: "SDL_SetColorKey", Kind: Function},
			{Name: "SDL_GetColorKey", Kind: Function},
			{Name: "SDL_SetSurfaceAlphaMod", Kind: Function},
			{Name: "SDL_GetSurfaceAlphaMod", Kind: Function},
			{Name: "SDL_SetClipRect", Kind: Function},
			{Name: "SDL_GetClipRect", Kind: Function},
			{Name: "SDL_CreateWindow", Kind: Function},
			{Name: "SDL_DestroyWindow", Kind: Function},
			{Name: "SDL_GetWindowSurface", Kind: Function},
			{Name: "SDL_UpdateWindowSurface", Kind: Function},
			{Name: "SDL_GetWindowFlags", Kind: Function},
			{Name: "SDL_SetWindowTitle", Kind: Function},
			{Name: "SDL_GetWindowTitle", Kind: Function},
			{Name: "SDL_GetCurrentVideoDriver", Kind: Function},
			{Name: "SDL_GetVideoDriver", Kind: Function},
			{Name: "SDL_GetTicks", Kind: Function},
			{Name: "SDL_Delay", Kind: Function},
			{Name: "SDL_GetPerformanceCounter", Kind: Function},
			{Name: "SDL_GetPerformanceFrequency", Kind: Function},
			{Name: "SDL_PumpEvents", Kind: Function},
			{Name: "SDL_RWFromFile", Kind: Function},
			{Name: "SDL_RWclose", Kind: Function},
			{Name: "SDL_LoadBMP_RW", Kind: Function},
			{Name: "SDL_SaveBMP_RW", Kind: Function},
			{Name: "sdl_create_surface", Kind: Function},
			{Name: "sdl_surface_info", Kind: Function},
			{Name: "sdl_surface_map_rgba", Kind: Function},
			{Name: "sdl_surface_get_rgba", Kind: Function},
			{Name: "sdl_surface_set_rgba", Kind: Function},
			{Name: "sdl_surface_tobytes", Kind: Function},
			{Name: "sdl_surface_frombytes", Kind: Function},
			{Name: "sdl_surface_decode_pixel", Kind: Function},
			{Name: "sdl_load_bmp", Kind: Function},
			{Name: "sdl_save_bmp", Kind: Function},
			{Name: "sdl_poll_event", Kind: Function},
			{Name: "sdl_peek_event", Kind: Function},
			{Name: "sdl_push_event", Kind: Function},
			{Name: "sdl_push_text_event", Kind: Function},
			{Name: "sdl_char_code", Kind: Function},
		},
	},
	// Pure-Python batches 1-2 (P7.31/P7.32) and P11.03 modules/packages. Their
	// exported names are compiled from the embedded sources, so
	// Entries is empty and the compiler validates from-imports against the
	// compiled module's globals. Embedded packages are registered together
	// with their submodules under dotted names.
	{Name: "collections", PurePython: true, IsPackage: true},
	{Name: "collections.abc", PurePython: true},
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
	{Name: "importlib", PurePython: true},
	{Name: "io", PurePython: true},
	{Name: "csv", PurePython: true},
	{Name: "posixpath", PurePython: true},
	{Name: "os.path", PurePython: true},
	{Name: "abc", PurePython: true},
	{Name: "enum", PurePython: true},
	{Name: "types", PurePython: true},
	{Name: "typing", PurePython: true},
	{Name: "datetime", PurePython: true},
	// Scute-native pygame compatibility package (P11.06). pygame is an
	// embedded pure-Python package over the native _sdl2 FFI binding.
	{Name: "pygame", PurePython: true, IsPackage: true},
	{Name: "pygame.version", PurePython: true},
	{Name: "pygame._error", PurePython: true},
	{Name: "pygame._state", PurePython: true},
	{Name: "pygame.rect", PurePython: true},
	{Name: "pygame.color", PurePython: true},
	{Name: "pygame.surface", PurePython: true},
	{Name: "pygame.display", PurePython: true},
	{Name: "pygame.event", PurePython: true},
	{Name: "pygame.time", PurePython: true},
	{Name: "pygame.draw", PurePython: true},
	{Name: "pygame.image", PurePython: true},
	{Name: "pygame.key", PurePython: true},
	{Name: "pygame.mouse", PurePython: true},
	{Name: "pygame.font", PurePython: true},
	{Name: "pygame.mixer", PurePython: true, IsPackage: true},
	{Name: "pygame.mixer.music", PurePython: true},
}

// pureSources maps a pure-Python built-in module or package submodule name to
// its embedded file. Every entry must also exist in modules with PurePython
// set.
var pureSources = map[string]string{
	"collections":        "lib/collections/__init__.py",
	"collections.abc":    "lib/collections/abc.py",
	"itertools":          "lib/itertools.py",
	"functools":          "lib/functools.py",
	"json":               "lib/json.py",
	"re":                 "lib/re.py",
	"pathlib":            "lib/pathlib.py",
	"dataclasses":        "lib/dataclasses.py",
	"bisect":             "lib/bisect.py",
	"heapq":              "lib/heapq.py",
	"string":             "lib/string.py",
	"textwrap":           "lib/textwrap.py",
	"statistics":         "lib/statistics.py",
	"importlib":          "lib/importlib.py",
	"io":                 "lib/io.py",
	"csv":                "lib/csv.py",
	"posixpath":          "lib/posixpath.py",
	"abc":                "lib/abc.py",
	"enum":               "lib/enum.py",
	"types":              "lib/types.py",
	"typing":             "lib/typing.py",
	"datetime":           "lib/datetime.py",
	"pygame":             "lib/pygame/__init__.py",
	"pygame.version":     "lib/pygame/version.py",
	"pygame._error":      "lib/pygame/_error.py",
	"pygame._state":      "lib/pygame/_state.py",
	"pygame.rect":        "lib/pygame/rect.py",
	"pygame.color":       "lib/pygame/color.py",
	"pygame.surface":     "lib/pygame/surface.py",
	"pygame.display":     "lib/pygame/display.py",
	"pygame.event":       "lib/pygame/event.py",
	"pygame.time":        "lib/pygame/time.py",
	"pygame.draw":        "lib/pygame/draw.py",
	"pygame.image":       "lib/pygame/image.py",
	"pygame.key":         "lib/pygame/key.py",
	"pygame.mouse":       "lib/pygame/mouse.py",
	"pygame.font":        "lib/pygame/font.py",
	"pygame.mixer":       "lib/pygame/mixer/__init__.py",
	"pygame.mixer.music": "lib/pygame/mixer/music.py",
}

// pureAliases maps a second import name for an embedded pure-Python module to
// the canonical module whose source supplies it. os.path is the posixpath
// module exposed as an attribute of the native os package.
var pureAliases = map[string]string{
	"os.path": "posixpath",
}

//go:embed lib/collections/__init__.py lib/collections/abc.py lib/itertools.py lib/functools.py lib/json.py lib/re.py lib/pathlib.py lib/dataclasses.py lib/bisect.py lib/heapq.py lib/string.py lib/textwrap.py lib/statistics.py lib/importlib.py lib/io.py lib/csv.py lib/posixpath.py lib/abc.py lib/enum.py lib/types.py lib/typing.py lib/datetime.py lib/pygame/__init__.py lib/pygame/version.py lib/pygame/_error.py lib/pygame/_state.py lib/pygame/rect.py lib/pygame/color.py lib/pygame/surface.py lib/pygame/display.py lib/pygame/event.py lib/pygame/time.py lib/pygame/draw.py lib/pygame/image.py lib/pygame/key.py lib/pygame/mouse.py lib/pygame/font.py lib/pygame/mixer/__init__.py lib/pygame/mixer/music.py
var pureLib embed.FS

// Source returns the pinned pure-Python source for a built-in module or
// embedded submodule. The second result is false for native built-in modules
// and unknown names.
func Source(name string) ([]byte, bool) {
	if canonical, ok := pureAliases[name]; ok {
		name = canonical
	}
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

// SourceFile returns the display filename used for compiler diagnostics and
// tracebacks for an embedded pure-Python module or submodule, in the form
// "<stdlib>/collections/abc.py". The second result is false for native
// built-in modules and unknown names.
func SourceFile(name string) (string, bool) {
	if canonical, ok := pureAliases[name]; ok {
		name = canonical
	}
	file, ok := pureSources[name]
	if !ok {
		return "", false
	}
	return "<stdlib>/" + strings.TrimPrefix(file, "lib/"), true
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

// Modules returns the registered built-in module descriptors in declaration
// order. The native emitter uses it to build the runtime dynamic-import
// dispatch table for native built-in modules.
func Modules() []*Module {
	out := make([]*Module, len(modules))
	for i := range modules {
		out[i] = &modules[i]
	}
	return out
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
