package native_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

func withDir(source, dir string) string {
	return strings.ReplaceAll(source, "__DIR__", strconv.Quote(dir))
}

func TestNativeFileIOBasic(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	dir := t.TempDir()
	run := runNative(t, withDir(`p = __DIR__ + "/data.txt"
f = open(p, "w", encoding="utf-8")
print(f.name == p, f.mode == "w", f.closed, f.encoding)
print(f.write("alpha\nbeta\n"))
print(f.closed)
f.flush()
f.close()
f.close()
print(f.closed)
try:
    f.write("x")
except ValueError as e:
    print("closed", str(e))
with open(p) as f:
    print(f.readline().strip())
    print([line.strip() for line in f])
with open(p, "r", encoding="utf-8") as f:
    print(f.read(3))
    print(repr(f.read()))
with open(p, "a") as f:
    f.write("gamma\n")
with open(p, "rb") as f:
    print(f.read(5), f.tell())
    print(f.seek(0), f.tell())
    print(f.readlines())
with open(p, "r") as f:
    print(next(f).strip())
    print(list(f))
with open(p, "w") as f:
    print(f.writelines(["one\n", "two\n"]))
with open(p, "r") as f:
    print(f.readlines())
`, dir))
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := "True True False utf-8\n" +
		"11\n" +
		"False\n" +
		"True\n" +
		"closed I/O operation on closed file\n" +
		"alpha\n" +
		"['beta']\n" +
		"alp\n" +
		"'ha\\nbeta\\n'\n" +
		"b'alpha' 5\n" +
		"0 0\n" +
		"[b'alpha\\n', b'beta\\n', b'gamma\\n']\n" +
		"alpha\n" +
		"['beta\\n', 'gamma\\n']\n" +
		"None\n" +
		"['one\\n', 'two\\n']\n"
	if run.stdout != want {
		t.Fatalf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

func TestNativeFileIOBinaryAndEncodings(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	dir := t.TempDir()
	run := runNative(t, withDir(`p = __DIR__ + "/bin.dat"
with open(p, "wb") as f:
    print(f.write(b"abcdef"))
    print(f.write(bytearray(b"gh")))
    print(f.truncate(4))
    f.seek(1)
    print(f.write(b"XYZ"))
with open(p, "rb") as f:
    print(f.read(), f.seek(-2, 2), f.read())
u = __DIR__ + "/u.txt"
with open(u, "w", encoding="utf-8") as f:
    f.write("héllo\n")
with open(u, "r", encoding="utf-8") as f:
    print(f.read(2), repr(f.read()))
l = __DIR__ + "/l.txt"
with open(l, "w", encoding="latin-1") as f:
    f.write("café")
with open(l, "rb") as f:
    print(f.read())
with open(l, "r", encoding="latin-1") as f:
    print(f.read())
try:
    with open(__DIR__ + "/a.txt", "w", encoding="ascii") as f:
        f.write("é")
except UnicodeEncodeError:
    print("ascii-error")
with open(__DIR__ + "/invalid.txt", "wb") as f:
    f.write(b"a\xffb")
with open(__DIR__ + "/invalid.txt", "r", encoding="utf-8", errors="replace") as f:
    print(f.read())
with open(__DIR__ + "/crlf.txt", "wb") as f:
    f.write(b"one\r\ntwo\r\n")
with open(__DIR__ + "/crlf.txt", "r") as f:
    print(repr(f.readline()))
    print(list(f))
`, dir))
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := "6\n2\n4\n3\n" +
		"b'aXYZ' 2 b'YZ'\n" +
		"hé 'llo\\n'\n" +
		"b'caf\\xe9'\n" +
		"café\n" +
		"ascii-error\n" +
		"a\ufffdb\n" +
		"'one\\r\\n'\n" +
		"['two\\r\\n']\n"
	if run.stdout != want {
		t.Fatalf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

func TestNativeFileIOErrorsAndModes(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	dir := t.TempDir()
	run := runNative(t, withDir(`p = __DIR__
try:
    open(p + "/missing.txt")
except FileNotFoundError:
    print("missing")
try:
    open(123)
except TypeError:
    print("path-type")
for bad in ["", "z", "rw", "rr", "++", "bt", "rbt", "r++"]:
    try:
        open(p + "/mode.txt", bad)
        print("BAD", bad)
    except ValueError:
        pass
print("modes")
with open(p + "/m.txt", "w") as f:
    pass
try:
    open(p + "/m.txt", "x")
except FileExistsError:
    print("exists")
try:
    open(p + "/m.txt", "w", encoding="nope")
except LookupError:
    print("encoding")
try:
    open(p + "/m.txt", "wb", encoding="utf-8")
except ValueError:
    print("binenc")
try:
    open(p, "r")
except IsADirectoryError:
    print("isdir")
try:
    open(p, "w")
except IsADirectoryError:
    print("isdirw")
with open(p + "/m.txt", "r") as f:
    try:
        f.write("x")
    except ValueError as e:
        print("notwritable", str(e))
with open(p + "/m.txt", "w") as f:
    try:
        f.read()
    except ValueError as e:
        print("notreadable", str(e))
with open(p + "/m.txt", "w") as f:
    f.write("x")
    gone = f
try:
    print("x", file=gone)
except ValueError as e:
    print("printclosed", str(e))
`, dir))
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := "missing\npath-type\nmodes\nexists\nencoding\nbinenc\nisdir\nisdirw\n" +
		"notwritable not writable\n" +
		"notreadable not readable\n" +
		"printclosed I/O operation on closed file\n"
	if run.stdout != want {
		t.Fatalf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}

	// Unsupported compile-time keyword forms reject explicitly.
	driver := compiler.New()
	for _, tc := range []struct{ source, want string }{
		{"open('x', newline='')\n", "keyword argument"},
		{"open('x', buffering=0)\n", "buffering"},
		{"print(1, bad=2)\n", "keyword argument"},
	} {
		res, err := driver.Compile(context.Background(), compiler.Options{Filename: "reject.py", Source: []byte(tc.source)})
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		artifact, buildErr := native.Compile(context.Background(), res.IR, native.Options{})
		if artifact.TempDir != "" {
			t.Cleanup(func() { os.RemoveAll(artifact.TempDir) })
		}
		if buildErr == nil || !compiler.IsUnsupported(buildErr) || !strings.Contains(buildErr.Error(), tc.want) {
			t.Fatalf("%q: build error = %v, want unsupported containing %q", tc.source, buildErr, tc.want)
		}
	}
}

func TestNativeFileIOContextManagerAndPrintTargets(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	dir := t.TempDir()
	source := withDir(`import sys
p = __DIR__ + "/ctx.txt"
try:
    with open(p, "w") as f:
        f.write("data")
        raise RuntimeError("boom")
except RuntimeError:
    print("caught", f.closed)
with open(p, "w") as f:
    print(f.__enter__() is f, f.__exit__(None, None, None), f.closed)
print("a", "b", sep="|", end="!\n")
print("flush", flush=True)
sys.stdout.write("raw\n")
sys.stdout.flush()
print(sys.stdout.closed, sys.stderr.closed, sys.stdout.encoding, sys.stdout.mode)
sys.stderr.write("toerr\n")
class Sink:
    def __init__(self):
        self.parts = []
        self.flushed = False
    def write(self, s):
        self.parts.append(s)
    def flush(self):
        self.flushed = True
s = Sink()
print("x", "y", sep=",", end=";", file=s, flush=True)
print("".join(s.parts), s.flushed)
out = __DIR__ + "/out.txt"
with open(out, "w") as f:
    print("target", 7, sep="-", end="!\n", file=f, flush=True)
with open(out) as f:
    print(f.read().strip())
print("none-target", end="\n", file=None)
`, dir)
	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	wantOut := "caught True\n" +
		"True False True\n" +
		"a|b!\n" +
		"flush\n" +
		"raw\n" +
		"False False utf-8 w\n" +
		"x,y; True\n" +
		"target-7!\n" +
		"none-target\n"
	if run.stdout != wantOut {
		t.Fatalf("stdout mismatch\n got: %q\nwant: %q", run.stdout, wantOut)
	}
	if run.stderr != "toerr\n" {
		t.Fatalf("stderr = %q, want %q", run.stderr, "toerr\n")
	}
}

func TestFileIOCrossCompileReportsMissingPlatformRuntime(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	res, err := compiler.New().Compile(context.Background(), compiler.Options{
		Filename: "crossio.py",
		Source:   []byte("f = open('/tmp/cross_scute.txt', 'w')\nf.write('x')\nf.close()\n"),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	_, buildErr := native.Compile(context.Background(), res.IR, native.Options{
		Output: filepath.Join(t.TempDir(), "prog"),
		Target: "linux/amd64",
	})
	if buildErr == nil {
		t.Fatal("cross-compiling file I/O to linux/amd64 unexpectedly succeeded")
	}
	if !strings.Contains(buildErr.Error(), "needs platform C runtime symbols") {
		t.Fatalf("error = %v, want a clear platform runtime message", buildErr)
	}
}

func TestNativeBuiltBinarySysArgv(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	res, err := compiler.New().Compile(ctx, compiler.Options{
		Filename: "argv.py",
		Source:   []byte("import sys\nprint(len(sys.argv), sys.argv[1:], sys.argv[0].endswith('argvprog'))\n"),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	output := filepath.Join(t.TempDir(), "argvprog")
	artifact, err := native.Compile(ctx, res.IR, native.Options{Output: output})
	if err != nil {
		t.Fatalf("native.Compile: %v", err)
	}
	cmd := exec.CommandContext(ctx, artifact.Path, "one", "--two", "three")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("running binary: %v\n%s", err, out)
	}
	want := "4 ['one', '--two', 'three'] True\n"
	if string(out) != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}
