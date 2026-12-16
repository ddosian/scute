package native

import "fmt"

// Container runtime support emitted as target-independent LLVM IR.
//
// Tag layout (64-bit tagged values):
//
//	tag 1: int
//	tag 2: bool
//	tag 3: None
//	tag 4: str pointer
//	tag 5: float pointer
//	tag 6: list pointer
//	tag 7: tuple pointer
//	tag 0: boxed object pointer; its first word holds the logical kind
//	       (8 iterator, 9 range, 10 slice, 11 dict, 12 set, 13 superseded,
//	       14 function, 15 type, 16 instance, 17 bound method, 20 big integer,
//	       25 the NotImplemented singleton, 26 the super proxy)
//
// The tag occupies the low three bits, so only physical tags 0..7 are
// representable. The requested iterator (8) and range (9) logical tags are
// therefore stored in the boxed object header; the heap pointer keeps low bits
// zero. Splitting them out this way keeps value dispatch a single mask and
// avoids colliding with the int tag.
//
// Object layouts (i64 words, payload points at the first word):
//
//	list:      [len][cap][elem0]...
//	tuple:     [len][elem0]...
//	iterator:  [kind = 8][index][source]
//	range:     [kind = 9][start][stop][step]   (start/stop/step tagged ints)
//	slice:     [kind = 10][lower][upper][step] (bounds/step tagged, None = tag 3)
//	dict:      [kind = 11][len][cap][k0][v0][k1][v1]...
//	set:       [kind = 12][len][cap][e0][e1]...
//	superseded:[kind = 13][new boxed value]
//
// A list that outgrows its capacity leaves a superseded header in place:
// [len = -1][replacement tagged list pointer]. Real lengths are non-negative,
// so the marker is unambiguous; scute_list_resolve follows the chain. See
// container_list_alias_ir.go.
//
// Dictionaries preserve insertion order. Sets iterate and print in insertion
// order, which is a deliberate divergence from CPython's hash order; see
// container_set_ir.go.
//
// Container payloads are allocated by a general bump allocator backed by
// runtime-provided memory mappings. It starts empty and requests a new mapping
// whenever the current chunk cannot satisfy an allocation, so programs are not
// limited by a fixed arena. Nothing is ever freed or reused: this is a general
// allocator, not yet a reclaiming one, so total memory grows with allocation.
// A failed mapping request is an explicit MemoryError, never memory corruption
// or a wrong answer.
//
// Growing a dict or a set allocates a larger object and copies its entries,
// exactly like list growth. Because a Python name or container may still hold
// the old tagged pointer, growth leaves a "superseded" record (kind 13) at the
// old address that points at the replacement. Every entry point that accepts a
// boxed dict or set resolves such chains with scute_resolve_boxed, so aliases
// keep observing the live object without rewriting every owner.

const (
	// containerChunkBytes is the size of one allocator mapping. Allocations
	// larger than a chunk get a dedicated mapping of their own.
	containerChunkBytes   = 1 << 20
	containerReprBytes    = 1 << 20
	containerReprLimit    = containerReprBytes - 1
	containerKindIter     = 8
	containerKindRange    = 9
	containerKindSlice    = 10
	containerKindDict     = 11
	containerKindSet      = 12
	containerKindMoved    = 13
	containerKindFunc     = 14
	containerKindType     = 15
	containerKindInstance = 16
	// Reserved kind slots for the Phase 7 parallel lanes. Reserving the whole
	// block up front keeps independent worktrees from choosing conflicting
	// numbers; a lane uses its own slot and must not renumber the others.
	containerKindBoundMethod    = 17 // P7.06
	containerKindException      = 18 // P7.12
	containerKindGenerator      = 19 // P7.20
	containerKindBigInt         = 20 // P7.25
	containerKindModule         = 21 // P7.28
	containerKindProperty       = 22 // P7.07
	containerKindSlotDescriptor = 23 // P7.07
	containerKindTraceback      = 24 // P7.16
	containerKindNotImplemented = 25 // P7.10
	containerKindSuper          = 26 // P7.08
	containerKindClassMethod    = 27 // P7.09
	containerKindStaticMethod   = 28 // P7.09
	containerKindCoroutine      = 29 // P7.23
	containerKindAsyncGenerator = 30 // P7.24
	containerKindAsyncAnExt     = 31 // P7.24: awaitable returned by __anext__/asend
	containerKindAsyncAClose    = 32 // P7.24: awaitable returned by aclose
	containerKindAsyncAThrow    = 33 // P7.24: awaitable returned by athrow
	containerKindBytes          = 34 // P11.03: immutable byte string
	containerKindByteArray      = 35 // P11.03: mutable byte array with stable header
	containerKindFile           = 36 // P11.03: file/stream object
	containerKindStat           = 37 // P11.03: os.stat_result record
	containerKindNativePtr      = 38 // P11.04: boxed foreign pointer handle
	containerDepthLimit         = 100
	containerMaxIntValue        = (1 << 60) - 1
	containerMinIntValue        = -(1 << 60)
)

// containerHelpers emits every target-independent container helper. The six
// assembly runtimes only provide scute_rt_str, scute_rt_truth, scute_rt_binary,
// scute_rt_compare, scute_rt_error and scute_rt_write_raw; all container logic
// lives here so the targets cannot drift apart.
func (e *emitter) containerHelpers(m containerMessages) {
	e.emitContainerData()
	e.emitHeapAlloc(m)
	e.emitContainerPrimitives(m)
	e.emitBigIntSupport(m)
	e.emitBigIntOpsSupport(m)
	e.emitExactNumericSupport(m)
	e.emitBigIntReprSupport(m)
	e.emitListAliasSupport()
	e.emitRepr(m)
	e.emitHashSupport(m)
	e.emitMapSupport(m)
	e.emitInlineCacheSupport()
	e.emitSetSupport(m)
	e.emitContainerTruth()
	e.emitLength(m)
	e.emitRangeSupport(m)
	e.emitListSupport(m)
	e.emitTupleSupport()
	e.emitItemSupport(m)
	e.emitItemMutationSupport(m)
	e.emitSliceSupport(m)
	e.emitSliceAssignmentSupport(m)
	e.emitIterationSupport(m)
	e.emitUnpackSupport(m)
	e.emitEqualitySupport(m)
	e.emitContainsSupport(m)
	e.emitCompareSupport(m)
	e.emitBinarySupport(m)
	e.emitStringSupport(m)
	e.emitBytesSupport(m)
	e.emitConversionSupport(m)
	e.emitBuiltinIterSupport(m)
	e.emitBuiltinOrderSupport()
	e.emitBuiltinScalarSupport(m)
	e.emitMethodSupport()
	e.emitFunctionSupport(m)
	e.emitObjectSupport(m)
	e.emitIntrospectionSupport(m)
	e.emitOperatorSupport(m)
	e.emitGeneratorSupport()
	e.emitGeneratorDelegationSupport()
	e.emitCoroutineSupport()
	e.emitAsyncIterationSupport()
	e.emitExceptionSupport(m)
	e.emitExceptionStateSupport(m)
	e.emitExceptionGroupSupport()
	e.emitTracebackSupport()
	e.emitErrorChannelSupport()
	e.emitWithSupport(m)
	e.emitMatchSupport()
	e.emitBoundMethodSupport(m)
	e.emitStdlibSupport(m)
	e.emitFileIOSupport(m)
	e.emitPlatformSupport(m)
	e.emitFormatSupport(m)
	e.emitPrintSupport()
}

func (e *emitter) emitContainerData() {
	e.line("@.scute_heap_ptr = internal global ptr null, align 8")
	e.line("@.scute_heap_end = internal global ptr null, align 8")
	// The built-in type objects (P7.11) are lazily created through one accessor
	// per type in type_object_ir.go. @.scute_type_object is the type of types,
	// including user classes; the remaining slots hold the core value types.
	e.line("@.scute_type_object = internal global i64 0, align 8")
	for _, spec := range builtinTypeSpecs {
		if spec.global == "@.scute_type_object" {
			continue
		}
		e.line("%s = internal global i64 0, align 8", spec.global)
	}
	// The NotImplemented singleton is a one-word boxed object (kind 25). A
	// global record gives it a stable address, so identity checks and
	// `is NotImplemented` work without allocating it lazily.
	e.line("@.scute_notimplemented = internal global [1 x i64] [i64 %d], align 8", containerKindNotImplemented)
	// Cooperative error channel (ADR-0012). Zero means no pending exception;
	// any other value is a boxed exception instance (kind 18). The current slot
	// holds the top of the handled-exception stack, so a bare RERAISE can
	// restore it after CATCH cleared the pending flag; the stack itself lives
	// in @.scute_except_stack (P7.17).
	e.line("@.scute_pending_exception = internal global i64 0, align 8")
	e.line("@.scute_current_exception = internal global i64 0, align 8")
	// Lookup inline caches accept an entry only while its recorded generation
	// matches this counter. Every mutation that can change attribute, method or
	// dictionary-subscript resolution bumps it (see inline_cache_ir.go).
	e.line("@.scute_inline_cache_epoch = internal global i64 1, align 8")
	e.line("@.scute_repr_buf = internal global [%d x i8] zeroinitializer, align 8", containerReprBytes)
	e.line(`@.scute_hex = private unnamed_addr constant [17 x i8] c"0123456789abcdef\00", align 1`)
	e.line("")
}

// emitHeapAlloc emits the general bump allocator. Blocks are aligned to eight
// bytes so pointer tags fit in the low bits. The allocator starts with no
// storage: the first allocation, and every allocation that does not fit in the
// current chunk, asks the runtime for a fresh mapping through scute_rt_map.
func (e *emitter) emitHeapAlloc(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal ptr @scute_alloc(i64 %%bytes) {
entry:
  %%rem = urem i64 %%bytes, 8
  %%nonzero = icmp ne i64 %%rem, 0
  %%pad0 = sub i64 8, %%rem
  %%pad = select i1 %%nonzero, i64 %%pad0, i64 0
  %%size = add i64 %%bytes, %%pad
  %%overflow = icmp ult i64 %%size, %%bytes
  %%zero = icmp eq i64 %%size, 0
  %%sized = select i1 %%zero, i64 8, i64 %%size
  br i1 %%overflow, label %%full, label %%try
try:
  %%ptr = load ptr, ptr @.scute_heap_ptr
  %%end = load ptr, ptr @.scute_heap_end
  %%ptr_i = ptrtoint ptr %%ptr to i64
  %%end_i = ptrtoint ptr %%end to i64
  %%next_i = add i64 %%ptr_i, %%sized
  %%wrap = icmp ult i64 %%next_i, %%ptr_i
  %%fits = icmp ule i64 %%next_i, %%end_i
  %%not_wrap = xor i1 %%wrap, true
  %%has_storage = icmp ne ptr %%ptr, null
  %%usable0 = and i1 %%fits, %%not_wrap
  %%usable = and i1 %%usable0, %%has_storage
  br i1 %%usable, label %%ok, label %%grow
ok:
  %%next = inttoptr i64 %%next_i to ptr
  store ptr %%next, ptr @.scute_heap_ptr
  ret ptr %%ptr
grow:
  %%large = icmp ugt i64 %%sized, %d
  %%want = select i1 %%large, i64 %%sized, i64 %d
  %%chunk = call ptr @scute_rt_map(i64 %%want)
  %%null = icmp eq ptr %%chunk, null
  br i1 %%null, label %%full, label %%carve
carve:
  %%base = ptrtoint ptr %%chunk to i64
  %%used = add i64 %%base, %%sized
  %%limit = add i64 %%base, %%want
  %%nextp = inttoptr i64 %%used to ptr
  %%limitp = inttoptr i64 %%limit to ptr
  store ptr %%nextp, ptr @.scute_heap_ptr
  store ptr %%limitp, ptr @.scute_heap_end
  ret ptr %%chunk
full:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal ptr @scute_alloc_words(i64 %%words) {
entry:
  %%too_many = icmp ugt i64 %%words, %d
  br i1 %%too_many, label %%full, label %%ok
ok:
  %%bytes = shl i64 %%words, 3
  %%ptr = call ptr @scute_alloc(i64 %%bytes)
  ret ptr %%ptr
full:
  call void @scute_rt_error(ptr %s)
  unreachable
}

`, containerChunkBytes, containerChunkBytes, m.arena,
		1<<57, m.arena)
}

// emitContainerPrimitives emits small helpers shared by the container code:
// integer re-tagging with range checks, word/byte copying, UTF-8 width and
// length, and index validation.
func (e *emitter) emitContainerPrimitives(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_tag_int(i64 %%value) {
entry:
  %%high = icmp sgt i64 %%value, %d
  %%low = icmp slt i64 %%value, %d
  %%bad = or i1 %%high, %%low
  br i1 %%bad, label %%overflow, label %%ok
ok:
  %%shifted = shl i64 %%value, 3
  %%tagged = or i64 %%shifted, 1
  ret i64 %%tagged
overflow:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal void @scute_copy_words(ptr %%dst, ptr %%src, i64 %%count) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%body ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%exit, label %%body
body:
  %%sp = getelementptr i64, ptr %%src, i64 %%i
  %%value = load i64, ptr %%sp
  %%dp = getelementptr i64, ptr %%dst, i64 %%i
  store i64 %%value, ptr %%dp
  %%next = add i64 %%i, 1
  br label %%loop
exit:
  ret void
}

define internal void @scute_copy_bytes(ptr %%dst, ptr %%src, i64 %%count) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%body ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%exit, label %%body
body:
  %%sp = getelementptr i8, ptr %%src, i64 %%i
  %%ch = load i8, ptr %%sp
  %%dp = getelementptr i8, ptr %%dst, i64 %%i
  store i8 %%ch, ptr %%dp
  %%next = add i64 %%i, 1
  br label %%loop
exit:
  ret void
}

define internal i64 @scute_utf8_width(i8 %%lead) {
entry:
  %%raw = zext i8 %%lead to i64
  %%is_one = icmp ult i64 %%raw, 128
  %%is_two = icmp uge i64 %%raw, 192
  %%is_three = icmp uge i64 %%raw, 224
  %%is_four = icmp uge i64 %%raw, 240
  %%w4 = select i1 %%is_four, i64 4, i64 3
  %%w3 = select i1 %%is_three, i64 %%w4, i64 2
  %%w2 = select i1 %%is_two, i64 %%w3, i64 1
  %%width = select i1 %%is_one, i64 1, i64 %%w2
  ret i64 %%width
}

define internal i64 @scute_utf8_len(ptr %%text) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%body ]
  %%count = phi i64 [ 0, %%entry ], [ %%count_next, %%body ]
  %%p = getelementptr i8, ptr %%text, i64 %%i
  %%ch = load i8, ptr %%p
  %%done = icmp eq i8 %%ch, 0
  br i1 %%done, label %%exit, label %%body
body:
  %%raw = zext i8 %%ch to i64
  %%masked = and i64 %%raw, 192
  %%continuation = icmp eq i64 %%masked, 128
  %%inc = select i1 %%continuation, i64 0, i64 1
  %%count_next = add i64 %%count, %%inc
  %%next = add i64 %%i, 1
  br label %%loop
exit:
  ret i64 %%count
}

define internal i64 @scute_index_int(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%is_int = icmp eq i64 %%tag, 1
  %%is_bool = icmp eq i64 %%tag, 2
  %%ok = or i1 %%is_int, %%is_bool
  br i1 %%ok, label %%convert, label %%bad
convert:
  %%raw = ashr i64 %%value, 3
  ret i64 %%raw
bad:
  call void @scute_raise(ptr %s)
  ret i64 0
}

`, containerMaxIntValue, containerMinIntValue, m.intOverflow, m.indexType)
}

// emitRepr emits the recursive representation writer. It renders into the
// fixed @.scute_repr_buf buffer and reports exhaustion explicitly; it never
// writes past the buffer.
func (e *emitter) emitRepr(m containerMessages) {
	openList := e.str("[")
	closeList := e.str("]")
	openTuple := e.str("(")
	closeTuple := e.str(")")
	comma := e.str(", ")
	bareComma := e.str(",")
	rangeOpen := e.str("range(")
	rangeClose := e.str(")")
	openClass := e.str("<class '")
	closeClass := e.str("'>")

	fmt.Fprintf(&e.out, `define internal i64 @scute_repr_putc(ptr %%buf, i64 %%pos, i8 %%ch) {
entry:
  %%full = icmp sge i64 %%pos, %d
  br i1 %%full, label %%overflow, label %%ok
ok:
  %%p = getelementptr i8, ptr %%buf, i64 %%pos
  store i8 %%ch, ptr %%p
  %%next = add i64 %%pos, 1
  ret i64 %%next
overflow:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal i64 @scute_repr_cstr(ptr %%text, ptr %%buf, i64 %%pos) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%body ]
  %%p = phi i64 [ %%pos, %%entry ], [ %%pnext, %%body ]
  %%sp = getelementptr i8, ptr %%text, i64 %%i
  %%ch = load i8, ptr %%sp
  %%done = icmp eq i8 %%ch, 0
  br i1 %%done, label %%exit, label %%body
body:
  %%pnext = call i64 @scute_repr_putc(ptr %%buf, i64 %%p, i8 %%ch)
  %%inext = add i64 %%i, 1
  br label %%loop
exit:
  ret i64 %%p
}

; scute_repr_save copies the first count bytes of the shared repr buffer before
; a user __repr__/__str__ hook runs. The hook may call repr() itself, which
; reuses the same global buffer from position zero; restoring the prefix keeps
; the outer container formatting intact.
define internal ptr @scute_repr_save(ptr %%src, i64 %%count) {
entry:
  %%bytes = add i64 %%count, 1
  %%dst = call ptr @scute_alloc(i64 %%bytes)
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%body ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%exit, label %%body
body:
  %%sp = getelementptr i8, ptr %%src, i64 %%i
  %%ch = load i8, ptr %%sp
  %%dp = getelementptr i8, ptr %%dst, i64 %%i
  store i8 %%ch, ptr %%dp
  %%inext = add i64 %%i, 1
  br label %%loop
exit:
  ret ptr %%dst
}

define internal void @scute_repr_restore(ptr %%dst, ptr %%src, i64 %%count) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%body ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%exit, label %%body
body:
  %%sp = getelementptr i8, ptr %%src, i64 %%i
  %%ch = load i8, ptr %%sp
  %%dp = getelementptr i8, ptr %%dst, i64 %%i
  store i8 %%ch, ptr %%dp
  %%inext = add i64 %%i, 1
  br label %%loop
exit:
  ret void
}

define internal i8 @scute_quote_char(ptr %%text) {
entry:
  br label %%scan
scan:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%body ]
  %%has_single = phi i64 [ 0, %%entry ], [ %%hs, %%body ]
  %%has_double = phi i64 [ 0, %%entry ], [ %%hd, %%body ]
  %%p = getelementptr i8, ptr %%text, i64 %%i
  %%ch = load i8, ptr %%p
  %%end = icmp eq i8 %%ch, 0
  br i1 %%end, label %%decide, label %%body
body:
  %%is_single = icmp eq i8 %%ch, 39
  %%is_double = icmp eq i8 %%ch, 34
  %%hs0 = zext i1 %%is_single to i64
  %%hd0 = zext i1 %%is_double to i64
  %%hs = or i64 %%has_single, %%hs0
  %%hd = or i64 %%has_double, %%hd0
  %%next = add i64 %%i, 1
  br label %%scan
decide:
  %%single = icmp ne i64 %%has_single, 0
  %%double = icmp ne i64 %%has_double, 0
  %%prefer_double = and i1 %%single, %%double
  %%not_double = xor i1 %%prefer_double, true
  %%use_double = and i1 %%single, %%not_double
  %%quote = select i1 %%use_double, i8 34, i8 39
  ret i8 %%quote
}

define internal i64 @scute_repr_quoted(ptr %%text, ptr %%buf, i64 %%pos) {
entry:
  %%chosen = call i8 @scute_quote_char(ptr %%text)
  %%chosen64 = zext i8 %%chosen to i64
  %%open = call i64 @scute_repr_putc(ptr %%buf, i64 %%pos, i8 %%chosen)
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%p = phi i64 [ %%open, %%entry ], [ %%pnext, %%next ]
  %%sp = getelementptr i8, ptr %%text, i64 %%i
  %%ch = load i8, ptr %%sp
  %%done = icmp eq i8 %%ch, 0
  br i1 %%done, label %%close, label %%body
body:
  %%raw = zext i8 %%ch to i64
  %%is_quote = icmp eq i64 %%raw, %%chosen64
  %%is_backslash = icmp eq i64 %%raw, 92
  %%is_newline = icmp eq i64 %%raw, 10
  %%is_cr = icmp eq i64 %%raw, 13
  %%is_tab = icmp eq i64 %%raw, 9
  %%is_low = icmp ult i64 %%raw, 32
  %%is_del = icmp eq i64 %%raw, 127
  %%special0 = or i1 %%is_quote, %%is_backslash
  %%special1 = or i1 %%is_newline, %%is_cr
  %%special2 = or i1 %%is_tab, %%is_low
  %%special3 = or i1 %%special2, %%is_del
  %%special4 = or i1 %%special0, %%special1
  %%special = or i1 %%special3, %%special4
  br i1 %%special, label %%escape, label %%plain
plain:
  %%pp = call i64 @scute_repr_putc(ptr %%buf, i64 %%p, i8 %%ch)
  br label %%next
escape:
  %%bp = call i64 @scute_repr_putc(ptr %%buf, i64 %%p, i8 92)
  %%simple0 = or i1 %%is_quote, %%is_backslash
  %%simple1 = or i1 %%simple0, %%is_newline
  %%simple2 = or i1 %%simple1, %%is_cr
  %%simple = or i1 %%simple2, %%is_tab
  br i1 %%simple, label %%simple_char, label %%hex
simple_char:
  %%esc0 = select i1 %%is_quote, i64 %%chosen64, i64 92
  %%esc1 = select i1 %%is_backslash, i64 92, i64 %%esc0
  %%esc2 = select i1 %%is_newline, i64 110, i64 %%esc1
  %%esc3 = select i1 %%is_cr, i64 114, i64 %%esc2
  %%esc4 = select i1 %%is_tab, i64 116, i64 %%esc3
  %%esc8 = trunc i64 %%esc4 to i8
  %%sp2 = call i64 @scute_repr_putc(ptr %%buf, i64 %%bp, i8 %%esc8)
  br label %%next
hex:
  %%xp = call i64 @scute_repr_putc(ptr %%buf, i64 %%bp, i8 120)
  %%hi = lshr i64 %%raw, 4
  %%hip = getelementptr [17 x i8], ptr @.scute_hex, i64 0, i64 %%hi
  %%hic = load i8, ptr %%hip
  %%hp = call i64 @scute_repr_putc(ptr %%buf, i64 %%xp, i8 %%hic)
  %%lo = and i64 %%raw, 15
  %%lop = getelementptr [17 x i8], ptr @.scute_hex, i64 0, i64 %%lo
  %%loc = load i8, ptr %%lop
  %%lp = call i64 @scute_repr_putc(ptr %%buf, i64 %%hp, i8 %%loc)
  br label %%next
next:
  %%pnext = phi i64 [ %%pp, %%plain ], [ %%sp2, %%simple_char ], [ %%lp, %%hex ]
  %%inext = add i64 %%i, 1
  br label %%loop
close:
  %%closep = call i64 @scute_repr_putc(ptr %%buf, i64 %%p, i8 %%chosen)
  ret i64 %%closep
}

define internal i64 @scute_repr_into(i64 %%value, i64 %%quoted, ptr %%buf, i64 %%pos, i64 %%depth) {
entry:
  %%tag = and i64 %%value, 7
  %%is_list = icmp eq i64 %%tag, 6
  %%is_tuple = icmp eq i64 %%tag, 7
  %%is_obj = icmp eq i64 %%tag, 0
  %%is_str = icmp eq i64 %%tag, 4
  %%is_seq = or i1 %%is_list, %%is_tuple
  br i1 %%is_seq, label %%seq, label %%check_obj
check_obj:
  br i1 %%is_obj, label %%obj, label %%check_str
obj:
  %%oresolved = call i64 @scute_resolve_boxed(i64 %%value)
  %%optraddr = and i64 %%oresolved, -8
  %%optr = inttoptr i64 %%optraddr to ptr
  %%okind = load i64, ptr %%optr
  %%is_range = icmp eq i64 %%okind, 9
  br i1 %%is_range, label %%range, label %%check_map
check_map:
  %%is_dict = icmp eq i64 %%okind, %d
  br i1 %%is_dict, label %%dict, label %%check_set
check_set:
  %%is_set = icmp eq i64 %%okind, %d
  br i1 %%is_set, label %%set, label %%check_bytes
check_bytes:
  %%is_bytes = icmp eq i64 %%okind, %d
  %%is_bytearray = icmp eq i64 %%okind, %d
  %%is_buf = or i1 %%is_bytes, %%is_bytearray
  br i1 %%is_buf, label %%bytes_repr, label %%check_file
check_file:
  ; containerKindFile = 36
  %%is_file = icmp eq i64 %%okind, 36
  br i1 %%is_file, label %%file_repr, label %%check_stat
check_stat:
  ; containerKindStat = 37
  %%is_stat = icmp eq i64 %%okind, 37
  br i1 %%is_stat, label %%stat_repr, label %%check_native_ptr
check_native_ptr:
  ; containerKindNativePtr = 38
  %%is_native_ptr = icmp eq i64 %%okind, 38
  br i1 %%is_native_ptr, label %%native_ptr_repr, label %%check_type
file_repr:
  %%freprpos = call i64 @scute_file_repr_into(i64 %%oresolved, ptr %%buf, i64 %%pos)
  ret i64 %%freprpos
stat_repr:
  %%sreprpos = call i64 @scute_stat_repr_into(i64 %%oresolved, ptr %%buf, i64 %%pos)
  ret i64 %%sreprpos
native_ptr_repr:
  %%npreprpos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%pos)
  ret i64 %%npreprpos
check_type:
  %%is_type = icmp eq i64 %%okind, %d
  br i1 %%is_type, label %%type_repr, label %%check_exception
check_exception:
  %%is_exception = icmp eq i64 %%okind, %d
  br i1 %%is_exception, label %%exception, label %%check_instance
check_instance:
  %%is_instance = icmp eq i64 %%okind, %d
  br i1 %%is_instance, label %%instance_repr, label %%check_bound
check_bound:
  %%is_bound = icmp eq i64 %%okind, %d
  br i1 %%is_bound, label %%bad_bound, label %%check_bigint
check_bigint:
  %%is_bigint = icmp eq i64 %%okind, %d
  br i1 %%is_bigint, label %%bigint, label %%check_notimplemented
check_notimplemented:
  %%is_ni = icmp eq i64 %%okind, %d
  br i1 %%is_ni, label %%notimplemented, label %%bad_repr
notimplemented:
  %%ni_pos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%pos)
  ret i64 %%ni_pos
exception:
  %%exc_role_p = getelementptr i64, ptr %%optr, i64 1
  %%exc_role = load i64, ptr %%exc_role_p
  %%exc_is_instance = icmp eq i64 %%exc_role, 1
  br i1 %%exc_is_instance, label %%exception_instance, label %%exception_class
exception_instance:
  %%exc_quoted = icmp ne i64 %%quoted, 0
  br i1 %%exc_quoted, label %%exception_repr, label %%exception_str
exception_str:
  %%exc_str_pos = call i64 @scute_exception_text_into(i64 %%value, ptr %%buf, i64 %%pos)
  ret i64 %%exc_str_pos
exception_repr:
  %%exc_repr_pos = call i64 @scute_exception_repr_into(i64 %%value, ptr %%buf, i64 %%pos)
  ret i64 %%exc_repr_pos
exception_class:
  %%exc_name_p = getelementptr i64, ptr %%optr, i64 2
  %%exc_name = load i64, ptr %%exc_name_p
  %%exc_name_addr = and i64 %%exc_name, -8
  %%exc_name_ptr = inttoptr i64 %%exc_name_addr to ptr
  %%exc_open_pos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%pos)
  %%exc_name_pos = call i64 @scute_repr_cstr(ptr %%exc_name_ptr, ptr %%buf, i64 %%exc_open_pos)
  %%exc_close_pos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%exc_name_pos)
  ret i64 %%exc_close_pos
dict:
  %%dictpos = call i64 @scute_repr_dict(i64 %%value, ptr %%buf, i64 %%pos, i64 %%depth)
  ret i64 %%dictpos
set:
  %%setpos = call i64 @scute_repr_set(i64 %%value, ptr %%buf, i64 %%pos, i64 %%depth)
  ret i64 %%setpos
bigint:
  %%bigpos = call i64 @scute_bigint_repr(i64 %%value, ptr %%buf, i64 %%pos)
  ret i64 %%bigpos
bytes_repr:
  %%bpos = call i64 @scute_bytes_repr_into(i64 %%oresolved, ptr %%buf, i64 %%pos)
  ret i64 %%bpos
check_str:
  br i1 %%is_str, label %%string, label %%scalar
scalar:
  %%text = call ptr @scute_rt_str(i64 %%value)
  %%spos = call i64 @scute_repr_cstr(ptr %%text, ptr %%buf, i64 %%pos)
  ret i64 %%spos
string:
  %%strptraddr = and i64 %%value, -8
  %%strptr = inttoptr i64 %%strptraddr to ptr
  %%want_quote = icmp ne i64 %%quoted, 0
  br i1 %%want_quote, label %%string_quoted, label %%string_plain
string_plain:
  %%plainpos = call i64 @scute_repr_cstr(ptr %%strptr, ptr %%buf, i64 %%pos)
  ret i64 %%plainpos
string_quoted:
  %%qpos = call i64 @scute_repr_quoted(ptr %%strptr, ptr %%buf, i64 %%pos)
  ret i64 %%qpos
seq:
  %%deep = icmp sge i64 %%depth, %d
  br i1 %%deep, label %%deep_error, label %%seq_body
seq_body:
  %%live = call i64 @scute_list_resolve(i64 %%value)
  %%ptraddr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%len = load i64, ptr %%ptr
  %%open = select i1 %%is_list, ptr %s, ptr %s
  %%openpos = call i64 @scute_repr_cstr(ptr %%open, ptr %%buf, i64 %%pos)
  %%base = select i1 %%is_list, i64 2, i64 1
  %%childdepth = add i64 %%depth, 1
  br label %%elem_loop
elem_loop:
  %%i = phi i64 [ 0, %%seq_body ], [ %%inext, %%elem_next ]
  %%p = phi i64 [ %%openpos, %%seq_body ], [ %%pnext, %%elem_next ]
  %%elem_done = icmp sge i64 %%i, %%len
  br i1 %%elem_done, label %%closing, label %%elem_body
elem_body:
  %%need_sep = icmp sgt i64 %%i, 0
  br i1 %%need_sep, label %%write_sep, label %%write_elem
write_sep:
  %%seppos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%p)
  br label %%write_elem
write_elem:
  %%elemp = phi i64 [ %%p, %%elem_body ], [ %%seppos, %%write_sep ]
  %%offset = add i64 %%i, %%base
  %%ep = getelementptr i64, ptr %%ptr, i64 %%offset
  %%elem = load i64, ptr %%ep
  %%pnext = call i64 @scute_repr_into(i64 %%elem, i64 1, ptr %%buf, i64 %%elemp, i64 %%childdepth)
  br label %%elem_next
elem_next:
  %%inext = add i64 %%i, 1
  br label %%elem_loop
closing:
  %%is_tuple_one = icmp eq i64 %%len, 1
  %%singleton = and i1 %%is_tuple_one, %%is_tuple
  br i1 %%singleton, label %%write_trailing_comma, label %%write_close
write_trailing_comma:
  %%commapos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%p)
  br label %%write_close
write_close:
  %%closep = phi i64 [ %%p, %%closing ], [ %%commapos, %%write_trailing_comma ]
  %%close = select i1 %%is_list, ptr %s, ptr %s
  %%finalpos = call i64 @scute_repr_cstr(ptr %%close, ptr %%buf, i64 %%closep)
  ret i64 %%finalpos
range:
  %%rptraddr = and i64 %%value, -8
  %%rptr = inttoptr i64 %%rptraddr to ptr
  %%rstartp = getelementptr i64, ptr %%rptr, i64 1
  %%rstart = load i64, ptr %%rstartp
  %%rstopp = getelementptr i64, ptr %%rptr, i64 2
  %%rstop = load i64, ptr %%rstopp
  %%rstepp = getelementptr i64, ptr %%rptr, i64 3
  %%rstep = load i64, ptr %%rstepp
  %%rstepraw = ashr i64 %%rstep, 3
  %%ropenpos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%pos)
  %%rspos = call i64 @scute_repr_into(i64 %%rstart, i64 0, ptr %%buf, i64 %%ropenpos, i64 %%depth)
  %%rcpos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%rspos)
  %%repos = call i64 @scute_repr_into(i64 %%rstop, i64 0, ptr %%buf, i64 %%rcpos, i64 %%depth)
  %%step_one = icmp eq i64 %%rstepraw, 1
  br i1 %%step_one, label %%range_done, label %%range_step
range_step:
  %%rc2pos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%repos)
  %%rsteppos = call i64 @scute_repr_into(i64 %%rstep, i64 0, ptr %%buf, i64 %%rc2pos, i64 %%depth)
  br label %%range_done
range_done:
  %%rtailpos = phi i64 [ %%repos, %%range ], [ %%rsteppos, %%range_step ]
  %%rclosepos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%rtailpos)
  ret i64 %%rclosepos
type_repr:
  %%typepos = call i64 @scute_type_repr_into(i64 %%value, ptr %%buf, i64 %%pos)
  ret i64 %%typepos
instance_repr:
  %%reprnameaddr = ptrtoint ptr %s to i64
  %%reprname = or i64 %%reprnameaddr, %d
  %%reprpair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%reprname)
  %%reprfound = extractvalue { i64, i64 } %%reprpair, 0
  %%hasrepr = icmp ne i64 %%reprfound, 0
  %%wantquoted = icmp ne i64 %%quoted, 0
  br i1 %%wantquoted, label %%instance_repr_use, label %%instance_str
instance_str:
  %%strnameaddr = ptrtoint ptr %s to i64
  %%strname = or i64 %%strnameaddr, %d
  %%strpair = call { i64, i64 } @scute_dunder_lookup(i64 %%value, i64 %%strname)
  %%strfound = extractvalue { i64, i64 } %%strpair, 0
  %%hasstr = icmp ne i64 %%strfound, 0
  br i1 %%hasstr, label %%instance_str_use, label %%instance_repr_use
instance_str_use:
  %%strfunc = extractvalue { i64, i64 } %%strpair, 1
  br label %%instance_call
instance_repr_use:
  br i1 %%hasrepr, label %%instance_repr_use2, label %%bad_instance
instance_repr_use2:
  %%reprfunc = extractvalue { i64, i64 } %%reprpair, 1
  br label %%instance_call
instance_call:
  %%hookfunc = phi i64 [ %%strfunc, %%instance_str_use ], [ %%reprfunc, %%instance_repr_use2 ]
  %%savebuf = call ptr @scute_repr_save(ptr %%buf, i64 %%pos)
  %%hookresult = call i64 @scute_dunder_call0(i64 %%hookfunc, i64 %%value)
  call void @scute_repr_restore(ptr %%buf, ptr %%savebuf, i64 %%pos)
  %%hookpending = load i64, ptr @.scute_pending_exception
  %%hookraised = icmp ne i64 %%hookpending, 0
  br i1 %%hookraised, label %%bad_instance_result, label %%instance_check
instance_check:
  %%restag = and i64 %%hookresult, 7
  %%isstr = icmp eq i64 %%restag, 4
  br i1 %%isstr, label %%instance_write, label %%bad_instance_result
instance_write:
  %%resaddr = and i64 %%hookresult, -8
  %%resptr = inttoptr i64 %%resaddr to ptr
  %%respos = call i64 @scute_repr_cstr(ptr %%resptr, ptr %%buf, i64 %%pos)
  ret i64 %%respos
bad_instance:
  call void @scute_rt_error(ptr %s)
  unreachable
bad_instance_result:
  call void @scute_rt_error(ptr %s)
  unreachable
bad_bound:
  call void @scute_rt_error(ptr %s)
  unreachable
bad_repr:
  call void @scute_rt_error(ptr %s)
  unreachable
deep_error:
  call void @scute_rt_error(ptr %s)
  unreachable
}

`,
		containerReprLimit, m.reprFull,
		containerKindDict, containerKindSet, containerKindBytes, containerKindByteArray,
		e.str("<native_pointer>"),
		containerKindType, containerKindException,
		containerKindInstance, containerKindBoundMethod, containerKindBigInt,
		containerKindNotImplemented, e.str("NotImplemented"),
		openClass, closeClass,
		containerDepthLimit, openList, openTuple, comma,
		bareComma, closeList, closeTuple, rangeOpen, comma, comma, rangeClose,
		e.str("__repr__"), tagStr, e.str("__str__"), tagStr,
		m.instanceRepr, m.instanceReprResult, m.boundMethodRepr, m.iteratorRepr, m.recursion)
}
