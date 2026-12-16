package native

import (
	"fmt"
	"strings"
)

// File object runtime support.
//
// A file object is a boxed object (tag 0, kind 36) laid out as eleven words:
//
//	[0 kind=36][1 handle][2 mode flags][3 closed][4 name][5 mode]
//	[6 encoding str or None][7 errors str][8 is_standard][9 encoding code]
//	[10 errors code]
//
// Mode flags: 1 read, 2 write, 4 append, 8 create, 16 exclusive,
// 32 truncate, 64 binary. Reads and writes go directly through the platform
// bridge with no userspace buffering; flush() is therefore a no-op and tell()
// is always exact. Text conversion reuses the bytes codec helpers.

func (e *emitter) emitFileIOSupport(m containerMessages) {
	// Environment dictionary cache is shared with the os module support.
	e.rawText("@.scute_environ_dict = internal global i64 3\n@.scute_stdin_obj = internal global i64 3\n@.scute_stdout_obj = internal global i64 3\n@.scute_stderr_obj = internal global i64 3\n")
	e.emitFileCore()
	e.emitFileReadHelpers()
	e.emitFileMethods()
	e.emitFileIterationAndPrint()
}

func (e *emitter) fileRepl() []string {
	return []string{
		"@@KIND_FILE@@", fmt.Sprintf("%d", containerKindFile),
		"@@KIND_BYTES@@", fmt.Sprintf("%d", containerKindBytes),
		"@@KIND_STAT@@", fmt.Sprintf("%d", containerKindStat),
		"@@TAG_NONE@@", fmt.Sprintf("%d", tagNone),
		"@@TAG_STR@@", fmt.Sprintf("%d", tagStr),
		"@@ERR_CLOSED@@", e.str("ValueError: I/O operation on closed file"),
		"@@ERR_NOT_READABLE@@", e.str("ValueError: not readable"),
		"@@ERR_NOT_WRITABLE@@", e.str("ValueError: not writable"),
		"@@ERR_MODE_TYPE@@", e.str("TypeError: mode must be str"),
		"@@ERR_BAD_MODE@@", e.str("ValueError: invalid mode"),
		"@@ERR_PATH@@", e.str("TypeError: open() path must be str"),
		"@@ERR_BIN_ENC@@", e.str("ValueError: binary mode doesn't take an encoding argument"),
		"@@ERR_BIN_ERR@@", e.str("ValueError: binary mode doesn't take an errors argument"),
		"@@ERR_ENC_TYPE@@", e.str("TypeError: encoding must be str"),
		"@@ERR_ENC_UNKNOWN@@", e.str("LookupError: unknown encoding"),
		"@@ERR_ERR_TYPE@@", e.str("TypeError: errors must be str"),
		"@@ERR_ERR_UNKNOWN@@", e.str("LookupError: unknown error handler name"),
		"@@ERR_STR_WRITE@@", e.str("TypeError: write() argument must be str"),
		"@@ERR_BYTES_WRITE@@", e.str("TypeError: a bytes-like object is required"),
		"@@ERR_INT_ARG@@", e.str("TypeError: an integer is required"),
		"@@ERR_WHENCE@@", e.str("ValueError: invalid whence"),
		"@@ERR_NEG_SIZE@@", e.str("ValueError: negative size"),
		"@@ERR_ISDIR_CODE@@", fmt.Sprintf("%d", map[bool]int{true: 267, false: 21}[e.target.GOOS == "windows"]),
		"@@ERR_PRINTFILE@@", e.str("TypeError: print() file must have a write method"),
		"@@UTF8_NAME@@", e.str("utf-8"),
		"@@STRICT_NAME@@", e.str("strict"),
	}
}

func (e *emitter) emitFileCore() {
	e.bytesIR(`define internal i64 @scute_file_new(i64 %handle, i64 %flags, i64 %name, i64 %mode, i64 %enc, i64 %errs, i64 %std, i64 %enccode, i64 %errcode) {
entry:
  %ptr = call ptr @scute_alloc_words(i64 11)
  store i64 @@KIND_FILE@@, ptr %ptr
  %w1 = getelementptr i64, ptr %ptr, i64 1
  store i64 %handle, ptr %w1
  %w2 = getelementptr i64, ptr %ptr, i64 2
  store i64 %flags, ptr %w2
  %w3 = getelementptr i64, ptr %ptr, i64 3
  store i64 0, ptr %w3
  %w4 = getelementptr i64, ptr %ptr, i64 4
  store i64 %name, ptr %w4
  %w5 = getelementptr i64, ptr %ptr, i64 5
  store i64 %mode, ptr %w5
  %w6 = getelementptr i64, ptr %ptr, i64 6
  store i64 %enc, ptr %w6
  %w7 = getelementptr i64, ptr %ptr, i64 7
  store i64 %errs, ptr %w7
  %w8 = getelementptr i64, ptr %ptr, i64 8
  store i64 %std, ptr %w8
  %w9 = getelementptr i64, ptr %ptr, i64 9
  store i64 %enccode, ptr %w9
  %w10 = getelementptr i64, ptr %ptr, i64 10
  store i64 %errcode, ptr %w10
  %addr = ptrtoint ptr %ptr to i64
  ret i64 %addr
}

define internal i64 @scute_file_check_open(i64 %file) {
entry:
  %addr = and i64 %file, -8
  %ptr = inttoptr i64 %addr to ptr
  %closedp = getelementptr i64, ptr %ptr, i64 3
  %closed = load i64, ptr %closedp
  %isclosed = icmp ne i64 %closed, 0
  br i1 %isclosed, label %bad, label %good
bad:
  call void @scute_raise(ptr @@ERR_CLOSED@@)
  ret i64 0
good:
  ret i64 1
}

define internal i64 @scute_file_check_mode(i64 %file, i64 %bit, ptr %msg) {
entry:
  %addr = and i64 %file, -8
  %ptr = inttoptr i64 %addr to ptr
  %flagsp = getelementptr i64, ptr %ptr, i64 2
  %flags = load i64, ptr %flagsp
  %masked = and i64 %flags, %bit
  %has = icmp ne i64 %masked, 0
  br i1 %has, label %good, label %bad
bad:
  call void @scute_raise(ptr %msg)
  ret i64 0
good:
  ret i64 1
}

define internal i64 @scute_file_parse_mode(i64 %mode) {
entry:
  %tag = and i64 %mode, 7
  %isstr = icmp eq i64 %tag, 4
  br i1 %isstr, label %start, label %typebad
typebad:
  call void @scute_raise(ptr @@ERR_MODE_TYPE@@)
  ret i64 -1
start:
  %addr = and i64 %mode, -8
  %text = inttoptr i64 %addr to ptr
  %len = call i64 @scute_cstr_bytes(ptr %text)
  %empty = icmp eq i64 %len, 0
  br i1 %empty, label %badmode, label %setup
setup:
  %ip = alloca i64
  store i64 0, ptr %ip
  %base = alloca i64
  store i64 0, ptr %base
  %plus = alloca i64
  store i64 0, ptr %plus
  %bcount = alloca i64
  store i64 0, ptr %bcount
  %tcount = alloca i64
  store i64 0, ptr %tcount
  br label %loop
loop:
  %i = load i64, ptr %ip
  %done = icmp sge i64 %i, %len
  br i1 %done, label %finish, label %body
body:
  %cp = getelementptr i8, ptr %text, i64 %i
  %ch = load i8, ptr %cp
  %isr = icmp eq i8 %ch, 114
  br i1 %isr, label %rchar, label %check_w
rchar:
  %cur0 = load i64, ptr %base
  %bad0 = icmp ne i64 %cur0, 0
  br i1 %bad0, label %badmode, label %set_r
set_r:
  store i64 1, ptr %base
  br label %next
check_w:
  %isw = icmp eq i8 %ch, 119
  br i1 %isw, label %wchar, label %check_a
wchar:
  %cur1 = load i64, ptr %base
  %bad1 = icmp ne i64 %cur1, 0
  br i1 %bad1, label %badmode, label %set_w
set_w:
  store i64 2, ptr %base
  br label %next
check_a:
  %isa = icmp eq i8 %ch, 97
  br i1 %isa, label %achar, label %check_x
achar:
  %cur2 = load i64, ptr %base
  %bad2 = icmp ne i64 %cur2, 0
  br i1 %bad2, label %badmode, label %set_a
set_a:
  store i64 3, ptr %base
  br label %next
check_x:
  %isx = icmp eq i8 %ch, 120
  br i1 %isx, label %xchar, label %check_plus
xchar:
  %cur3 = load i64, ptr %base
  %bad3 = icmp ne i64 %cur3, 0
  br i1 %bad3, label %badmode, label %set_x
set_x:
  store i64 4, ptr %base
  br label %next
check_plus:
  %isplus = icmp eq i8 %ch, 43
  br i1 %isplus, label %pluschar, label %check_b
pluschar:
  %pv = load i64, ptr %plus
  %padd = add i64 %pv, 1
  store i64 %padd, ptr %plus
  br label %next
check_b:
  %isb = icmp eq i8 %ch, 98
  br i1 %isb, label %bchar, label %check_t
bchar:
  %bv0 = load i64, ptr %bcount
  %badd = add i64 %bv0, 1
  store i64 %badd, ptr %bcount
  br label %next
check_t:
  %ist = icmp eq i8 %ch, 116
  br i1 %ist, label %tchar, label %badmode
tchar:
  %tv0 = load i64, ptr %tcount
  %tadd = add i64 %tv0, 1
  store i64 %tadd, ptr %tcount
  br label %next
next:
  %curi = load i64, ptr %ip
  %nexti = add i64 %curi, 1
  store i64 %nexti, ptr %ip
  br label %loop
finish:
  %basev = load i64, ptr %base
  %plusv = load i64, ptr %plus
  %bv = load i64, ptr %bcount
  %tv = load i64, ptr %tcount
  %no_base = icmp eq i64 %basev, 0
  %plus_bad = icmp ugt i64 %plusv, 1
  %b_bad = icmp ugt i64 %bv, 1
  %t_bad = icmp ugt i64 %tv, 1
  %b_has = icmp ne i64 %bv, 0
  %t_has = icmp ne i64 %tv, 0
  %both_bt = and i1 %b_has, %t_has
  %bad01 = or i1 %no_base, %plus_bad
  %bad12 = or i1 %bad01, %b_bad
  %bad23 = or i1 %bad12, %t_bad
  %badall = or i1 %bad23, %both_bt
  br i1 %badall, label %badmode, label %computeflags
computeflags:
  %plusnz = icmp ne i64 %plusv, 0
  %rflags = select i1 %plusnz, i64 3, i64 1
  %wflags = select i1 %plusnz, i64 43, i64 42
  %aflags = select i1 %plusnz, i64 15, i64 14
  %xflags = select i1 %plusnz, i64 27, i64 26
  %isr2 = icmp eq i64 %basev, 1
  %isw2 = icmp eq i64 %basev, 2
  %isa2 = icmp eq i64 %basev, 3
  %f0 = select i1 %isr2, i64 %rflags, i64 %xflags
  %f1 = select i1 %isa2, i64 %aflags, i64 %f0
  %f2 = select i1 %isw2, i64 %wflags, i64 %f1
  %bflag = select i1 %b_has, i64 64, i64 0
  %final = or i64 %f2, %bflag
  ret i64 %final
badmode:
  call void @scute_raise(ptr @@ERR_BAD_MODE@@)
  ret i64 -1
}

define internal i64 @scute_open_file(i64 %path, i64 %mode, i64 %encoding, i64 %errors) {
entry:
  %ptag = and i64 %path, 7
  %pisstr = icmp eq i64 %ptag, 4
  br i1 %pisstr, label %pathok, label %pathbad
pathbad:
  call void @scute_raise(ptr @@ERR_PATH@@)
  ret i64 3
pathok:
  %flags = call i64 @scute_file_parse_mode(i64 %mode)
  %badmode = icmp slt i64 %flags, 0
  br i1 %badmode, label %fail, label %modeok
modeok:
  %isbinbit = and i64 %flags, 64
  %binary = icmp ne i64 %isbinbit, 0
  %paddr = and i64 %path, -8
  %pathptr = inttoptr i64 %paddr to ptr
  %statbuf = alloca i64, i32 10
  %st = call i64 @scute_os_stat(ptr %pathptr, ptr %statbuf)
  %stok = icmp eq i64 %st, 0
  br i1 %stok, label %checkdir, label %afterstat
checkdir:
  %modep = getelementptr i64, ptr %statbuf, i64 0
  %smode = load i64, ptr %modep
  %ftype = and i64 %smode, 61440
  %isdir = icmp eq i64 %ftype, 16384
  br i1 %isdir, label %direrr, label %afterstat
direrr:
  call void @scute_file_raise_os(i64 @@ERR_ISDIR_CODE@@, i64 %path)
  ret i64 3
afterstat:
  %encnull = icmp eq i64 %encoding, 3
  br i1 %binary, label %binary_enc, label %text_enc
binary_enc:
  br i1 %encnull, label %bin_enc_ok, label %bin_enc_err
bin_enc_err:
  call void @scute_raise(ptr @@ERR_BIN_ENC@@)
  ret i64 3
bin_enc_ok:
  %errmnull = icmp eq i64 %errors, 3
  br i1 %errmnull, label %enc_done_bin, label %bin_err_err
bin_err_err:
  call void @scute_raise(ptr @@ERR_BIN_ERR@@)
  ret i64 3
enc_done_bin:
  br label %enc_ready
text_enc:
  br i1 %encnull, label %default_enc, label %given_enc
default_enc:
  %defencptr = ptrtoint ptr @@UTF8_NAME@@ to i64
  %defenc = or i64 %defencptr, 4
  br label %errors_parse
given_enc:
  %ecode = call i64 @scute_codec_code(i64 %encoding)
  %et_nonstr = icmp eq i64 %ecode, -2
  br i1 %et_nonstr, label %enc_type_err, label %enc_check_unknown
enc_type_err:
  call void @scute_raise(ptr @@ERR_ENC_TYPE@@)
  ret i64 3
enc_check_unknown:
  %eu = icmp eq i64 %ecode, -1
  br i1 %eu, label %enc_unknown_err, label %given_enc_ok
enc_unknown_err:
  call void @scute_raise(ptr @@ERR_ENC_UNKNOWN@@)
  ret i64 3
given_enc_ok:
  br label %errors_parse
errors_parse:
  %encval = phi i64 [ %defenc, %default_enc ], [ %encoding, %given_enc_ok ]
  %encn = phi i64 [ 1, %default_enc ], [ %ecode, %given_enc_ok ]
  %errnull = icmp eq i64 %errors, 3
  br i1 %errnull, label %default_err, label %given_err
default_err:
  %deferrptr = ptrtoint ptr @@STRICT_NAME@@ to i64
  %deferr = or i64 %deferrptr, 4
  br label %enc_ready2
given_err:
  %errcode = call i64 @scute_error_code(i64 %errors)
  %ert_nonstr = icmp eq i64 %errcode, -2
  br i1 %ert_nonstr, label %err_type_err, label %err_check_unknown
err_type_err:
  call void @scute_raise(ptr @@ERR_ERR_TYPE@@)
  ret i64 3
err_check_unknown:
  %erru = icmp eq i64 %errcode, -1
  br i1 %erru, label %err_unknown_err, label %err_given_ok
err_unknown_err:
  call void @scute_raise(ptr @@ERR_ERR_UNKNOWN@@)
  ret i64 3
err_given_ok:
  br label %enc_ready2
enc_ready2:
  %errval = phi i64 [ %deferr, %default_err ], [ %errors, %err_given_ok ]
  %errn = phi i64 [ 0, %default_err ], [ %errcode, %err_given_ok ]
  br label %enc_ready
enc_ready:
  %enc_final = phi i64 [ 3, %enc_done_bin ], [ %encval, %enc_ready2 ]
  %err_final = phi i64 [ 3, %enc_done_bin ], [ %errval, %enc_ready2 ]
  %encn_final = phi i64 [ 0, %enc_done_bin ], [ %encn, %enc_ready2 ]
  %errn_final = phi i64 [ 0, %enc_done_bin ], [ %errn, %enc_ready2 ]
  %handle = call i64 @scute_os_open(ptr %pathptr, i64 %flags)
  %openfail = icmp eq i64 %handle, -1
  br i1 %openfail, label %openerr, label %opened
openerr:
  %oe = call i64 @scute_os_last_error()
  call void @scute_file_raise_os(i64 %oe, i64 %path)
  ret i64 3
opened:
  %appendbit = and i64 %flags, 4
  %isappend = icmp ne i64 %appendbit, 0
  br i1 %isappend, label %seekend, label %makefile
seekend:
  %sr = call i64 @scute_os_seek(i64 %handle, i64 0, i64 2)
  %sfail = icmp slt i64 %sr, 0
  br i1 %sfail, label %seekerr, label %makefile
seekerr:
  %se = call i64 @scute_os_last_error()
  call void @scute_file_raise_os(i64 %se, i64 %path)
  ret i64 3
makefile:
  %file = call i64 @scute_file_new(i64 %handle, i64 %flags, i64 %path, i64 %mode, i64 %enc_final, i64 %err_final, i64 0, i64 %encn_final, i64 %errn_final)
  ret i64 %file
fail:
  ret i64 3
}
`, e.fileRepl()...)
}

func (e *emitter) emitFileReadHelpers() {
	e.bytesIR(`define internal i64 @scute_file_read_all_into_ba(i64 %file, i64 %ba) {
entry:
  %addr = and i64 %file, -8
  %ptr = inttoptr i64 %addr to ptr
  %handlep = getelementptr i64, ptr %ptr, i64 1
  %handle = load i64, ptr %handlep
  %chunk = alloca i8, i32 4096
  %totalp = alloca i64
  store i64 0, ptr %totalp
  br label %loop
loop:
  %n = call i64 @scute_os_read(i64 %handle, ptr %chunk, i64 4096)
  %failed = icmp slt i64 %n, 0
  br i1 %failed, label %readerr, label %got
got:
  %eof = icmp eq i64 %n, 0
  br i1 %eof, label %finish, label %store
store:
  call void @scute_bytearray_append_raw(i64 %ba, ptr %chunk, i64 %n)
  %cur = load i64, ptr %totalp
  %next = add i64 %cur, %n
  store i64 %next, ptr %totalp
  br label %loop
readerr:
  %err = call i64 @scute_os_last_error()
  %namep = getelementptr i64, ptr %ptr, i64 4
  %name = load i64, ptr %namep
  call void @scute_file_raise_os(i64 %err, i64 %name)
  ret i64 -1
finish:
  %total = load i64, ptr %totalp
  ret i64 %total
}

define internal i64 @scute_file_read_into_ba(i64 %file, i64 %ba, i64 %count) {
entry:
  %addr = and i64 %file, -8
  %ptr = inttoptr i64 %addr to ptr
  %handlep = getelementptr i64, ptr %ptr, i64 1
  %handle = load i64, ptr %handlep
  %chunk = alloca i8, i32 4096
  %remainingp = alloca i64
  store i64 %count, ptr %remainingp
  %totalp = alloca i64
  store i64 0, ptr %totalp
  br label %loop
loop:
  %remaining = load i64, ptr %remainingp
  %done = icmp sle i64 %remaining, 0
  br i1 %done, label %finish, label %body
body:
  %small = icmp slt i64 %remaining, 4096
  %need = select i1 %small, i64 %remaining, i64 4096
  %n = call i64 @scute_os_read(i64 %handle, ptr %chunk, i64 %need)
  %failed = icmp slt i64 %n, 0
  br i1 %failed, label %readerr, label %got
got:
  %eof = icmp eq i64 %n, 0
  br i1 %eof, label %finish, label %store
store:
  call void @scute_bytearray_append_raw(i64 %ba, ptr %chunk, i64 %n)
  %cur = load i64, ptr %totalp
  %next = add i64 %cur, %n
  store i64 %next, ptr %totalp
  %rem = load i64, ptr %remainingp
  %nrem = sub i64 %rem, %n
  store i64 %nrem, ptr %remainingp
  br label %loop
readerr:
  %err = call i64 @scute_os_last_error()
  %namep = getelementptr i64, ptr %ptr, i64 4
  %name = load i64, ptr %namep
  call void @scute_file_raise_os(i64 %err, i64 %name)
  ret i64 -1
finish:
  %total = load i64, ptr %totalp
  ret i64 %total
}

define internal i64 @scute_file_ba_to_bytes(i64 %ba) {
entry:
  %data = call ptr @scute_b_data(i64 %ba)
  %len = call i64 @scute_b_len(i64 %ba)
  %result = call i64 @scute_b_alloc_result(i64 @@KIND_BYTES@@, ptr %data, i64 %len)
  ret i64 %result
}

define internal i64 @scute_file_read_bytes_value(i64 %file, i64 %limit) {
entry:
  %ba = call i64 @scute_bytearray_new(ptr null, i64 0)
  %all = icmp slt i64 %limit, 0
  br i1 %all, label %readall, label %readlimited
readall:
  %r0 = call i64 @scute_file_read_all_into_ba(i64 %file, i64 %ba)
  %f0 = icmp slt i64 %r0, 0
  br i1 %f0, label %fail, label %done
readlimited:
  %r1 = call i64 @scute_file_read_into_ba(i64 %file, i64 %ba, i64 %limit)
  %f1 = icmp slt i64 %r1, 0
  br i1 %f1, label %fail, label %done
done:
  %result = call i64 @scute_file_ba_to_bytes(i64 %ba)
  ret i64 %result
fail:
  ret i64 3
}

define internal i64 @scute_file_readline_raw(i64 %file, i64 %binary) {
entry:
  %addr = and i64 %file, -8
  %ptr = inttoptr i64 %addr to ptr
  %handlep = getelementptr i64, ptr %ptr, i64 1
  %handle = load i64, ptr %handlep
  %ba = call i64 @scute_bytearray_new(ptr null, i64 0)
  %buf = alloca i8
  br label %loop
loop:
  %n = call i64 @scute_os_read(i64 %handle, ptr %buf, i64 1)
  %failed = icmp slt i64 %n, 0
  br i1 %failed, label %readerr, label %got
got:
  %eof = icmp eq i64 %n, 0
  br i1 %eof, label %done, label %store
store:
  call void @scute_bytearray_append_raw(i64 %ba, ptr %buf, i64 1)
  %ch = load i8, ptr %buf
  %isnl = icmp eq i8 %ch, 10
  br i1 %isnl, label %done, label %loop
readerr:
  %err = call i64 @scute_os_last_error()
  %namep = getelementptr i64, ptr %ptr, i64 4
  %name = load i64, ptr %namep
  call void @scute_file_raise_os(i64 %err, i64 %name)
  ret i64 3
done:
  %isbin = icmp ne i64 %binary, 0
  br i1 %isbin, label %asbytes, label %astext
asbytes:
  %bres = call i64 @scute_file_ba_to_bytes(i64 %ba)
  ret i64 %bres
astext:
  %encp = getelementptr i64, ptr %ptr, i64 6
  %enc = load i64, ptr %encp
  %errsp = getelementptr i64, ptr %ptr, i64 7
  %errs = load i64, ptr %errsp
  %sres = call i64 @scute_bytes_decode(i64 %ba, i64 %enc, i64 %errs, i64 2)
  ret i64 %sres
}

define internal i64 @scute_file_value_is_empty(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %isstr = icmp eq i64 %tag, 4
  br i1 %isstr, label %str, label %checkbuf
str:
  %sp = and i64 %value, -8
  %sptr = inttoptr i64 %sp to ptr
  %slen = call i64 @scute_cstr_bytes(ptr %sptr)
  %szero = icmp eq i64 %slen, 0
  %sraw = zext i1 %szero to i64
  ret i64 %sraw
checkbuf:
  %k = call i64 @scute_b_kind(i64 %value)
  %isbuf = icmp ne i64 %k, 0
  br i1 %isbuf, label %buf, label %other
buf:
  %blen = call i64 @scute_b_len(i64 %value)
  %bzero = icmp eq i64 %blen, 0
  %braw = zext i1 %bzero to i64
  ret i64 %braw
other:
  ret i64 0
}

define internal i64 @scute_file_write_raw(i64 %file, ptr %data, i64 %len) {
entry:
  %addr = and i64 %file, -8
  %ptr = inttoptr i64 %addr to ptr
  %handlep = getelementptr i64, ptr %ptr, i64 1
  %flagsp = getelementptr i64, ptr %ptr, i64 2
  %flags = load i64, ptr %flagsp
  %appendbit = and i64 %flags, 4
  %isappend = icmp ne i64 %appendbit, 0
  br i1 %isappend, label %seekend, label %start
seekend:
  %handle0 = load i64, ptr %handlep
  %sr = call i64 @scute_os_seek(i64 %handle0, i64 0, i64 2)
  %sfail = icmp slt i64 %sr, 0
  br i1 %sfail, label %writeerr, label %start
start:
  %writtenp = alloca i64
  store i64 0, ptr %writtenp
  br label %loop
loop:
  %written = load i64, ptr %writtenp
  %done = icmp sge i64 %written, %len
  br i1 %done, label %success, label %body
body:
  %handle = load i64, ptr %handlep
  %remaining = sub i64 %len, %written
  %datap = getelementptr i8, ptr %data, i64 %written
  %n = call i64 @scute_os_write(i64 %handle, ptr %datap, i64 %remaining)
  %failed = icmp sle i64 %n, 0
  br i1 %failed, label %writeerr, label %advance
advance:
  %neww = add i64 %written, %n
  store i64 %neww, ptr %writtenp
  br label %loop
writeerr:
  %err = call i64 @scute_os_last_error()
  %namep = getelementptr i64, ptr %ptr, i64 4
  %name = load i64, ptr %namep
  call void @scute_file_raise_os(i64 %err, i64 %name)
  ret i64 -1
success:
  ret i64 %len
}
`, e.fileRepl()...)
}

func (e *emitter) emitFileMethods() {
	repl := append(e.fileRepl(),
		"@@STR_METHOD@@", e.str("__str__unused"),
		"@@WRITE_KEY@@", e.str("write"),
		"@@FLUSH_KEY@@", e.str("flush"),
		"@@NAME_KEY@@", e.str("name"),
		"@@MODE_KEY@@", e.str("mode"),
		"@@CLOSED_KEY@@", e.str("closed"),
		"@@ENCODING_KEY@@", e.str("encoding"),
		"@@ATTR_MISSING@@", e.str("AttributeError: 'file' object has no attribute"),
		"@@FILE_OPEN@@", e.str("<file name="),
		"@@FILE_MID@@", e.str(" mode="),
		"@@FILE_CLOSE@@", e.str(">"),
	)
	e.bytesIR(`define internal i64 @scute_m_file_read(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %openok = call i64 @scute_file_check_open(i64 %recv)
  %closed = icmp eq i64 %openok, 0
  br i1 %closed, label %fail, label %readable
readable:
  %rok = call i64 @scute_file_check_mode(i64 %recv, i64 1, ptr @@ERR_NOT_READABLE@@)
  %badread = icmp eq i64 %rok, 0
  br i1 %badread, label %fail, label %args
args:
  %hasarg = icmp sgt i64 %argc, 0
  br i1 %hasarg, label %checkarg, label %nneg
checkarg:
  %isnone = icmp eq i64 %a0, 3
  br i1 %isnone, label %nneg, label %conv
conv:
  %tag = and i64 %a0, 7
  %isint = icmp eq i64 %tag, 1
  %isbool = icmp eq i64 %tag, 2
  %isnum = or i1 %isint, %isbool
  br i1 %isnum, label %gotn, label %badarg
gotn:
  %raw = ashr i64 %a0, 3
  %negative = icmp slt i64 %raw, 0
  br i1 %negative, label %nneg, label %nval
nneg:
  br label %nval
nval:
  %limit = phi i64 [ -1, %nneg ], [ %raw, %gotn ]
  %addr = and i64 %recv, -8
  %ptr = inttoptr i64 %addr to ptr
  %flagsp = getelementptr i64, ptr %ptr, i64 2
  %flags = load i64, ptr %flagsp
  %binbit = and i64 %flags, 64
  %binary = icmp ne i64 %binbit, 0
  br i1 %binary, label %binpath, label %textpath
binpath:
  %bres = call i64 @scute_file_read_bytes_value(i64 %recv, i64 %limit)
  ret i64 %bres
textpath:
  %allmode = icmp slt i64 %limit, 0
  br i1 %allmode, label %textall, label %textn
textall:
  %rawbytes = call i64 @scute_file_read_bytes_value(i64 %recv, i64 -1)
  %failed = icmp eq i64 %rawbytes, 3
  br i1 %failed, label %fail, label %decodeall
decodeall:
  %encp = getelementptr i64, ptr %ptr, i64 6
  %enc = load i64, ptr %encp
  %errp = getelementptr i64, ptr %ptr, i64 7
  %errs = load i64, ptr %errp
  %sres = call i64 @scute_bytes_decode(i64 %rawbytes, i64 %enc, i64 %errs, i64 2)
  ret i64 %sres
textn:
  %zero = icmp eq i64 %limit, 0
  br i1 %zero, label %textzero, label %charloop_setup
textzero:
  %rawzero = call i64 @scute_file_read_bytes_value(i64 %recv, i64 0)
  %encp0 = getelementptr i64, ptr %ptr, i64 6
  %enc0 = load i64, ptr %encp0
  %errp0 = getelementptr i64, ptr %ptr, i64 7
  %errs0 = load i64, ptr %errp0
  %sres0 = call i64 @scute_bytes_decode(i64 %rawzero, i64 %enc0, i64 %errs0, i64 2)
  ret i64 %sres0
charloop_setup:
  %handlep = getelementptr i64, ptr %ptr, i64 1
  %handle = load i64, ptr %handlep
  %enccodep = getelementptr i64, ptr %ptr, i64 9
  %enccode = load i64, ptr %enccodep
  %isutf8 = icmp eq i64 %enccode, 1
  %ba = call i64 @scute_bytearray_new(ptr null, i64 0)
  %charcountp = alloca i64
  store i64 0, ptr %charcountp
  %onebuf = alloca i8
  br label %charloop
charloop:
  %count = load i64, ptr %charcountp
  %cdone = icmp sge i64 %count, %limit
  br i1 %cdone, label %charfinish, label %charread
charread:
  %n0 = call i64 @scute_os_read(i64 %handle, ptr %onebuf, i64 1)
  %f0 = icmp slt i64 %n0, 0
  br i1 %f0, label %charerr, label %got0
got0:
  %eof0 = icmp eq i64 %n0, 0
  br i1 %eof0, label %charfinish, label %app0
app0:
  call void @scute_bytearray_append_raw(i64 %ba, ptr %onebuf, i64 1)
  %b0 = load i8, ptr %onebuf
  %r0 = zext i8 %b0 to i64
  %lt8 = icmp ult i64 %r0, 128
  br i1 %lt8, label %widthone, label %checkutf
checkutf:
  br i1 %isutf8, label %utfcase, label %widthone
utfcase:
  %ge2lo = icmp uge i64 %r0, 192
  %le2hi = icmp ule i64 %r0, 223
  %is2 = and i1 %ge2lo, %le2hi
  br i1 %is2, label %widthtwo, label %utf3
utf3:
  %ge3lo = icmp uge i64 %r0, 224
  %le3hi = icmp ule i64 %r0, 239
  %is3 = and i1 %ge3lo, %le3hi
  br i1 %is3, label %widththree, label %utf4
utf4:
  %ge4lo = icmp uge i64 %r0, 240
  %le4hi = icmp ule i64 %r0, 247
  %is4 = and i1 %ge4lo, %le4hi
  br i1 %is4, label %widthfour, label %widthone
widthone:
  br label %extradone
widthtwo:
  br label %extradone
widththree:
  br label %extradone
widthfour:
  br label %extradone
extradone:
  %width = phi i64 [ 1, %widthone ], [ 2, %widthtwo ], [ 3, %widththree ], [ 4, %widthfour ]
  %extra = sub i64 %width, 1
  %extrap = alloca i64
  store i64 0, ptr %extrap
  br label %extraloop
extraloop:
  %ei = load i64, ptr %extrap
  %edone = icmp sge i64 %ei, %extra
  br i1 %edone, label %charadvance, label %extraread
extraread:
  %en = call i64 @scute_os_read(i64 %handle, ptr %onebuf, i64 1)
  %ef = icmp slt i64 %en, 0
  br i1 %ef, label %charerr, label %egot
egot:
  %eeof = icmp eq i64 %en, 0
  br i1 %eeof, label %charadvance, label %eappend
eappend:
  call void @scute_bytearray_append_raw(i64 %ba, ptr %onebuf, i64 1)
  %enext = add i64 %ei, 1
  store i64 %enext, ptr %extrap
  br label %extraloop
charadvance:
  %nextcount = add i64 %count, 1
  store i64 %nextcount, ptr %charcountp
  br label %charloop
charerr:
  %err = call i64 @scute_os_last_error()
  %namep = getelementptr i64, ptr %ptr, i64 4
  %name = load i64, ptr %namep
  call void @scute_file_raise_os(i64 %err, i64 %name)
  ret i64 3
charfinish:
  %encp2 = getelementptr i64, ptr %ptr, i64 6
  %enc2 = load i64, ptr %encp2
  %errp2 = getelementptr i64, ptr %ptr, i64 7
  %errs2 = load i64, ptr %errp2
  %sres2 = call i64 @scute_bytes_decode(i64 %ba, i64 %enc2, i64 %errs2, i64 2)
  ret i64 %sres2
badarg:
  call void @scute_raise(ptr @@ERR_INT_ARG@@)
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_file_binary_flag(i64 %file) {
entry:
  %addr = and i64 %file, -8
  %ptr = inttoptr i64 %addr to ptr
  %flagsp = getelementptr i64, ptr %ptr, i64 2
  %flags = load i64, ptr %flagsp
  %bit = and i64 %flags, 64
  %nz = icmp ne i64 %bit, 0
  %raw = zext i1 %nz to i64
  ret i64 %raw
}

define internal i64 @scute_m_file_readline(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %openok = call i64 @scute_file_check_open(i64 %recv)
  %closed = icmp eq i64 %openok, 0
  br i1 %closed, label %fail, label %readable
readable:
  %rok = call i64 @scute_file_check_mode(i64 %recv, i64 1, ptr @@ERR_NOT_READABLE@@)
  %badread = icmp eq i64 %rok, 0
  br i1 %badread, label %fail, label %go
go:
  %bin = call i64 @scute_file_binary_flag(i64 %recv)
  %line = call i64 @scute_file_readline_raw(i64 %recv, i64 %bin)
  ret i64 %line
fail:
  ret i64 3
}

define internal i64 @scute_m_file_readlines(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %openok = call i64 @scute_file_check_open(i64 %recv)
  %closed = icmp eq i64 %openok, 0
  br i1 %closed, label %fail, label %readable
readable:
  %rok = call i64 @scute_file_check_mode(i64 %recv, i64 1, ptr @@ERR_NOT_READABLE@@)
  %badread = icmp eq i64 %rok, 0
  br i1 %badread, label %fail, label %setup
setup:
  %bin = call i64 @scute_file_binary_flag(i64 %recv)
  %list = call i64 @scute_list_new(i64 0)
  br label %loop
loop:
  %line = call i64 @scute_file_readline_raw(i64 %recv, i64 %bin)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %fail, label %checkempty
checkempty:
  %empty = call i64 @scute_file_value_is_empty(i64 %line)
  %isempty = icmp ne i64 %empty, 0
  br i1 %isempty, label %done, label %append
append:
  %next = call i64 @scute_list_append_value(i64 %list, i64 %line)
  br label %loop
done:
  ret i64 %list
fail:
  ret i64 3
}

define internal i64 @scute_m_file_write(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %openok = call i64 @scute_file_check_open(i64 %recv)
  %closed = icmp eq i64 %openok, 0
  br i1 %closed, label %fail, label %writable
writable:
  %wok = call i64 @scute_file_check_mode(i64 %recv, i64 2, ptr @@ERR_NOT_WRITABLE@@)
  %badwrite = icmp eq i64 %wok, 0
  br i1 %badwrite, label %fail, label %mode
mode:
  %addr = and i64 %recv, -8
  %ptr = inttoptr i64 %addr to ptr
  %bin = call i64 @scute_file_binary_flag(i64 %recv)
  %isbin = icmp ne i64 %bin, 0
  br i1 %isbin, label %binpath, label %textpath
binpath:
  %bk = call i64 @scute_b_kind(i64 %a0)
  %isbuf = icmp ne i64 %bk, 0
  br i1 %isbuf, label %binok, label %binbad
binbad:
  call void @scute_raise(ptr @@ERR_BYTES_WRITE@@)
  ret i64 3
binok:
  %data = call ptr @scute_b_data(i64 %a0)
  %len = call i64 @scute_b_len(i64 %a0)
  %wr = call i64 @scute_file_write_raw(i64 %recv, ptr %data, i64 %len)
  %wfail = icmp slt i64 %wr, 0
  br i1 %wfail, label %fail, label %bintag
bintag:
  %tagged = call i64 @scute_time_tag_ns(i64 %len)
  ret i64 %tagged
textpath:
  %atag = and i64 %a0, 7
  %isstr = icmp eq i64 %atag, 4
  br i1 %isstr, label %textok, label %textbad
textbad:
  call void @scute_raise(ptr @@ERR_STR_WRITE@@)
  ret i64 3
textok:
  %encp = getelementptr i64, ptr %ptr, i64 6
  %enc = load i64, ptr %encp
  %errp = getelementptr i64, ptr %ptr, i64 7
  %errs = load i64, ptr %errp
  %encoded = call i64 @scute_string_encode(i64 %a0, i64 %enc, i64 %errs, i64 2)
  %epending = load i64, ptr @.scute_pending_exception
  %eraised = icmp ne i64 %epending, 0
  br i1 %eraised, label %fail, label %writeencoded
writeencoded:
  %edata = call ptr @scute_b_data(i64 %encoded)
  %elen = call i64 @scute_b_len(i64 %encoded)
  %twr = call i64 @scute_file_write_raw(i64 %recv, ptr %edata, i64 %elen)
  %twfail = icmp slt i64 %twr, 0
  br i1 %twfail, label %fail, label %countchars
countchars:
  %saddr = and i64 %a0, -8
  %sptr = inttoptr i64 %saddr to ptr
  %slen = call i64 @scute_cstr_bytes(ptr %sptr)
  br label %charloop
charloop:
  %ci = phi i64 [ 0, %countchars ], [ %cinext, %charnext ]
  %cc = phi i64 [ 0, %countchars ], [ %ccnext, %charnext ]
  %cdone = icmp sge i64 %ci, %slen
  br i1 %cdone, label %taggedcount, label %charbody
charbody:
  %cp = getelementptr i8, ptr %sptr, i64 %ci
  %ch = load i8, ptr %cp
  %rawch = zext i8 %ch to i64
  %masked = and i64 %rawch, 192
  %iscont = icmp eq i64 %masked, 128
  %inc = select i1 %iscont, i64 0, i64 1
  %ccnext = add i64 %cc, %inc
  %cinext = add i64 %ci, 1
  br label %charnext
charnext:
  br label %charloop
taggedcount:
  %ctag = call i64 @scute_time_tag_ns(i64 %cc)
  ret i64 %ctag
fail:
  ret i64 3
}

define internal i64 @scute_m_file_writelines(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %openok = call i64 @scute_file_check_open(i64 %recv)
  %closed = icmp eq i64 %openok, 0
  br i1 %closed, label %fail, label %writable
writable:
  %wok = call i64 @scute_file_check_mode(i64 %recv, i64 2, ptr @@ERR_NOT_WRITABLE@@)
  %badwrite = icmp eq i64 %wok, 0
  br i1 %badwrite, label %fail, label %setup
setup:
  %iter = call i64 @scute_get_iter(i64 %a0)
  %ip = load i64, ptr @.scute_pending_exception
  %iraised = icmp ne i64 %ip, 0
  br i1 %iraised, label %fail, label %loop
loop:
  %pair = call { i64, i64 } @scute_iter_next(i64 %iter)
  %value = extractvalue { i64, i64 } %pair, 0
  %done = extractvalue { i64, i64 } %pair, 1
  %finished = icmp ne i64 %done, 0
  br i1 %finished, label %success, label %body
body:
  %np = load i64, ptr @.scute_pending_exception
  %nraised = icmp ne i64 %np, 0
  br i1 %nraised, label %fail, label %writeitem
writeitem:
  %wr = call i64 @scute_m_file_write(i64 %recv, i64 %value, i64 3, i64 1)
  %wp = load i64, ptr @.scute_pending_exception
  %wraised = icmp ne i64 %wp, 0
  br i1 %wraised, label %fail, label %loop
success:
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_m_file_flush(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %openok = call i64 @scute_file_check_open(i64 %recv)
  %closed = icmp eq i64 %openok, 0
  br i1 %closed, label %fail, label %ok
ok:
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_m_file_close(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %addr = and i64 %recv, -8
  %ptr = inttoptr i64 %addr to ptr
  %closedp = getelementptr i64, ptr %ptr, i64 3
  %closed = load i64, ptr %closedp
  %already = icmp ne i64 %closed, 0
  br i1 %already, label %done, label %doclose
doclose:
  store i64 1, ptr %closedp
  %stdp = getelementptr i64, ptr %ptr, i64 8
  %std = load i64, ptr %stdp
  %isstd = icmp ne i64 %std, 0
  br i1 %isstd, label %done, label %closehandle
closehandle:
  %handlep = getelementptr i64, ptr %ptr, i64 1
  %handle = load i64, ptr %handlep
  %r = call i64 @scute_os_close(i64 %handle)
  %failed = icmp slt i64 %r, 0
  br i1 %failed, label %fail, label %done
fail:
  %err = call i64 @scute_os_last_error()
  %namep = getelementptr i64, ptr %ptr, i64 4
  %name = load i64, ptr %namep
  call void @scute_file_raise_os(i64 %err, i64 %name)
  ret i64 3
done:
  ret i64 3
}

define internal i64 @scute_m_file_tell(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %openok = call i64 @scute_file_check_open(i64 %recv)
  %closed = icmp eq i64 %openok, 0
  br i1 %closed, label %fail, label %go
go:
  %addr = and i64 %recv, -8
  %ptr = inttoptr i64 %addr to ptr
  %handlep = getelementptr i64, ptr %ptr, i64 1
  %handle = load i64, ptr %handlep
  %pos = call i64 @scute_os_seek(i64 %handle, i64 0, i64 1)
  %failed = icmp slt i64 %pos, 0
  br i1 %failed, label %seekerr, label %ok
seekerr:
  %err = call i64 @scute_os_last_error()
  %namep = getelementptr i64, ptr %ptr, i64 4
  %name = load i64, ptr %namep
  call void @scute_file_raise_os(i64 %err, i64 %name)
  ret i64 3
ok:
  %tagged = call i64 @scute_time_tag_ns(i64 %pos)
  ret i64 %tagged
fail:
  ret i64 3
}

define internal i64 @scute_m_file_seek(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %openok = call i64 @scute_file_check_open(i64 %recv)
  %closed = icmp eq i64 %openok, 0
  br i1 %closed, label %fail, label %checkoff
checkoff:
  %otag = and i64 %a0, 7
  %oisint = icmp eq i64 %otag, 1
  %oisbool = icmp eq i64 %otag, 2
  %oisnum = or i1 %oisint, %oisbool
  br i1 %oisnum, label %gotoff, label %badoff
gotoff:
  %offset = ashr i64 %a0, 3
  %haswhence = icmp sgt i64 %argc, 1
  br i1 %haswhence, label %checkwhence, label %whencezero
whencezero:
  br label %whencedone
checkwhence:
  %wnone = icmp eq i64 %a1, 3
  br i1 %wnone, label %whencezero, label %convwhence
convwhence:
  %wtag = and i64 %a1, 7
  %wisint = icmp eq i64 %wtag, 1
  %wisbool = icmp eq i64 %wtag, 2
  %wisnum = or i1 %wisint, %wisbool
  br i1 %wisnum, label %gotwhence, label %badwhence
gotwhence:
  br label %whencedone
whencedone:
  %whence = phi i64 [ 0, %whencezero ], [ %a1, %gotwhence ]
  %wraw = ashr i64 %whence, 3
  %wlow = icmp slt i64 %wraw, 0
  %whigh = icmp sgt i64 %wraw, 2
  %wbad = or i1 %wlow, %whigh
  br i1 %wbad, label %badwhence, label %doseek
doseek:
  %addr = and i64 %recv, -8
  %ptr = inttoptr i64 %addr to ptr
  %handlep = getelementptr i64, ptr %ptr, i64 1
  %handle = load i64, ptr %handlep
  %pos = call i64 @scute_os_seek(i64 %handle, i64 %offset, i64 %wraw)
  %failed = icmp slt i64 %pos, 0
  br i1 %failed, label %seekerr, label %ok
seekerr:
  %err = call i64 @scute_os_last_error()
  %namep = getelementptr i64, ptr %ptr, i64 4
  %name = load i64, ptr %namep
  call void @scute_file_raise_os(i64 %err, i64 %name)
  ret i64 3
ok:
  %tagged = call i64 @scute_time_tag_ns(i64 %pos)
  ret i64 %tagged
badoff:
  call void @scute_raise(ptr @@ERR_INT_ARG@@)
  ret i64 3
badwhence:
  call void @scute_raise(ptr @@ERR_WHENCE@@)
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_m_file___enter__(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %ok = call i64 @scute_file_check_open(i64 %recv)
  %closed = icmp eq i64 %ok, 0
  br i1 %closed, label %fail, label %good
good:
  ret i64 %recv
fail:
  ret i64 3
}

define internal i64 @scute_m_file___exit__(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %closed = call i64 @scute_m_file_close(i64 %recv, i64 3, i64 3, i64 0)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %fail, label %ok
ok:
  ret i64 2
fail:
  ret i64 4
}

define internal i64 @scute_file_repr_into(i64 %value, ptr %buf, i64 %pos) {
entry:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %namep = getelementptr i64, ptr %ptr, i64 4
  %name = load i64, ptr %namep
  %modep = getelementptr i64, ptr %ptr, i64 5
  %mode = load i64, ptr %modep
  %p1 = call i64 @scute_repr_cstr(ptr @@FILE_OPEN@@, ptr %buf, i64 %pos)
  %p2 = call i64 @scute_repr_into(i64 %name, i64 1, ptr %buf, i64 %p1, i64 0)
  %p3 = call i64 @scute_repr_cstr(ptr @@FILE_MID@@, ptr %buf, i64 %p2)
  %p4 = call i64 @scute_repr_into(i64 %mode, i64 1, ptr %buf, i64 %p3, i64 0)
  %p5 = call i64 @scute_repr_cstr(ptr @@FILE_CLOSE@@, ptr %buf, i64 %p4)
  ret i64 %p5
}

define internal i64 @scute_m_file_truncate(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %openok = call i64 @scute_file_check_open(i64 %recv)
  %closed = icmp eq i64 %openok, 0
  br i1 %closed, label %fail, label %writable
writable:
  %wok = call i64 @scute_file_check_mode(i64 %recv, i64 2, ptr @@ERR_NOT_WRITABLE@@)
  %badwrite = icmp eq i64 %wok, 0
  br i1 %badwrite, label %fail, label %args
args:
  %addr = and i64 %recv, -8
  %ptr = inttoptr i64 %addr to ptr
  %handlep = getelementptr i64, ptr %ptr, i64 1
  %handle = load i64, ptr %handlep
  %hasarg = icmp sgt i64 %argc, 0
  br i1 %hasarg, label %checkarg, label %curpos
checkarg:
  %isnone = icmp eq i64 %a0, 3
  br i1 %isnone, label %curpos, label %conv
conv:
  %tag = and i64 %a0, 7
  %isint = icmp eq i64 %tag, 1
  %isbool = icmp eq i64 %tag, 2
  %isnum = or i1 %isint, %isbool
  br i1 %isnum, label %gotsize, label %badarg
curpos:
  %pos = call i64 @scute_os_seek(i64 %handle, i64 0, i64 1)
  %posfail = icmp slt i64 %pos, 0
  br i1 %posfail, label %seekerr, label %checksize
gotsize:
  %rawsize = ashr i64 %a0, 3
  br label %checksize
checksize:
  %size = phi i64 [ %pos, %curpos ], [ %rawsize, %gotsize ]
  %neg = icmp slt i64 %size, 0
  br i1 %neg, label %negsize, label %dotrunc
dotrunc:
  %r = call i64 @scute_os_truncate(i64 %handle, i64 %size)
  %failed = icmp slt i64 %r, 0
  br i1 %failed, label %seekerr, label %ok
ok:
  %tagged = call i64 @scute_time_tag_ns(i64 %size)
  ret i64 %tagged
seekerr:
  %err = call i64 @scute_os_last_error()
  %namep = getelementptr i64, ptr %ptr, i64 4
  %name = load i64, ptr %namep
  call void @scute_file_raise_os(i64 %err, i64 %name)
  ret i64 3
negsize:
  call void @scute_raise(ptr @@ERR_NEG_SIZE@@)
  ret i64 3
badarg:
  call void @scute_raise(ptr @@ERR_INT_ARG@@)
  ret i64 3
fail:
  ret i64 3
}
`, repl...)
}

func (e *emitter) emitFileIterationAndPrint() {
	var attr strings.Builder
	attr.WriteString(`define internal i64 @scute_file_attr_get(i64 %file, i64 %key) {
entry:
`)
	for _, spec := range []struct {
		label string
		field int
		key   string
	}{
		{"nameval", 4, "name"},
		{"modeval", 5, "mode"},
		{"encodingval", 6, "encoding"},
	} {
		fmt.Fprintf(&attr, "  %%kp_%s = ptrtoint ptr %s to i64\n", spec.label, e.str(spec.key))
		fmt.Fprintf(&attr, "  %%k_%s = or i64 %%kp_%s, 4\n", spec.label, spec.label)
		fmt.Fprintf(&attr, "  %%eq_%s = icmp eq i64 %%key, %%k_%s\n", spec.label, spec.label)
		fmt.Fprintf(&attr, "  br i1 %%eq_%s, label %%ret_%s, label %%chk_%s_next\n", spec.label, spec.label, spec.label)
		fmt.Fprintf(&attr, "ret_%s:\n", spec.label)
		fmt.Fprintf(&attr, "  %%addr_%s = and i64 %%file, -8\n", spec.label)
		fmt.Fprintf(&attr, "  %%ptr_%s = inttoptr i64 %%addr_%s to ptr\n", spec.label, spec.label)
		fmt.Fprintf(&attr, "  %%fp_%s = getelementptr i64, ptr %%ptr_%s, i64 %d\n", spec.label, spec.label, spec.field)
		fmt.Fprintf(&attr, "  %%val_%s = load i64, ptr %%fp_%s\n", spec.label, spec.label)
		fmt.Fprintf(&attr, "  ret i64 %%val_%s\n", spec.label)
		fmt.Fprintf(&attr, "chk_%s_next:\n", spec.label)
	}
	fmt.Fprintf(&attr, "  %%kp_closed = ptrtoint ptr %s to i64\n", e.str("closed"))
	attr.WriteString(`  %k_closed = or i64 %kp_closed, 4
  %eq_closed = icmp eq i64 %key, %k_closed
  br i1 %eq_closed, label %ret_closed, label %missing
ret_closed:
  %addr_closed = and i64 %file, -8
  %ptr_closed = inttoptr i64 %addr_closed to ptr
  %fp_closed = getelementptr i64, ptr %ptr_closed, i64 3
  %val_closed = load i64, ptr %fp_closed
  %nz = icmp ne i64 %val_closed, 0
  %nz64 = zext i1 %nz to i64
  %shifted = shl i64 %nz64, 3
  %boolval = or i64 %shifted, 2
  ret i64 %boolval
missing:
  call void @scute_raise(ptr @@ATTR_MISSING@@)
  ret i64 3
}
`)
	repl := append(e.fileRepl(), "@@ATTR_MISSING@@", e.str("AttributeError: 'file' object has no attribute"))
	e.bytesIR(attr.String(), repl...)

	e.bytesIR(`
define internal { i64, i64 } @scute_file_iter_next(i64 %file) {
entry:
  %openok = call i64 @scute_file_check_open(i64 %file)
  %closed = icmp eq i64 %openok, 0
  br i1 %closed, label %fail, label %readable
readable:
  %rok = call i64 @scute_file_check_mode(i64 %file, i64 1, ptr @@ERR_NOT_READABLE@@)
  %badread = icmp eq i64 %rok, 0
  br i1 %badread, label %fail, label %go
go:
  %bin = call i64 @scute_file_binary_flag(i64 %file)
  %line = call i64 @scute_file_readline_raw(i64 %file, i64 %bin)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %fail, label %checkempty
checkempty:
  %empty = call i64 @scute_file_value_is_empty(i64 %line)
  %p0 = insertvalue { i64, i64 } undef, i64 %line, 0
  %p1 = insertvalue { i64, i64 } %p0, i64 %empty, 1
  ret { i64, i64 } %p1
fail:
  %z0 = insertvalue { i64, i64 } undef, i64 3, 0
  %z1 = insertvalue { i64, i64 } %z0, i64 1, 1
  ret { i64, i64 } %z1
}

define internal i64 @scute_sys_stream(i64 %which) {
entry:
  %is0 = icmp eq i64 %which, 0
  %is1 = icmp eq i64 %which, 1
  %gptr0 = select i1 %is0, ptr @.scute_stdin_obj, ptr @.scute_stderr_obj
  %gptr = select i1 %is1, ptr @.scute_stdout_obj, ptr %gptr0
  %cached = load i64, ptr %gptr
  %missing = icmp eq i64 %cached, 3
  br i1 %missing, label %build, label %done
build:
  %handle = call i64 @scute_os_std_handle(i64 %which)
  %isstdin = icmp eq i64 %which, 0
  %flags = select i1 %isstdin, i64 1, i64 2
  %mode_rp = ptrtoint ptr @@MODE_R@@ to i64
  %mode_r = or i64 %mode_rp, 4
  %mode_wp = ptrtoint ptr @@MODE_W@@ to i64
  %mode_w = or i64 %mode_wp, 4
  %mode = select i1 %isstdin, i64 %mode_r, i64 %mode_w
  %name_rp = ptrtoint ptr @@NAME_R@@ to i64
  %name_r = or i64 %name_rp, 4
  %name_wp = ptrtoint ptr @@NAME_W@@ to i64
  %name_w = or i64 %name_wp, 4
  %name_ep = ptrtoint ptr @@NAME_E@@ to i64
  %name_e = or i64 %name_ep, 4
  %iserr = icmp eq i64 %which, 2
  %name_we = select i1 %iserr, i64 %name_e, i64 %name_w
  %name = select i1 %isstdin, i64 %name_r, i64 %name_we
  %encp = ptrtoint ptr @@UTF8_NAME@@ to i64
  %enc = or i64 %encp, 4
  %errsp = ptrtoint ptr @@STRICT_NAME@@ to i64
  %errs = or i64 %errsp, 4
  %obj = call i64 @scute_file_new(i64 %handle, i64 %flags, i64 %name, i64 %mode, i64 %enc, i64 %errs, i64 1, i64 1, i64 0)
  store i64 %obj, ptr %gptr
  br label %done
done:
  %res = phi i64 [ %cached, %entry ], [ %obj, %build ]
  ret i64 %res
}

define internal i64 @scute_print_target(i64 %file, i64 %str) {
entry:
  %existing = load i64, ptr @.scute_pending_exception
  %already = icmp ne i64 %existing, 0
  br i1 %already, label %skip, label %body
skip:
  ret i64 3
body:
  %isnone = icmp eq i64 %file, 3
  br i1 %isnone, label %tostdout, label %checkobj
tostdout:
  %saddr = and i64 %str, -8
  %sptr = inttoptr i64 %saddr to ptr
  call void @scute_rt_write_raw(ptr %sptr)
  ret i64 3
checkobj:
  %tag = and i64 %file, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %kindcheck, label %bad
kindcheck:
  %faddr = and i64 %file, -8
  %fptr = inttoptr i64 %faddr to ptr
  %kind = load i64, ptr %fptr
  %isfile = icmp eq i64 %kind, @@KIND_FILE@@
  br i1 %isfile, label %isafile, label %userwrite
isafile:
  %wres = call i64 @scute_m_file_write(i64 %file, i64 %str, i64 3, i64 1)
  ret i64 3
userwrite:
  %wkeyptr = ptrtoint ptr @@WRITE_KEY@@ to i64
  %wkey = or i64 %wkeyptr, 4
  %method = call i64 @scute_attr_get(i64 %file, i64 %wkey)
  %pend = load i64, ptr @.scute_pending_exception
  %fail = icmp ne i64 %pend, 0
  br i1 %fail, label %done, label %callw
callw:
  %args = alloca i64, i64 1
  store i64 %str, ptr %args
  %r = call i64 @scute_call_value(i64 %method, i32 1, ptr %args, i64 0)
  br label %done
bad:
  call void @scute_raise(ptr @@ERR_PRINTFILE@@)
  br label %done
done:
  ret i64 3
}

define internal i64 @scute_print_check_str(i64 %value, ptr %msg) {
entry:
  %tag = and i64 %value, 7
  %isstr = icmp eq i64 %tag, 4
  br i1 %isstr, label %ok, label %bad
ok:
  ret i64 %value
bad:
  call void @scute_raise(ptr %msg)
  %empty = call i64 @scute_str_copy(ptr null, i64 0)
  ret i64 %empty
}

define internal i64 @scute_print_flush(i64 %file) {
entry:
  %isnone = icmp eq i64 %file, 3
  br i1 %isnone, label %done, label %checkobj
checkobj:
  %tag = and i64 %file, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %kindcheck, label %done
kindcheck:
  %faddr = and i64 %file, -8
  %fptr = inttoptr i64 %faddr to ptr
  %kind = load i64, ptr %fptr
  %isfile = icmp eq i64 %kind, @@KIND_FILE@@
  br i1 %isfile, label %flushfile, label %userflush
flushfile:
  %r = call i64 @scute_m_file_flush(i64 %file, i64 3, i64 3, i64 0)
  ret i64 3
userflush:
  %flkeyp = ptrtoint ptr @@FLUSH_KEY@@ to i64
  %flkey = or i64 %flkeyp, 4
  %flmethod = call i64 @scute_attr_get(i64 %file, i64 %flkey)
  %flpend = load i64, ptr @.scute_pending_exception
  %flfail = icmp ne i64 %flpend, 0
  br i1 %flfail, label %done, label %callflush
callflush:
  %flres = call i64 @scute_call_value(i64 %flmethod, i32 0, ptr null, i64 0)
  ret i64 3
done:
  ret i64 3
}
`, append(e.fileRepl(),
		"@@MODE_R@@", e.str("r"),
		"@@MODE_W@@", e.str("w"),
		"@@NAME_R@@", e.str("<stdin>"),
		"@@NAME_W@@", e.str("<stdout>"),
		"@@NAME_E@@", e.str("<stderr>"),
		"@@WRITE_KEY@@", e.str("write"),
		"@@FLUSH_KEY@@", e.str("flush"),
	)...)
}
