package native_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ddosian/scute/internal/compiler"
)

func runNativeInput(t *testing.T, source, input string) nativeRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var stdout, stderr bytes.Buffer
	driver := compiler.New()
	res, err := driver.Run(ctx, compiler.Options{
		Filename: "runtime.py",
		Source:   []byte(source),
	}, strings.NewReader(input), &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run: %v (stderr: %s)", err, stderr.String())
	}
	return nativeRun{stdout: stdout.String(), stderr: stderr.String(), status: res.ExitStatus}
}

func TestNativeOSFilesystemAndEnvironment(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	dir := t.TempDir()
	run := runNative(t, withDir(`import os
from os import getcwd as cwd
base = __DIR__
sub = base + "/sub"
try:
    os.rmdir(sub)
except OSError:
    pass
try:
    os.remove(sub)
except OSError:
    pass
os.mkdir(sub)
print(os.listdir(sub))
old = os.getcwd()
os.chdir(sub)
print(len(cwd()) > 0, cwd() == os.getcwd(), os.getenv("SCUTE_TEST_DEFAULT", "d"))
with open("in.txt", "w") as f:
    f.write("123")
print(os.listdir("."))
os.chdir(old)
p = sub + "/in.txt"
st = os.stat(p)
print(st.st_size, st[6], st.st_mode == 0o100644, st.st_nlink > 0, st.st_mtime > 0, st[-1] == st.st_ctime)
print(str(st).startswith("os.stat_result("))
os.rename(p, sub + "/r.txt")
os.replace(sub + "/r.txt", sub + "/q.txt")
print(os.listdir(sub))
os.remove(sub + "/q.txt")
print(os.listdir(sub))
with open(sub + "/u.txt", "w") as f:
    f.write("u")
os.unlink(sub + "/u.txt")
os.rmdir(sub)
print("rmdir-ok")
try:
    os.listdir(sub)
except FileNotFoundError:
    print("listdir-missing")
try:
    os.chdir(sub)
except FileNotFoundError:
    print("chdir-missing")
os.mkdir(base + "/sub2", mode=0o755)
os.rmdir(base + "/sub2")
print("mkdir-kw")
os.environ["SCUTE_ENV_A"] = "one"
print(os.getenv("SCUTE_ENV_A"), os.environ.get("SCUTE_ENV_A"), os.environ["SCUTE_ENV_A"])
os.putenv("SCUTE_ENV_B", "two")
print(os.getenv("SCUTE_ENV_B"), "SCUTE_ENV_B" in os.environ)
os.unsetenv("SCUTE_ENV_B")
print(os.getenv("SCUTE_ENV_B", default="gone"), "SCUTE_ENV_B" in os.environ)
f = os.getcwd
print(f() == os.getcwd())
try:
    os.stat(base + "/missing")
except FileNotFoundError:
    print("stat-missing")
try:
    os.mkdir(123)
except TypeError:
    print("type-err")
try:
    os.getenv(123)
except TypeError:
    print("getenv-type")
`, dir))
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := "[]\n" +
		"True True d\n" +
		"['in.txt']\n" +
		"3 3 True True True True\n" +
		"True\n" +
		"['q.txt']\n" +
		"[]\n" +
		"rmdir-ok\n" +
		"listdir-missing\n" +
		"chdir-missing\n" +
		"mkdir-kw\n" +
		"one one one\n" +
		"two True\n" +
		"gone False\n" +
		"True\n" +
		"stat-missing\n" +
		"type-err\n" +
		"getenv-type\n"
	if run.stdout != want {
		t.Fatalf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

func TestNativeOSStatAttributeAndIndexErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	dir := t.TempDir()
	run := runNative(t, withDir(`import os
p = __DIR__ + "/s.txt"
with open(p, "w") as f:
    f.write("abc")
st = os.stat(p)
print(st.st_mode, st.st_ino > 0, st.st_dev >= 0, st.st_nlink > 0, st.st_size, st.st_atime > 0, st.st_mtime > 0, st.st_ctime > 0)
print(st[0] == st.st_mode, st[6] == st.st_size, st[-4] == st.st_size)
try:
    print(st[10])
except IndexError:
    print("index")
try:
    print(st.nope)
except AttributeError:
    print("attr")
`, dir))
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := "33188 True True True 3 True True True\n" +
		"True True True\n" +
		"index\n" +
		"attr\n"
	if run.stdout != want {
		t.Fatalf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

func TestNativeSysStreamsAndStdin(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	run := runNativeInput(t, `import sys
print(sys.stdin.closed, sys.stdout.closed, sys.stderr.closed)
print("line", sys.stdin.readline().strip())
print("rest", repr(sys.stdin.read()))
sys.stdout.write("out\n")
sys.stdout.flush()
sys.stderr.write("err\n")
`, "first\nsecond\nthird\n")
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	wantOut := "False False False\nline first\nrest 'second\\nthird\\n'\nout\n"
	if run.stdout != wantOut {
		t.Fatalf("stdout = %q, want %q", run.stdout, wantOut)
	}
	if run.stderr != "err\n" {
		t.Fatalf("stderr = %q, want %q", run.stderr, "err\n")
	}
}

func TestNativeExtendedTime(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	run := runNative(t, `import time
a = time.monotonic_ns()
time.sleep(0.02)
b = time.monotonic_ns()
print(b > a, time.time_ns() > 0, time.perf_counter_ns() > 0)
print(time.monotonic() >= 0.0, time.perf_counter() >= 0.0)
time.sleep(0)
time.sleep(-1)
print("slept")
`)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := "True True True\nTrue True\nslept\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q", run.stdout, want)
	}
}
