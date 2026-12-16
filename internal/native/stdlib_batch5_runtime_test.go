package native_test

import (
	"testing"
)

func TestNativeStdlibBatch5IOAndCSV(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	run := runNative(t, `import io
import csv

s = io.StringIO("alpha\nbeta\n")
print(s.readline(), repr(s.read()))
out = io.StringIO()
print(out.write("x"), out.write("yz"), out.getvalue())
out.seek(1)
out.write("Z")
print(out.getvalue(), out.tell(), out.read(), out.closed)
out.close()
print(out.closed)
try:
    out.write("no")
except ValueError:
    print("closed write")

b = io.BytesIO(b"abc")
print(b.read(1), b.read(), b.getvalue())
print(b.write(b"XY"), b.getvalue())
b.seek(1)
print(b.read(2))
b.truncate(2)
print(b.getvalue())

rows = list(csv.reader(io.StringIO('a,"b,c"\n1,"say ""hi"""\n')))
print(rows)
buf = io.StringIO()
w = csv.writer(buf, lineterminator="\n")
print(w.writerow(["x", "y,z"]))
print(w.writerow([1, "plain"]))
print(repr(buf.getvalue()))
dr = csv.DictReader(io.StringIO("name,age\nada,36\nbob,40\n"))
for row in dr:
    print(row)
dwbuf = io.StringIO()
dw = csv.DictWriter(dwbuf, ["k", "v"], lineterminator="\n")
dw.writeheader()
dw.writerow({"k": "a", "v": "b"})
print(repr(dwbuf.getvalue()))
half = io.StringIO("a,b\nc\n")
for row in csv.DictReader(half):
    print(row)
`)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := "alpha\n 'beta\\n'\n1 2 xyz\nxZz 2 z False\nTrue\nclosed write\n" +
		"b'a' b'bc' b'abc'\n" +
		"2 b'abcXY'\n" +
		"b'bc'\n" +
		"b'ab'\n" +
		"[['a', 'b,c'], ['1', 'say \"hi\"']]\n" +
		"8\n" +
		"8\n" +
		"'x,\"y,z\"\\n1,plain\\n'\n" +
		"{'name': 'ada', 'age': '36'}\n" +
		"{'name': 'bob', 'age': '40'}\n" +
		"'k,v\\na,b\\n'\n" +
		"{'a': 'c', 'b': None}\n"
	if run.stdout != want {
		t.Fatalf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

func TestNativeStdlibBatch5OSPathAndJSONFiles(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	dir := t.TempDir()
	run := runNative(t, withDir(`import os
import os.path
from os.path import join, basename, dirname, splitext, normpath, exists, isfile, isdir
import json
import pathlib

base = __DIR__
print(join("a", "b"), join("/a", "/b"), join("", "x"))
print(basename("/a/b.txt"), dirname("/a/b.txt"), splitext("/a/b.tar.gz"))
print(normpath("/a/./b/../c//d"), normpath("//a//b"), normpath(""))
print(os.path.commonprefix(["abc", "abd", "ab"]))
print(os.path.abspath(".") == os.getcwd())
print(exists(base), isdir(base), isfile(base), exists(base + "/missing"))

p = pathlib.Path(base) / "data.json"
p.write_text(json.dumps({"a": [1, True, None], "s": "x"}))
print(p.exists(), p.is_file(), p.is_dir(), p.suffix)
print(json.loads(p.read_text())["a"])
with open(str(p), "w") as handle:
    json.dump({"k": [1, 2, 3]}, handle, sort_keys=True)
with open(str(p)) as handle:
    print(json.load(handle))
raw = p.parent / "raw.bin"
raw.write_bytes(b"abc\x00def")
print(raw.read_bytes(), raw.stat().st_size)
print(sorted([child.name for child in pathlib.Path(base).iterdir()]))
sub = pathlib.Path(base) / "nested" / "deep"
sub.mkdir(parents=True)
(sub / "f.txt").write_text("hello")
print((sub / "f.txt").read_text())
print(sorted([p.name for p in pathlib.Path(base).rglob("*.txt")]))
print(pathlib.Path(base).joinpath("x", "y").as_posix().endswith("/x/y"))
print(p.absolute().is_absolute(), p.resolve().is_absolute())
moved = p.parent / "moved.json"
p.rename(moved)
print(moved.exists(), p.exists())
moved.unlink()
(sub / "f.txt").unlink()
sub.rmdir()
(sub.parent).rmdir()
raw.unlink()
print("cleaned")
`, dir))
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	want := "a/b /b x\n" +
		"b.txt /a ('/a/b.tar', '.gz')\n" +
		"/a/c/d //a/b .\n" +
		"ab\n" +
		"True\n" +
		"True True False False\n" +
		"True True False .json\n" +
		"[1, True, None]\n" +
		"{'k': [1, 2, 3]}\n" +
		"b'abc\\x00def' 7\n" +
		"['data.json', 'raw.bin']\n" +
		"hello\n" +
		"['f.txt']\n" +
		"True\n" +
		"True True\n" +
		"True False\n" +
		"cleaned\n"
	if run.stdout != want {
		t.Fatalf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}
