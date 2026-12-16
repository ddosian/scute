package native

import (
	"fmt"
)

// SDL2 binding helpers exposed by the _sdl2 native module (P11.04/P11.06).
//
// Raw SDL2 functions are generated from the ffiBinding declarations in
// ffi_bindings.go. This file adds the narrow binding-level helpers pygame
// needs that cannot be expressed as a direct C signature: SDL_Surface pixel and
// metadata access (SDL2's own API exposes pixels only through the struct),
// SDL_Event field extraction/injection, and BMP/format conversion wrappers
// that call the resolved SDL2 symbols through the FFI seam. These are real SDL2
// calls, not fake pixels.

type sdlHelperSpec struct {
	name   string
	params []binderParam
	// callPrefix is the implementation function name; binder calls it with the
	// bound tagged arguments in order.
	callPrefix string
}

// sdlHelpers is the deterministic helper list; arity and module dictionary
// entries are derived from it.
var sdlHelpers = []sdlHelperSpec{
	{name: "sdl_create_surface", params: []binderParam{
		{name: "width", required: true},
		{name: "height", required: true},
		{name: "flags", required: false, def: taggedIntConst(0)},
		{name: "format", required: false, def: taggedIntConst(0x16762004)},
	}},
	{name: "sdl_surface_info", params: []binderParam{{name: "surface", required: true}}},
	{name: "sdl_surface_map_rgba", params: []binderParam{
		{name: "surface", required: true},
		{name: "r", required: true},
		{name: "g", required: true},
		{name: "b", required: true},
		{name: "a", required: true},
	}},
	{name: "sdl_surface_get_rgba", params: []binderParam{
		{name: "surface", required: true},
		{name: "x", required: true},
		{name: "y", required: true},
	}},
	{name: "sdl_surface_set_rgba", params: []binderParam{
		{name: "surface", required: true},
		{name: "x", required: true},
		{name: "y", required: true},
		{name: "r", required: true},
		{name: "g", required: true},
		{name: "b", required: true},
		{name: "a", required: true},
	}},
	{name: "sdl_surface_tobytes", params: []binderParam{{name: "surface", required: true}}},
	{name: "sdl_surface_frombytes", params: []binderParam{
		{name: "surface", required: true},
		{name: "data", required: true},
	}},
	{name: "sdl_surface_decode_pixel", params: []binderParam{
		{name: "surface", required: true},
		{name: "pixel", required: true},
	}},
	{name: "sdl_load_bmp", params: []binderParam{{name: "path", required: true}}},
	{name: "sdl_save_bmp", params: []binderParam{
		{name: "surface", required: true},
		{name: "path", required: true},
	}},
	{name: "sdl_poll_event", params: nil},
	{name: "sdl_peek_event", params: []binderParam{
		{name: "min_type", required: true},
		{name: "max_type", required: true},
	}},
	{name: "sdl_push_event", params: []binderParam{
		{name: "kind", required: true},
		{name: "v1", required: false, def: taggedIntConst(0)},
		{name: "v2", required: false, def: taggedIntConst(0)},
		{name: "v3", required: false, def: taggedIntConst(0)},
		{name: "v4", required: false, def: taggedIntConst(0)},
		{name: "v5", required: false, def: taggedIntConst(0)},
	}},
	{name: "sdl_push_text_event", params: []binderParam{{name: "text", required: true}}},
	{name: "sdl_char_code", params: []binderParam{{name: "text", required: true}}},
}

func taggedIntConst(v int64) string {
	return fmt.Sprintf("%d", (v<<3)|tagInt)
}

func sdlHelperArity(name string) int {
	for _, spec := range sdlHelpers {
		if spec.name == name {
			return len(spec.params)
		}
	}
	return 0
}

func sdlHelperNames() []string {
	out := make([]string, len(sdlHelpers))
	for i, spec := range sdlHelpers {
		out[i] = spec.name
	}
	return out
}

func (e *emitter) emitSDLHelpersSupport() {
	// Shared SDL struct/event helpers.
	e.emitSDLSharedSupport()
	for _, spec := range sdlHelpers {
		call := fmt.Sprintf("call i64 @scute_ffi_helper_sdl2_%s(", spec.name)
		for i := range spec.params {
			if i > 0 {
				call += ", "
			}
			call += "i64 %s"
		}
		call += ")"
		e.emitStdlibBinder("_sdl2", spec.name, spec.params, func(args []string) string {
			return fmt.Sprintf(call, stringArgs(args)...)
		})
	}
	e.emitSDLHelperImplementations()
}

func (e *emitter) emitSDLSharedSupport() {
	typeMsg := e.str("TypeError: expected a native SDL pointer handle")
	nullMsg := e.str(ffiNullArgMsg())
	e.bytesIR(`define internal i64 @scute_sdl_read_pixel(ptr %p, i64 %bytes) {
entry:
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %body ]
  %acc = phi i64 [ 0, %entry ], [ %accnext, %body ]
  %done = icmp sge i64 %i, %bytes
  br i1 %done, label %exit, label %body
body:
  %ip = getelementptr i8, ptr %p, i64 %i
  %b = load i8, ptr %ip
  %b64 = zext i8 %b to i64
  %shift = shl i64 %i, 3
  %part = shl i64 %b64, %shift
  %accnext = or i64 %acc, %part
  %next = add i64 %i, 1
  br label %loop
exit:
  ret i64 %acc
}

define internal void @scute_sdl_write_pixel(ptr %p, i64 %bytes, i64 %value) {
entry:
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %body ]
  %done = icmp sge i64 %i, %bytes
  br i1 %done, label %exit, label %body
body:
  %shift = shl i64 %i, 3
  %part = lshr i64 %value, %shift
  %b64 = and i64 %part, 255
  %b = trunc i64 %b64 to i8
  %ip = getelementptr i8, ptr %p, i64 %i
  store i8 %b, ptr %ip
  %next = add i64 %i, 1
  br label %loop
exit:
  ret void
}

define internal i64 @scute_sdl_utf8_from_codepoint(i64 %cp) {
entry:
  %buf = alloca [8 x i8], align 1
  %zero = icmp eq i64 %cp, 0
  br i1 %zero, label %empty, label %checksmall
empty:
  %es = call i64 @scute_str_copy(ptr %buf, i64 0)
  ret i64 %es
checksmall:
  %isascii = icmp ule i64 %cp, 127
  br i1 %isascii, label %ascii, label %check2
ascii:
  %ac = trunc i64 %cp to i8
  store i8 %ac, ptr %buf
  %as = call i64 @scute_str_copy(ptr %buf, i64 1)
  ret i64 %as
check2:
  %is2 = icmp ule i64 %cp, 2047
  br i1 %is2, label %two, label %check3
two:
  %t6 = lshr i64 %cp, 6
  %t6o = or i64 %t6, 192
  %t6b = trunc i64 %t6o to i8
  store i8 %t6b, ptr %buf
  %tlo = and i64 %cp, 63
  %tloo = or i64 %tlo, 128
  %tlob = trunc i64 %tloo to i8
  %p2 = getelementptr i8, ptr %buf, i64 1
  store i8 %tlob, ptr %p2
  %s2 = call i64 @scute_str_copy(ptr %buf, i64 2)
  ret i64 %s2
check3:
  %is3 = icmp ule i64 %cp, 65535
  br i1 %is3, label %three, label %four
three:
  %u12 = lshr i64 %cp, 12
  %u12o = or i64 %u12, 224
  %u12b = trunc i64 %u12o to i8
  store i8 %u12b, ptr %buf
  %u6 = lshr i64 %cp, 6
  %u6m = and i64 %u6, 63
  %u6o = or i64 %u6m, 128
  %u6b = trunc i64 %u6o to i8
  %p31 = getelementptr i8, ptr %buf, i64 1
  store i8 %u6b, ptr %p31
  %ulo = and i64 %cp, 63
  %uloo = or i64 %ulo, 128
  %ulob = trunc i64 %uloo to i8
  %p32 = getelementptr i8, ptr %buf, i64 2
  store i8 %ulob, ptr %p32
  %s3 = call i64 @scute_str_copy(ptr %buf, i64 3)
  ret i64 %s3
four:
  %v18 = lshr i64 %cp, 18
  %v18o = or i64 %v18, 240
  %v18b = trunc i64 %v18o to i8
  store i8 %v18b, ptr %buf
  %v12 = lshr i64 %cp, 12
  %v12m = and i64 %v12, 63
  %v12o = or i64 %v12m, 128
  %v12b = trunc i64 %v12o to i8
  %p41 = getelementptr i8, ptr %buf, i64 1
  store i8 %v12b, ptr %p41
  %v6 = lshr i64 %cp, 6
  %v6m = and i64 %v6, 63
  %v6o = or i64 %v6m, 128
  %v6b = trunc i64 %v6o to i8
  %p42 = getelementptr i8, ptr %buf, i64 2
  store i8 %v6b, ptr %p42
  %vlo = and i64 %cp, 63
  %vloo = or i64 %vlo, 128
  %vlob = trunc i64 %vloo to i8
  %p43 = getelementptr i8, ptr %buf, i64 3
  store i8 %vlob, ptr %p43
  %s4 = call i64 @scute_str_copy(ptr %buf, i64 4)
  ret i64 %s4
}

define internal ptr @scute_sdl_ptr_arg(i64 %value) {
entry:
  %p = call ptr @scute_ffi_ptr_arg(i64 %value, i64 0, ptr @@TYPE_MSG@@, ptr @@NULL_MSG@@)
  ret ptr %p
}

; scute_sdl_decode_event returns a fixed seven-slot tuple:
; (type, a, b, c, d, e, f). The event module interprets the slots by type.
; Unsupported event types produce just the type slot, never uninitialized
; union bytes.
define internal i64 @scute_sdl_decode_event(ptr %ev) {
entry:
  %vals = alloca [7 x i64], align 8
  %v0p = getelementptr i64, ptr %vals, i64 0
  %v1p = getelementptr i64, ptr %vals, i64 1
  %v2p = getelementptr i64, ptr %vals, i64 2
  %v3p = getelementptr i64, ptr %vals, i64 3
  %v4p = getelementptr i64, ptr %vals, i64 4
  %v5p = getelementptr i64, ptr %vals, i64 5
  %v6p = getelementptr i64, ptr %vals, i64 6
  store i64 3, ptr %v0p
  store i64 3, ptr %v1p
  store i64 3, ptr %v2p
  store i64 3, ptr %v3p
  store i64 3, ptr %v4p
  store i64 3, ptr %v5p
  store i64 3, ptr %v6p
  %type32 = load i32, ptr %ev
  %type64 = zext i32 %type32 to i64
  %type_tag = call i64 @scute_ffi_int_result(i64 %type64)
  store i64 %type_tag, ptr %v0p
  %iskeydown = icmp eq i64 %type64, 768
  %iskeyup = icmp eq i64 %type64, 769
  %iskey = or i1 %iskeydown, %iskeyup
  br i1 %iskey, label %key, label %checktext
key:
  %scancode_p = getelementptr i8, ptr %ev, i64 16
  %scancode32 = load i32, ptr %scancode_p
  %scancode64 = sext i32 %scancode32 to i64
  %scancode_tag = call i64 @scute_ffi_int_result(i64 %scancode64)
  store i64 %scancode_tag, ptr %v1p
  %sym_p = getelementptr i8, ptr %ev, i64 20
  %sym32 = load i32, ptr %sym_p
  %sym64 = sext i32 %sym32 to i64
  %sym_tag = call i64 @scute_ffi_int_result(i64 %sym64)
  store i64 %sym_tag, ptr %v2p
  %mod_p = getelementptr i8, ptr %ev, i64 24
  %mod16 = load i16, ptr %mod_p
  %mod64 = zext i16 %mod16 to i64
  %mod_tag = call i64 @scute_ffi_int_result(i64 %mod64)
  store i64 %mod_tag, ptr %v3p
  %rep_p = getelementptr i8, ptr %ev, i64 13
  %rep8 = load i8, ptr %rep_p
  %rep64 = zext i8 %rep8 to i64
  %rep_tag = call i64 @scute_ffi_int_result(i64 %rep64)
  store i64 %rep_tag, ptr %v4p
  %uni_p = getelementptr i8, ptr %ev, i64 28
  %uni32 = load i32, ptr %uni_p
  %uni64 = zext i32 %uni32 to i64
  %uni_str = call i64 @scute_sdl_utf8_from_codepoint(i64 %uni64)
  store i64 %uni_str, ptr %v5p
  br label %pack
checktext:
  %istext = icmp eq i64 %type64, 771
  br i1 %istext, label %text, label %checkmotion
text:
  %text_p = getelementptr i8, ptr %ev, i64 12
  %text_str = call i64 @scute_str_from_cstr(ptr %text_p)
  store i64 %text_str, ptr %v1p
  br label %pack
checkmotion:
  %ismotion = icmp eq i64 %type64, 1024
  br i1 %ismotion, label %motion, label %checkbutton
motion:
  %mxp = getelementptr i8, ptr %ev, i64 20
  %mx32 = load i32, ptr %mxp
  %mx64 = sext i32 %mx32 to i64
  %mx_tag = call i64 @scute_ffi_int_result(i64 %mx64)
  store i64 %mx_tag, ptr %v1p
  %myp = getelementptr i8, ptr %ev, i64 24
  %my32 = load i32, ptr %myp
  %my64 = sext i32 %my32 to i64
  %my_tag = call i64 @scute_ffi_int_result(i64 %my64)
  store i64 %my_tag, ptr %v2p
  %mxrp = getelementptr i8, ptr %ev, i64 28
  %mxr32 = load i32, ptr %mxrp
  %mxr64 = sext i32 %mxr32 to i64
  %mxr_tag = call i64 @scute_ffi_int_result(i64 %mxr64)
  store i64 %mxr_tag, ptr %v3p
  %myrp = getelementptr i8, ptr %ev, i64 32
  %myr32 = load i32, ptr %myrp
  %myr64 = sext i32 %myr32 to i64
  %myr_tag = call i64 @scute_ffi_int_result(i64 %myr64)
  store i64 %myr_tag, ptr %v4p
  %mstp = getelementptr i8, ptr %ev, i64 16
  %mst32 = load i32, ptr %mstp
  %mst64 = zext i32 %mst32 to i64
  %mst_tag = call i64 @scute_ffi_int_result(i64 %mst64)
  store i64 %mst_tag, ptr %v5p
  br label %pack
checkbutton:
  %isdown = icmp eq i64 %type64, 1025
  %isup = icmp eq i64 %type64, 1026
  %isbutton = or i1 %isdown, %isup
  br i1 %isbutton, label %button, label %checkwindow
button:
  %bxp = getelementptr i8, ptr %ev, i64 20
  %bx32 = load i32, ptr %bxp
  %bx64 = sext i32 %bx32 to i64
  %bx_tag = call i64 @scute_ffi_int_result(i64 %bx64)
  store i64 %bx_tag, ptr %v1p
  %byp = getelementptr i8, ptr %ev, i64 24
  %by32 = load i32, ptr %byp
  %by64 = sext i32 %by32 to i64
  %by_tag = call i64 @scute_ffi_int_result(i64 %by64)
  store i64 %by_tag, ptr %v2p
  %bbp = getelementptr i8, ptr %ev, i64 16
  %bb8 = load i8, ptr %bbp
  %bb64 = zext i8 %bb8 to i64
  %bb_tag = call i64 @scute_ffi_int_result(i64 %bb64)
  store i64 %bb_tag, ptr %v3p
  %bsp = getelementptr i8, ptr %ev, i64 17
  %bs8 = load i8, ptr %bsp
  %bs64 = zext i8 %bs8 to i64
  %bs_tag = call i64 @scute_ffi_int_result(i64 %bs64)
  store i64 %bs_tag, ptr %v4p
  %bcp = getelementptr i8, ptr %ev, i64 18
  %bc8 = load i8, ptr %bcp
  %bc64 = zext i8 %bc8 to i64
  %bc_tag = call i64 @scute_ffi_int_result(i64 %bc64)
  store i64 %bc_tag, ptr %v5p
  br label %pack
checkwindow:
  %iswindow = icmp eq i64 %type64, 512
  br i1 %iswindow, label %window, label %pack
window:
  %wep = getelementptr i8, ptr %ev, i64 12
  %we8 = load i8, ptr %wep
  %we64 = zext i8 %we8 to i64
  %we_tag = call i64 @scute_ffi_int_result(i64 %we64)
  store i64 %we_tag, ptr %v1p
  %wd1p = getelementptr i8, ptr %ev, i64 16
  %wd132 = load i32, ptr %wd1p
  %wd164 = sext i32 %wd132 to i64
  %wd1_tag = call i64 @scute_ffi_int_result(i64 %wd164)
  store i64 %wd1_tag, ptr %v2p
  %wd2p = getelementptr i8, ptr %ev, i64 20
  %wd232 = load i32, ptr %wd2p
  %wd264 = sext i32 %wd232 to i64
  %wd2_tag = call i64 @scute_ffi_int_result(i64 %wd264)
  store i64 %wd2_tag, ptr %v3p
  br label %pack
pack:
  %tuple = call i64 @scute_tuple_new(i64 7)
  %a0 = load i64, ptr %v0p
  call void @scute_tuple_init(i64 %tuple, i64 0, i64 %a0)
  %a1 = load i64, ptr %v1p
  call void @scute_tuple_init(i64 %tuple, i64 1, i64 %a1)
  %a2 = load i64, ptr %v2p
  call void @scute_tuple_init(i64 %tuple, i64 2, i64 %a2)
  %a3 = load i64, ptr %v3p
  call void @scute_tuple_init(i64 %tuple, i64 3, i64 %a3)
  %a4 = load i64, ptr %v4p
  call void @scute_tuple_init(i64 %tuple, i64 4, i64 %a4)
  %a5 = load i64, ptr %v5p
  call void @scute_tuple_init(i64 %tuple, i64 5, i64 %a5)
  %a6 = load i64, ptr %v6p
  call void @scute_tuple_init(i64 %tuple, i64 6, i64 %a6)
  ret i64 %tuple
}
`, "@@TYPE_MSG@@", typeMsg, "@@NULL_MSG@@", nullMsg)
}

// emitSDLHelperImplementations emits the tagged-argument implementations for
// each custom _sdl2 helper.
func (e *emitter) emitSDLHelperImplementations() {
	typeMsg := e.str(ffiTypeMsg(ffiI32Type()))
	overflow := e.str(ffiOverflowMsg())
	ptrMsg := e.str("TypeError: expected a native SDL pointer handle")
	ptrNullMsg := e.str(ffiNullArgMsg())
	nullRet := e.str(ffiNullReturnMsg())
	indexMsg := e.str("IndexError: pixel index out of range")

	e.bytesIR(`define internal ptr @scute_sdl_ptr(i64 %value) {
entry:
  %p = call ptr @scute_ffi_ptr_arg(i64 %value, i64 0, ptr @@PTR_MSG@@, ptr @@NULL_MSG@@)
  ret ptr %p
}

define internal ptr @scute_sdl_fmt(ptr %surf) {
entry:
  %fmtp = getelementptr i8, ptr %surf, i64 8
  %fmt = load ptr, ptr %fmtp
  %isnull = icmp eq ptr %fmt, null
  br i1 %isnull, label %bad, label %ok
bad:
  call void @scute_raise(ptr @@NOFMT@@)
  ret ptr null
ok:
  ret ptr %fmt
}
`, "@@PTR_MSG@@", ptrMsg, "@@NULL_MSG@@", ptrNullMsg, "@@NOFMT@@", e.str("ValueError: SDL_Surface has no pixel format"))

	// sdl_create_surface(width, height, flags, format)
	e.line(`define internal i64 @scute_ffi_helper_sdl2_sdl_create_surface(i64 %%w, i64 %%h, i64 %%flags, i64 %%fmt) {
entry:`)
	w := e.temp()
	e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%w, i64 -2147483648, i64 2147483647, ptr %s, ptr %s)", w, typeMsg, overflow)
	h := e.temp()
	e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%h, i64 -2147483648, i64 2147483647, ptr %s, ptr %s)", h, typeMsg, overflow)
	fl := e.temp()
	e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%flags, i64 0, i64 4294967295, ptr %s, ptr %s)", fl, typeMsg, overflow)
	fm := e.temp()
	e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%fmt, i64 0, i64 4294967295, ptr %s, ptr %s)", fm, typeMsg, overflow)
	pd := e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pd)
	raised := e.temp()
	e.line("  %s = icmp ne i64 %s, 0", raised, pd)
	e.line("  br i1 %s, label %%fail, label %%call", raised)
	e.line("fail:")
	e.line("  ret i64 3")
	e.line("call:")
	e.line("  %%w32 = trunc i64 %s to i32", w)
	e.line("  %%h32 = trunc i64 %s to i32", h)
	e.line("  %%f32 = trunc i64 %s to i32", fl)
	e.line("  %%fmt32 = trunc i64 %s to i32", fm)
	e.line("  %%fn = load ptr, ptr @.ffi_sdl2_sym_SDL_CreateRGBSurfaceWithFormat")
	e.line("  %%surf = call ptr %%fn(i32 %%f32, i32 %%w32, i32 %%h32, i32 32, i32 %%fmt32)")
	e.line("  %%res = call i64 @scute_ffi_ptr_result(ptr %%surf, i64 1, ptr %s)", nullRet)
	e.line("  ret i64 %%res")
	e.line("}")
	e.line("")

	// sdl_surface_info(surface)
	e.line(`define internal i64 @scute_ffi_helper_sdl2_sdl_surface_info(i64 %%surface) {
entry:`)
	sp := e.temp()
	e.line("  %s = call ptr @scute_sdl_ptr(i64 %%surface)", sp)
	e.line("  %%wp = getelementptr i8, ptr %s, i64 16", sp)
	e.line("  %%w32 = load i32, ptr %%wp")
	e.line("  %%w64 = sext i32 %%w32 to i64")
	e.line("  %%wt = call i64 @scute_ffi_int_result(i64 %%w64)")
	e.line("  %%hp = getelementptr i8, ptr %s, i64 20", sp)
	e.line("  %%h32 = load i32, ptr %%hp")
	e.line("  %%h64 = sext i32 %%h32 to i64")
	e.line("  %%ht = call i64 @scute_ffi_int_result(i64 %%h64)")
	e.line("  %%pp = getelementptr i8, ptr %s, i64 24", sp)
	e.line("  %%p32 = load i32, ptr %%pp")
	e.line("  %%p64 = sext i32 %%p32 to i64")
	e.line("  %%pt = call i64 @scute_ffi_int_result(i64 %%p64)")
	e.line("  %%flp = getelementptr i8, ptr %s, i64 0", sp)
	e.line("  %%fl32 = load i32, ptr %%flp")
	e.line("  %%fl64 = zext i32 %%fl32 to i64")
	e.line("  %%flt = call i64 @scute_ffi_int_result(i64 %%fl64)")
	e.line("  %%fmtp = getelementptr i8, ptr %s, i64 8", sp)
	e.line("  %%fmt = load ptr, ptr %%fmtp")
	e.line("  %%fmtd = call ptr @scute_sdl_fmt(ptr %s)", sp)
	e.line("  %%fmti32 = load i32, ptr %%fmtd")
	e.line("  %%fmti64 = zext i32 %%fmti32 to i64")
	e.line("  %%fmtt = call i64 @scute_ffi_int_result(i64 %%fmti64)")
	e.line("  %%bitsp = getelementptr i8, ptr %%fmtd, i64 16")
	e.line("  %%bits8 = load i8, ptr %%bitsp")
	e.line("  %%bits64 = zext i8 %%bits8 to i64")
	e.line("  %%bitst = call i64 @scute_ffi_int_result(i64 %%bits64)")
	e.line("  %%bytesp = getelementptr i8, ptr %%fmtd, i64 17")
	e.line("  %%bytes8 = load i8, ptr %%bytesp")
	e.line("  %%bytes64 = zext i8 %%bytes8 to i64")
	e.line("  %%bytest = call i64 @scute_ffi_int_result(i64 %%bytes64)")
	masks := []struct {
		name string
		off  int
	}{
		{"rmask", 20}, {"gmask", 24}, {"bmask", 28}, {"amask", 32},
	}
	var maskTemps []string
	for _, m := range masks {
		e.line("  %%sp_%s = getelementptr i8, ptr %%fmtd, i64 %d", m.name, m.off)
		e.line("  %%sv_%s = load i32, ptr %%sp_%s", m.name, m.name)
		e.line("  %%sz_%s = zext i32 %%sv_%s to i64", m.name, m.name)
		e.line("  %%st_%s = call i64 @scute_ffi_int_result(i64 %%sz_%s)", m.name, m.name)
		maskTemps = append(maskTemps, fmt.Sprintf("%%st_%s", m.name))
	}
	e.line("  %%pending = load i64, ptr @.scute_pending_exception")
	e.line("  %%bad = icmp ne i64 %%pending, 0")
	e.line("  br i1 %%bad, label %%fail, label %%ok")
	e.line("fail:")
	e.line("  ret i64 3")
	e.line("ok:")
	e.line("  %%tuple = call i64 @scute_tuple_new(i64 11)")
	vals := []string{"%wt", "%ht", "%pt", "%bitst", "%bytest", "%flt", maskTemps[0], maskTemps[1], maskTemps[2], maskTemps[3], "%fmtt"}
	for i, v := range vals {
		e.line("  call void @scute_tuple_init(i64 %%tuple, i64 %d, i64 %s)", i, v)
	}
	e.line("  ret i64 %%tuple")
	e.line("}")
	e.line("")

	// sdl_surface_map_rgba(surface, r, g, b, a)
	e.line(`define internal i64 @scute_ffi_helper_sdl2_sdl_surface_map_rgba(i64 %%surface, i64 %%r, i64 %%g, i64 %%b, i64 %%a) {
entry:`)
	sp = e.temp()
	e.line("  %s = call ptr @scute_sdl_ptr(i64 %%surface)", sp)
	fmtp := e.temp()
	e.line("  %s = call ptr @scute_sdl_fmt(ptr %s)", fmtp, sp)
	conv := func(name string) string {
		t := e.temp()
		e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%%s, i64 0, i64 255, ptr %s, ptr %s)", t, name, typeMsg, overflow)
		out := e.temp()
		e.line("  %s = trunc i64 %s to i8", out, t)
		return out
	}
	r8 := conv("r")
	g8 := conv("g")
	b8 := conv("b")
	a8 := conv("a")
	pd = e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pd)
	raised = e.temp()
	e.line("  %s = icmp ne i64 %s, 0", raised, pd)
	e.line("  br i1 %s, label %%fail, label %%call", raised)
	e.line("fail:")
	e.line("  ret i64 3")
	e.line("call:")
	e.line("  %%fn = load ptr, ptr @.ffi_sdl2_sym_SDL_MapRGBA")
	e.line("  %%pix = call i32 %%fn(ptr %s, i8 zeroext %s, i8 zeroext %s, i8 zeroext %s, i8 zeroext %s)", fmtp, r8, g8, b8, a8)
	e.line("  %%pix64 = zext i32 %%pix to i64")
	e.line("  %%res = call i64 @scute_ffi_int_result(i64 %%pix64)")
	e.line("  ret i64 %%res")
	e.line("}")
	e.line("")

	// sdl_surface_decode_pixel(surface, pixel)
	e.line(`define internal i64 @scute_ffi_helper_sdl2_sdl_surface_decode_pixel(i64 %%surface, i64 %%pixel) {
entry:`)
	sp = e.temp()
	e.line("  %s = call ptr @scute_sdl_ptr(i64 %%surface)", sp)
	fmtp = e.temp()
	e.line("  %s = call ptr @scute_sdl_fmt(ptr %s)", fmtp, sp)
	pix64 := e.temp()
	e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%pixel, i64 0, i64 4294967295, ptr %s, ptr %s)", pix64, typeMsg, overflow)
	pd = e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pd)
	raised = e.temp()
	e.line("  %s = icmp ne i64 %s, 0", raised, pd)
	e.line("  br i1 %s, label %%fail, label %%call", raised)
	e.line("fail:")
	e.line("  ret i64 3")
	e.line("call:")
	e.emitSDLDecodePixelBody(fmtp, pix64)
	e.line("  ret i64 %%tuple")
	e.line("}")
	e.line("")

	// sdl_surface_get_rgba(surface, x, y)
	e.line(`define internal i64 @scute_ffi_helper_sdl2_sdl_surface_get_rgba(i64 %%surface, i64 %%x, i64 %%y) {
entry:`)
	sp = e.temp()
	e.line("  %s = call ptr @scute_sdl_ptr(i64 %%surface)", sp)
	fmtp = e.temp()
	e.line("  %s = call ptr @scute_sdl_fmt(ptr %s)", fmtp, sp)
	xv := e.temp()
	e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%x, i64 -2147483648, i64 2147483647, ptr %s, ptr %s)", xv, typeMsg, overflow)
	yv := e.temp()
	e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%y, i64 -2147483648, i64 2147483647, ptr %s, ptr %s)", yv, typeMsg, overflow)
	pd = e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pd)
	raised = e.temp()
	e.line("  %s = icmp ne i64 %s, 0", raised, pd)
	e.line("  br i1 %s, label %%fail, label %%bounds", raised)
	e.line("fail:")
	e.line("  ret i64 3")
	e.line("bounds:")
	e.line("  %%wp = getelementptr i8, ptr %s, i64 16", sp)
	e.line("  %%w32 = load i32, ptr %%wp")
	e.line("  %%w64 = sext i32 %%w32 to i64")
	e.line("  %%hp = getelementptr i8, ptr %s, i64 20", sp)
	e.line("  %%h32 = load i32, ptr %%hp")
	e.line("  %%h64 = sext i32 %%h32 to i64")
	e.line("  %%xneg = icmp slt i64 %s, 0", xv)
	e.line("  %%xge = icmp sge i64 %s, %%w64", xv)
	e.line("  %%yneg = icmp slt i64 %s, 0", yv)
	e.line("  %%yge = icmp sge i64 %s, %%h64", yv)
	e.line("  %%badx = or i1 %%xneg, %%xge")
	e.line("  %%bady = or i1 %%yneg, %%yge")
	e.line("  %%bad = or i1 %%badx, %%bady")
	e.line("  br i1 %%bad, label %%oob, label %%ok")
	e.line("oob:")
	e.line("  call void @scute_raise(ptr %s)", indexMsg)
	e.line("  ret i64 3")
	e.line("ok:")
	e.emitSDLPixelAddress(sp, fmtp, xv, yv)
	e.line("  %%pix64 = call i64 @scute_sdl_read_pixel(ptr %%pixptr, i64 %%bytes)")
	e.emitSDLDecodePixelBody(fmtp, "%pix64")
	e.line("  ret i64 %%tuple")
	e.line("}")
	e.line("")

	// sdl_surface_set_rgba(surface, x, y, r, g, b, a)
	e.line(`define internal i64 @scute_ffi_helper_sdl2_sdl_surface_set_rgba(i64 %%surface, i64 %%x, i64 %%y, i64 %%r, i64 %%g, i64 %%b, i64 %%a) {
entry:`)
	sp = e.temp()
	e.line("  %s = call ptr @scute_sdl_ptr(i64 %%surface)", sp)
	fmtp = e.temp()
	e.line("  %s = call ptr @scute_sdl_fmt(ptr %s)", fmtp, sp)
	xv = e.temp()
	e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%x, i64 -2147483648, i64 2147483647, ptr %s, ptr %s)", xv, typeMsg, overflow)
	yv = e.temp()
	e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%y, i64 -2147483648, i64 2147483647, ptr %s, ptr %s)", yv, typeMsg, overflow)
	r8 = conv2(e, "r", typeMsg, overflow)
	g8 = conv2(e, "g", typeMsg, overflow)
	b8 = conv2(e, "b", typeMsg, overflow)
	a8 = conv2(e, "a", typeMsg, overflow)
	pd = e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pd)
	raised = e.temp()
	e.line("  %s = icmp ne i64 %s, 0", raised, pd)
	e.line("  br i1 %s, label %%fail, label %%bounds", raised)
	e.line("fail:")
	e.line("  ret i64 3")
	e.line("bounds:")
	e.line("  %%wp = getelementptr i8, ptr %s, i64 16", sp)
	e.line("  %%w32 = load i32, ptr %%wp")
	e.line("  %%w64 = sext i32 %%w32 to i64")
	e.line("  %%hp = getelementptr i8, ptr %s, i64 20", sp)
	e.line("  %%h32 = load i32, ptr %%hp")
	e.line("  %%h64 = sext i32 %%h32 to i64")
	e.line("  %%xneg = icmp slt i64 %s, 0", xv)
	e.line("  %%xge = icmp sge i64 %s, %%w64", xv)
	e.line("  %%yneg = icmp slt i64 %s, 0", yv)
	e.line("  %%yge = icmp sge i64 %s, %%h64", yv)
	e.line("  %%badx = or i1 %%xneg, %%xge")
	e.line("  %%bady = or i1 %%yneg, %%yge")
	e.line("  %%bad = or i1 %%badx, %%bady")
	e.line("  br i1 %%bad, label %%oob, label %%ok")
	e.line("oob:")
	e.line("  call void @scute_raise(ptr %s)", indexMsg)
	e.line("  ret i64 3")
	e.line("ok:")
	e.line("  %%fn = load ptr, ptr @.ffi_sdl2_sym_SDL_MapRGBA")
	e.line("  %%pix = call i32 %%fn(ptr %s, i8 zeroext %s, i8 zeroext %s, i8 zeroext %s, i8 zeroext %s)", fmtp, r8, g8, b8, a8)
	e.line("  %%pix64 = zext i32 %%pix to i64")
	e.emitSDLPixelAddress(sp, fmtp, xv, yv)
	e.line("  call void @scute_sdl_write_pixel(ptr %%pixptr, i64 %%bytes, i64 %%pix64)")
	e.line("  ret i64 3")
	e.line("}")
	e.line("")

	// sdl_surface_tobytes(surface)
	e.line(`define internal i64 @scute_ffi_helper_sdl2_sdl_surface_tobytes(i64 %%surface) {
entry:`)
	sp = e.temp()
	e.line("  %s = call ptr @scute_sdl_ptr(i64 %%surface)", sp)
	e.line("  %%pp = getelementptr i8, ptr %s, i64 32", sp)
	e.line("  %%pix = load ptr, ptr %%pp")
	e.line("  %%hp = getelementptr i8, ptr %s, i64 20", sp)
	e.line("  %%h32 = load i32, ptr %%hp")
	e.line("  %%h64 = sext i32 %%h32 to i64")
	e.line("  %%pitchp = getelementptr i8, ptr %s, i64 24", sp)
	e.line("  %%pitch32 = load i32, ptr %%pitchp")
	e.line("  %%pitch64 = sext i32 %%pitch32 to i64")
	e.line("  %%len = mul i64 %%pitch64, %%h64")
	e.line("  %%neg = icmp slt i64 %%len, 0")
	e.line("  %%nullpix = icmp eq ptr %%pix, null")
	e.line("  %%bad0 = or i1 %%neg, %%nullpix")
	e.line("  %%empty = icmp eq i64 %%len, 0")
	e.line("  %%bad = and i1 %%bad0, %%empty")
	e.line("  %%bad2 = xor i1 %%empty, true")
	e.line("  %%bad3 = and i1 %%bad0, %%bad2")
	e.line("  br i1 %%bad3, label %%err, label %%copy")
	e.line("err:")
	e.line("  call void @scute_raise(ptr %s)", e.str("ValueError: surface has no pixel buffer"))
	e.line("  ret i64 3")
	e.line("copy:")
	e.line("  %%bytes = call i64 @scute_bytes_new(ptr %%pix, i64 %%len)")
	e.line("  ret i64 %%bytes")
	e.line("}")
	e.line("")

	// sdl_surface_frombytes(surface, data)
	e.line(`define internal i64 @scute_ffi_helper_sdl2_sdl_surface_frombytes(i64 %%surface, i64 %%data) {
entry:`)
	sp = e.temp()
	e.line("  %s = call ptr @scute_sdl_ptr(i64 %%surface)", sp)
	e.line("  %%kind = call i64 @scute_b_kind(i64 %%data)")
	e.line("  %%isbuf = icmp ne i64 %%kind, 0")
	e.line("  br i1 %%isbuf, label %%havesource, label %%badtype")
	e.line("badtype:")
	e.line("  call void @scute_raise(ptr %s)", e.str("TypeError: expected bytes or bytearray pixel data"))
	e.line("  ret i64 3")
	e.line("havesource:")
	e.line("  %%dlen = call i64 @scute_b_len(i64 %%data)")
	e.line("  %%dptr = call ptr @scute_b_data(i64 %%data)")
	e.line("  %%pp = getelementptr i8, ptr %s, i64 32", sp)
	e.line("  %%pix = load ptr, ptr %%pp")
	e.line("  %%hp = getelementptr i8, ptr %s, i64 20", sp)
	e.line("  %%h32 = load i32, ptr %%hp")
	e.line("  %%h64 = sext i32 %%h32 to i64")
	e.line("  %%pitchp = getelementptr i8, ptr %s, i64 24", sp)
	e.line("  %%pitch32 = load i32, ptr %%pitchp")
	e.line("  %%pitch64 = sext i32 %%pitch32 to i64")
	e.line("  %%cap = mul i64 %%pitch64, %%h64")
	e.line("  %%neg = icmp slt i64 %%cap, 0")
	e.line("  br i1 %%neg, label %%badcap, label %%compare")
	e.line("badcap:")
	e.line("  call void @scute_raise(ptr %s)", e.str("ValueError: surface has an invalid pixel buffer size"))
	e.line("  ret i64 3")
	e.line("compare:")
	e.line("  %%small = icmp slt i64 %%dlen, %%cap")
	e.line("  %%n = select i1 %%small, i64 %%dlen, i64 %%cap")
	e.line("  %%zero = icmp sle i64 %%n, 0")
	e.line("  br i1 %%zero, label %%done, label %%copy")
	e.line("  %%nullpix = icmp eq ptr %%pix, null")
	e.line("  br i1 %%nullpix, label %%nopix, label %%copy")
	e.line("nopix:")
	e.line("  call void @scute_raise(ptr %s)", e.str("ValueError: surface has no pixel buffer"))
	e.line("  ret i64 3")
	e.line("copy:")
	e.line("  call void @scute_copy_bytes(ptr %%pix, ptr %%dptr, i64 %%n)")
	e.line("  br label %%done")
	e.line("done:")
	e.line("  ret i64 3")
	e.line("}")
	e.line("")

	// sdl_load_bmp(path)
	e.line(`define internal i64 @scute_ffi_helper_sdl2_sdl_load_bmp(i64 %%path) {
entry:`)
	pv := e.temp()
	e.line("  %s = call ptr @scute_ffi_cstr_arg(i64 %%path, i64 0, ptr %s, ptr %s)", pv, e.str(ffiTypeMsg(ffiCStrType(false))), ptrNullMsg)
	pd = e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pd)
	raised = e.temp()
	e.line("  %s = icmp ne i64 %s, 0", raised, pd)
	e.line("  br i1 %s, label %%fail, label %%go", raised)
	e.line("fail:")
	e.line("  ret i64 3")
	e.line("go:")
	e.line("  %%rwfn = load ptr, ptr @.ffi_sdl2_sym_SDL_RWFromFile")
	e.line("  %%rw = call ptr %%rwfn(ptr %s, ptr %s)", pv, e.str("rb"))
	e.line("  %%rwnull = icmp eq ptr %%rw, null")
	e.line("  br i1 %%rwnull, label %%none, label %%load")
	e.line("none:")
	e.line("  ret i64 3")
	e.line("load:")
	e.line("  %%bfn = load ptr, ptr @.ffi_sdl2_sym_SDL_LoadBMP_RW")
	e.line("  %%surf = call ptr %%bfn(ptr %%rw, i32 1)")
	e.line("  %%res = call i64 @scute_ffi_ptr_result(ptr %%surf, i64 1, ptr %s)", nullRet)
	e.line("  ret i64 %%res")
	e.line("}")
	e.line("")

	// sdl_save_bmp(surface, path)
	e.line(`define internal i64 @scute_ffi_helper_sdl2_sdl_save_bmp(i64 %%surface, i64 %%path) {
entry:`)
	sp = e.temp()
	e.line("  %s = call ptr @scute_sdl_ptr(i64 %%surface)", sp)
	pv = e.temp()
	e.line("  %s = call ptr @scute_ffi_cstr_arg(i64 %%path, i64 0, ptr %s, ptr %s)", pv, e.str(ffiTypeMsg(ffiCStrType(false))), ptrNullMsg)
	// ASCII "wb" constant is emitted through e.str.
	pd = e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pd)
	raised = e.temp()
	e.line("  %s = icmp ne i64 %s, 0", raised, pd)
	e.line("  br i1 %s, label %%fail, label %%go", raised)
	e.line("fail:")
	e.line("  ret i64 3")
	e.line("go:")
	e.line("  %%rwfn = load ptr, ptr @.ffi_sdl2_sym_SDL_RWFromFile")
	e.line("  %%rw = call ptr %%rwfn(ptr %s, ptr %s)", pv, e.str("wb"))
	e.line("  %%rwnull = icmp eq ptr %%rw, null")
	e.line("  br i1 %%rwnull, label %%badwrite, label %%save")
	e.line("badwrite:")
	e.line("  ret i64 %d", (-1<<3)|tagInt)
	e.line("save:")
	e.line("  %%sfn = load ptr, ptr @.ffi_sdl2_sym_SDL_SaveBMP_RW")
	e.line("  %%status = call i32 %%sfn(ptr %s, ptr %%rw, i32 1)", sp)
	e.line("  %%s64 = sext i32 %%status to i64")
	e.line("  %%res = call i64 @scute_ffi_int_result(i64 %%s64)")
	e.line("  ret i64 %%res")
	e.line("}")
	e.line("")

	// sdl_poll_event()
	e.rawText(`define internal i64 @scute_ffi_helper_sdl2_sdl_poll_event() {
entry:
  %ev = alloca i8, i32 64, align 8
  call void @scute_ffi_zero(ptr %ev, i64 56)
  %fn = load ptr, ptr @.ffi_sdl2_sym_SDL_PollEvent
  %has = call i32 %fn(ptr %ev)
  %positive = icmp sgt i32 %has, 0
  br i1 %positive, label %decode, label %none
decode:
  %t = call i64 @scute_sdl_decode_event(ptr %ev)
  ret i64 %t
none:
  ret i64 3
}
`)
	e.line("")

	// sdl_peek_event(min, max)
	e.line(`define internal i64 @scute_ffi_helper_sdl2_sdl_peek_event(i64 %%min, i64 %%max) {
entry:`)
	mn := e.temp()
	e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%min, i64 0, i64 4294967295, ptr %s, ptr %s)", mn, typeMsg, overflow)
	mx := e.temp()
	e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%max, i64 0, i64 4294967295, ptr %s, ptr %s)", mx, typeMsg, overflow)
	pd = e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pd)
	raised = e.temp()
	e.line("  %s = icmp ne i64 %s, 0", raised, pd)
	e.line("  br i1 %s, label %%fail, label %%call", raised)
	e.line("fail:")
	e.line("  ret i64 3")
	e.line("call:")
	e.line("  %%ev = alloca i8, i32 64, align 8")
	e.line("  call void @scute_ffi_zero(ptr %%ev, i64 56)")
	e.line("  %%min32 = trunc i64 %s to i32", mn)
	e.line("  %%max32 = trunc i64 %s to i32", mx)
	e.line("  %%fn = load ptr, ptr @.ffi_sdl2_sym_SDL_PeepEvents")
	e.line("  %%has = call i32 %%fn(ptr %%ev, i32 1, i32 1, i32 %%min32, i32 %%max32)")
	e.line("  %%positive = icmp sgt i32 %%has, 0")
	e.line("  br i1 %%positive, label %%decode, label %%none")
	e.line("decode:")
	e.line("  %%t = call i64 @scute_sdl_decode_event(ptr %%ev)")
	e.line("  ret i64 %%t")
	e.line("none:")
	e.line("  ret i64 3")
	e.line("}")
	e.line("")

	// sdl_push_event(kind, v1..v5)
	e.line(`define internal i64 @scute_ffi_helper_sdl2_sdl_push_event(i64 %%kind, i64 %%v1, i64 %%v2, i64 %%v3, i64 %%v4, i64 %%v5) {
entry:`)
	convI32 := func(v string) string {
		t := e.temp()
		e.line("  %s = call i64 @scute_ffi_int_arg(i64 %s, i64 -2147483648, i64 2147483647, ptr %s, ptr %s)", t, v, typeMsg, overflow)
		return t
	}
	kv := e.temp()
	e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%kind, i64 0, i64 4294967295, ptr %s, ptr %s)", kv, typeMsg, overflow)
	v1 := convI32("%v1")
	v2 := convI32("%v2")
	v3 := convI32("%v3")
	v4 := convI32("%v4")
	v5 := convI32("%v5")
	pd = e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pd)
	raised = e.temp()
	e.line("  %s = icmp ne i64 %s, 0", raised, pd)
	e.line("  br i1 %s, label %%fail, label %%build", raised)
	e.line("fail:")
	e.line("  ret i64 3")
	e.line("build:")
	e.line("  %%ev = alloca i8, i32 64, align 8")
	e.line("  call void @scute_ffi_zero(ptr %%ev, i64 56)")
	e.line("  %%kind32 = trunc i64 %s to i32", kv)
	e.line("  store i32 %%kind32, ptr %%ev")
	e.line("  %%tfn = load ptr, ptr @.ffi_sdl2_sym_SDL_GetTicks")
	e.line("  %%now = call i32 %%tfn()")
	e.line("  %%tsp = getelementptr i8, ptr %%ev, i64 4")
	e.line("  store i32 %%now, ptr %%tsp")
	e.line("  %%iskeydown = icmp eq i64 %s, 768", kv)
	e.line("  %%iskeyup = icmp eq i64 %s, 769", kv)
	e.line("  %%iskey = or i1 %%iskeydown, %%iskeyup")
	e.line("  br i1 %%iskey, label %%key, label %%checkbutton")
	e.line("key:")
	e.line("  %%stp = getelementptr i8, ptr %%ev, i64 12")
	e.line("  %%st = select i1 %%iskeydown, i8 1, i8 0")
	e.line("  store i8 %%st, ptr %%stp")
	e.line("  %%repp = getelementptr i8, ptr %%ev, i64 13")
	e.line("  %%rep8 = trunc i64 %s to i8", v4)
	e.line("  store i8 %%rep8, ptr %%repp")
	e.line("  %%scp = getelementptr i8, ptr %%ev, i64 16")
	e.line("  %%sc32 = trunc i64 %s to i32", v2)
	e.line("  store i32 %%sc32, ptr %%scp")
	e.line("  %%symp = getelementptr i8, ptr %%ev, i64 20")
	e.line("  %%sym32 = trunc i64 %s to i32", v1)
	e.line("  store i32 %%sym32, ptr %%symp")
	e.line("  %%modp = getelementptr i8, ptr %%ev, i64 24")
	e.line("  %%mod16 = trunc i64 %s to i16", v3)
	e.line("  store i16 %%mod16, ptr %%modp")
	e.line("  %%unip = getelementptr i8, ptr %%ev, i64 28")
	e.line("  %%uni32 = trunc i64 %s to i32", v5)
	e.line("  store i32 %%uni32, ptr %%unip")
	e.line("  br label %%push")
	e.line("checkbutton:")
	e.line("  %%isdown = icmp eq i64 %s, 1025", kv)
	e.line("  %%isup = icmp eq i64 %s, 1026", kv)
	e.line("  %%isbutton = or i1 %%isdown, %%isup")
	e.line("  br i1 %%isbutton, label %%button, label %%checkmotion")
	e.line("button:")
	e.line("  %%bbp = getelementptr i8, ptr %%ev, i64 16")
	e.line("  %%bb8 = trunc i64 %s to i8", v3)
	e.line("  store i8 %%bb8, ptr %%bbp")
	e.line("  %%bsp = getelementptr i8, ptr %%ev, i64 17")
	e.line("  %%bs8 = trunc i64 %s to i8", v4)
	e.line("  store i8 %%bs8, ptr %%bsp")
	e.line("  %%bcp = getelementptr i8, ptr %%ev, i64 18")
	e.line("  %%bc8 = trunc i64 %s to i8", v5)
	e.line("  store i8 %%bc8, ptr %%bcp")
	e.line("  %%bxp = getelementptr i8, ptr %%ev, i64 20")
	e.line("  %%bx32 = trunc i64 %s to i32", v1)
	e.line("  store i32 %%bx32, ptr %%bxp")
	e.line("  %%byp = getelementptr i8, ptr %%ev, i64 24")
	e.line("  %%by32 = trunc i64 %s to i32", v2)
	e.line("  store i32 %%by32, ptr %%byp")
	e.line("  br label %%push")
	e.line("checkmotion:")
	e.line("  %%ismotion = icmp eq i64 %s, 1024", kv)
	e.line("  br i1 %%ismotion, label %%motion, label %%checkwindow")
	e.line("motion:")
	e.line("  %%mstp = getelementptr i8, ptr %%ev, i64 16")
	e.line("  %%mst32 = trunc i64 %s to i32", v5)
	e.line("  store i32 %%mst32, ptr %%mstp")
	e.line("  %%mxp = getelementptr i8, ptr %%ev, i64 20")
	e.line("  %%mx32 = trunc i64 %s to i32", v1)
	e.line("  store i32 %%mx32, ptr %%mxp")
	e.line("  %%myp = getelementptr i8, ptr %%ev, i64 24")
	e.line("  %%my32 = trunc i64 %s to i32", v2)
	e.line("  store i32 %%my32, ptr %%myp")
	e.line("  %%mxrp = getelementptr i8, ptr %%ev, i64 28")
	e.line("  %%mxr32 = trunc i64 %s to i32", v3)
	e.line("  store i32 %%mxr32, ptr %%mxrp")
	e.line("  %%myrp = getelementptr i8, ptr %%ev, i64 32")
	e.line("  %%myr32 = trunc i64 %s to i32", v4)
	e.line("  store i32 %%myr32, ptr %%myrp")
	e.line("  br label %%push")
	e.line("checkwindow:")
	e.line("  %%iswindow = icmp eq i64 %s, 512", kv)
	e.line("  br i1 %%iswindow, label %%window, label %%push")
	e.line("window:")
	e.line("  %%wep = getelementptr i8, ptr %%ev, i64 12")
	e.line("  %%we8 = trunc i64 %s to i8", v1)
	e.line("  store i8 %%we8, ptr %%wep")
	e.line("  %%wd1p = getelementptr i8, ptr %%ev, i64 16")
	e.line("  %%wd132 = trunc i64 %s to i32", v2)
	e.line("  store i32 %%wd132, ptr %%wd1p")
	e.line("  %%wd2p = getelementptr i8, ptr %%ev, i64 20")
	e.line("  %%wd232 = trunc i64 %s to i32", v3)
	e.line("  store i32 %%wd232, ptr %%wd2p")
	e.line("  br label %%push")
	e.line("push:")
	e.line("  %%pfn = load ptr, ptr @.ffi_sdl2_sym_SDL_PushEvent")
	e.line("  %%pr = call i32 %%pfn(ptr %%ev)")
	e.line("  %%pr64 = sext i32 %%pr to i64")
	e.line("  %%res = call i64 @scute_ffi_int_result(i64 %%pr64)")
	e.line("  ret i64 %%res")
	e.line("}")
	e.line("")

	// sdl_push_text_event(text)
	e.line(`define internal i64 @scute_ffi_helper_sdl2_sdl_push_text_event(i64 %%text) {
entry:`)
	tv := e.temp()
	e.line("  %s = call ptr @scute_ffi_cstr_arg(i64 %%text, i64 0, ptr %s, ptr %s)", tv, e.str(ffiTypeMsg(ffiCStrType(false))), ptrNullMsg)
	pd = e.temp()
	e.line("  %s = load i64, ptr @.scute_pending_exception", pd)
	raised = e.temp()
	e.line("  %s = icmp ne i64 %s, 0", raised, pd)
	e.line("  br i1 %s, label %%fail, label %%build", raised)
	e.line("fail:")
	e.line("  ret i64 3")
	e.line("build:")
	e.line("  %%ev = alloca i8, i32 64, align 8")
	e.line("  call void @scute_ffi_zero(ptr %%ev, i64 56)")
	e.line("  store i32 771, ptr %%ev")
	e.line("  %%tfn = load ptr, ptr @.ffi_sdl2_sym_SDL_GetTicks")
	e.line("  %%now = call i32 %%tfn()")
	e.line("  %%tsp = getelementptr i8, ptr %%ev, i64 4")
	e.line("  store i32 %%now, ptr %%tsp")
	e.line("  %%dst = getelementptr i8, ptr %%ev, i64 12")
	e.line("  %%slen = call i64 @scute_cstr_bytes(ptr %s)", tv)
	e.line("  %%cap = icmp sgt i64 %%slen, 31")
	e.line("  %%n = select i1 %%cap, i64 31, i64 %%slen")
	e.line("  call void @scute_copy_bytes(ptr %%dst, ptr %s, i64 %%n)", tv)
	e.line("  %%nulp = getelementptr i8, ptr %%dst, i64 %%n")
	e.line("  store i8 0, ptr %%nulp")
	e.line("  %%pfn = load ptr, ptr @.ffi_sdl2_sym_SDL_PushEvent")
	e.line("  %%pr = call i32 %%pfn(ptr %%ev)")
	e.line("  %%pr64 = sext i32 %%pr to i64")
	e.line("  %%res = call i64 @scute_ffi_int_result(i64 %%pr64)")
	e.line("  ret i64 %%res")
	e.line("}")
	e.line("")

	e.bytesIR(`define internal i64 @scute_ffi_helper_sdl2_sdl_char_code(i64 %text) {
entry:
  %tag = and i64 %text, 7
  %isstr = icmp eq i64 %tag, 4
  br i1 %isstr, label %decode, label %badtype
badtype:
  call void @scute_raise(ptr @@MSG@@)
  ret i64 3
decode:
  %addr = and i64 %text, -8
  %ptr = inttoptr i64 %addr to ptr
  %b0 = load i8, ptr %ptr
  %zero = icmp eq i8 %b0, 0
  br i1 %zero, label %retzero, label %nonzero
retzero:
  ret i64 1
nonzero:
  %b0z = zext i8 %b0 to i64
  %is1 = icmp ult i64 %b0z, 128
  br i1 %is1, label %one, label %check2
one:
  %r1 = call i64 @scute_ffi_int_result(i64 %b0z)
  ret i64 %r1
check2:
  %m2 = and i64 %b0z, 224
  %is2 = icmp eq i64 %m2, 192
  br i1 %is2, label %two, label %check3
two:
  %b1p = getelementptr i8, ptr %ptr, i64 1
  %b1 = load i8, ptr %b1p
  %b1z = zext i8 %b1 to i64
  %lo0 = and i64 %b0z, 31
  %s0 = shl i64 %lo0, 6
  %lo1 = and i64 %b1z, 63
  %cp2 = or i64 %s0, %lo1
  %r2 = call i64 @scute_ffi_int_result(i64 %cp2)
  ret i64 %r2
check3:
  %m3 = and i64 %b0z, 240
  %is3 = icmp eq i64 %m3, 224
  br i1 %is3, label %three, label %four
three:
  %b1p3 = getelementptr i8, ptr %ptr, i64 1
  %b1_3 = load i8, ptr %b1p3
  %b1z3 = zext i8 %b1_3 to i64
  %b2p3 = getelementptr i8, ptr %ptr, i64 2
  %b2_3 = load i8, ptr %b2p3
  %b2z3 = zext i8 %b2_3 to i64
  %l03 = and i64 %b0z, 15
  %s03 = shl i64 %l03, 12
  %l13 = and i64 %b1z3, 63
  %s13 = shl i64 %l13, 6
  %l23 = and i64 %b2z3, 63
  %m123 = or i64 %s13, %l23
  %cp3 = or i64 %s03, %m123
  %r3 = call i64 @scute_ffi_int_result(i64 %cp3)
  ret i64 %r3
four:
  %b1p4 = getelementptr i8, ptr %ptr, i64 1
  %b1_4 = load i8, ptr %b1p4
  %b1z4 = zext i8 %b1_4 to i64
  %b2p4 = getelementptr i8, ptr %ptr, i64 2
  %b2_4 = load i8, ptr %b2p4
  %b2z4 = zext i8 %b2_4 to i64
  %b3p4 = getelementptr i8, ptr %ptr, i64 3
  %b3_4 = load i8, ptr %b3p4
  %b3z4 = zext i8 %b3_4 to i64
  %l04 = and i64 %b0z, 7
  %s04 = shl i64 %l04, 18
  %l14 = and i64 %b1z4, 63
  %s14 = shl i64 %l14, 12
  %l24 = and i64 %b2z4, 63
  %s24 = shl i64 %l24, 6
  %l34 = and i64 %b3z4, 63
  %m14 = or i64 %s14, %s24
  %m24 = or i64 %m14, %l34
  %cp4 = or i64 %s04, %m24
  %r4 = call i64 @scute_ffi_int_result(i64 %cp4)
  ret i64 %r4
}
`, "@@MSG@@", e.str("TypeError: expected str for sdl_char_code"))
}

// conv2 is a small helper for SDL rgba component conversions in helper IR.
func conv2(e *emitter, name, typeMsg, overflow string) string {
	t := e.temp()
	e.line("  %s = call i64 @scute_ffi_int_arg(i64 %%%s, i64 0, i64 255, ptr %s, ptr %s)", t, name, typeMsg, overflow)
	out := e.temp()
	e.line("  %s = trunc i64 %s to i8", out, t)
	return out
}

// emitSDLDecodePixelBody emits code that calls SDL_GetRGBA for pixelValue into
// stack bytes and builds a tagged (r, g, b, a) tuple in %tuple.
func (e *emitter) emitSDLDecodePixelBody(fmtp, pixelValue string) {
	e.line("  %%rgbap = alloca [4 x i8], align 1")
	e.line("  %%rp = getelementptr i8, ptr %%rgbap, i64 0")
	e.line("  %%gp = getelementptr i8, ptr %%rgbap, i64 1")
	e.line("  %%bp = getelementptr i8, ptr %%rgbap, i64 2")
	e.line("  %%ap = getelementptr i8, ptr %%rgbap, i64 3")
	e.line("  %%pix32 = trunc i64 %s to i32", pixelValue)
	e.line("  %%gfn = load ptr, ptr @.ffi_sdl2_sym_SDL_GetRGBA")
	e.line("  call void %%gfn(i32 %%pix32, ptr %s, ptr %%rp, ptr %%gp, ptr %%bp, ptr %%ap)", fmtp)
	e.line("  %%rv8 = load i8, ptr %%rp")
	e.line("  %%rv64 = zext i8 %%rv8 to i64")
	e.line("  %%rt = call i64 @scute_ffi_int_result(i64 %%rv64)")
	e.line("  %%gv8 = load i8, ptr %%gp")
	e.line("  %%gv64 = zext i8 %%gv8 to i64")
	e.line("  %%gt = call i64 @scute_ffi_int_result(i64 %%gv64)")
	e.line("  %%bv8 = load i8, ptr %%bp")
	e.line("  %%bv64 = zext i8 %%bv8 to i64")
	e.line("  %%bt = call i64 @scute_ffi_int_result(i64 %%bv64)")
	e.line("  %%av8 = load i8, ptr %%ap")
	e.line("  %%av64 = zext i8 %%av8 to i64")
	e.line("  %%at = call i64 @scute_ffi_int_result(i64 %%av64)")
	e.line("  %%tuple = call i64 @scute_tuple_new(i64 4)")
	e.line("  call void @scute_tuple_init(i64 %%tuple, i64 0, i64 %%rt)")
	e.line("  call void @scute_tuple_init(i64 %%tuple, i64 1, i64 %%gt)")
	e.line("  call void @scute_tuple_init(i64 %%tuple, i64 2, i64 %%bt)")
	e.line("  call void @scute_tuple_init(i64 %%tuple, i64 3, i64 %%at)")
}

// emitSDLPixelAddress computes %pixptr and %bytes for (xv, yv) from the
// surface pointer sp and format pointer fmtp.
func (e *emitter) emitSDLPixelAddress(sp, fmtp, xv, yv string) {
	e.line("  %%pitchp = getelementptr i8, ptr %s, i64 24", sp)
	e.line("  %%pitch32 = load i32, ptr %%pitchp")
	e.line("  %%pitch64 = sext i32 %%pitch32 to i64")
	e.line("  %%bytesp = getelementptr i8, ptr %s, i64 17", fmtp)
	e.line("  %%bytes8 = load i8, ptr %%bytesp")
	e.line("  %%bytes = zext i8 %%bytes8 to i64")
	e.line("  %%pp = getelementptr i8, ptr %s, i64 32", sp)
	e.line("  %%pixels = load ptr, ptr %%pp")
	e.line("  %%yoff = mul i64 %s, %%pitch64", yv)
	e.line("  %%xoff = mul i64 %s, %%bytes", xv)
	e.line("  %%off = add i64 %%yoff, %%xoff")
	e.line("  %%pixptr = getelementptr i8, ptr %%pixels, i64 %%off")
}
