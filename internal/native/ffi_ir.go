package native

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

// FFI loader, typed wrapper and marshalling emission (ADR-0015, P11.04).
//
// Only programs that reach an FFI-backed binding module link or reference the
// platform loader symbols. The generated LLVM IR contains:
//
//   - a small loader bridge (dlopen/dlsym/dlerror on POSIX, LoadLibraryExW/
//     GetProcAddress/GetLastError on Windows) that captures loader errors as
//     tagged strings;
//   - one module init helper that searches the configured library roots (or
//     the platform defaults plus the plain candidate name), opens the first
//     candidate that succeeds, resolves every declared symbol eagerly, caches
//     the handle and function pointers for the process lifetime, and raises a
//     catchable ImportError naming the module, candidate, symbol, target and
//     loader error on failure;
//   - typed wrappers for every exported function that marshal Scute tagged
//     values to the exact C signature and back, setting the cooperative error
//     channel on TypeError/OverflowError instead of terminating;
//   - first-class binder functions using the generic stdlib binder support so
//     functions work as values, aliases and keyword calls.
//
// This file deliberately keeps the C signature subset small and explicit.
// Unsupported shapes are rejected by validateFFIBindings before emission.

// markFFI records that the program needs the native FFI loader seam.
func (e *emitter) markFFI() {
	if !e.suppressPlatform {
		e.usesFFI = true
	}
}

func ffiModuleIdent(module string) string {
	return strings.TrimPrefix(module, "_")
}

func ffiSymGlobal(ident, name string) string {
	return fmt.Sprintf("@.ffi_%s_sym_%s", ident, name)
}

func ffiLLVMType(t ffiType) string {
	switch t.kind {
	case ffiVoid:
		return "void"
	case ffiBool, ffiI8, ffiU8:
		return "i8"
	case ffiI16, ffiU16:
		return "i16"
	case ffiI32, ffiU32:
		return "i32"
	case ffiI64, ffiU64:
		return "i64"
	case ffiFloat:
		return "float"
	case ffiDouble:
		return "double"
	case ffiPointer, ffiCStr, ffiStructPtr, ffiScalarPtr:
		return "ptr"
	case ffiStructVal:
		return "" // resolved with the binding's struct table
	default:
		return "i64"
	}
}

func ffiStructLLVMType(st ffiStruct) string {
	parts := make([]string, 0, len(st.Fields))
	for _, field := range st.Fields {
		if field.Type.kind == ffiPad {
			parts = append(parts, fmt.Sprintf("[%d x i8]", field.Type.pad))
			continue
		}
		parts = append(parts, ffiLLVMType(field.Type))
	}
	if len(parts) == 0 {
		return "{}"
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

func ffiTypeInBinding(b *ffiBinding, t ffiType) string {
	if t.kind == ffiStructVal {
		if st, ok := b.Structs[t.structName]; ok {
			return ffiStructLLVMType(st)
		}
	}
	return ffiLLVMType(t)
}

func ffiIntLimits(t ffiType) (int64, int64) {
	const tagMin = -(int64(1) << 60)
	const tagMax = (int64(1) << 60) - 1
	switch t.kind {
	case ffiBool:
		return tagMin, tagMax
	case ffiI8:
		return -128, 127
	case ffiI16:
		return -32768, 32767
	case ffiI32:
		return -2147483648, 2147483647
	case ffiI64:
		return tagMin, tagMax
	case ffiU8:
		return 0, 255
	case ffiU16:
		return 0, 65535
	case ffiU32:
		return 0, 4294967295
	case ffiU64:
		return 0, tagMax
	}
	return tagMin, tagMax
}

func ffiSigned(t ffiType) bool {
	switch t.kind {
	case ffiI8, ffiI16, ffiI32, ffiI64:
		return true
	}
	return false
}

func ffiReturnAttr(t ffiType) string {
	switch t.kind {
	case ffiBool, ffiU8, ffiU16:
		return "zeroext "
	case ffiI8, ffiI16:
		return "signext "
	}
	return ""
}

func ffiParamAttr(t ffiType) string {
	switch t.kind {
	case ffiBool, ffiU8, ffiU16:
		return " zeroext"
	case ffiI8, ffiI16:
		return " signext"
	}
	return ""
}

func ffiTypeMsg(t ffiType) string {
	switch t.kind {
	case ffiCStr:
		return "TypeError: expected str for C string argument"
	case ffiPointer:
		return "TypeError: expected a native pointer handle or None"
	case ffiFloat, ffiDouble:
		return "TypeError: expected int or float for C floating-point argument"
	case ffiBool:
		return "TypeError: expected int or bool for C _Bool argument"
	default:
		return "TypeError: expected int for C integer argument"
	}
}

func ffiOverflowMsg() string {
	return "OverflowError: integer out of range for declared C type"
}
func ffiNullArgMsg() string {
	return "TypeError: null pointer passed for non-nullable parameter"
}
func ffiNullReturnMsg() string {
	return "RuntimeError: native function returned null for non-nullable pointer"
}
func ffiUpdateErrMsg() string {
	return "RuntimeError: native function returned null for non-nullable pointer"
}

func ffiNullableFlag(nullable bool) string {
	if nullable {
		return "1"
	}
	return "0"
}

// emitFFISupport emits the loader bridge, module init helpers, typed wrappers
// and binders for every declared binding. When the program does not use an FFI
// binding it emits only small stubs so simple programs and SDK-free cross
// builds reference no loader symbols.
func (e *emitter) emitFFISupport() {
	// Validate declarations before emitting anything; malformed declarations
	// fail explicitly at build time.
	if !e.usesFFI {
		e.emitFFIStubs()
		return
	}
	e.emitFFIRuntime()
	for _, binding := range ffiBindings() {
		e.emitFFIBinding(&binding)
		if binding.Module == "_sdl2" {
			e.emitSDLHelpersSupport()
		}
	}
}

func (e *emitter) emitFFIStubs() {
	for _, binding := range ffiBindings() {
		ident := ffiModuleIdent(binding.Module)
		msg := e.str(fmt.Sprintf("ImportError: %s: native FFI loader support is not linked in this build", binding.Module))
		e.line("define internal void @scute_ffi_%s_init() {", ident)
		e.line("entry:")
		e.line("  call void @scute_raise(ptr %s)", msg)
		e.line("  ret void")
		e.line("}")
		e.line("")
	}
}

func (e *emitter) emitFFIRuntime() {
	e.emitFFILoaderRuntime()
	e.line("@.ffi_last_error = internal global i64 0, align 8")
	e.rawText(`define internal void @scute_ffi_zero(ptr %p, i64 %n) {
entry:
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %body ]
  %done = icmp sge i64 %i, %n
  br i1 %done, label %exit, label %body
body:
  %ip = getelementptr i8, ptr %p, i64 %i
  store i8 0, ptr %ip
  %next = add i64 %i, 1
  br label %loop
exit:
  ret void
}

define internal void @scute_ffi_raise_import(i64 %message) {
entry:
  %class = call i64 @scute_exception_type_ImportError()
  call void @scute_raise_class(i64 %class, i64 %message)
  ret void
}

define internal i64 @scute_ffi_box_ptr(ptr %p) {
entry:
  %ptr = call ptr @scute_alloc(i64 16)
  store i64 38, ptr %ptr
  %addr = ptrtoint ptr %p to i64
  %wp = getelementptr i64, ptr %ptr, i64 1
  store i64 %addr, ptr %wp
  %tagged = ptrtoint ptr %ptr to i64
  ret i64 %tagged
}

define internal ptr @scute_ffi_ptr_arg(i64 %value, i64 %nullable, ptr %type_msg, ptr %null_msg) {
entry:
  %tag = and i64 %value, 7
  %isnone = icmp eq i64 %tag, 3
  br i1 %isnone, label %none, label %checkobj
none:
  %allownull = icmp ne i64 %nullable, 0
  br i1 %allownull, label %retnull, label %badnull
checkobj:
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %obj, label %badtype
obj:
  %nonnull = icmp ne i64 %value, 0
  br i1 %nonnull, label %kind, label %badtype
kind:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %k = load i64, ptr %ptr
  %isptr = icmp eq i64 %k, 38
  br i1 %isptr, label %load, label %badtype
load:
  %ap = getelementptr i64, ptr %ptr, i64 1
  %a = load i64, ptr %ap
  %p = inttoptr i64 %a to ptr
  ret ptr %p
retnull:
  ret ptr null
badnull:
  call void @scute_raise(ptr %null_msg)
  ret ptr null
badtype:
  call void @scute_raise(ptr %type_msg)
  ret ptr null
}

define internal ptr @scute_ffi_cstr_arg(i64 %value, i64 %nullable, ptr %type_msg, ptr %null_msg) {
entry:
  %tag = and i64 %value, 7
  %isstr = icmp eq i64 %tag, 4
  br i1 %isstr, label %str, label %checknone
str:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  ret ptr %ptr
checknone:
  %isnone = icmp eq i64 %tag, 3
  br i1 %isnone, label %none, label %badtype
none:
  %allownull = icmp ne i64 %nullable, 0
  br i1 %allownull, label %retnull, label %badnull
retnull:
  ret ptr null
badnull:
  call void @scute_raise(ptr %null_msg)
  ret ptr null
badtype:
  call void @scute_raise(ptr %type_msg)
  ret ptr null
}

define internal i64 @scute_ffi_ptr_result(ptr %p, i64 %nullable, ptr %null_msg) {
entry:
  %isnull = icmp eq ptr %p, null
  br i1 %isnull, label %null, label %ok
null:
  %allow = icmp ne i64 %nullable, 0
  br i1 %allow, label %retnone, label %bad
retnone:
  ret i64 3
bad:
  call void @scute_raise(ptr %null_msg)
  ret i64 3
ok:
  %boxed = call i64 @scute_ffi_box_ptr(ptr %p)
  ret i64 %boxed
}

define internal i64 @scute_ffi_cstr_result(ptr %p, i64 %nullable, ptr %null_msg) {
entry:
  %isnull = icmp eq ptr %p, null
  br i1 %isnull, label %null, label %ok
null:
  %allow = icmp ne i64 %nullable, 0
  br i1 %allow, label %retnone, label %bad
retnone:
  ret i64 3
bad:
  call void @scute_raise(ptr %null_msg)
  ret i64 3
ok:
  %tagged = call i64 @scute_str_from_cstr(ptr %p)
  ret i64 %tagged
}

define internal i64 @scute_ffi_int_arg(i64 %value, i64 %min, i64 %max, ptr %type_msg, ptr %overflow_msg) {
entry:
  %tag = and i64 %value, 7
  %isint = icmp eq i64 %tag, 1
  %isbool = icmp eq i64 %tag, 2
  %isnum = or i1 %isint, %isbool
  br i1 %isnum, label %num, label %checkbig
checkbig:
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %obj, label %badtype
obj:
  %nonnull = icmp ne i64 %value, 0
  br i1 %nonnull, label %loadkind, label %badtype
loadkind:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isbig = icmp eq i64 %kind, 20
  br i1 %isbig, label %overflow, label %badtype
num:
  %raw = ashr i64 %value, 3
  %below = icmp slt i64 %raw, %min
  %above = icmp sgt i64 %raw, %max
  %oor = or i1 %below, %above
  br i1 %oor, label %overflow, label %ok
ok:
  ret i64 %raw
overflow:
  call void @scute_raise(ptr %overflow_msg)
  ret i64 0
badtype:
  call void @scute_raise(ptr %type_msg)
  ret i64 0
}

define internal i8 @scute_ffi_bool_arg(i64 %value, ptr %type_msg, ptr %overflow_msg) {
entry:
  %raw = call i64 @scute_ffi_int_arg(i64 %value, i64 -1152921504606846976, i64 1152921504606846975, ptr %type_msg, ptr %overflow_msg)
  %nonzero = icmp ne i64 %raw, 0
  %b = zext i1 %nonzero to i8
  ret i8 %b
}

define internal double @scute_ffi_double_arg(i64 %value, ptr %type_msg) {
entry:
  %tag = and i64 %value, 7
  %isint = icmp eq i64 %tag, 1
  %isbool = icmp eq i64 %tag, 2
  %isnum = or i1 %isint, %isbool
  br i1 %isnum, label %num, label %checkfloat
num:
  %raw = ashr i64 %value, 3
  %d = sitofp i64 %raw to double
  ret double %d
checkfloat:
  %isfloat = icmp eq i64 %tag, 5
  br i1 %isfloat, label %flt, label %bad
flt:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %f = load double, ptr %ptr
  ret double %f
bad:
  call void @scute_raise(ptr %type_msg)
  ret double 0.0
}

define internal i64 @scute_ffi_int_result(i64 %raw) {
entry:
  %high = icmp sgt i64 %raw, 1152921504606846975
  %low = icmp slt i64 %raw, -1152921504606846976
  %big = or i1 %high, %low
  br i1 %big, label %promote, label %small
small:
  %shifted = shl i64 %raw, 3
  %tagged = or i64 %shifted, 1
  ret i64 %tagged
promote:
  %b = call i64 @scute_bigint_from_raw(i64 %raw)
  ret i64 %b
}

define internal i64 @scute_ffi_u64_result(i64 %raw) {
entry:
  %negative = icmp slt i64 %raw, 0
  br i1 %negative, label %big, label %smallcheck
smallcheck:
  %high = icmp sgt i64 %raw, 1152921504606846975
  br i1 %high, label %big, label %small
small:
  %shifted = shl i64 %raw, 3
  %tagged = or i64 %shifted, 1
  ret i64 %tagged
big:
  %ptr = call ptr @scute_bigint_alloc(i64 0, i64 2)
  %limbs = getelementptr i64, ptr %ptr, i64 3
  %lo = and i64 %raw, 4294967295
  store i64 %lo, ptr %limbs
  %hi = lshr i64 %raw, 32
  %hi1 = getelementptr i64, ptr %ptr, i64 4
  store i64 %hi, ptr %hi1
  %normalized = call i64 @scute_bigint_normalize(ptr %ptr)
  ret i64 %normalized
}

define internal i64 @scute_ffi_bool_result(i8 %raw) {
entry:
  %nonzero = icmp ne i8 %raw, 0
  %b = zext i1 %nonzero to i64
  %shifted = shl i64 %b, 3
  %tagged = or i64 %shifted, 2
  ret i64 %tagged
}

define internal i64 @scute_ffi_float_result(float %raw) {
entry:
  %d = fpext float %raw to double
  %tagged = call i64 @scute_float_make(double %d)
  ret i64 %tagged
}

define internal i64 @scute_ffi_double_result(double %raw) {
entry:
  %tagged = call i64 @scute_float_make(double %raw)
  ret i64 %tagged
}
`)
}

func (e *emitter) emitFFILoaderRuntime() {
	if e.target.GOOS == "windows" {
		prefix := e.str("Win32 error ")
		lastErrorDecl := "declare i32 @GetLastError()\n"
		if e.usesPlatform {
			// The Windows platform bridge already declares GetLastError.
			lastErrorDecl = ""
		}
		e.bytesIR(`declare ptr @LoadLibraryExW(ptr, ptr, i32)
declare ptr @GetProcAddress(ptr, ptr)
@@LASTERR@@declare i32 @FreeLibrary(ptr)
declare i32 @MultiByteToWideChar(i32, i32, ptr, i32, ptr, i32)

define internal void @scute_ffi_capture_error() {
entry:
  %code = call i32 @GetLastError()
  %c64 = zext i32 %code to i64
  %shifted = shl i64 %c64, 3
  %tagged = or i64 %shifted, 1
  %numptr = call ptr @scute_rt_str(i64 %tagged)
  %numstr = call i64 @scute_str_from_cstr(ptr %numptr)
  %pp = ptrtoint ptr @@PREFIX@@ to i64
  %prefix = or i64 %pp, 4
  %msg = call i64 @scute_str_concat(i64 %prefix, i64 %numstr)
  store i64 %msg, ptr @.ffi_last_error
  ret void
}

define internal ptr @scute_ffi_open_path(ptr %path) {
entry:
  %need = call i32 @MultiByteToWideChar(i32 65001, i32 0, ptr %path, i32 -1, ptr null, i32 0)
  %needed = icmp sle i32 %need, 0
  br i1 %needed, label %fail, label %conv
conv:
  %n64 = zext i32 %need to i64
  %bytes = shl i64 %n64, 1
  %buf = call ptr @scute_alloc(i64 %bytes)
  %got = call i32 @MultiByteToWideChar(i32 65001, i32 0, ptr %path, i32 -1, ptr %buf, i32 %need)
  %bad = icmp sle i32 %got, 0
  br i1 %bad, label %fail, label %load
load:
  %h = call ptr @LoadLibraryExW(ptr %buf, ptr null, i32 0)
  %null = icmp eq ptr %h, null
  br i1 %null, label %fail, label %ok
fail:
  call void @scute_ffi_capture_error()
  ret ptr null
ok:
  ret ptr %h
}

define internal ptr @scute_ffi_sym(ptr %handle, ptr %name) {
entry:
  %sym = call ptr @GetProcAddress(ptr %handle, ptr %name)
  %null = icmp eq ptr %sym, null
  br i1 %null, label %fail, label %ok
fail:
  call void @scute_ffi_capture_error()
  ret ptr null
ok:
  ret ptr %sym
}
`, "@@PREFIX@@", prefix, "@@LASTERR@@", lastErrorDecl)
	} else {
		flags := 2 // RTLD_NOW
		if e.target.GOOS == "darwin" {
			flags = 6 // RTLD_NOW | RTLD_LOCAL
		}
		e.bytesIR(`declare ptr @dlopen(ptr, i32)
declare ptr @dlsym(ptr, ptr)
declare ptr @dlerror()

define internal void @scute_ffi_capture_error() {
entry:
  %p = call ptr @dlerror()
  %isnull = icmp eq ptr %p, null
  br i1 %isnull, label %empty, label %copy
empty:
  %e0 = call i64 @scute_str_from_cstr(ptr null)
  br label %done
copy:
  %e1 = call i64 @scute_str_from_cstr(ptr %p)
  br label %done
done:
  %res = phi i64 [ %e0, %empty ], [ %e1, %copy ]
  store i64 %res, ptr @.ffi_last_error
  ret void
}

define internal ptr @scute_ffi_open_path(ptr %path) {
entry:
  %h = call ptr @dlopen(ptr %path, i32 @@FLAGS@@)
  %null = icmp eq ptr %h, null
  br i1 %null, label %fail, label %ok
fail:
  call void @scute_ffi_capture_error()
  ret ptr null
ok:
  ret ptr %h
}

define internal ptr @scute_ffi_sym(ptr %handle, ptr %name) {
entry:
  %clear = call ptr @dlerror()
  %sym = call ptr @dlsym(ptr %handle, ptr %name)
  %null = icmp eq ptr %sym, null
  br i1 %null, label %fail, label %ok
fail:
  call void @scute_ffi_capture_error()
  ret ptr null
ok:
  ret ptr %sym
}
`, "@@FLAGS@@", fmt.Sprintf("%d", flags))
	}
	sep := '/'
	if e.target.GOOS == "windows" {
		sep = '\\'
	}
	e.bytesIR(`define internal ptr @scute_ffi_open_joined(ptr %dir, ptr %name) {
entry:
  %dlen = call i64 @scute_cstr_bytes(ptr %dir)
  %nlen = call i64 @scute_cstr_bytes(ptr %name)
  %total0 = add i64 %dlen, %nlen
  %total = add i64 %total0, 2
  %buf = call ptr @scute_alloc(i64 %total)
  call void @scute_copy_bytes(ptr %buf, ptr %dir, i64 %dlen)
  %sepp = getelementptr i8, ptr %buf, i64 %dlen
  store i8 @@SEP@@, ptr %sepp
  %noff = add i64 %dlen, 1
  %np = getelementptr i8, ptr %buf, i64 %noff
  call void @scute_copy_bytes(ptr %np, ptr %name, i64 %nlen)
  %nuloff = add i64 %total, -1
  %nulp = getelementptr i8, ptr %buf, i64 %nuloff
  store i8 0, ptr %nulp
  %h = call ptr @scute_ffi_open_path(ptr %buf)
  ret ptr %h
}
`, "@@SEP@@", fmt.Sprintf("%d", int(sep)))
}

// emitFFIBinding emits the per-module globals, struct conversion helpers, init
// helper, typed wrappers, first-class binders and module helpers.
func (e *emitter) emitFFIBinding(b *ffiBinding) {
	ident := ffiModuleIdent(b.Module)
	e.line("@.ffi_%s_ready = internal global i64 0, align 8", ident)
	e.line("@.ffi_%s_handle = internal global ptr null, align 8", ident)
	e.line("@.ffi_%s_loaded = internal global i64 0, align 8", ident)
	for _, fn := range b.Funcs {
		e.line("%s = internal global ptr null, align 8", ffiSymGlobal(ident, fn.Name))
	}
	e.line("")
	e.emitFFIStructHelpers(b)
	e.emitFFIBindingInit(b, ident)
	for _, fn := range b.Funcs {
		if fn.Internal {
			continue
		}
		e.emitFFIFunctionWrapper(b, ident, fn)
		e.emitFFIFunctionBinder(b, ident, fn)
	}
}

func (e *emitter) emitFFIStructHelpers(b *ffiBinding) {
	names := make([]string, 0, len(b.Structs))
	for name := range b.Structs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		st := b.Structs[name]
		layout, err := st.layout()
		if err != nil {
			continue
		}
		e.emitFFIStructFromTuple(b, st, layout)
		e.emitFFIStructToTuple(b, st, layout)
		e.emitFFIStructValueFromTuple(b, st, layout)
		e.emitFFIStructValueToTuple(b, st, layout)
	}
}

func ffiNonPadFields(st ffiStruct) []ffiStructField {
	var out []ffiStructField
	for _, field := range st.Fields {
		if field.Type.kind == ffiPad {
			continue
		}
		out = append(out, field)
	}
	return out
}

// emitFFIStructFromTuple writes a Python tuple/list of scalar values into an
// aligned scratch buffer. It validates shape, arity and field conversions and
// sets the cooperative error channel on failure; it never dereferences an
// invalid Python value.
func (e *emitter) emitFFIStructFromTuple(b *ffiBinding, st ffiStruct, layout ffiLayout) {
	fields := ffiNonPadFields(st)
	fieldOffsets := make([]int, 0, len(fields))
	for i, field := range st.Fields {
		if field.Type.kind == ffiPad {
			continue
		}
		fieldOffsets = append(fieldOffsets, layout.Offsets[i])
	}
	e.line("define internal void @scute_ffi_store_%s(ptr %%scratch, i64 %%value, i64 %%nullable) {", strings.ToLower(st.Name))
	e.line("entry:")
	e.line("  %%tag = and i64 %%value, 7")
	e.line("  %%isnone = icmp eq i64 %%tag, 3")
	e.line("  br i1 %%isnone, label %%maybe_null, label %%checkseq")
	e.line("maybe_null:")
	e.line("  %%allownull = icmp ne i64 %%nullable, 0")
	e.line("  br i1 %%allownull, label %%done, label %%badnull")
	e.line("checkseq:")
	e.line("  %%islist = icmp eq i64 %%tag, 6")
	e.line("  %%istuple = icmp eq i64 %%tag, 7")
	e.line("  %%isseq = or i1 %%islist, %%istuple")
	e.line("  br i1 %%isseq, label %%seq, label %%badtype")
	e.line("seq:")
	e.line("  %%live = call i64 @scute_list_resolve(i64 %%value)")
	e.line("  %%addr = and i64 %%live, -8")
	e.line("  %%ptr = inttoptr i64 %%addr to ptr")
	e.line("  %%length = load i64, ptr %%ptr")
	e.line("  %%oklen = icmp eq i64 %%length, %d", len(fields))
	e.line("  br i1 %%oklen, label %%fields, label %%badlen")
	e.line("fields:")
	e.line("  %%base = select i1 %%islist, i64 2, i64 1")
	for i, field := range fields {
		e.line("  %%ep%d = add i64 %%base, %d", i, i)
		e.line("  %%epp%d = getelementptr i64, ptr %%ptr, i64 %%ep%d", i, i)
		e.line("  %%ev%d = load i64, ptr %%epp%d", i, i)
		e.emitFFIFieldStore("  ", fmt.Sprintf("%%scratch"), field.Type, fmt.Sprintf("%%ev%d", i), fieldOffsets[i], fmt.Sprintf("f%d", i))
	}
	e.rawText("  br label %done")
	e.line("done:")
	e.line("  ret void")
	e.line("badnull:")
	e.line("  call void @scute_raise(ptr %s)", e.str(ffiNullArgMsg()))
	e.line("  ret void")
	e.line("badtype:")
	e.line("  call void @scute_raise(ptr %s)", e.str("TypeError: expected a sequence of struct field values"))
	e.line("  ret void")
	e.line("badlen:")
	e.line("  call void @scute_raise(ptr %s)", e.str("ValueError: struct field sequence has the wrong length"))
	e.line("  ret void")
	e.line("}")
	e.line("")
}

// emitFFIFieldStore emits native conversion + store at a byte offset in
// scratch. The scratch pointer is always %scratch.
func (e *emitter) emitFFIFieldStore(indent, scratch string, t ffiType, value string, offset int, suffix string) {
	typemsg := e.str(ffiTypeMsg(t))
	overflow := e.str(ffiOverflowMsg())
	nullmsg := e.str(ffiNullArgMsg())
	nullret := e.str(ffiNullReturnMsg())
	switch t.kind {
	case ffiBool:
		e.line("%s%%b%s = call i8 @scute_ffi_bool_arg(i64 %s, ptr %s, ptr %s)", indent, suffix, value, typemsg, overflow)
		e.line("%s%%sp%s = getelementptr i8, ptr %s, i64 %d", indent, suffix, scratch, offset)
		e.line("%sstore i8 %%b%s, ptr %%sp%s", indent, suffix, suffix)
	case ffiI8, ffiI16, ffiI32, ffiI64, ffiU8, ffiU16, ffiU32, ffiU64:
		min, max := ffiIntLimits(t)
		raw := fmt.Sprintf("%%raw%s", suffix)
		e.line("%s%s = call i64 @scute_ffi_int_arg(i64 %s, i64 %d, i64 %d, ptr %s, ptr %s)", indent, raw, value, min, max, typemsg, overflow)
		native := raw
		width := ffiLLVMType(t)
		if width != "i64" {
			native = fmt.Sprintf("%%nat%s", suffix)
			e.line("%s%s = trunc i64 %s to %s", indent, native, raw, width)
		}
		e.line("%s%%sp%s = getelementptr i8, ptr %s, i64 %d", indent, suffix, scratch, offset)
		e.line("%sstore %s %s, ptr %%sp%s", indent, width, native, suffix)
	case ffiFloat, ffiDouble:
		d := fmt.Sprintf("%%d%s", suffix)
		e.line("%s%s = call double @scute_ffi_double_arg(i64 %s, ptr %s)", indent, d, value, typemsg)
		if t.kind == ffiFloat {
			f := fmt.Sprintf("%%fl%s", suffix)
			e.line("%s%s = fptrunc double %s to float", indent, f, d)
			e.line("%s%%sp%s = getelementptr i8, ptr %s, i64 %d", indent, suffix, scratch, offset)
			e.line("%sstore float %s, ptr %%sp%s", indent, f, suffix)
		} else {
			e.line("%s%%sp%s = getelementptr i8, ptr %s, i64 %d", indent, suffix, scratch, offset)
			e.line("%sstore double %s, ptr %%sp%s", indent, d, suffix)
		}
	case ffiPointer:
		p := fmt.Sprintf("%%p%s", suffix)
		e.line("%s%s = call ptr @scute_ffi_ptr_arg(i64 %s, i64 %s, ptr %s, ptr %s)", indent, p, value, ffiNullableFlag(t.nullable), typemsg, nullmsg)
		e.line("%s%%sp%s = getelementptr i8, ptr %s, i64 %d", indent, suffix, scratch, offset)
		e.line("%sstore ptr %s, ptr %%sp%s", indent, p, suffix)
	case ffiCStr:
		p := fmt.Sprintf("%%c%s", suffix)
		e.line("%s%s = call ptr @scute_ffi_cstr_arg(i64 %s, i64 %s, ptr %s, ptr %s)", indent, p, value, ffiNullableFlag(t.nullable), typemsg, nullmsg)
		e.line("%s%%sp%s = getelementptr i8, ptr %s, i64 %d", indent, suffix, scratch, offset)
		e.line("%sstore ptr %s, ptr %%sp%s", indent, p, suffix)
	default:
		e.line("%s%%sp%s = getelementptr i8, ptr %s, i64 %d", indent, suffix, scratch, offset)
		e.line("%sstore i64 0, ptr %%sp%s", indent, suffix)
	}
	_ = nullret
}

// emitFFIStructToTuple reads scalar fields from scratch and builds a Python
// tuple in declaration order.
func (e *emitter) emitFFIStructToTuple(b *ffiBinding, st ffiStruct, layout ffiLayout) {
	fields := ffiNonPadFields(st)
	fieldOffsets := make([]int, 0, len(fields))
	for i, field := range st.Fields {
		if field.Type.kind == ffiPad {
			continue
		}
		fieldOffsets = append(fieldOffsets, layout.Offsets[i])
	}
	e.line("define internal i64 @scute_ffi_tuple_%s(ptr %%scratch) {", strings.ToLower(st.Name))
	e.line("entry:")
	e.line("  %%tuple = call i64 @scute_tuple_new(i64 %d)", len(fields))
	for i, field := range fields {
		tagged := e.emitFFIFieldLoad("  ", "%scratch", field.Type, fieldOffsets[i], fmt.Sprintf("r%d", i))
		e.line("  call void @scute_tuple_init(i64 %%tuple, i64 %d, i64 %s)", i, tagged)
	}
	e.line("  ret i64 %%tuple")
	e.line("}")
	e.line("")
}

// emitFFIFieldLoad loads a scalar field from scratch and converts it to a
// tagged Python value.
func (e *emitter) emitFFIFieldLoad(indent, scratch string, t ffiType, offset int, suffix string) string {
	nullmsg := e.str(ffiNullReturnMsg())
	switch t.kind {
	case ffiBool:
		e.line("%s%%lp%s = getelementptr i8, ptr %s, i64 %d", indent, suffix, scratch, offset)
		e.line("%s%%lv%s = load i8, ptr %%lp%s", indent, suffix, suffix)
		e.line("%s%%lt%s = call i64 @scute_ffi_bool_result(i8 %%lv%s)", indent, suffix, suffix)
		return fmt.Sprintf("%%lt%s", suffix)
	case ffiI8, ffiI16, ffiI32, ffiI64, ffiU8, ffiU16, ffiU32, ffiU64:
		width := ffiLLVMType(t)
		e.line("%s%%lp%s = getelementptr i8, ptr %s, i64 %d", indent, suffix, scratch, offset)
		e.line("%s%%lv%s = load %s, ptr %%lp%s", indent, suffix, width, suffix)
		var raw string
		if width == "i64" {
			raw = fmt.Sprintf("%%lv%s", suffix)
		} else {
			raw = fmt.Sprintf("%%lx%s", suffix)
			if ffiSigned(t) {
				e.line("%s%s = sext %s %%lv%s to i64", indent, raw, width, suffix)
			} else {
				e.line("%s%s = zext %s %%lv%s to i64", indent, raw, width, suffix)
			}
		}
		if t.kind == ffiU64 {
			e.line("%s%%lt%s = call i64 @scute_ffi_u64_result(i64 %s)", indent, suffix, raw)
		} else {
			e.line("%s%%lt%s = call i64 @scute_ffi_int_result(i64 %s)", indent, suffix, raw)
		}
		return fmt.Sprintf("%%lt%s", suffix)
	case ffiFloat:
		e.line("%s%%lp%s = getelementptr i8, ptr %s, i64 %d", indent, suffix, scratch, offset)
		e.line("%s%%lv%s = load float, ptr %%lp%s", indent, suffix, suffix)
		e.line("%s%%lt%s = call i64 @scute_ffi_float_result(float %%lv%s)", indent, suffix, suffix)
		return fmt.Sprintf("%%lt%s", suffix)
	case ffiDouble:
		e.line("%s%%lp%s = getelementptr i8, ptr %s, i64 %d", indent, suffix, scratch, offset)
		e.line("%s%%lv%s = load double, ptr %%lp%s", indent, suffix, suffix)
		e.line("%s%%lt%s = call i64 @scute_ffi_double_result(double %%lv%s)", indent, suffix, suffix)
		return fmt.Sprintf("%%lt%s", suffix)
	case ffiPointer:
		e.line("%s%%lp%s = getelementptr i8, ptr %s, i64 %d", indent, suffix, scratch, offset)
		e.line("%s%%lv%s = load ptr, ptr %%lp%s", indent, suffix, suffix)
		e.line("%s%%lt%s = call i64 @scute_ffi_ptr_result(ptr %%lv%s, i64 %s, ptr %s)", indent, suffix, suffix, ffiNullableFlag(t.nullable), nullmsg)
		return fmt.Sprintf("%%lt%s", suffix)
	case ffiCStr:
		e.line("%s%%lp%s = getelementptr i8, ptr %s, i64 %d", indent, suffix, scratch, offset)
		e.line("%s%%lv%s = load ptr, ptr %%lp%s", indent, suffix, suffix)
		e.line("%s%%lt%s = call i64 @scute_ffi_cstr_result(ptr %%lv%s, i64 %s, ptr %s)", indent, suffix, suffix, ffiNullableFlag(t.nullable), nullmsg)
		return fmt.Sprintf("%%lt%s", suffix)
	}
	return "3"
}

// emitFFIStructValueFromTuple builds a by-value LLVM struct from a Python
// tuple/list; used for by-value struct arguments. The validation mirrors
// emitFFIStructFromTuple but returns the aggregate directly.
func (e *emitter) emitFFIStructValueFromTuple(b *ffiBinding, st ffiStruct, layout ffiLayout) {
	fields := ffiNonPadFields(st)
	llvmType := ffiStructLLVMType(st)
	e.line("define internal %s @scute_ffi_val_%s(i64 %%value) {", llvmType, strings.ToLower(st.Name))
	e.line("entry:")
	e.line("  %%tag = and i64 %%value, 7")
	e.line("  %%islist = icmp eq i64 %%tag, 6")
	e.line("  %%istuple = icmp eq i64 %%tag, 7")
	e.line("  %%isseq = or i1 %%islist, %%istuple")
	e.line("  br i1 %%isseq, label %%seq, label %%badtype")
	e.line("seq:")
	e.line("  %%live = call i64 @scute_list_resolve(i64 %%value)")
	e.line("  %%addr = and i64 %%live, -8")
	e.line("  %%ptr = inttoptr i64 %%addr to ptr")
	e.line("  %%length = load i64, ptr %%ptr")
	e.line("  %%oklen = icmp eq i64 %%length, %d", len(fields))
	e.line("  br i1 %%oklen, label %%fields, label %%badlen")
	e.line("fields:")
	e.line("  %%base = select i1 %%islist, i64 2, i64 1")
	// Build the aggregate with insertvalue for each declared field in order
	// (pads are inserted as zero byte arrays).
	agg := "undef"
	fieldIndex := 0
	nonPad := 0
	for _, field := range st.Fields {
		if field.Type.kind == ffiPad {
			next := fmt.Sprintf("%%agg%d", fieldIndex+1)
			e.line("  %s = insertvalue %s %s, [%d x i8] zeroinitializer, %d", next, llvmType, agg, field.Type.pad, fieldIndex)
			agg = next
			fieldIndex++
			continue
		}
		fld := fields[nonPad]
		e.line("  %%ep%d = add i64 %%base, %d", nonPad, nonPad)
		e.line("  %%epp%d = getelementptr i64, ptr %%ptr, i64 %%ep%d", nonPad, nonPad)
		e.line("  %%ev%d = load i64, ptr %%epp%d", nonPad, nonPad)
		typemsg := e.str(ffiTypeMsg(fld.Type))
		overflow := e.str(ffiOverflowMsg())
		nullmsg := e.str(ffiNullArgMsg())
		var val string
		switch fld.Type.kind {
		case ffiBool:
			val = fmt.Sprintf("%%fb%d", nonPad)
			e.line("  %s = call i8 @scute_ffi_bool_arg(i64 %%ev%d, ptr %s, ptr %s)", val, nonPad, typemsg, overflow)
		case ffiI8, ffiI16, ffiI32, ffiI64, ffiU8, ffiU16, ffiU32, ffiU64:
			raw := fmt.Sprintf("%%fr%d", nonPad)
			min, max := ffiIntLimits(fld.Type)
			e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%ev%d, i64 %d, i64 %d, ptr %s, ptr %s)", raw, nonPad, min, max, typemsg, overflow)
			width := ffiLLVMType(fld.Type)
			if width == "i64" {
				val = raw
			} else {
				val = fmt.Sprintf("%%fn%d", nonPad)
				e.line("  %s = trunc i64 %s to %s", val, raw, width)
			}
		case ffiFloat:
			d := fmt.Sprintf("%%fd%d", nonPad)
			e.line("  %s = call double @scute_ffi_double_arg(i64 %%ev%d, ptr %s)", d, nonPad, typemsg)
			val = fmt.Sprintf("%%ff%d", nonPad)
			e.line("  %s = fptrunc double %s to float", val, d)
		case ffiDouble:
			val = fmt.Sprintf("%%fdv%d", nonPad)
			e.line("  %s = call double @scute_ffi_double_arg(i64 %%ev%d, ptr %s)", val, nonPad, typemsg)
		case ffiPointer:
			val = fmt.Sprintf("%%fp%d", nonPad)
			e.line("  %s = call ptr @scute_ffi_ptr_arg(i64 %%ev%d, i64 %s, ptr %s, ptr %s)", val, nonPad, ffiNullableFlag(fld.Type.nullable), typemsg, nullmsg)
		case ffiCStr:
			val = fmt.Sprintf("%%fc%d", nonPad)
			e.line("  %s = call ptr @scute_ffi_cstr_arg(i64 %%ev%d, i64 %s, ptr %s, ptr %s)", val, nonPad, ffiNullableFlag(fld.Type.nullable), typemsg, nullmsg)
		default:
			val = "null"
		}
		next := fmt.Sprintf("%%agg%d", fieldIndex+1)
		e.line("  %s = insertvalue %s %s, %s %s, %d", next, llvmType, agg, ffiLLVMType(fld.Type), val, fieldIndex)
		agg = next
		fieldIndex++
		nonPad++
	}
	e.line("  ret %s %s", llvmType, agg)
	e.line("badtype:")
	e.line("  call void @scute_raise(ptr %s)", e.str("TypeError: expected a sequence of struct field values"))
	e.line("  ret %s zeroinitializer", llvmType)
	e.line("badlen:")
	e.line("  call void @scute_raise(ptr %s)", e.str("ValueError: struct field sequence has the wrong length"))
	e.line("  ret %s zeroinitializer", llvmType)
	e.line("}")
	e.line("")
}

// emitFFIStructValueToTuple converts a by-value struct return into a Python
// tuple.
func (e *emitter) emitFFIStructValueToTuple(b *ffiBinding, st ffiStruct, layout ffiLayout) {
	fields := ffiNonPadFields(st)
	llvmType := ffiStructLLVMType(st)
	e.line("define internal i64 @scute_ffi_structpy_%s(%s %%value) {", strings.ToLower(st.Name), llvmType)
	e.line("entry:")
	e.line("  %%tuple = call i64 @scute_tuple_new(i64 %d)", len(fields))
	nonPad := 0
	for idx, field := range st.Fields {
		if field.Type.kind == ffiPad {
			continue
		}
		fld := fields[nonPad]
		extracted := fmt.Sprintf("%%x%d", nonPad)
		e.line("  %s = extractvalue %s %%value, %d", extracted, llvmType, idx)
		nullmsg := e.str(ffiNullReturnMsg())
		var tagged string
		switch fld.Type.kind {
		case ffiBool:
			tagged = fmt.Sprintf("%%t%d", nonPad)
			e.line("  %s = call i64 @scute_ffi_bool_result(i8 %s)", tagged, extracted)
		case ffiI8, ffiI16, ffiI32, ffiI64, ffiU8, ffiU16, ffiU32, ffiU64:
			width := ffiLLVMType(fld.Type)
			var raw string
			if width == "i64" {
				raw = extracted
			} else {
				raw = fmt.Sprintf("%%z%d", nonPad)
				if ffiSigned(fld.Type) {
					e.line("  %s = sext %s %s to i64", raw, width, extracted)
				} else {
					e.line("  %s = zext %s %s to i64", raw, width, extracted)
				}
			}
			tagged = fmt.Sprintf("%%t%d", nonPad)
			if fld.Type.kind == ffiU64 {
				e.line("  %s = call i64 @scute_ffi_u64_result(i64 %s)", tagged, raw)
			} else {
				e.line("  %s = call i64 @scute_ffi_int_result(i64 %s)", tagged, raw)
			}
		case ffiFloat:
			tagged = fmt.Sprintf("%%t%d", nonPad)
			e.line("  %s = call i64 @scute_ffi_float_result(float %s)", tagged, extracted)
		case ffiDouble:
			tagged = fmt.Sprintf("%%t%d", nonPad)
			e.line("  %s = call i64 @scute_ffi_double_result(double %s)", tagged, extracted)
		case ffiPointer:
			tagged = fmt.Sprintf("%%t%d", nonPad)
			e.line("  %s = call i64 @scute_ffi_ptr_result(ptr %s, i64 %s, ptr %s)", tagged, extracted, ffiNullableFlag(fld.Type.nullable), nullmsg)
		case ffiCStr:
			tagged = fmt.Sprintf("%%t%d", nonPad)
			e.line("  %s = call i64 @scute_ffi_cstr_result(ptr %s, i64 %s, ptr %s)", tagged, extracted, ffiNullableFlag(fld.Type.nullable), nullmsg)
		default:
			tagged = "3"
		}
		e.line("  call void @scute_tuple_init(i64 %%tuple, i64 %d, i64 %s)", nonPad, tagged)
		nonPad++
	}
	e.line("  ret i64 %%tuple")
	e.line("}")
	e.line("")
}

// emitFFITaggedConst emits an SSA tagged string value for a static Go string.
func (e *emitter) emitFFITaggedConst(value string) string {
	ptr := e.temp()
	e.line("  %s = ptrtoint ptr %s to i64", ptr, e.str(value))
	tag := e.temp()
	e.line("  %s = or i64 %s, 4", tag, ptr)
	return tag
}

func (e *emitter) emitFFIConcat(a, b string) string {
	out := e.temp()
	e.line("  %s = call i64 @scute_str_concat(i64 %s, i64 %s)", out, a, b)
	return out
}

func (e *emitter) emitFFILoadError() string {
	raw := e.temp()
	e.line("  %s = load i64, ptr @.ffi_last_error", raw)
	zero := e.temp()
	e.line("  %s = icmp eq i64 %s, 0", zero, raw)
	fallback := e.emitFFITaggedConst("unknown loader error")
	err := e.temp()
	e.line("  %s = select i1 %s, i64 %s, i64 %s", err, zero, fallback, raw)
	return err
}

func (e *emitter) emitFFIBindingInit(b *ffiBinding, ident string) {
	candidates, _ := b.candidates(e.target.GOOS)
	roots := e.program.LibraryPaths
	explicit := len(roots) > 0
	if !explicit && e.target.GOOS != "windows" {
		roots = platformDefaultLibraryPaths(e.target.GOOS)
	}
	sep := "/"
	if e.target.GOOS == "windows" {
		sep = "\\"
	}
	var searched []string
	if explicit {
		for _, root := range roots {
			for _, cand := range candidates {
				searched = append(searched, root+sep+cand)
			}
		}
	} else {
		for _, root := range roots {
			for _, cand := range candidates {
				searched = append(searched, root+sep+cand)
			}
		}
		for _, cand := range candidates {
			searched = append(searched, cand)
		}
	}
	candidateList := strings.Join(candidates, ", ")
	searchList := strings.Join(searched, ", ")
	missingPrefix := fmt.Sprintf("%s: cannot load %s shared library for target %s (candidates: %s; searched: %s): ",
		b.Module, b.LogicalLibrary, e.target.String(), candidateList, searchList)

	e.line("define internal void @scute_ffi_%s_init() {", ident)
	e.line("entry:")
	e.line("  %%ready = load i64, ptr @.ffi_%s_ready", ident)
	e.line("  %%isready = icmp ne i64 %%ready, 0")
	e.line("  br i1 %%isready, label %%done, label %%checkhandle")
	e.line("checkhandle:")
	e.line("  %%h0 = load ptr, ptr @.ffi_%s_handle", ident)
	e.line("  %%haveh = icmp ne ptr %%h0, null")
	e.line("  br i1 %%haveh, label %%resolve, label %%open")
	e.line("open:")
	// Attempt chain. Each attempt branches to loaded on success, otherwise
	// falls through to the next block.
	type ffiAttempt struct {
		kind string // joined or plain
		root string
		cand string
	}
	var attempts []ffiAttempt
	if explicit {
		// Root precedence: every candidate name is tried in the first explicit
		// root before moving to the next root.
		for _, root := range roots {
			for _, cand := range candidates {
				attempts = append(attempts, ffiAttempt{"joined", root, cand})
			}
		}
	} else if e.target.GOOS != "windows" {
		for _, root := range roots {
			for _, cand := range candidates {
				attempts = append(attempts, ffiAttempt{"joined", root, cand})
			}
		}
		for _, cand := range candidates {
			attempts = append(attempts, ffiAttempt{"plain", "", cand})
		}
	} else {
		for _, cand := range candidates {
			attempts = append(attempts, ffiAttempt{"plain", "", cand})
		}
	}
	for index, attempt := range attempts {
		next := e.label("open_next")
		ok := e.label("open_ok")
		var call string
		var loadedName string
		if attempt.kind == "joined" {
			call = fmt.Sprintf("call ptr @scute_ffi_open_joined(ptr %s, ptr %s)", e.str(attempt.root), e.str(attempt.cand))
			loadedName = attempt.root + sep + attempt.cand
		} else {
			call = fmt.Sprintf("call ptr @scute_ffi_open_path(ptr %s)", e.str(attempt.cand))
			loadedName = attempt.cand
		}
		h := e.temp()
		e.line("  %s = %s", h, call)
		isnull := e.temp()
		e.line("  %s = icmp eq ptr %s, null", isnull, h)
		e.line("  br i1 %s, label %%%s, label %%%s", isnull, next, ok)
		e.line("%s:", ok)
		e.line("  store ptr %s, ptr @.ffi_%s_handle", h, ident)
		tagged := e.emitFFITaggedConst(loadedName)
		e.line("  store i64 %s, ptr @.ffi_%s_loaded", tagged, ident)
		e.line("  br label %%resolve")
		e.line("%s:", next)
		_ = index
	}
	// All attempts failed.
	e.line("  br label %%open_failed")
	e.line("open_failed:")
	prefix := e.emitFFITaggedConst(missingPrefix)
	err := e.emitFFILoadError()
	msg := e.emitFFIConcat(prefix, err)
	e.line("  call void @scute_ffi_raise_import(i64 %s)", msg)
	e.line("  ret void")

	e.line("resolve:")
	e.line("  %%hdl = load ptr, ptr @.ffi_%s_handle", ident)
	for _, fn := range b.Funcs {
		symGlobal := ffiSymGlobal(ident, fn.Name)
		load := e.temp()
		need := e.temp()
		fetch := e.label("sym_fetch")
		have := e.label("sym_have")
		e.line("  %s = load ptr, ptr %s", load, symGlobal)
		e.line("  %s = icmp eq ptr %s, null", need, load)
		e.line("  br i1 %s, label %%%s, label %%%s", need, fetch, have)
		e.line("%s:", fetch)
		resolved := e.temp()
		e.line("  %s = call ptr @scute_ffi_sym(ptr %%hdl, ptr %s)", resolved, e.str(fn.Symbol()))
		missing := e.temp()
		e.line("  %s = icmp eq ptr %s, null", missing, resolved)
		missingLabel := e.label("sym_missing")
		storeLabel := e.label("sym_store")
		e.line("  br i1 %s, label %%%s, label %%%s", missing, missingLabel, storeLabel)
		e.line("%s:", storeLabel)
		e.line("  store ptr %s, ptr %s", resolved, symGlobal)
		e.line("  br label %%%s", have)
		e.line("%s:", missingLabel)
		// Build missing-symbol ImportError naming module, library/candidate,
		// symbol, target and captured loader error.
		prefixText := fmt.Sprintf("%s: missing symbol '%s' in %s library ", b.Module, fn.Symbol(), b.LogicalLibrary)
		midText := fmt.Sprintf(" for target %s: ", e.target.String())
		loaded := e.temp()
		e.line("  %s = load i64, ptr @.ffi_%s_loaded", loaded, ident)
		err := e.emitFFILoadError()
		part1 := e.emitFFIConcat(e.emitFFITaggedConst(prefixText), loaded)
		part2 := e.emitFFIConcat(part1, e.emitFFITaggedConst(midText))
		full := e.emitFFIConcat(part2, err)
		e.line("  call void @scute_ffi_raise_import(i64 %s)", full)
		e.line("  ret void")
		e.line("%s:", have)
	}
	e.line("  store i64 1, ptr @.ffi_%s_ready", ident)
	e.rawText("  br label %done")
	e.line("done:")
	e.line("  ret void")
	e.line("}")
	e.line("")
}

// ffiCallArg describes one native argument at the C call site.
type ffiCallArg struct {
	typ    ffiType
	expr   string
	llvmTy string
}

func (e *emitter) emitFFIFunctionWrapper(b *ffiBinding, ident string, fn ffiFunc) {
	// Python-facing parameters exclude out-only pointer parameters.
	var pyParams []ffiParam
	argIndex := make(map[int]int)
	for i, p := range fn.Params {
		if isFFIOutOnly(p) {
			continue
		}
		argIndex[i] = len(pyParams)
		pyParams = append(pyParams, p)
	}
	// Wrapper signature.
	var sigParts []string
	for i := range pyParams {
		sigParts = append(sigParts, fmt.Sprintf("i64 %%a%d", i))
	}
	sig := ""
	if len(sigParts) > 0 {
		sig = strings.Join(sigParts, ", ")
	}
	e.line("define internal i64 @scute_ffi_%s_call_%s(%s) {", ident, fn.Name, sig)
	e.line("entry:")

	// Allocate scratch for every pointer parameter.
	type scratchInfo struct {
		name     string
		ptr      string
		typ      ffiType
		paramIdx int
		argIdx   int
	}
	var scratches []scratchInfo
	scratchByParam := make(map[int]scratchInfo)
	for i, p := range fn.Params {
		if p.Type.kind != ffiStructPtr && p.Type.kind != ffiScalarPtr {
			continue
		}
		alloc := fmt.Sprintf("%%s%d", i)
		info := scratchInfo{name: alloc, ptr: alloc, typ: p.Type, paramIdx: i, argIdx: -1}
		if idx, ok := argIndex[i]; ok {
			info.argIdx = idx
		}
		// Reuse the alloca name as pointer; for structs allocate exact size.
		if p.Type.kind == ffiStructPtr {
			st := b.Structs[p.Type.structName]
			layout, _ := st.layout()
			e.line("  %s = alloca i8, i32 %d, align %d", alloc, layout.Size, layout.Align)
			e.line("  call void @scute_ffi_zero(ptr %s, i64 %d)", alloc, layout.Size)
		} else {
			size, align := scalarSizeAlignForFFI(*p.Type.elem)
			e.line("  %s = alloca i8, i32 %d, align %d", alloc, size, align)
			e.line("  call void @scute_ffi_zero(ptr %s, i64 %d)", alloc, size)
		}
		scratches = append(scratches, info)
		scratchByParam[i] = info
	}

	// Marshal Python-facing arguments in C parameter order. Non-pointer
	// arguments become SSA native values; pointer scratch params are filled.
	nativeArgs := make([]ffiCallArg, len(fn.Params))
	passPtrExpr := make(map[int]string)
	for i, p := range fn.Params {
		t := p.Type
		switch t.kind {
		case ffiStructPtr:
			info := scratchByParam[i]
			if p.Dir == ffiDirectionOut {
				passPtrExpr[i] = fmt.Sprintf("%s", info.ptr)
				continue
			}
			a := fmt.Sprintf("%%a%d", info.argIdx)
			typemsg := e.str("TypeError: expected a sequence of struct field values or None")
			nullmsg := e.str(ffiNullArgMsg())
			_ = typemsg
			_ = nullmsg
			e.line("  call void @scute_ffi_store_%s(ptr %s, i64 %s, i64 %s)", strings.ToLower(t.structName), info.ptr, a, ffiNullableFlag(t.nullable))
			if t.nullable {
				tag := e.temp()
				e.line("  %s = and i64 %s, 7", tag, a)
				isnone := e.temp()
				e.line("  %s = icmp eq i64 %s, 3", isnone, tag)
				sel := e.temp()
				e.line("  %s = select i1 %s, ptr null, ptr %s", sel, isnone, info.ptr)
				passPtrExpr[i] = sel
			} else {
				passPtrExpr[i] = info.ptr
			}
			nativeArgs[i] = ffiCallArg{typ: t, llvmTy: "ptr"}
		case ffiScalarPtr:
			info := scratchByParam[i]
			if p.Dir == ffiDirectionOut {
				passPtrExpr[i] = info.ptr
				nativeArgs[i] = ffiCallArg{typ: t, llvmTy: "ptr"}
				continue
			}
			a := fmt.Sprintf("%%a%d", info.argIdx)
			elem := *t.elem
			native := e.emitFFIScalarArg(elem, a)
			width := ffiLLVMType(elem)
			e.line("  store %s %s, ptr %s", width, native, info.ptr)
			passPtrExpr[i] = info.ptr
			nativeArgs[i] = ffiCallArg{typ: t, llvmTy: "ptr"}
		case ffiStructVal:
			a := fmt.Sprintf("%%a%d", argIndex[i])
			val := fmt.Sprintf("%%sa%d", i)
			e.line("  %s = call %s @scute_ffi_val_%s(i64 %s)", val, ffiStructLLVMType(b.Structs[t.structName]), strings.ToLower(t.structName), a)
			nativeArgs[i] = ffiCallArg{typ: t, expr: val, llvmTy: ffiStructLLVMType(b.Structs[t.structName])}
		case ffiCStr:
			a := fmt.Sprintf("%%a%d", argIndex[i])
			pv := fmt.Sprintf("%%cp%d", i)
			e.line("  %s = call ptr @scute_ffi_cstr_arg(i64 %s, i64 %s, ptr %s, ptr %s)", pv, a, ffiNullableFlag(t.nullable), e.str(ffiTypeMsg(t)), e.str(ffiNullArgMsg()))
			nativeArgs[i] = ffiCallArg{typ: t, expr: pv, llvmTy: "ptr"}
		case ffiPointer:
			a := fmt.Sprintf("%%a%d", argIndex[i])
			pv := fmt.Sprintf("%%pp%d", i)
			e.line("  %s = call ptr @scute_ffi_ptr_arg(i64 %s, i64 %s, ptr %s, ptr %s)", pv, a, ffiNullableFlag(t.nullable), e.str(ffiTypeMsg(t)), e.str(ffiNullArgMsg()))
			nativeArgs[i] = ffiCallArg{typ: t, expr: pv, llvmTy: "ptr"}
		default:
			a := fmt.Sprintf("%%a%d", argIndex[i])
			native := e.emitFFIScalarArg(t, a)
			nativeArgs[i] = ffiCallArg{typ: t, expr: native, llvmTy: ffiLLVMType(t)}
		}
	}

	pending := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pending)
	raised := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", raised, pending)
	e.line("  br i1 %s, label %%ffi_fail, label %%ffi_call", raised)
	e.line("ffi_fail:")
	e.line("  ret i64 3")
	e.line("ffi_call:")

	symGlobal := ffiSymGlobal(ident, fn.Name)
	sym := e.temp()
	e.line("  %s = load ptr, ptr %s", sym, symGlobal)
	var callArgs []string
	for i, p := range fn.Params {
		if p.Type.kind == ffiStructPtr || p.Type.kind == ffiScalarPtr {
			callArgs = append(callArgs, fmt.Sprintf("ptr %s", passPtrExpr[i]))
			continue
		}
		na := nativeArgs[i]
		callArgs = append(callArgs, fmt.Sprintf("%s%s %s", na.llvmTy, ffiParamAttr(na.typ), na.expr))
	}
	argList := strings.Join(callArgs, ", ")
	var retExpr string
	retNativeType := ""
	if fn.Ret.kind == ffiVoid {
		e.line("  call void %s(%s)", sym, argList)
		retExpr = "i64 3"
	} else {
		retLLVM := ffiTypeInBinding(b, fn.Ret)
		retNativeType = retLLVM
		retVar := e.temp()
		attr := ffiReturnAttr(fn.Ret)
		e.line("  %s = call %s%s %s(%s)", retVar, attr, retLLVM, sym, argList)
		retExpr = retVar
	}

	// Convert the C return value to a tagged Python value (if not void).
	var taggedRet string
	switch fn.Ret.kind {
	case ffiVoid:
		taggedRet = fmt.Sprintf("i64 %d", tagNone)
	case ffiBool:
		v := e.temp()
		e.line("  %s = call i64 @scute_ffi_bool_result(i8 %s)", v, retExpr)
		taggedRet = v
	case ffiI8, ffiI16, ffiI32, ffiI64, ffiU8, ffiU16, ffiU32, ffiU64:
		width := ffiLLVMType(fn.Ret)
		raw := retExpr
		if width != "i64" {
			conv := e.temp()
			if ffiSigned(fn.Ret) {
				e.line("  %s = sext %s %s to i64", conv, width, retExpr)
			} else {
				e.line("  %s = zext %s %s to i64", conv, width, retExpr)
			}
			raw = conv
		}
		v := e.temp()
		if fn.Ret.kind == ffiU64 {
			e.line("  %s = call i64 @scute_ffi_u64_result(i64 %s)", v, raw)
		} else {
			e.line("  %s = call i64 @scute_ffi_int_result(i64 %s)", v, raw)
		}
		taggedRet = v
	case ffiFloat:
		v := e.temp()
		e.line("  %s = call i64 @scute_ffi_float_result(float %s)", v, retExpr)
		taggedRet = v
	case ffiDouble:
		v := e.temp()
		e.line("  %s = call i64 @scute_ffi_double_result(double %s)", v, retExpr)
		taggedRet = v
	case ffiPointer:
		v := e.temp()
		e.line("  %s = call i64 @scute_ffi_ptr_result(ptr %s, i64 %s, ptr %s)", v, retExpr, ffiNullableFlag(fn.Ret.nullable), e.str(ffiNullReturnMsg()))
		taggedRet = v
	case ffiCStr:
		v := e.temp()
		e.line("  %s = call i64 @scute_ffi_cstr_result(ptr %s, i64 %s, ptr %s)", v, retExpr, ffiNullableFlag(fn.Ret.nullable), e.str(ffiNullReturnMsg()))
		taggedRet = v
	case ffiStructVal:
		llvmType := ffiStructLLVMType(b.Structs[fn.Ret.structName])
		res := e.temp()
		e.line("  %s = call i64 @scute_ffi_structpy_%s(%s %s)", res, strings.ToLower(fn.Ret.structName), llvmType, retExpr)
		taggedRet = res
	default:
		taggedRet = fmt.Sprintf("i64 %d", tagNone)
	}
	_ = retNativeType

	// If there are out/inout parameters, return (retval, out1, ...).
	var outIndices []int
	for i, p := range fn.Params {
		if p.Type.kind == ffiScalarPtr || p.Type.kind == ffiStructPtr {
			if p.Dir == ffiDirectionOut || p.Dir == ffiDirectionInOut {
				outIndices = append(outIndices, i)
			}
		}
	}
	if len(outIndices) > 0 {
		// Ensure taggedRet is an SSA value or constant usable in tuple_init.
		retVal := taggedRet
		if strings.HasPrefix(retVal, "i64 ") {
			tmp := e.temp()
			e.line("  %s = add i64 0, %s", tmp, strings.TrimPrefix(retVal, "i64 "))
			retVal = tmp
		}
		tuple := e.temp()
		e.line("  %s = call i64 @scute_tuple_new(i64 %d)", tuple, 1+len(outIndices))
		e.line("  call void @scute_tuple_init(i64 %s, i64 0, i64 %s)", tuple, retVal)
		for j, pidx := range outIndices {
			p := fn.Params[pidx]
			info := scratchByParam[pidx]
			var tagged string
			if p.Type.kind == ffiStructPtr {
				tupleVal := e.temp()
				e.line("  %s = call i64 @scute_ffi_tuple_%s(ptr %s)", tupleVal, strings.ToLower(p.Type.structName), info.ptr)
				if p.Dir == ffiDirectionInOut && p.Type.nullable && info.argIdx >= 0 {
					arg := fmt.Sprintf("%%a%d", info.argIdx)
					tag := e.temp()
					e.line("  %s = and i64 %s, 7", tag, arg)
					isnone := e.temp()
					e.line("  %s = icmp eq i64 %s, 3", isnone, tag)
					selected := e.temp()
					e.line("  %s = select i1 %s, i64 %d, i64 %s", selected, isnone, tagNone, tupleVal)
					tagged = selected
				} else {
					tagged = tupleVal
				}
			} else {
				tagged = e.emitFFIFieldLoad("  ", info.ptr, *p.Type.elem, 0, fmt.Sprintf("out%d", j))
			}
			e.line("  call void @scute_tuple_init(i64 %s, i64 %d, i64 %s)", tuple, j+1, tagged)
		}
		e.line("  ret i64 %s", tuple)
	} else {
		if strings.HasPrefix(taggedRet, "i64 ") {
			e.line("  ret %s", taggedRet)
		} else {
			e.line("  ret i64 %s", taggedRet)
		}
	}
	e.line("}")
	e.line("")
}

func isFFIOutOnly(p ffiParam) bool {
	if p.Dir != ffiDirectionOut {
		return false
	}
	return p.Type.kind == ffiScalarPtr || p.Type.kind == ffiStructPtr
}

func scalarSizeAlignForFFI(t ffiType) (int, int) {
	size, align, err := ffiScalarSizeAlign(t)
	if err != nil {
		return 8, 8
	}
	return size, align
}

// emitFFIScalarArg emits conversion of a tagged Python value to a native scalar
// expression of the declared C type, setting the cooperative error channel on
// TypeError/OverflowError.
func (e *emitter) emitFFIScalarArg(t ffiType, value string) string {
	typemsg := e.str(ffiTypeMsg(t))
	overflow := e.str(ffiOverflowMsg())
	switch t.kind {
	case ffiBool:
		out := e.temp()
		e.line("  %s = call i8 @scute_ffi_bool_arg(i64 %s, ptr %s, ptr %s)", out, value, typemsg, overflow)
		return out
	case ffiI8, ffiI16, ffiI32, ffiI64, ffiU8, ffiU16, ffiU32, ffiU64:
		min, max := ffiIntLimits(t)
		raw := e.temp()
		e.line("  %s = call i64 @scute_ffi_int_arg(i64 %s, i64 %d, i64 %d, ptr %s, ptr %s)", raw, value, min, max, typemsg, overflow)
		width := ffiLLVMType(t)
		if width == "i64" {
			return raw
		}
		out := e.temp()
		e.line("  %s = trunc i64 %s to %s", out, raw, width)
		return out
	case ffiFloat:
		d := e.temp()
		e.line("  %s = call double @scute_ffi_double_arg(i64 %s, ptr %s)", d, value, typemsg)
		out := e.temp()
		e.line("  %s = fptrunc double %s to float", out, d)
		return out
	case ffiDouble:
		out := e.temp()
		e.line("  %s = call double @scute_ffi_double_arg(i64 %s, ptr %s)", out, value, typemsg)
		return out
	}
	return "0"
}

// emitFFIFunctionBinder emits the first-class function binder for one exported
// FFI function using the generic stdlib binder helper.
func (e *emitter) emitFFIFunctionBinder(b *ffiBinding, ident string, fn ffiFunc) {
	var params []binderParam
	for _, p := range fn.Params {
		if isFFIOutOnly(p) {
			continue
		}
		params = append(params, binderParam{name: p.Name, required: true})
	}
	callFormat := fmt.Sprintf("call i64 @scute_ffi_%s_call_%s(", ident, fn.Name)
	for i := range params {
		if i > 0 {
			callFormat += ", "
		}
		callFormat += "i64 %s"
	}
	callFormat += ")"
	e.emitStdlibBinder(b.Module, fn.Name, params, func(args []string) string {
		return fmt.Sprintf(callFormat, stringArgs(args)...)
	})
}

// ffiModuleStubInitCall emits the runtime FFI init call for a module in the
// module-construction path. With usesFFI false it only calls the stub.
func (e *emitter) emitFFIInitCall(module string) {
	ident := ffiModuleIdent(module)
	e.line("  call void @scute_ffi_%s_init()", ident)
}

// ffiPythonArity returns the positional arity of an exported FFI function.
func ffiPythonArity(module, name string) (int, bool) {
	b, ok := ffiBindingForModule(module)
	if !ok {
		return 0, false
	}
	for _, fn := range b.exportedFuncs() {
		if fn.Name == name {
			arity := 0
			for _, p := range fn.Params {
				if !isFFIOutOnly(p) {
					arity++
				}
			}
			return arity, true
		}
	}
	return 0, false
}

// compile-time use of ir keeps the imported package referenced if future
// helpers inspect instructions here.
var _ = ir.OpImport
