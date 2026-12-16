package native

import (
	"fmt"
	"strings"
)

// Native os module support: binders, OS value helpers, the environment
// dictionary and the os.stat_result record object.

func (e *emitter) emitOSSupport() {
	type spec struct {
		name   string
		params []binderParam
		call   string
	}
	specs := []spec{
		{"getcwd", nil, "call i64 @scute_os_getcwd_value()"},
		{"chdir", []binderParam{{name: "path", required: true}}, "call i64 @scute_os_chdir_value(i64 %s)"},
		{"listdir", []binderParam{{name: "path", required: false, defStr: "."}}, "call i64 @scute_os_listdir_value(i64 %s)"},
		{"mkdir", []binderParam{{name: "path", required: true}, {name: "mode", required: false, def: fmt.Sprintf("%d", (493<<3)|tagInt)}}, "call i64 @scute_os_mkdir_value(i64 %s, i64 %s)"},
		{"rmdir", []binderParam{{name: "path", required: true}}, "call i64 @scute_os_rmdir_value(i64 %s)"},
		{"remove", []binderParam{{name: "path", required: true}}, "call i64 @scute_os_remove_value(i64 %s)"},
		{"unlink", []binderParam{{name: "path", required: true}}, "call i64 @scute_os_remove_value(i64 %s)"},
		{"rename", []binderParam{{name: "src", required: true}, {name: "dst", required: true}}, "call i64 @scute_os_rename_value(i64 %s, i64 %s, i64 0)"},
		{"replace", []binderParam{{name: "src", required: true}, {name: "dst", required: true}}, "call i64 @scute_os_rename_value(i64 %s, i64 %s, i64 1)"},
		{"stat", []binderParam{{name: "path", required: true}}, "call i64 @scute_os_stat_value(i64 %s)"},
		{"getenv", []binderParam{{name: "key", required: true}, {name: "default", required: false, def: "3"}}, "call i64 @scute_os_getenv_value(i64 %s, i64 %s)"},
		{"putenv", []binderParam{{name: "key", required: true}, {name: "value", required: true}}, "call i64 @scute_os_putenv_value(i64 %s, i64 %s)"},
		{"unsetenv", []binderParam{{name: "key", required: true}}, "call i64 @scute_os_unsetenv_value(i64 %s)"},
	}
	for _, sp := range specs {
		callFormat := sp.call
		e.emitStdlibBinder("os", sp.name, sp.params, func(args []string) string {
			return fmt.Sprintf(callFormat, stringArgs(args)...)
		})
	}
	e.emitOSValueHelpers()
	e.emitStatSupport()
	e.emitArgvSupport()
}

func (e *emitter) emitArgvSupport() {
	if e.target.GOOS == "windows" {
		e.rawText(`declare ptr @scute_rt_command_line()
declare ptr @GetEnvironmentStringsA()
declare i32 @FreeEnvironmentStringsA(ptr)

define internal i64 @scute_build_argv() {
entry:
  %cmd = call ptr @scute_rt_command_line()
  %listp = alloca i64
  %list0 = call i64 @scute_list_new(i64 0)
  store i64 %list0, ptr %listp
  %ip = alloca i64
  store i64 0, ptr %ip
  br label %outer
outer:
  %i = load i64, ptr %ip
  %cp = getelementptr i8, ptr %cmd, i64 %i
  %ch = load i8, ptr %cp
  %zero = icmp eq i8 %ch, 0
  br i1 %zero, label %done, label %wscheck
wscheck:
  %isspace = icmp eq i8 %ch, 32
  %istab = icmp eq i8 %ch, 9
  %ws = or i1 %isspace, %istab
  br i1 %ws, label %skipws, label %tokenstart
skipws:
  %snext = add i64 %i, 1
  store i64 %snext, ptr %ip
  br label %outer
tokenstart:
  %ba = call i64 @scute_bytearray_new(ptr null, i64 0)
  %quotedp = alloca i64
  store i64 0, ptr %quotedp
  br label %inner
inner:
  %ti = load i64, ptr %ip
  %tcp = getelementptr i8, ptr %cmd, i64 %ti
  %tch = load i8, ptr %tcp
  %tend = icmp eq i8 %tch, 0
  br i1 %tend, label %tokenfinish, label %quotecheck
quotecheck:
  %isquote = icmp eq i8 %tch, 34
  br i1 %isquote, label %togglequote, label %sepcheck
togglequote:
  %qv = load i64, ptr %quotedp
  %qnext = xor i64 %qv, 1
  store i64 %qnext, ptr %quotedp
  %qadv = add i64 %ti, 1
  store i64 %qadv, ptr %ip
  br label %inner
sepcheck:
  %qcur = load i64, ptr %quotedp
  %inq = icmp ne i64 %qcur, 0
  %notinq = xor i1 %inq, true
  %sp2 = icmp eq i8 %tch, 32
  %tab2 = icmp eq i8 %tch, 9
  %ws2 = or i1 %sp2, %tab2
  %sep = and i1 %ws2, %notinq
  br i1 %sep, label %tokenfinish, label %appendchar
appendchar:
  call void @scute_bytearray_append_raw(i64 %ba, ptr %tcp, i64 1)
  %cadv = add i64 %ti, 1
  store i64 %cadv, ptr %ip
  br label %inner
tokenfinish:
  %tlen = call i64 @scute_b_len(i64 %ba)
  %tdata = call ptr @scute_b_data(i64 %ba)
  %str = call i64 @scute_str_copy(ptr %tdata, i64 %tlen)
  %curlist = load i64, ptr %listp
  %nextlist = call i64 @scute_list_append_value(i64 %curlist, i64 %str)
  store i64 %nextlist, ptr %listp
  br label %outer
done:
  %final = load i64, ptr %listp
  ret i64 %final
}
`)
		return
	}
	e.rawText(`@scute_rt_argc_value = external global i64
@scute_rt_argv_value = external global ptr

define internal i64 @scute_build_argv() {
entry:
  %listp = alloca i64
  %list0 = call i64 @scute_list_new(i64 0)
  store i64 %list0, ptr %listp
  %argc = load i64, ptr @scute_rt_argc_value
  %argv = load ptr, ptr @scute_rt_argv_value
  %ip = alloca i64
  store i64 0, ptr %ip
  br label %loop
loop:
  %i = load i64, ptr %ip
  %done = icmp sge i64 %i, %argc
  br i1 %done, label %finish, label %body
body:
  %off = mul i64 %i, 8
  %pp = getelementptr i8, ptr %argv, i64 %off
  %cstr = load ptr, ptr %pp
  %str = call i64 @scute_str_from_cstr(ptr %cstr)
  %cur = load i64, ptr %listp
  %next = call i64 @scute_list_append_value(i64 %cur, i64 %str)
  store i64 %next, ptr %listp
  %inext = add i64 %i, 1
  store i64 %inext, ptr %ip
  br label %loop
finish:
  %final = load i64, ptr %listp
  ret i64 %final
}
`)
}

func stringArgs(args []string) []any {
	out := make([]any, len(args))
	for i, arg := range args {
		out[i] = arg
	}
	return out
}

func (e *emitter) emitOSValueHelpers() {
	e.bytesIR(`define internal ptr @scute_os_path_ptr(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %isstr = icmp eq i64 %tag, 4
  br i1 %isstr, label %ok, label %bad
ok:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  ret ptr %ptr
bad:
  call void @scute_raise(ptr @@TYPE_PATH@@)
  ret ptr null
}

define internal i64 @scute_os_int_raw(i64 %value, ptr %msg) {
entry:
  %tag = and i64 %value, 7
  %isint = icmp eq i64 %tag, 1
  %isbool = icmp eq i64 %tag, 2
  %isnum = or i1 %isint, %isbool
  br i1 %isnum, label %ok, label %bad
ok:
  %raw = ashr i64 %value, 3
  ret i64 %raw
bad:
  call void @scute_raise(ptr %msg)
  ret i64 0
}

define internal i64 @scute_os_getcwd_value() {
entry:
  %buf = call ptr @scute_alloc(i64 4096)
  %r = call i64 @scute_os_getcwd(ptr %buf, i64 4096)
  %failed = icmp slt i64 %r, 0
  br i1 %failed, label %err, label %ok
ok:
  %res = call i64 @scute_str_from_cstr(ptr %buf)
  ret i64 %res
err:
  %e = call i64 @scute_os_last_error()
  call void @scute_file_raise_os(i64 %e, i64 3)
  ret i64 3
}

define internal i64 @scute_os_chdir_value(i64 %path) {
entry:
  %pp = call ptr @scute_os_path_ptr(i64 %path)
  %pending = load i64, ptr @.scute_pending_exception
  %bad = icmp ne i64 %pending, 0
  br i1 %bad, label %fail, label %go
go:
  %r = call i64 @scute_os_chdir(ptr %pp)
  %failed = icmp slt i64 %r, 0
  br i1 %failed, label %err, label %ok
err:
  %e = call i64 @scute_os_last_error()
  call void @scute_file_raise_os(i64 %e, i64 %path)
  ret i64 3
ok:
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_os_mkdir_value(i64 %path, i64 %mode) {
entry:
  %pp = call ptr @scute_os_path_ptr(i64 %path)
  %p0 = load i64, ptr @.scute_pending_exception
  %b0 = icmp ne i64 %p0, 0
  br i1 %b0, label %fail, label %checkmode
checkmode:
  %raw = call i64 @scute_os_int_raw(i64 %mode, ptr @@TYPE_MODE@@)
  %p1 = load i64, ptr @.scute_pending_exception
  %b1 = icmp ne i64 %p1, 0
  br i1 %b1, label %fail, label %go
go:
  %r = call i64 @scute_os_mkdir(ptr %pp, i64 %raw)
  %failed = icmp slt i64 %r, 0
  br i1 %failed, label %err, label %ok
err:
  %e = call i64 @scute_os_last_error()
  call void @scute_file_raise_os(i64 %e, i64 %path)
  ret i64 3
ok:
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_os_rmdir_value(i64 %path) {
entry:
  %pp = call ptr @scute_os_path_ptr(i64 %path)
  %pending = load i64, ptr @.scute_pending_exception
  %bad = icmp ne i64 %pending, 0
  br i1 %bad, label %fail, label %go
go:
  %r = call i64 @scute_os_rmdir(ptr %pp)
  %failed = icmp slt i64 %r, 0
  br i1 %failed, label %err, label %ok
err:
  %e = call i64 @scute_os_last_error()
  call void @scute_file_raise_os(i64 %e, i64 %path)
  ret i64 3
ok:
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_os_remove_value(i64 %path) {
entry:
  %pp = call ptr @scute_os_path_ptr(i64 %path)
  %pending = load i64, ptr @.scute_pending_exception
  %bad = icmp ne i64 %pending, 0
  br i1 %bad, label %fail, label %go
go:
  %r = call i64 @scute_os_unlink(ptr %pp)
  %failed = icmp slt i64 %r, 0
  br i1 %failed, label %err, label %ok
err:
  %e = call i64 @scute_os_last_error()
  call void @scute_file_raise_os(i64 %e, i64 %path)
  ret i64 3
ok:
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_os_rename_value(i64 %src, i64 %dst, i64 %replace) {
entry:
  %sp = call ptr @scute_os_path_ptr(i64 %src)
  %p0 = load i64, ptr @.scute_pending_exception
  %b0 = icmp ne i64 %p0, 0
  br i1 %b0, label %fail, label %dstpath
dstpath:
  %dp = call ptr @scute_os_path_ptr(i64 %dst)
  %p1 = load i64, ptr @.scute_pending_exception
  %b1 = icmp ne i64 %p1, 0
  br i1 %b1, label %fail, label %go
go:
  %r = call i64 @scute_os_rename(ptr %sp, ptr %dp, i64 %replace)
  %failed = icmp slt i64 %r, 0
  br i1 %failed, label %err, label %ok
err:
  %e = call i64 @scute_os_last_error()
  call void @scute_file_raise_os(i64 %e, i64 %src)
  ret i64 3
ok:
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_os_listdir_value(i64 %path) {
entry:
  %pp = call ptr @scute_os_path_ptr(i64 %path)
  %pending = load i64, ptr @.scute_pending_exception
  %bad = icmp ne i64 %pending, 0
  br i1 %bad, label %fail, label %go
go:
  %dir = call i64 @scute_os_opendir(ptr %pp)
  %isnull = icmp eq i64 %dir, 0
  br i1 %isnull, label %openerr, label %loop_setup
openerr:
  %oe = call i64 @scute_os_last_error()
  call void @scute_file_raise_os(i64 %oe, i64 %path)
  ret i64 3
loop_setup:
  %listp = alloca i64
  %init = call i64 @scute_list_new(i64 0)
  store i64 %init, ptr %listp
  br label %loop
loop:
  %name = call ptr @scute_os_readdir(i64 %dir)
  %end = icmp eq ptr %name, null
  br i1 %end, label %done, label %checkdot
checkdot:
  %isdot = call i64 @scute_cstr_eq(ptr %name, ptr @@DOT@@)
  %isdotb = icmp ne i64 %isdot, 0
  br i1 %isdotb, label %loop, label %checkdotdot
checkdotdot:
  %isdotdot = call i64 @scute_cstr_eq(ptr %name, ptr @@DOTDOT@@)
  %isdotdotb = icmp ne i64 %isdotdot, 0
  br i1 %isdotdotb, label %loop, label %append
append:
  %item = call i64 @scute_str_from_cstr(ptr %name)
  %cur = load i64, ptr %listp
  %next = call i64 @scute_list_append_value(i64 %cur, i64 %item)
  store i64 %next, ptr %listp
  br label %loop
done:
  call void @scute_os_closedir(i64 %dir)
  %final = load i64, ptr %listp
  ret i64 %final
fail:
  ret i64 3
}

define internal i64 @scute_os_stat_value(i64 %path) {
entry:
  %pp = call ptr @scute_os_path_ptr(i64 %path)
  %pending = load i64, ptr @.scute_pending_exception
  %bad = icmp ne i64 %pending, 0
  br i1 %bad, label %fail, label %go
go:
  %out = alloca i64, i32 10
  %r = call i64 @scute_os_stat(ptr %pp, ptr %out)
  %failed = icmp slt i64 %r, 0
  br i1 %failed, label %err, label %build
err:
  %e = call i64 @scute_os_last_error()
  call void @scute_file_raise_os(i64 %e, i64 %path)
  ret i64 3
build:
  %ptr = call ptr @scute_alloc_words(i64 11)
  store i64 @@KIND_STAT@@, ptr %ptr
@@STAT_FIELDS@@
  %addr = ptrtoint ptr %ptr to i64
  ret i64 %addr
fail:
  ret i64 3
}

`, append(e.fileRepl(),
		"@@TYPE_PATH@@", e.str("TypeError: path should be str"),
		"@@TYPE_MODE@@", e.str("TypeError: mode should be an integer"),
		"@@DOT@@", e.str("."),
		"@@DOTDOT@@", e.str(".."),
		"@@STAT_FIELDS@@", statFieldsIR(),
	)...)

	// Environment mapping: a shared Python dict materialised from the
	// process environment, consulted by getenv/putenv/unsetenv.
	e.bytesIR(`define internal i64 @scute_os_environ_object() {
entry:
  %existing = load i64, ptr @.scute_environ_dict
  %present = icmp ne i64 %existing, 3
  br i1 %present, label %return_existing, label %build
return_existing:
  %live0 = call i64 @scute_resolve_boxed(i64 %existing)
  ret i64 %live0
build:
@@ENV_BUILD@@
`, append(e.fileRepl(),
		"@@ENV_BUILD@@", e.envBuildIR(),
	)...)

	e.bytesIR(`define internal i64 @scute_os_getenv_value(i64 %key, i64 %def) {
entry:
  %pp = call ptr @scute_os_path_ptr(i64 %key)
  %pending = load i64, ptr @.scute_pending_exception
  %bad = icmp ne i64 %pending, 0
  br i1 %bad, label %fail, label %lookup
lookup:
  %dict = call i64 @scute_os_environ_object()
  %live = call i64 @scute_resolve_boxed(i64 %dict)
  %idx = call i64 @scute_dict_find_index(i64 %live, i64 %key)
  %missing = icmp slt i64 %idx, 0
  br i1 %missing, label %usedef, label %found
usedef:
  ret i64 %def
found:
  %value = call i64 @scute_dict_get(i64 %live, i64 %key)
  ret i64 %value
fail:
  ret i64 3
}

define internal i64 @scute_os_putenv_value(i64 %key, i64 %value) {
entry:
  %kp = call ptr @scute_os_path_ptr(i64 %key)
  %p0 = load i64, ptr @.scute_pending_exception
  %b0 = icmp ne i64 %p0, 0
  br i1 %b0, label %fail, label %valpath
valpath:
  %vp = call ptr @scute_os_path_ptr(i64 %value)
  %p1 = load i64, ptr @.scute_pending_exception
  %b1 = icmp ne i64 %p1, 0
  br i1 %b1, label %fail, label %go
go:
  %r = call i64 @scute_os_setenv(ptr %kp, ptr %vp)
  %failed = icmp slt i64 %r, 0
  br i1 %failed, label %err, label %updatedict
err:
  %e = call i64 @scute_os_last_error()
  call void @scute_file_raise_os(i64 %e, i64 %key)
  ret i64 3
updatedict:
  %dict = call i64 @scute_os_environ_object()
  %live = call i64 @scute_resolve_boxed(i64 %dict)
  %next = call i64 @scute_dict_put(i64 %live, i64 %key, i64 %value)
  %nextlive = call i64 @scute_resolve_boxed(i64 %next)
  store i64 %nextlive, ptr @.scute_environ_dict
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_os_unsetenv_value(i64 %key) {
entry:
  %kp = call ptr @scute_os_path_ptr(i64 %key)
  %pending = load i64, ptr @.scute_pending_exception
  %bad = icmp ne i64 %pending, 0
  br i1 %bad, label %fail, label %go
go:
  %r = call i64 @scute_os_unsetenv(ptr %kp)
  %failed = icmp slt i64 %r, 0
  br i1 %failed, label %err, label %updatedict
err:
  %e = call i64 @scute_os_last_error()
  call void @scute_file_raise_os(i64 %e, i64 %key)
  ret i64 3
updatedict:
  %dict = call i64 @scute_os_environ_object()
  %live = call i64 @scute_resolve_boxed(i64 %dict)
  %idx = call i64 @scute_dict_find_index(i64 %live, i64 %key)
  %missing = icmp slt i64 %idx, 0
  br i1 %missing, label %done, label %delete
delete:
  call void @scute_dict_delete(i64 %live, i64 %key)
  ret i64 3
done:
  ret i64 3
fail:
  ret i64 3
}
`, e.fileRepl()...)
}

func statFieldsIR() string {
	var b strings.Builder
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&b, "  %%of%d = getelementptr i64, ptr %%out, i64 %d\n", i, i)
		fmt.Fprintf(&b, "  %%ov%d = load i64, ptr %%of%d\n", i, i)
		fmt.Fprintf(&b, "  %%tv%d = call i64 @scute_time_tag_ns(i64 %%ov%d)\n", i, i)
		fmt.Fprintf(&b, "  %%wf%d = getelementptr i64, ptr %%ptr, i64 %d\n", i, i+1)
		fmt.Fprintf(&b, "  store i64 %%tv%d, ptr %%wf%d\n", i, i)
	}
	return b.String()
}

func (e *emitter) envBuildIR() string {
	var b strings.Builder
	if e.target.GOOS == "windows" {
		b.WriteString(`  %dictp = alloca i64
  %dict0 = call i64 @scute_dict_new(i64 0)
  store i64 %dict0, ptr %dictp
  %block = call ptr @GetEnvironmentStringsA()
  %noblock = icmp eq ptr %block, null
  br i1 %noblock, label %finish, label %win_setup
win_setup:
  %curp = alloca ptr
  store ptr %block, ptr %curp
  br label %win_loop
win_loop:
  %cur = load ptr, ptr %curp
  %first = load i8, ptr %cur
  %isend = icmp eq i8 %first, 0
  br i1 %isend, label %win_done, label %win_scan_setup
win_scan_setup:
  %slenp = alloca i64
  store i64 0, ptr %slenp
  br label %win_scan
win_scan:
  %si = load i64, ptr %slenp
  %sp = getelementptr i8, ptr %cur, i64 %si
  %sch = load i8, ptr %sp
  %send = icmp eq i8 %sch, 0
  br i1 %send, label %win_scanned, label %win_scan_next
win_scan_next:
  %snext = add i64 %si, 1
  store i64 %snext, ptr %slenp
  br label %win_scan
win_scanned:
  %slen = load i64, ptr %slenp
  %eqp = alloca i64
  store i64 -1, ptr %eqp
  %jcell = alloca i64
  store i64 0, ptr %jcell
  br label %win_find
win_find:
  %ji = load i64, ptr %jcell
  %jdone = icmp sge i64 %ji, %slen
  br i1 %jdone, label %win_found, label %win_find_body
win_find_body:
  %jp = getelementptr i8, ptr %cur, i64 %ji
  %jch = load i8, ptr %jp
  %jeq = icmp eq i8 %jch, 61
  br i1 %jeq, label %win_seteq, label %win_find_next
win_seteq:
  store i64 %ji, ptr %eqp
  br label %win_found
win_find_next:
  %jnext = add i64 %ji, 1
  store i64 %jnext, ptr %jcell
  br label %win_find
win_found:
  %eqi = load i64, ptr %eqp
  %noeq = icmp slt i64 %eqi, 0
  %emptykey = icmp eq i64 %eqi, 0
  %skip = or i1 %noeq, %emptykey
  br i1 %skip, label %win_advance, label %win_put
win_put:
  %key = call i64 @scute_str_copy(ptr %cur, i64 %eqi)
  %voff = add i64 %eqi, 1
  %vptr = getelementptr i8, ptr %cur, i64 %voff
  %val = call i64 @scute_str_from_cstr(ptr %vptr)
  %dcur = load i64, ptr %dictp
  %dnext = call i64 @scute_dict_put(i64 %dcur, i64 %key, i64 %val)
  store i64 %dnext, ptr %dictp
  br label %win_advance
win_advance:
  %advoff = add i64 %slen, 1
  %nextcur = getelementptr i8, ptr %cur, i64 %advoff
  store ptr %nextcur, ptr %curp
  br label %win_loop
win_done:
  %fr = call i32 @FreeEnvironmentStringsA(ptr %block)
  br label %finish
finish:
  %final = load i64, ptr %dictp
  %finlive = call i64 @scute_resolve_boxed(i64 %final)
  store i64 %finlive, ptr @.scute_environ_dict
  ret i64 %finlive
}`)
		return b.String()
	}
	b.WriteString(`  %dictp = alloca i64
  %dict0 = call i64 @scute_dict_new(i64 0)
  store i64 %dict0, ptr %dictp
  %envpp = call ptr @scute_os_environ_ptr()
  %nullstart = icmp eq ptr %envpp, null
  br i1 %nullstart, label %finish, label %posix_setup
posix_setup:
  %idxp = alloca i64
  store i64 0, ptr %idxp
  br label %posix_loop
posix_loop:
  %idx = load i64, ptr %idxp
  %off = mul i64 %idx, 8
  %epp = getelementptr i8, ptr %envpp, i64 %off
  %entryp = load ptr, ptr %epp
  %isend = icmp eq ptr %entryp, null
  br i1 %isend, label %finish, label %posix_scan_setup
posix_scan_setup:
  %slenp = alloca i64
  store i64 0, ptr %slenp
  %eqp = alloca i64
  store i64 -1, ptr %eqp
  br label %posix_scan
posix_scan:
  %si = load i64, ptr %slenp
  %sp = getelementptr i8, ptr %entryp, i64 %si
  %sch = load i8, ptr %sp
  %send = icmp eq i8 %sch, 0
  br i1 %send, label %posix_scanned, label %posix_scan_body
posix_scan_body:
  %jeq = icmp eq i8 %sch, 61
  %eqcur = load i64, ptr %eqp
  %equnset = icmp slt i64 %eqcur, 0
  %take = and i1 %jeq, %equnset
  br i1 %take, label %seteq, label %scan_next
seteq:
  store i64 %si, ptr %eqp
  br label %scan_next
scan_next:
  %snext = add i64 %si, 1
  store i64 %snext, ptr %slenp
  br label %posix_scan
posix_scanned:
  %eqi = load i64, ptr %eqp
  %noeq = icmp slt i64 %eqi, 0
  %emptykey = icmp eq i64 %eqi, 0
  %skip = or i1 %noeq, %emptykey
  br i1 %skip, label %posix_next, label %posix_put
posix_put:
  %key = call i64 @scute_str_copy(ptr %entryp, i64 %eqi)
  %voff = add i64 %eqi, 1
  %vptr = getelementptr i8, ptr %entryp, i64 %voff
  %val = call i64 @scute_str_from_cstr(ptr %vptr)
  %dcur = load i64, ptr %dictp
  %dnext = call i64 @scute_dict_put(i64 %dcur, i64 %key, i64 %val)
  store i64 %dnext, ptr %dictp
  br label %posix_next
posix_next:
  %inext = add i64 %idx, 1
  store i64 %inext, ptr %idxp
  br label %posix_loop
finish:
  %final = load i64, ptr %dictp
  %finlive = call i64 @scute_resolve_boxed(i64 %final)
  store i64 %finlive, ptr @.scute_environ_dict
  ret i64 %finlive
}`)
	return b.String()
}

func (e *emitter) emitStatSupport() {
	e.bytesIR(`define internal i64 @scute_stat_item(i64 %obj, i64 %index) {
entry:
  %raw = call i64 @scute_index_int(i64 %index)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %fail, label %bounds
bounds:
  %negative = icmp slt i64 %raw, 0
  %shifted = add i64 %raw, 10
  %use = select i1 %negative, i64 %shifted, i64 %raw
  %below = icmp slt i64 %use, 0
  %above = icmp sge i64 %use, 10
  %out = or i1 %below, %above
  br i1 %out, label %bad, label %ok
ok:
  %addr = and i64 %obj, -8
  %ptr = inttoptr i64 %addr to ptr
  %word = add i64 %use, 1
  %fp = getelementptr i64, ptr %ptr, i64 %word
  %value = load i64, ptr %fp
  ret i64 %value
bad:
  call void @scute_raise(ptr @@STAT_INDEX@@)
  ret i64 3
fail:
  ret i64 3
}
`, append(e.fileRepl(), "@@STAT_INDEX@@", e.str("IndexError: os.stat_result index out of range"))...)

	var b strings.Builder
	b.WriteString(`define internal i64 @scute_stat_attr(i64 %obj, i64 %key) {
entry:
  %addr = and i64 %obj, -8
  %ptr = inttoptr i64 %addr to ptr
`)
	names := []string{"st_mode", "st_ino", "st_dev", "st_nlink", "st_uid", "st_gid", "st_size", "st_atime", "st_mtime", "st_ctime"}
	for i, name := range names {
		label := fmt.Sprintf("st_%d", i)
		fmt.Fprintf(&b, "  %%kp_%s = ptrtoint ptr %s to i64\n", label, e.str(name))
		fmt.Fprintf(&b, "  %%k_%s = or i64 %%kp_%s, 4\n", label, label)
		fmt.Fprintf(&b, "  %%eq_%s = icmp eq i64 %%key, %%k_%s\n", label, label)
		fmt.Fprintf(&b, "  br i1 %%eq_%s, label %%ret_%s, label %%next_%s\n", label, label, label)
		fmt.Fprintf(&b, "ret_%s:\n", label)
		fmt.Fprintf(&b, "  %%fp_%s = getelementptr i64, ptr %%ptr, i64 %d\n", label, i+1)
		fmt.Fprintf(&b, "  %%v_%s = load i64, ptr %%fp_%s\n", label, label)
		fmt.Fprintf(&b, "  ret i64 %%v_%s\n", label)
		fmt.Fprintf(&b, "next_%s:\n", label)
	}
	b.WriteString("  call void @scute_raise(ptr " + e.str("AttributeError: 'os.stat_result' object has no attribute") + ")\n")
	b.WriteString("  ret i64 3\n}\n")
	e.rawText(b.String())

	var r strings.Builder
	r.WriteString("define internal i64 @scute_stat_repr_into(i64 %value, ptr %buf, i64 %pos) {\nentry:\n")
	r.WriteString("  %addr = and i64 %value, -8\n  %ptr = inttoptr i64 %addr to ptr\n")
	fmt.Fprintf(&r, "  %%rp0 = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%pos)\n", e.str("os.stat_result("))
	current := "%rp0"
	fieldNames := []string{"st_mode=", "st_ino=", "st_dev=", "st_nlink=", "st_uid=", "st_gid=", "st_size=", "st_atime=", "st_mtime=", "st_ctime="}
	for i, field := range fieldNames {
		if i > 0 {
			sep := fmt.Sprintf("%%rpsep%d", i)
			fmt.Fprintf(&r, "  %s = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %s)\n", sep, e.str(", "), current)
			current = sep
		}
		pref := fmt.Sprintf("%%rpref%d", i)
		fmt.Fprintf(&r, "  %s = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %s)\n", pref, e.str(field), current)
		fmt.Fprintf(&r, "  %%rfp%d = getelementptr i64, ptr %%ptr, i64 %d\n", i, i+1)
		fmt.Fprintf(&r, "  %%rfv%d = load i64, ptr %%rfp%d\n", i, i)
		val := fmt.Sprintf("%%rval%d", i)
		fmt.Fprintf(&r, "  %s = call i64 @scute_repr_into(i64 %%rfv%d, i64 0, ptr %%buf, i64 %s, i64 0)\n", val, i, pref)
		current = val
	}
	fmt.Fprintf(&r, "  %%rend = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %s)\n", e.str(")"), current)
	r.WriteString("  ret i64 %rend\n}\n")
	e.rawText(r.String())
}
