package native

import (
	"fmt"
	"strings"
)

// Native FFI binding declarations (ADR-0015, Phase 11 P11.04).
//
// A binding declaration is compiler-owned trusted metadata: a Python module
// name, the logical shared library it needs, per-target candidate library
// names, the C struct layouts it uses, and the foreign functions it exposes.
// The backend emits a typed LLVM wrapper for every declared function. Python
// code never chooses a library path or resolves an arbitrary symbol.
//
// This file holds the declaration model, validation, the target-neutral struct
// layout rules, and the SDL2 declaration backing the _sdl2 binding module.
// Wrapper and loader emission live in ffi_ir.go; SDL-specific helper bindings
// (surface/event/pixel helpers) live in sdl_ir.go.

// ffiKind identifies one C type shape understood by the FFI boundary.
type ffiKind uint8

const (
	ffiVoid ffiKind = iota
	ffiBool
	ffiI8
	ffiI16
	ffiI32
	ffiI64
	ffiU8
	ffiU16
	ffiU32
	ffiU64
	ffiFloat
	ffiDouble
	// ffiPointer is an opaque pointer represented at the Python boundary as a
	// boxed native-pointer handle (kind 38) or None when nullable.
	ffiPointer
	// ffiCStr is a NUL-terminated UTF-8 C string. Inputs are copied from a
	// Python str (Scute strings are already NUL-terminated); returned strings
	// are copied immediately to Python str.
	ffiCStr
	// ffiStruct is a by-value struct (layout declared in ffiBinding.Structs).
	ffiStructVal
	// ffiStructPtr is a pointer to a declared struct. Direction and nullability
	// determine whether Python supplies a field tuple in/inout or receives the
	// copied-back fields as part of the result tuple.
	ffiStructPtr
	// ffiScalarPtr is a pointer to a scalar (out/in-out parameter or in copy).
	ffiScalarPtr
	// ffiPad is a byte-padding field inside a struct declaration. It is never
	// valid outside a struct field list.
	ffiPad

	// Explicitly unsupported C shapes. Declarations using them are rejected at
	// build/declaration validation time with an explicit diagnostic; keeping
	// distinct kinds lets the validator name the exact unsupported feature.
	ffiVariadic
	ffiCallback
	ffiUnion
	ffiBitfield
	ffiComplex
	ffiLongDouble
	ffiVector
)

// ffiType is one C type descriptor. Fields are only meaningful for the kinds
// that use them; unused fields are ignored.
type ffiType struct {
	kind       ffiKind
	structName string   // ffiStruct, ffiStructPtr
	elem       *ffiType // ffiScalarPtr target scalar
	nullable   bool     // ffiPointer, ffiCStr, ffiStructPtr, ffiScalarPtr
	pad        int      // ffiPad
}

func ffiVoidType() ffiType   { return ffiType{kind: ffiVoid} }
func ffiBoolType() ffiType   { return ffiType{kind: ffiBool} }
func ffiI8Type() ffiType     { return ffiType{kind: ffiI8} }
func ffiI16Type() ffiType    { return ffiType{kind: ffiI16} }
func ffiI32Type() ffiType    { return ffiType{kind: ffiI32} }
func ffiI64Type() ffiType    { return ffiType{kind: ffiI64} }
func ffiU8Type() ffiType     { return ffiType{kind: ffiU8} }
func ffiU16Type() ffiType    { return ffiType{kind: ffiU16} }
func ffiU32Type() ffiType    { return ffiType{kind: ffiU32} }
func ffiU64Type() ffiType    { return ffiType{kind: ffiU64} }
func ffiFloatType() ffiType  { return ffiType{kind: ffiFloat} }
func ffiDoubleType() ffiType { return ffiType{kind: ffiDouble} }
func ffiPointerType(nullable bool) ffiType {
	return ffiType{kind: ffiPointer, nullable: nullable}
}
func ffiCStrType(nullable bool) ffiType { return ffiType{kind: ffiCStr, nullable: nullable} }
func ffiStructType(name string) ffiType {
	return ffiType{kind: ffiStructVal, structName: name}
}
func ffiStructPtrType(name string, nullable bool) ffiType {
	return ffiType{kind: ffiStructPtr, structName: name, nullable: nullable}
}
func ffiScalarPtrType(elem ffiType, nullable bool) ffiType {
	copy := elem
	return ffiType{kind: ffiScalarPtr, elem: &copy, nullable: nullable}
}

// ffiDirection describes how a pointer parameter transfers data.
type ffiDirection uint8

const (
	ffiDirectionIn ffiDirection = iota
	ffiDirectionOut
	ffiDirectionInOut
)

// ffiParam is one declared C parameter.
type ffiParam struct {
	Name string
	Type ffiType
	Dir  ffiDirection
}

// ffiStructField is one ordered field of a declared struct. Fields use natural
// C alignment for 64-bit targets (all supported Scute targets are 64-bit and
// little-endian); explicit ffiPad fields insert byte padding when a declaration
// needs it.
type ffiStructField struct {
	Name string
	Type ffiType
}

// ffiStruct declares an ordered, naturally aligned struct layout.
type ffiStruct struct {
	Name   string
	Fields []ffiStructField
}

// ffiLayout is the computed target-neutral layout of a declared struct.
type ffiLayout struct {
	Size    int
	Align   int
	Offsets []int
}

// ffiFunc is one declared foreign function.
type ffiFunc struct {
	// Name is the Python-visible function name in the binding module.
	Name string
	// CName is the symbol resolved from the shared library. Empty means Name.
	CName string
	Ret   ffiType
	// Params are the C parameters in order. Parameters whose Type is
	// ffiScalarPtr/ffiStructPtr and Dir is ffiDirectionOut have no Python
	// argument; their copied-back values are returned in the result tuple.
	Params []ffiParam
	// Internal functions are resolved eagerly with the rest of the module's
	// symbols and used by generated binding helpers, but are not exported as
	// Python attributes.
	Internal bool
}

// Symbol returns the C symbol name to resolve.
func (f ffiFunc) Symbol() string {
	if f.CName != "" {
		return f.CName
	}
	return f.Name
}

// ffiBinding is one binding module declaration.
type ffiBinding struct {
	// Module is the Python module name, for example "_sdl2".
	Module string
	// LogicalLibrary is the human-readable library name used in error messages.
	LogicalLibrary string
	// Candidates maps a target GOOS to the ordered library file candidates the
	// loader may try. The binding manifest is the complete capability grant.
	Candidates map[string][]string
	// Structs holds the declared struct layouts by name.
	Structs map[string]ffiStruct
	// Funcs are the declared functions in deterministic resolution/export
	// order.
	Funcs []ffiFunc
}

// exportedFuncs returns the module-visible functions in declaration order.
func (b *ffiBinding) exportedFuncs() []ffiFunc {
	var out []ffiFunc
	for _, fn := range b.Funcs {
		if !fn.Internal {
			out = append(out, fn)
		}
	}
	return out
}

// candidates returns the per-target candidate names, or an error naming the
// missing target.
func (b *ffiBinding) candidates(goos string) ([]string, error) {
	names := b.Candidates[goos]
	if len(names) == 0 {
		return nil, fmt.Errorf("native: FFI binding %s has no library candidates for target OS %q", b.Module, goos)
	}
	return names, nil
}

func ffiTypeUnsupportedReason(t ffiType) string {
	switch t.kind {
	case ffiVariadic:
		return "variadic C functions"
	case ffiCallback:
		return "function-pointer arguments and callbacks"
	case ffiUnion:
		return "unions"
	case ffiBitfield:
		return "bitfields"
	case ffiComplex:
		return "complex numbers"
	case ffiLongDouble:
		return "long double"
	case ffiVector:
		return "SIMD/vector types"
	}
	return ""
}

func ffiIsScalar(t ffiType) bool {
	switch t.kind {
	case ffiBool, ffiI8, ffiI16, ffiI32, ffiI64, ffiU8, ffiU16, ffiU32, ffiU64, ffiFloat, ffiDouble:
		return true
	}
	return false
}

func ffiIsInteger(t ffiType) bool {
	switch t.kind {
	case ffiBool, ffiI8, ffiI16, ffiI32, ffiI64, ffiU8, ffiU16, ffiU32, ffiU64:
		return true
	}
	return false
}

func ffiScalarSizeAlign(t ffiType) (int, int, error) {
	if reason := ffiTypeUnsupportedReason(t); reason != "" {
		return 0, 0, fmt.Errorf("%s are not supported", reason)
	}
	switch t.kind {
	case ffiBool, ffiI8, ffiU8:
		return 1, 1, nil
	case ffiI16, ffiU16:
		return 2, 2, nil
	case ffiI32, ffiU32, ffiFloat:
		return 4, 4, nil
	case ffiI64, ffiU64, ffiDouble, ffiPointer, ffiCStr:
		return 8, 8, nil
	case ffiPad:
		if t.pad < 0 {
			return 0, 0, fmt.Errorf("negative padding is not supported")
		}
		return t.pad, 1, nil
	default:
		return 0, 0, fmt.Errorf("type kind %d is not a layout scalar", t.kind)
	}
}

// layout computes the natural 64-bit C layout for s. All six supported Scute
// targets are 64-bit little-endian, so primitive sizes and pointer alignment
// are target-neutral; explicit padding fields cover declarations that need it.
func (s ffiStruct) layout() (ffiLayout, error) {
	layout := ffiLayout{Align: 1}
	for _, field := range s.Fields {
		size, align, err := ffiScalarSizeAlign(field.Type)
		if err != nil {
			return ffiLayout{}, fmt.Errorf("field %q: %w", field.Name, err)
		}
		if align > layout.Align {
			layout.Align = align
		}
		if layout.Size%align != 0 {
			layout.Size += align - layout.Size%align
		}
		layout.Offsets = append(layout.Offsets, layout.Size)
		layout.Size += size
	}
	if layout.Align > 1 && layout.Size%layout.Align != 0 {
		layout.Size += layout.Align - layout.Size%layout.Align
	}
	return layout, nil
}

// validateFFIBindings validates every declaration in bindings. It is called
// before code generation and by declaration tests so unsupported C shapes fail
// explicitly at build/declaration time instead of producing broken IR.
func validateFFIBindings(bindings []ffiBinding) error {
	for i := range bindings {
		if err := validateFFIBinding(&bindings[i]); err != nil {
			return err
		}
	}
	return nil
}

func validateFFIBinding(b *ffiBinding) error {
	if b.Module == "" {
		return fmt.Errorf("native: FFI binding is missing a module name")
	}
	if b.LogicalLibrary == "" {
		return fmt.Errorf("native: FFI binding %s is missing a logical library name", b.Module)
	}
	for _, goos := range []string{"darwin", "linux", "windows"} {
		names := b.Candidates[goos]
		if len(names) == 0 {
			return fmt.Errorf("native: FFI binding %s has no library candidates for %s", b.Module, goos)
		}
		for _, name := range names {
			if name == "" {
				return fmt.Errorf("native: FFI binding %s has an empty library candidate for %s", b.Module, goos)
			}
			if strings.ContainsAny(name, `/\`) {
				return fmt.Errorf("native: FFI binding %s candidate %q must be a plain library name", b.Module, name)
			}
		}
	}
	// Validate struct declarations and reject cycles/nested by-value structs.
	for name, st := range b.Structs {
		if st.Name != "" && st.Name != name {
			return fmt.Errorf("native: FFI struct %s is registered under mismatched name %q", name, st.Name)
		}
		if len(st.Fields) == 0 {
			return fmt.Errorf("native: FFI struct %s has no fields", name)
		}
		for _, field := range st.Fields {
			if reason := ffiTypeUnsupportedReason(field.Type); reason != "" {
				return fmt.Errorf("native: FFI struct %s field %q: %s is not supported", name, field.Name, reason)
			}
			switch field.Type.kind {
			case ffiBool, ffiI8, ffiI16, ffiI32, ffiI64,
				ffiU8, ffiU16, ffiU32, ffiU64, ffiFloat, ffiDouble,
				ffiPointer, ffiCStr, ffiPad:
			default:
				return fmt.Errorf("native: FFI struct %s field %q struct field type kind %d is not supported (nested struct fields are not supported)", name, field.Name, field.Type.kind)
			}
		}
		if _, err := st.layout(); err != nil {
			return fmt.Errorf("native: FFI struct %s: %w", name, err)
		}
	}
	seen := make(map[string]bool)
	for fi, fn := range b.Funcs {
		if fn.Name == "" {
			return fmt.Errorf("native: FFI binding %s function %d has no name", b.Module, fi)
		}
		if seen[fn.Name] {
			return fmt.Errorf("native: FFI binding %s declares function %q twice", b.Module, fn.Name)
		}
		seen[fn.Name] = true
		if err := validateFFIReturn(b, fn); err != nil {
			return fmt.Errorf("native: FFI function %s.%s: %w", b.Module, fn.Name, err)
		}
		for _, param := range fn.Params {
			if err := validateFFIParam(b, fn, param); err != nil {
				return fmt.Errorf("native: FFI function %s.%s param %s: %w", b.Module, fn.Name, param.Name, err)
			}
		}
	}
	return nil
}

func validateFFIReturn(b *ffiBinding, fn ffiFunc) error {
	t := fn.Ret
	if reason := ffiTypeUnsupportedReason(t); reason != "" {
		return fmt.Errorf("%s are not supported", reason)
	}
	switch t.kind {
	case ffiVoid, ffiBool, ffiI8, ffiI16, ffiI32, ffiI64,
		ffiU8, ffiU16, ffiU32, ffiU64, ffiFloat, ffiDouble,
		ffiPointer, ffiCStr:
		return nil
	case ffiStructVal:
		if _, ok := b.Structs[t.structName]; !ok {
			return fmt.Errorf("unknown struct %q is not supported", t.structName)
		}
		return nil
	case ffiStructPtr, ffiScalarPtr, ffiPad:
		return fmt.Errorf("return type kind %d is not supported by the FFI subset", t.kind)
	default:
		return fmt.Errorf("return type kind %d is not supported", t.kind)
	}
}

func validateFFIParam(b *ffiBinding, fn ffiFunc, param ffiParam) error {
	if param.Name == "" {
		return fmt.Errorf("parameter has no name")
	}
	t := param.Type
	if reason := ffiTypeUnsupportedReason(t); reason != "" {
		return fmt.Errorf("%s are not supported", reason)
	}
	switch t.kind {
	case ffiBool, ffiI8, ffiI16, ffiI32, ffiI64,
		ffiU8, ffiU16, ffiU32, ffiU64, ffiFloat, ffiDouble,
		ffiPointer, ffiCStr, ffiStructVal:
		if param.Dir != ffiDirectionIn {
			return fmt.Errorf("direction is only valid for pointer parameters")
		}
		if t.kind == ffiStructVal {
			if _, ok := b.Structs[t.structName]; !ok {
				return fmt.Errorf("unknown struct %q is not supported", t.structName)
			}
		}
		return nil
	case ffiStructPtr:
		if _, ok := b.Structs[t.structName]; !ok {
			return fmt.Errorf("unknown struct %q is not supported", t.structName)
		}
		return nil
	case ffiScalarPtr:
		if t.elem == nil || !ffiIsScalar(*t.elem) || !ffiIsInteger(*t.elem) && t.elem.kind != ffiFloat && t.elem.kind != ffiDouble {
			return fmt.Errorf("pointer target must be a scalar integer, bool, float or double")
		}
		if param.Dir == ffiDirectionOut && t.nullable {
			return fmt.Errorf("nullable out pointer is not supported")
		}
		return nil
	case ffiPad:
		return fmt.Errorf("padding is only valid inside a struct declaration")
	default:
		return fmt.Errorf("parameter type kind %d is not supported", t.kind)
	}
}

// ---------------------------------------------------------------------------
// SDL2 binding declarations backing _sdl2.

// sdl2Structs declares the SDL2 structs used by the generic FFI wrappers.
// SDL_Rect is also used by SDL_FillRect/SDL_UpperBlit/SDL_GetClipRect.
var sdl2Structs = map[string]ffiStruct{
	"SDL_Rect": {
		Name: "SDL_Rect",
		Fields: []ffiStructField{
			{Name: "x", Type: ffiI32Type()},
			{Name: "y", Type: ffiI32Type()},
			{Name: "w", Type: ffiI32Type()},
			{Name: "h", Type: ffiI32Type()},
		},
	},
	"SDL_Point": {
		Name: "SDL_Point",
		Fields: []ffiStructField{
			{Name: "x", Type: ffiI32Type()},
			{Name: "y", Type: ffiI32Type()},
		},
	},
	"SDL_Color": {
		Name: "SDL_Color",
		Fields: []ffiStructField{
			{Name: "r", Type: ffiU8Type()},
			{Name: "g", Type: ffiU8Type()},
			{Name: "b", Type: ffiU8Type()},
			{Name: "a", Type: ffiU8Type()},
		},
	},
}

// sdl2Binding builds the SDL2 binding declaration used by _sdl2. Raw SDL2
// functions are exported under their real names; internal functions are
// eagerly resolved and used by generated helpers for events and pixel RGBA
// decoding, which need raw SDL_Event/SDL_PixelFormat pointers.
func sdl2Binding() ffiBinding {
	rectPtrIn := ffiStructPtrType("SDL_Rect", true)
	rectPtrOut := ffiStructPtrType("SDL_Rect", false)
	rectPtrInOut := ffiStructPtrType("SDL_Rect", true)
	return ffiBinding{
		Module:         "_sdl2",
		LogicalLibrary: "SDL2",
		Candidates: map[string][]string{
			"darwin": {
				"libSDL2-2.0.0.dylib",
				"libSDL2-2.0.dylib",
				"libSDL2.dylib",
			},
			"linux": {
				"libSDL2-2.0.so.0",
				"libSDL2-2.0.so",
				"libSDL2.so",
			},
			"windows": {
				"SDL2.dll",
			},
		},
		Structs: sdl2Structs,
		Funcs: []ffiFunc{
			{Name: "SDL_Init", Ret: ffiI32Type(), Params: []ffiParam{{Name: "flags", Type: ffiU32Type()}}},
			{Name: "SDL_InitSubSystem", Ret: ffiI32Type(), Params: []ffiParam{{Name: "flags", Type: ffiU32Type()}}},
			{Name: "SDL_Quit", Ret: ffiVoidType()},
			{Name: "SDL_QuitSubSystem", Ret: ffiVoidType(), Params: []ffiParam{{Name: "flags", Type: ffiU32Type()}}},
			{Name: "SDL_WasInit", Ret: ffiU32Type(), Params: []ffiParam{{Name: "flags", Type: ffiU32Type()}}},
			{Name: "SDL_GetError", Ret: ffiCStrType(false)},
			{Name: "SDL_ClearError", Ret: ffiVoidType()},
			{Name: "SDL_SetHint", Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "name", Type: ffiCStrType(false)},
				{Name: "value", Type: ffiCStrType(false)},
			}},
			{Name: "SDL_CreateRGBSurfaceWithFormat", Ret: ffiPointerType(true), Params: []ffiParam{
				{Name: "flags", Type: ffiU32Type()},
				{Name: "width", Type: ffiI32Type()},
				{Name: "height", Type: ffiI32Type()},
				{Name: "depth", Type: ffiI32Type()},
				{Name: "format", Type: ffiU32Type()},
			}},
			{Name: "SDL_FreeSurface", Ret: ffiVoidType(), Params: []ffiParam{{Name: "surface", Type: ffiPointerType(false)}}},
			{Name: "SDL_FillRect", Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "dst", Type: ffiPointerType(false)},
				{Name: "rect", Type: rectPtrIn, Dir: ffiDirectionIn},
				{Name: "color", Type: ffiU32Type()},
			}},
			{Name: "SDL_BlitSurface", CName: "SDL_UpperBlit", Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "src", Type: ffiPointerType(false)},
				{Name: "srcrect", Type: rectPtrIn, Dir: ffiDirectionIn},
				{Name: "dst", Type: ffiPointerType(false)},
				{Name: "dstrect", Type: rectPtrInOut, Dir: ffiDirectionInOut},
			}},
			{Name: "SDL_LockSurface", Ret: ffiI32Type(), Params: []ffiParam{{Name: "surface", Type: ffiPointerType(false)}}},
			{Name: "SDL_UnlockSurface", Ret: ffiVoidType(), Params: []ffiParam{{Name: "surface", Type: ffiPointerType(false)}}},
			{Name: "SDL_ConvertSurfaceFormat", Ret: ffiPointerType(true), Params: []ffiParam{
				{Name: "src", Type: ffiPointerType(false)},
				{Name: "pixel_format", Type: ffiU32Type()},
				{Name: "flags", Type: ffiU32Type()},
			}},
			{Name: "SDL_SetSurfaceBlendMode", Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "surface", Type: ffiPointerType(false)},
				{Name: "blendMode", Type: ffiI32Type()},
			}},
			{Name: "SDL_GetSurfaceBlendMode", Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "surface", Type: ffiPointerType(false)},
				{Name: "blendMode", Type: ffiScalarPtrType(ffiI32Type(), false), Dir: ffiDirectionOut},
			}},
			{Name: "SDL_SetColorKey", Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "surface", Type: ffiPointerType(false)},
				{Name: "flag", Type: ffiI32Type()},
				{Name: "key", Type: ffiU32Type()},
			}},
			{Name: "SDL_GetColorKey", Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "surface", Type: ffiPointerType(false)},
				{Name: "key", Type: ffiScalarPtrType(ffiU32Type(), false), Dir: ffiDirectionOut},
			}},
			{Name: "SDL_SetSurfaceAlphaMod", Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "surface", Type: ffiPointerType(false)},
				{Name: "alpha", Type: ffiU8Type()},
			}},
			{Name: "SDL_GetSurfaceAlphaMod", Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "surface", Type: ffiPointerType(false)},
				{Name: "alpha", Type: ffiScalarPtrType(ffiU8Type(), false), Dir: ffiDirectionOut},
			}},
			{Name: "SDL_SetClipRect", Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "surface", Type: ffiPointerType(false)},
				{Name: "rect", Type: rectPtrIn, Dir: ffiDirectionIn},
			}},
			{Name: "SDL_GetClipRect", Ret: ffiVoidType(), Params: []ffiParam{
				{Name: "surface", Type: ffiPointerType(false)},
				{Name: "rect", Type: rectPtrOut, Dir: ffiDirectionOut},
			}},
			{Name: "SDL_CreateWindow", Ret: ffiPointerType(true), Params: []ffiParam{
				{Name: "title", Type: ffiCStrType(false)},
				{Name: "x", Type: ffiI32Type()},
				{Name: "y", Type: ffiI32Type()},
				{Name: "w", Type: ffiI32Type()},
				{Name: "h", Type: ffiI32Type()},
				{Name: "flags", Type: ffiU32Type()},
			}},
			{Name: "SDL_DestroyWindow", Ret: ffiVoidType(), Params: []ffiParam{{Name: "window", Type: ffiPointerType(false)}}},
			{Name: "SDL_GetWindowSurface", Ret: ffiPointerType(true), Params: []ffiParam{{Name: "window", Type: ffiPointerType(false)}}},
			{Name: "SDL_UpdateWindowSurface", Ret: ffiI32Type(), Params: []ffiParam{{Name: "window", Type: ffiPointerType(false)}}},
			{Name: "SDL_GetWindowFlags", Ret: ffiU32Type(), Params: []ffiParam{{Name: "window", Type: ffiPointerType(false)}}},
			{Name: "SDL_SetWindowTitle", Ret: ffiVoidType(), Params: []ffiParam{
				{Name: "window", Type: ffiPointerType(false)},
				{Name: "title", Type: ffiCStrType(false)},
			}},
			{Name: "SDL_GetWindowTitle", Ret: ffiCStrType(true), Params: []ffiParam{{Name: "window", Type: ffiPointerType(false)}}},
			{Name: "SDL_GetCurrentVideoDriver", Ret: ffiCStrType(true)},
			{Name: "SDL_GetVideoDriver", Ret: ffiCStrType(true), Params: []ffiParam{{Name: "index", Type: ffiI32Type()}}},
			{Name: "SDL_GetTicks", Ret: ffiU32Type()},
			{Name: "SDL_Delay", Ret: ffiVoidType(), Params: []ffiParam{{Name: "ms", Type: ffiU32Type()}}},
			{Name: "SDL_GetPerformanceCounter", Ret: ffiU64Type()},
			{Name: "SDL_GetPerformanceFrequency", Ret: ffiU64Type()},
			{Name: "SDL_PumpEvents", Ret: ffiVoidType()},
			{Name: "SDL_RWFromFile", Ret: ffiPointerType(true), Params: []ffiParam{
				{Name: "file", Type: ffiCStrType(false)},
				{Name: "mode", Type: ffiCStrType(false)},
			}},
			{Name: "SDL_RWclose", Ret: ffiI32Type(), Params: []ffiParam{{Name: "context", Type: ffiPointerType(false)}}},
			{Name: "SDL_LoadBMP_RW", Ret: ffiPointerType(true), Params: []ffiParam{
				{Name: "src", Type: ffiPointerType(false)},
				{Name: "freesrc", Type: ffiI32Type()},
			}},
			{Name: "SDL_SaveBMP_RW", Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "surface", Type: ffiPointerType(false)},
				{Name: "dst", Type: ffiPointerType(false)},
				{Name: "freedst", Type: ffiI32Type()},
			}},
			// Internal SDL2 functions resolved eagerly for generated helpers.
			{Name: "SDL_MapRGBA", Internal: true, Ret: ffiU32Type(), Params: []ffiParam{
				{Name: "format", Type: ffiPointerType(false)},
				{Name: "r", Type: ffiU8Type()},
				{Name: "g", Type: ffiU8Type()},
				{Name: "b", Type: ffiU8Type()},
				{Name: "a", Type: ffiU8Type()},
			}},
			{Name: "SDL_GetRGBA", Internal: true, Ret: ffiVoidType(), Params: []ffiParam{
				{Name: "pixel", Type: ffiU32Type()},
				{Name: "format", Type: ffiPointerType(false)},
				{Name: "r", Type: ffiScalarPtrType(ffiU8Type(), false), Dir: ffiDirectionOut},
				{Name: "g", Type: ffiScalarPtrType(ffiU8Type(), false), Dir: ffiDirectionOut},
				{Name: "b", Type: ffiScalarPtrType(ffiU8Type(), false), Dir: ffiDirectionOut},
				{Name: "a", Type: ffiScalarPtrType(ffiU8Type(), false), Dir: ffiDirectionOut},
			}},
			{Name: "SDL_PollEvent", Internal: true, Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "event", Type: ffiPointerType(false)},
			}},
			{Name: "SDL_PeepEvents", Internal: true, Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "events", Type: ffiPointerType(false)},
				{Name: "numevents", Type: ffiI32Type()},
				{Name: "action", Type: ffiI32Type()},
				{Name: "minType", Type: ffiU32Type()},
				{Name: "maxType", Type: ffiU32Type()},
			}},
			{Name: "SDL_PushEvent", Internal: true, Ret: ffiI32Type(), Params: []ffiParam{
				{Name: "event", Type: ffiPointerType(false)},
			}},
		},
	}
}

// ffiBindings returns the complete binding declaration table. It is a function
// (not a mutable global slice) so tests cannot accidentally mutate the shipped
// declarations; validation runs on every copy.
func ffiBindings() []ffiBinding {
	return []ffiBinding{sdl2Binding()}
}

// ffiBindingForModule returns the binding for a Python module name.
func ffiBindingForModule(module string) (*ffiBinding, bool) {
	for _, binding := range ffiBindings() {
		if binding.Module == module {
			copy := binding
			return &copy, true
		}
	}
	return nil, false
}

// platformDefaultLibraryPaths returns the documented compile-independent
// default roots searched only when no explicit --library-path or
// SCUTE_LIBRARY_PATH roots were configured.
func platformDefaultLibraryPaths(goos string) []string {
	switch goos {
	case "darwin":
		return []string{"/opt/homebrew/lib", "/usr/local/lib", "/usr/lib"}
	case "linux":
		return []string{
			"/usr/local/lib",
			"/usr/lib",
			"/lib",
			"/usr/lib/x86_64-linux-gnu",
			"/usr/lib/aarch64-linux-gnu",
			"/lib/x86_64-linux-gnu",
			"/lib/aarch64-linux-gnu",
		}
	default:
		return nil
	}
}
