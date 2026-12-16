package native

import (
	"fmt"
	"strings"
)

// Runtime file/OS bridge and exception helpers.
//
// Generated LLVM IR never embeds raw platform calls in the container helpers.
// Instead it calls a small internal bridge (scute_os_*) that is emitted only
// for the selected target. On macOS and Linux the bridge calls POSIX libc
// functions (the host links libSystem/-lc only when the bridge is real); on
// Windows it calls kernel32 directly. Programs that do not touch file/OS APIs
// get lightweight stubs that reference no external symbols, which keeps the
// SDK-free cross-compile matrix working for simple programs.

type bridgeSig struct {
	name string
	ret  string
	args string
}

var platformBridgeSignatures = []bridgeSig{
	{"scute_os_open", "i64", "ptr, i64"},
	{"scute_os_read", "i64", "i64, ptr, i64"},
	{"scute_os_write", "i64", "i64, ptr, i64"},
	{"scute_os_seek", "i64", "i64, i64, i64"},
	{"scute_os_close", "i64", "i64"},
	{"scute_os_truncate", "i64", "i64, i64"},
	{"scute_os_last_error", "i64", ""},
	{"scute_os_std_handle", "i64", "i64"},
	{"scute_os_getcwd", "i64", "ptr, i64"},
	{"scute_os_chdir", "i64", "ptr"},
	{"scute_os_mkdir", "i64", "ptr, i64"},
	{"scute_os_rmdir", "i64", "ptr"},
	{"scute_os_unlink", "i64", "ptr"},
	{"scute_os_rename", "i64", "ptr, ptr, i64"},
	{"scute_os_stat", "i64", "ptr, ptr"},
	{"scute_os_opendir", "i64", "ptr"},
	{"scute_os_readdir", "ptr", "i64"},
	{"scute_os_closedir", "void", "i64"},
	{"scute_os_getenv", "ptr", "ptr"},
	{"scute_os_setenv", "i64", "ptr, ptr"},
	{"scute_os_unsetenv", "i64", "ptr"},
	{"scute_os_environ_ptr", "ptr", ""},
}

func (e *emitter) rawText(text string) {
	e.out.WriteString(text)
	if !strings.HasSuffix(text, "\n") {
		e.out.WriteByte('\n')
	}
}

func (e *emitter) emitPlatformSupport(m containerMessages) {
	e.emitPlatformExceptionHelpers()
	e.emitStrFromCstrHelper()
	if !e.usesPlatform {
		e.emitBridgeStubs()
		return
	}
	switch e.target.GOOS {
	case "windows":
		e.emitWindowsBridge()
	default:
		e.emitPOSIXBridge()
	}
}

func (e *emitter) emitBridgeStubs() {
	var b strings.Builder
	for _, sig := range platformBridgeSignatures {
		fmt.Fprintf(&b, "define internal %s @%s(%s) {\nentry:\n", sig.ret, sig.name, namedSignature(sig.args))
		fmt.Fprintf(&b, "  call void @scute_rt_error(ptr %s)\n  unreachable\n}\n\n", e.str("NotImplementedError: file/OS runtime support is not linked"))
	}
	e.rawText(b.String())
}

func namedSignature(args string) string {
	if args == "" {
		return ""
	}
	parts := strings.Split(args, ", ")
	out := make([]string, len(parts))
	for i, part := range parts {
		out[i] = fmt.Sprintf("%s %%a%d", part, i)
	}
	return strings.Join(out, ", ")
}

func (e *emitter) emitPlatformExceptionHelpers() {
	// scute_raise_class publishes a constructed exception on the cooperative
	// error channel, preserving exception chaining and traceback capture.
	e.rawText(`define internal void @scute_raise_class(i64 %class, i64 %message) {
entry:
  %args = call i64 @scute_tuple_new(i64 1)
  call void @scute_tuple_init(i64 %args, i64 0, i64 %message)
  %exc = call i64 @scute_exception_new(i64 %class, i64 %args, i64 3)
  call void @scute_exception_chain(i64 %exc)
  call void @scute_frame_capture(i64 %exc)
  store i64 %exc, ptr @.scute_pending_exception
  ret void
}
`)
	// Map platform error codes to CPython-shaped exception classes and
	// messages. The caller passes the tagged path string (or None).
	enoent1, enoent2 := 2, -1
	acc1, acc2, acc3 := 13, 1, -1
	exist1, exist2 := 17, -1
	isdir := 21
	notdir1, notdir2 := 20, -1
	if e.target.GOOS == "windows" {
		enoent1, enoent2 = 2, 3
		acc1, acc2, acc3 = 5, -1, -1
		exist1, exist2 = 183, -1
		isdir = 267
		notdir1, notdir2 = 267, -1
	}
	prefixes := map[string]string{
		"ENOENT":  e.str("No such file or directory: "),
		"EACCES":  e.str("Permission denied: "),
		"EEXIST":  e.str("File exists: "),
		"EISDIR":  e.str("Is a directory: "),
		"ENOTDIR": e.str("Not a directory: "),
		"GENERIC": e.str("OS error: "),
	}
	empty := e.str("")
	_ = empty
	var b strings.Builder
	b.WriteString(`define internal void @scute_file_raise_os(i64 %err, i64 %path) {
entry:
  %ptag = and i64 %path, 7
  %isstr = icmp eq i64 %ptag, 4
  %emptyptr = ptrtoint ptr ` + e.str("") + ` to i64
  %emptytag = or i64 %emptyptr, 4
  %pathstr = select i1 %isstr, i64 %path, i64 %emptytag
`)
	// Build error categories with a small chain.
	type category struct {
		name   string
		codes  []int
		class  string
		prefix string
	}
	cats := []category{
		{"ENOENT", []int{enoent1, enoent2}, "FileNotFoundError", prefixes["ENOENT"]},
		{"EACCES", []int{acc1, acc2, acc3}, "PermissionError", prefixes["EACCES"]},
		{"EEXIST", []int{exist1, exist2}, "FileExistsError", prefixes["EEXIST"]},
		{"EISDIR", []int{isdir}, "IsADirectoryError", prefixes["EISDIR"]},
		{"ENOTDIR", []int{notdir1, notdir2}, "NotADirectoryError", prefixes["ENOTDIR"]},
	}
	for i, cat := range cats {
		label := fmt.Sprintf("cat_%s", cat.name)
		next := "generic"
		if i+1 < len(cats) {
			next = fmt.Sprintf("cat_%s", cats[i+1].name)
		}
		fmt.Fprintf(&b, "  br label %%%s\n", label)
		fmt.Fprintf(&b, "%s:\n", label)
		for j, code := range cat.codes {
			if code < 0 {
				continue
			}
			cmp := fmt.Sprintf("  %%is_%s_%d = icmp eq i64 %%err, %d\n", cat.name, j, code)
			b.WriteString(cmp)
			fmt.Fprintf(&b, "  br i1 %%is_%s_%d, label %%hit_%s, label %%miss_%s_%d\n", cat.name, j, cat.name, cat.name, j)
			fmt.Fprintf(&b, "miss_%s_%d:\n", cat.name, j)
		}
		fmt.Fprintf(&b, "  br label %%%s\n", next)
		fmt.Fprintf(&b, "hit_%s:\n", cat.name)
		fmt.Fprintf(&b, "  %%prefixptr_%s = ptrtoint ptr %s to i64\n", cat.name, cat.prefix)
		fmt.Fprintf(&b, "  %%prefixtag_%s = or i64 %%prefixptr_%s, 4\n", cat.name, cat.name)
		fmt.Fprintf(&b, "  %%msg_%s = call i64 @scute_str_concat(i64 %%prefixtag_%s, i64 %%pathstr)\n", cat.name, cat.name)
		fmt.Fprintf(&b, "  %%class_%s = call i64 @%s()\n", cat.name, exceptionClassAccessor(cat.class))
		fmt.Fprintf(&b, "  call void @scute_raise_class(i64 %%class_%s, i64 %%msg_%s)\n", cat.name, cat.name)
		b.WriteString("  ret void\n")
	}
	b.WriteString("generic:\n")
	fmt.Fprintf(&b, "  %%gprefixptr = ptrtoint ptr %s to i64\n", prefixes["GENERIC"])
	b.WriteString("  %gprefixtag = or i64 %gprefixptr, 4\n")
	b.WriteString("  %gmsg = call i64 @scute_str_concat(i64 %gprefixtag, i64 %pathstr)\n")
	fmt.Fprintf(&b, "  %%gclass = call i64 @%s()\n", exceptionClassAccessor("OSError"))
	b.WriteString("  call void @scute_raise_class(i64 %gclass, i64 %gmsg)\n")
	b.WriteString("  ret void\n}\n\n")
	e.rawText(b.String())
}

func (e *emitter) emitStrFromCstrHelper() {
	e.rawText(`define internal i64 @scute_str_from_cstr(ptr %text) {
entry:
  %null = icmp eq ptr %text, null
  br i1 %null, label %empty, label %copy
empty:
  %eptr = call ptr @scute_alloc(i64 1)
  store i8 0, ptr %eptr
  %eaddr = ptrtoint ptr %eptr to i64
  %etag = or i64 %eaddr, 4
  ret i64 %etag
copy:
  %len = call i64 @scute_cstr_bytes(ptr %text)
  %result = call i64 @scute_str_copy(ptr %text, i64 %len)
  ret i64 %result
}
`)
}

func (e *emitter) emitPOSIXBridge() {
	var b strings.Builder
	errnoFn := "__error"
	statName := "@stat"
	if e.target.GOOS == "linux" {
		errnoFn = "__errno_location"
	} else if e.target.GOOS == "darwin" && e.target.GOARCH == "amd64" {
		statName = `@"stat$INODE64"`
	}
	// open is variadic; declaring it variadic is required by the Apple arm64
	// ABI, where variadic arguments are passed on the stack rather than in
	// registers.
	b.WriteString("declare i32 @open(ptr, i32, ...)\n")
	b.WriteString("declare i64 @read(i32, ptr, i64)\n")
	b.WriteString("declare i64 @write(i32, ptr, i64)\n")
	b.WriteString("declare i64 @lseek(i32, i64, i32)\n")
	b.WriteString("declare i32 @close(i32)\n")
	b.WriteString("declare i32 @ftruncate(i32, i64)\n")
	fmt.Fprintf(&b, "declare ptr @%s()\n", errnoFn)
	b.WriteString("declare ptr @getcwd(ptr, i64)\n")
	b.WriteString("declare i32 @chdir(ptr)\n")
	b.WriteString("declare i32 @mkdir(ptr, i32)\n")
	b.WriteString("declare i32 @rmdir(ptr)\n")
	b.WriteString("declare i32 @unlink(ptr)\n")
	b.WriteString("declare i32 @rename(ptr, ptr)\n")
	fmt.Fprintf(&b, "declare i32 %s(ptr, ptr)\n", statName)
	b.WriteString("declare ptr @getenv(ptr)\n")
	b.WriteString("declare i32 @setenv(ptr, ptr, i32)\n")
	b.WriteString("declare i32 @unsetenv(ptr)\n")
	b.WriteString("declare ptr @opendir(ptr)\n")
	b.WriteString("declare ptr @readdir(ptr)\n")
	b.WriteString("declare i32 @closedir(ptr)\n")
	b.WriteString("@environ = external global ptr\n\n")

	oCreate, oExcl, oTrunc := 0x200, 0x800, 0x400
	if e.target.GOOS == "linux" {
		oCreate, oExcl, oTrunc = 0x40, 0x80, 0x200
	}
	fmt.Fprintf(&b, `define internal i64 @scute_os_open(ptr %%path, i64 %%flags) {
entry:
  %%readbit = and i64 %%flags, 1
  %%wantread = icmp ne i64 %%readbit, 0
  %%writebit = and i64 %%flags, 2
  %%wantwrite = icmp ne i64 %%writebit, 0
  %%both = and i1 %%wantread, %%wantwrite
  %%wr_only = select i1 %%wantwrite, i32 1, i32 0
  %%acc = select i1 %%both, i32 2, i32 %%wr_only
  %%createbit = and i64 %%flags, 8
  %%create = icmp ne i64 %%createbit, 0
  %%createmask = select i1 %%create, i32 %d, i32 0
  %%f1 = or i32 %%acc, %%createmask
  %%exclbit = and i64 %%flags, 16
  %%excl = icmp ne i64 %%exclbit, 0
  %%exclmask = select i1 %%excl, i32 %d, i32 0
  %%f2 = or i32 %%f1, %%exclmask
  %%truncbit = and i64 %%flags, 32
  %%trunc = icmp ne i64 %%truncbit, 0
  %%truncmask = select i1 %%trunc, i32 %d, i32 0
  %%f3 = or i32 %%f2, %%truncmask
  %%fd = call i32 (ptr, i32, ...) @open(ptr %%path, i32 %%f3, i32 438)
  %%fd64 = sext i32 %%fd to i64
  ret i64 %%fd64
}

define internal i64 @scute_os_read(i64 %%handle, ptr %%buf, i64 %%count) {
entry:
  %%fd = trunc i64 %%handle to i32
  %%n = call i64 @read(i32 %%fd, ptr %%buf, i64 %%count)
  ret i64 %%n
}

define internal i64 @scute_os_write(i64 %%handle, ptr %%buf, i64 %%count) {
entry:
  %%fd = trunc i64 %%handle to i32
  %%n = call i64 @write(i32 %%fd, ptr %%buf, i64 %%count)
  ret i64 %%n
}

define internal i64 @scute_os_seek(i64 %%handle, i64 %%offset, i64 %%whence) {
entry:
  %%fd = trunc i64 %%handle to i32
  %%wh = trunc i64 %%whence to i32
  %%pos = call i64 @lseek(i32 %%fd, i64 %%offset, i32 %%wh)
  ret i64 %%pos
}

define internal i64 @scute_os_close(i64 %%handle) {
entry:
  %%fd = trunc i64 %%handle to i32
  %%r = call i32 @close(i32 %%fd)
  %%bad = icmp ne i32 %%r, 0
  %%result = select i1 %%bad, i64 -1, i64 0
  ret i64 %%result
}

define internal i64 @scute_os_truncate(i64 %%handle, i64 %%size) {
entry:
  %%fd = trunc i64 %%handle to i32
  %%r = call i32 @ftruncate(i32 %%fd, i64 %%size)
  %%bad = icmp ne i32 %%r, 0
  %%result = select i1 %%bad, i64 -1, i64 0
  ret i64 %%result
}

define internal i64 @scute_os_last_error() {
entry:
  %%p = call ptr @%s()
  %%e = load i32, ptr %%p
  %%e64 = sext i32 %%e to i64
  ret i64 %%e64
}

define internal i64 @scute_os_std_handle(i64 %%which) {
entry:
  ret i64 %%which
}
`, oCreate, oExcl, oTrunc, errnoFn)

	b.WriteString(`define internal i64 @scute_os_getcwd(ptr %buf, i64 %size) {
entry:
  %r = call ptr @getcwd(ptr %buf, i64 %size)
  %ok = icmp ne ptr %r, null
  %result = select i1 %ok, i64 0, i64 -1
  ret i64 %result
}

define internal i64 @scute_os_chdir(ptr %path) {
entry:
  %r = call i32 @chdir(ptr %path)
  %bad = icmp ne i32 %r, 0
  %result = select i1 %bad, i64 -1, i64 0
  ret i64 %result
}

define internal i64 @scute_os_mkdir(ptr %path, i64 %mode) {
entry:
  %m = trunc i64 %mode to i32
  %r = call i32 @mkdir(ptr %path, i32 %m)
  %bad = icmp ne i32 %r, 0
  %result = select i1 %bad, i64 -1, i64 0
  ret i64 %result
}

define internal i64 @scute_os_rmdir(ptr %path) {
entry:
  %r = call i32 @rmdir(ptr %path)
  %bad = icmp ne i32 %r, 0
  %result = select i1 %bad, i64 -1, i64 0
  ret i64 %result
}

define internal i64 @scute_os_unlink(ptr %path) {
entry:
  %r = call i32 @unlink(ptr %path)
  %bad = icmp ne i32 %r, 0
  %result = select i1 %bad, i64 -1, i64 0
  ret i64 %result
}

define internal i64 @scute_os_rename(ptr %old, ptr %new, i64 %replace) {
entry:
  %r = call i32 @rename(ptr %old, ptr %new)
  %bad = icmp ne i32 %r, 0
  %result = select i1 %bad, i64 -1, i64 0
  ret i64 %result
}

define internal ptr @scute_os_getenv(ptr %key) {
entry:
  %r = call ptr @getenv(ptr %key)
  ret ptr %r
}

define internal i64 @scute_os_setenv(ptr %key, ptr %value) {
entry:
  %r = call i32 @setenv(ptr %key, ptr %value, i32 1)
  %bad = icmp ne i32 %r, 0
  %result = select i1 %bad, i64 -1, i64 0
  ret i64 %result
}

define internal i64 @scute_os_unsetenv(ptr %key) {
entry:
  %r = call i32 @unsetenv(ptr %key)
  %bad = icmp ne i32 %r, 0
  %result = select i1 %bad, i64 -1, i64 0
  ret i64 %result
}

define internal i64 @scute_os_opendir(ptr %path) {
entry:
  %d = call ptr @opendir(ptr %path)
  %h = ptrtoint ptr %d to i64
  ret i64 %h
}

define internal void @scute_os_closedir(i64 %handle) {
entry:
  %d = inttoptr i64 %handle to ptr
  %r = call i32 @closedir(ptr %d)
  ret void
}

define internal ptr @scute_os_environ_ptr() {
entry:
  %p = load ptr, ptr @environ
  ret ptr %p
}
`)
	dirOffset := 21
	if e.target.GOOS == "linux" {
		dirOffset = 19
	}
	fmt.Fprintf(&b, `define internal ptr @scute_os_readdir(i64 %%handle) {
entry:
  %%d = inttoptr i64 %%handle to ptr
  %%ent = call ptr @readdir(ptr %%d)
  %%null = icmp eq ptr %%ent, null
  br i1 %%null, label %%none, label %%ok
ok:
  %%namep = getelementptr i8, ptr %%ent, i64 %d
  ret ptr %%namep
none:
  ret ptr null
}
`, dirOffset)
	b.WriteString(e.posixStatBridge(statName))
	e.rawText(b.String())
}

func (e *emitter) posixStatBridge(statName string) string {
	modeOff, inoOff, devOff, nlinkOff, uidOff, gidOff, sizeOff := 4, 8, 0, 6, 16, 20, 96
	atimeOff, mtimeOff, ctimeOff := 32, 48, 64
	modeWidth, modeType := 16, "zext i16"
	nlinkType, nlinkConv := "i16", "zext i16"
	if e.target.GOOS == "linux" {
		atimeOff, mtimeOff, ctimeOff = 72, 88, 104
		sizeOff = 48
		if e.target.GOARCH == "arm64" {
			modeOff, nlinkOff, uidOff, gidOff = 16, 20, 24, 28
			modeWidth, modeType = 32, "zext i32"
			nlinkType, nlinkConv = "i32", "zext i32"
		} else {
			modeOff, nlinkOff, uidOff, gidOff = 24, 16, 28, 32
			modeWidth, modeType = 32, "zext i32"
			nlinkType, nlinkConv = "i64", "add i64"
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `define internal i64 @scute_os_stat(ptr %%path, ptr %%out) {
entry:
  %%buf = alloca i8, i32 256, align 16
  %%r = call i32 %s(ptr %%path, ptr %%buf)
  %%fail = icmp ne i32 %%r, 0
  br i1 %%fail, label %%err, label %%ok
ok:
`, statName)
	writeField := func(index int, off int, groovyType string, conv func(int) string) {
		fmt.Fprintf(&b, "  %%p%d = getelementptr i8, ptr %%buf, i64 %d\n", index, off)
		fmt.Fprintf(&b, "  %%v%d = load %s, ptr %%p%d\n", index, groovyType, index)
		fmt.Fprintf(&b, "  %%w%d = %s\n", index, conv(index))
		fmt.Fprintf(&b, "  %%o%d = getelementptr i64, ptr %%out, i64 %d\n", index, index)
		fmt.Fprintf(&b, "  store i64 %%w%d, ptr %%o%d\n", index, index)
	}
	writeField(0, modeOff, fmt.Sprintf("i%d", modeWidth), func(i int) string {
		return fmt.Sprintf("%s %%v%d to i64", modeType, i)
	})
	writeField(1, inoOff, "i64", func(i int) string { return fmt.Sprintf("add i64 %%v%d, 0", i) })
	writeField(2, devOff, "i32", func(i int) string { return fmt.Sprintf("sext i32 %%v%d to i64", i) })
	if nlinkType == "i64" {
		writeField(3, nlinkOff, nlinkType, func(i int) string { return fmt.Sprintf("%s %%v%d, 0", nlinkConv, i) })
	} else {
		writeField(3, nlinkOff, nlinkType, func(i int) string { return fmt.Sprintf("%s %%v%d to i64", nlinkConv, i) })
	}
	writeField(4, uidOff, "i32", func(i int) string { return fmt.Sprintf("zext i32 %%v%d to i64", i) })
	writeField(5, gidOff, "i32", func(i int) string { return fmt.Sprintf("zext i32 %%v%d to i64", i) })
	writeField(6, sizeOff, "i64", func(i int) string { return fmt.Sprintf("add i64 %%v%d, 0", i) })
	writeField(7, atimeOff, "i64", func(i int) string { return fmt.Sprintf("add i64 %%v%d, 0", i) })
	writeField(8, mtimeOff, "i64", func(i int) string { return fmt.Sprintf("add i64 %%v%d, 0", i) })
	writeField(9, ctimeOff, "i64", func(i int) string { return fmt.Sprintf("add i64 %%v%d, 0", i) })
	b.WriteString("  ret i64 0\nerr:\n  ret i64 -1\n}\n\n")
	return b.String()
}

func (e *emitter) emitWindowsBridge() {
	var b strings.Builder
	decls := []string{
		"declare ptr @CreateFileA(ptr, i32, i32, ptr, i32, i32, ptr)",
		"declare i32 @ReadFile(ptr, ptr, i32, ptr, ptr)",
		"declare i32 @WriteFile(ptr, ptr, i32, ptr, ptr)",
		"declare i32 @SetFilePointerEx(ptr, i64, ptr, i32)",
		"declare i32 @GetFileSizeEx(ptr, ptr)",
		"declare i32 @CloseHandle(ptr)",
		"declare i32 @DeleteFileA(ptr)",
		"declare i32 @MoveFileExA(ptr, ptr, i32)",
		"declare i32 @CreateDirectoryA(ptr, ptr)",
		"declare i32 @RemoveDirectoryA(ptr)",
		"declare ptr @GetCurrentDirectoryA(i32, ptr)",
		"declare i32 @SetCurrentDirectoryA(ptr)",
		"declare i32 @GetFileAttributesA(ptr)",
		"declare ptr @FindFirstFileA(ptr, ptr)",
		"declare i32 @FindNextFileA(ptr, ptr)",
		"declare i32 @FindClose(ptr)",
		"declare ptr @GetEnvironmentVariableA(ptr, ptr, i32)",
		"declare i32 @SetEnvironmentVariableA(ptr, ptr)",
		"declare i32 @GetLastError()",
		"declare ptr @GetStdHandle(i32)",
		"declare i32 @SetEndOfFile(ptr)",
	}
	for _, d := range decls {
		b.WriteString(d + "\n")
	}
	b.WriteString("\n")
	// stat constants: 0o40755 = 16877, 0o100666 = 33206, 0o100444 = 33060.
	b.WriteString(`define internal i64 @scute_os_open(ptr %path, i64 %flags) {
entry:
  %readbit = and i64 %flags, 1
  %wantread = icmp ne i64 %readbit, 0
  %writebit = and i64 %flags, 2
  %wantwrite = icmp ne i64 %writebit, 0
  %readmask = select i1 %wantread, i32 -2147483648, i32 0
  %writemask = select i1 %wantwrite, i32 1073741824, i32 0
  %access = or i32 %readmask, %writemask
  %createbit = and i64 %flags, 8
  %create = icmp ne i64 %createbit, 0
  %exclbit = and i64 %flags, 16
  %excl = icmp ne i64 %exclbit, 0
  %truncbit = and i64 %flags, 32
  %trunc = icmp ne i64 %truncbit, 0
  %excl_create = and i1 %create, %excl
  %trunc_create = and i1 %create, %trunc
  %disp_excl = select i1 %excl_create, i32 1, i32 0
  %disp_trunc = select i1 %trunc_create, i32 2, i32 %disp_excl
  %disp_create = select i1 %create, i32 4, i32 3
  %disp = select i1 %create, i32 %disp_trunc, i32 %disp_create
  %handle = call ptr @CreateFileA(ptr %path, i32 %access, i32 3, ptr null, i32 %disp, i32 128, ptr null)
  %hi = ptrtoint ptr %handle to i64
  %invalid = icmp eq i64 %hi, -1
  %result = select i1 %invalid, i64 -1, i64 %hi
  ret i64 %result
}

define internal i64 @scute_os_read(i64 %handle, ptr %buf, i64 %count) {
entry:
  %n32 = trunc i64 %count to i32
  %readp = alloca i32
  store i32 0, ptr %readp
  %h = inttoptr i64 %handle to ptr
  %ok = call i32 @ReadFile(ptr %h, ptr %buf, i32 %n32, ptr %readp, ptr null)
  %failed = icmp eq i32 %ok, 0
  br i1 %failed, label %err, label %done
done:
  %n = load i32, ptr %readp
  %n64 = zext i32 %n to i64
  ret i64 %n64
err:
  ret i64 -1
}

define internal i64 @scute_os_write(i64 %handle, ptr %buf, i64 %count) {
entry:
  %n32 = trunc i64 %count to i32
  %writtenp = alloca i32
  store i32 0, ptr %writtenp
  %h = inttoptr i64 %handle to ptr
  %ok = call i32 @WriteFile(ptr %h, ptr %buf, i32 %n32, ptr %writtenp, ptr null)
  %failed = icmp eq i32 %ok, 0
  br i1 %failed, label %err, label %done
done:
  %n = load i32, ptr %writtenp
  %n64 = zext i32 %n to i64
  ret i64 %n64
err:
  ret i64 -1
}

define internal i64 @scute_os_seek(i64 %handle, i64 %offset, i64 %whence) {
entry:
  %posp = alloca i64
  %h = inttoptr i64 %handle to ptr
  %wh = trunc i64 %whence to i32
  %ok = call i32 @SetFilePointerEx(ptr %h, i64 %offset, ptr %posp, i32 %wh)
  %failed = icmp eq i32 %ok, 0
  br i1 %failed, label %err, label %done
done:
  %pos = load i64, ptr %posp
  ret i64 %pos
err:
  ret i64 -1
}

define internal i64 @scute_os_close(i64 %handle) {
entry:
  %h = inttoptr i64 %handle to ptr
  %ok = call i32 @CloseHandle(ptr %h)
  %failed = icmp eq i32 %ok, 0
  %result = select i1 %failed, i64 -1, i64 0
  ret i64 %result
}

define internal i64 @scute_os_truncate(i64 %handle, i64 %size) {
entry:
  %posp = alloca i64
  %h = inttoptr i64 %handle to ptr
  %seekok = call i32 @SetFilePointerEx(ptr %h, i64 %size, ptr %posp, i32 0)
  %seekfail = icmp eq i32 %seekok, 0
  br i1 %seekfail, label %err, label %trunc
trunc:
  %ok = call i32 @SetEndOfFile(ptr %h)
  %failed = icmp eq i32 %ok, 0
  %result = select i1 %failed, i64 -1, i64 0
  ret i64 %result
err:
  ret i64 -1
}

define internal i64 @scute_os_last_error() {
entry:
  %e = call i32 @GetLastError()
  %e64 = zext i32 %e to i64
  ret i64 %e64
}

define internal i64 @scute_os_std_handle(i64 %which) {
entry:
  %iszero = icmp eq i64 %which, 0
  %isone = icmp eq i64 %which, 1
  %w0 = select i1 %iszero, i32 -10, i32 -12
  %w1 = select i1 %isone, i32 -11, i32 %w0
  %h = call ptr @GetStdHandle(i32 %w1)
  %hi = ptrtoint ptr %h to i64
  ret i64 %hi
}

define internal i64 @scute_os_getcwd(ptr %buf, i64 %size) {
entry:
  %s32 = trunc i64 %size to i32
  %r = call ptr @GetCurrentDirectoryA(i32 %s32, ptr %buf)
  %ri = ptrtoint ptr %r to i64
  %empty = icmp eq i64 %ri, 0
  %result = select i1 %empty, i64 -1, i64 0
  ret i64 %result
}

define internal i64 @scute_os_chdir(ptr %path) {
entry:
  %ok = call i32 @SetCurrentDirectoryA(ptr %path)
  %failed = icmp eq i32 %ok, 0
  %result = select i1 %failed, i64 -1, i64 0
  ret i64 %result
}

define internal i64 @scute_os_mkdir(ptr %path, i64 %mode) {
entry:
  %ok = call i32 @CreateDirectoryA(ptr %path, ptr null)
  %failed = icmp eq i32 %ok, 0
  %result = select i1 %failed, i64 -1, i64 0
  ret i64 %result
}

define internal i64 @scute_os_rmdir(ptr %path) {
entry:
  %ok = call i32 @RemoveDirectoryA(ptr %path)
  %failed = icmp eq i32 %ok, 0
  %result = select i1 %failed, i64 -1, i64 0
  ret i64 %result
}

define internal i64 @scute_os_unlink(ptr %path) {
entry:
  %ok = call i32 @DeleteFileA(ptr %path)
  %failed = icmp eq i32 %ok, 0
  %result = select i1 %failed, i64 -1, i64 0
  ret i64 %result
}

define internal i64 @scute_os_rename(ptr %old, ptr %new, i64 %replace) {
entry:
  %replb = icmp ne i64 %replace, 0
  %flags = select i1 %replb, i32 1, i32 0
  %ok = call i32 @MoveFileExA(ptr %old, ptr %new, i32 %flags)
  %failed = icmp eq i32 %ok, 0
  %result = select i1 %failed, i64 -1, i64 0
  ret i64 %result
}

define internal ptr @scute_os_getenv(ptr %key) {
entry:
  %need = call ptr @GetEnvironmentVariableA(ptr %key, ptr null, i32 0)
  %need64 = ptrtoint ptr %need to i64
  %empty = icmp eq i64 %need64, 0
  br i1 %empty, label %none, label %alloc
alloc:
  %buf = call ptr @scute_alloc(i64 %need64)
  %n32 = trunc i64 %need64 to i32
  %got = call ptr @GetEnvironmentVariableA(ptr %key, ptr %buf, i32 %n32)
  %got64 = ptrtoint ptr %got to i64
  %miss = icmp eq i64 %got64, 0
  br i1 %miss, label %none, label %ok
ok:
  ret ptr %buf
none:
  ret ptr null
}

define internal i64 @scute_os_setenv(ptr %key, ptr %value) {
entry:
  %ok = call i32 @SetEnvironmentVariableA(ptr %key, ptr %value)
  %failed = icmp eq i32 %ok, 0
  %result = select i1 %failed, i64 -1, i64 0
  ret i64 %result
}

define internal i64 @scute_os_unsetenv(ptr %key) {
entry:
  %ok = call i32 @SetEnvironmentVariableA(ptr %key, ptr null)
  %failed = icmp eq i32 %ok, 0
  %result = select i1 %failed, i64 -1, i64 0
  ret i64 %result
}

define internal ptr @scute_os_environ_ptr() {
entry:
  ret ptr null
}

define internal i64 @scute_os_opendir(ptr %path) {
entry:
  %len = call i64 @scute_cstr_bytes(ptr %path)
  %total = add i64 %len, 3
  %pat = call ptr @scute_alloc(i64 %total)
  call void @scute_copy_bytes(ptr %pat, ptr %path, i64 %len)
  %slashp = getelementptr i8, ptr %pat, i64 %len
  store i8 92, ptr %slashp
  %starp = getelementptr i8, ptr %pat, i64 %len
  %staroff = add i64 %len, 1
  %starp2 = getelementptr i8, ptr %pat, i64 %staroff
  store i8 42, ptr %starp2
  %nuloff = add i64 %len, 2
  %nulp = getelementptr i8, ptr %pat, i64 %nuloff
  store i8 0, ptr %nulp
  %state = call ptr @scute_alloc(i64 608)
  %find = getelementptr i8, ptr %state, i64 16
  %handle = call ptr @FindFirstFileA(ptr %pat, ptr %find)
  %hi = ptrtoint ptr %handle to i64
  %invalid = icmp eq i64 %hi, -1
  br i1 %invalid, label %fail, label %ok
ok:
  store i64 %hi, ptr %state
  %flagp = getelementptr i8, ptr %state, i64 8
  store i64 1, ptr %flagp
  %si = ptrtoint ptr %state to i64
  ret i64 %si
fail:
  ret i64 0
}

define internal ptr @scute_os_readdir(i64 %handle) {
entry:
  %state = inttoptr i64 %handle to ptr
  %flagp = getelementptr i8, ptr %state, i64 8
  %flag = load i64, ptr %flagp
  %has = icmp ne i64 %flag, 0
  br i1 %has, label %current, label %next
current:
  store i64 0, ptr %flagp
  br label %return_name
next:
  %h = load i64, ptr %state
  %hp = inttoptr i64 %h to ptr
  %find = getelementptr i8, ptr %state, i64 16
  %ok = call i32 @FindNextFileA(ptr %hp, ptr %find)
  %failed = icmp eq i32 %ok, 0
  br i1 %failed, label %none, label %return_name
return_name:
  %namep = getelementptr i8, ptr %state, i64 60
  ret ptr %namep
none:
  ret ptr null
}

define internal void @scute_os_closedir(i64 %handle) {
entry:
  %state = inttoptr i64 %handle to ptr
  %h = load i64, ptr %state
  %hp = inttoptr i64 %h to ptr
  %r = call i32 @FindClose(ptr %hp)
  ret void
}

define internal i64 @scute_os_stat(ptr %path, ptr %out) {
entry:
  %attrs = call i32 @GetFileAttributesA(ptr %path)
  %invalid = icmp eq i32 %attrs, -1
  br i1 %invalid, label %err, label %ok
ok:
  %isdirbit = and i32 %attrs, 16
  %isdir = icmp ne i32 %isdirbit, 0
  %readonlybit = and i32 %attrs, 1
  %readonly = icmp ne i32 %readonlybit, 0
  %filermode = select i1 %readonly, i64 33060, i64 33206
  %mode = select i1 %isdir, i64 16877, i64 %filermode
  %o0 = getelementptr i64, ptr %out, i64 0
  store i64 %mode, ptr %o0
  %o1 = getelementptr i64, ptr %out, i64 1
  store i64 0, ptr %o1
  %o2 = getelementptr i64, ptr %out, i64 2
  store i64 0, ptr %o2
  %o3 = getelementptr i64, ptr %out, i64 3
  store i64 0, ptr %o3
  %o4 = getelementptr i64, ptr %out, i64 4
  store i64 0, ptr %o4
  %o5 = getelementptr i64, ptr %out, i64 5
  store i64 0, ptr %o5
  %o6 = getelementptr i64, ptr %out, i64 6
  store i64 0, ptr %o6
  %o7 = getelementptr i64, ptr %out, i64 7
  store i64 0, ptr %o7
  %o8 = getelementptr i64, ptr %out, i64 8
  store i64 0, ptr %o8
  %o9 = getelementptr i64, ptr %out, i64 9
  store i64 0, ptr %o9
  br i1 %isdir, label %done, label %size_open
size_open:
  %file = call ptr @CreateFileA(ptr %path, i32 -2147483648, i32 3, ptr null, i32 3, i32 128, ptr null)
  %fi = ptrtoint ptr %file to i64
  %badfile = icmp eq i64 %fi, -1
  br i1 %badfile, label %done, label %size_query
size_query:
  %sizep = alloca i64
  %szok = call i32 @GetFileSizeEx(ptr %file, ptr %sizep)
  %szfail = icmp eq i32 %szok, 0
  br i1 %szfail, label %size_close, label %size_store
size_store:
  %size = load i64, ptr %sizep
  store i64 %size, ptr %o6
  br label %size_close
size_close:
  %closed = call i32 @CloseHandle(ptr %file)
  br label %done
done:
  ret i64 0
err:
  ret i64 -1
}
`)
	b.WriteString(e.windowsStatCleanup())
	_ = fsReadFileUnused
	e.rawText(b.String())
}

const fsReadFileUnused = 0

func (e *emitter) windowsStatCleanup() string { return "" }
