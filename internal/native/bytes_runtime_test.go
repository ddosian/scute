package native_test

import (
	"strings"
	"testing"
)

func TestNativeBytes(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "literals repr len truth",
			source: `print(b"abc", b"", b"a\x00b", len(b"a\x00b"))
print(bool(b""), bool(b"\x00"), bool(bytearray()), bool(bytearray([0])))
print(repr(b"a'b"), repr(b'a"b'), repr(b"a'\"b"), repr(b"\t\n\r\\\x00\x7f\xff"))
print(str(b"abc"), str(bytearray(b"x")))
print(f"{b'ab'}", f"{bytearray(b'cd')!r}")
`,
			want: "b'abc' b'' b'a\\x00b' 3\n" +
				"False True False True\n" +
				"b\"a'b\" b'a\"b' b'a\\'\"b' b'\\t\\n\\r\\\\\\x00\\x7f\\xff'\n" +
				"b'abc' bytearray(b'x')\n" +
				"b'ab' bytearray(b'cd')\n",
		},
		{
			name: "index slicing iteration unpacking",
			source: `b = b"abcdef"
print(b[0], b[-1], b[1:4], b[::-1], b[::2], b[4:1:-1], type(b[1:4]))
ba = bytearray(b"abcdef")
print(ba[0], ba[-1], ba[1:4], ba[::-1], type(ba[1:4]))
for x in b"abc":
    print(x)
print(list(b"abc"), tuple(bytearray(b"de")))
x, y, z = b"abc"
print(x, y, z)
a, *rest = b"wxyz"
print(a, rest)
`,
			want: "97 102 b'bcd' b'fedcba' b'ace' b'edc' <class 'bytes'>\n" +
				"97 102 bytearray(b'bcd') bytearray(b'fedcba') <class 'bytearray'>\n" +
				"97\n98\n99\n" +
				"[97, 98, 99] (100, 101)\n" +
				"97 98 99\n" +
				"119 [120, 121, 122]\n",
		},
		{
			name: "equality ordering",
			source: `print(b"a" == b"a", b"a" == bytearray(b"a"), bytearray(b"a") == b"a", b"a" != b"b", b"a" == "a", b"a" != "a")
print(b"a" < b"b", b"ab" < b"a", b"a" <= b"a", b"a" > b"\x00", b"a" >= b"b")
print(bytearray(b"abc") < bytearray(b"abd"))
print(sorted([b"b", b"a", b"aa"]))
print(b"a" == [97], b"" == bytearray())
try:
    print(b"a" < "a")
except TypeError:
    print("TypeError")
`,
			want: "True True True True False True\n" +
				"True False True True False\n" +
				"True\n" +
				"[b'a', b'aa', b'b']\n" +
				"False True\n" +
				"TypeError\n",
		},
		{
			name: "concat repeat in-place",
			source: `print(b"a" + b"b", bytearray(b"a") + b"b", b"a" + bytearray(b"b"), bytearray(b"a") + bytearray(b"b"))
print(b"ab" * 3, 3 * b"ab", bytearray(b"ab") * 2, 2 * bytearray(b"ab"))
print(b"" * 5, b"x" * 0, bytearray(b"x") * -1)
ba = bytearray(b"a")
alias = ba
ba += b"bc"
ba += bytearray(b"d")
print(ba, alias, ba is alias)
`,
			want: "b'ab' bytearray(b'ab') b'ab' bytearray(b'ab')\n" +
				"b'ababab' b'ababab' bytearray(b'abab') bytearray(b'abab')\n" +
				"b'' b'' bytearray(b'')\n" +
				"bytearray(b'abcd') bytearray(b'abcd') True\n",
		},
		{
			name: "membership",
			source: `print(97 in b"abc", 98 in b"abc")
print(b"bc" in b"abc", b"" in b"abc", bytearray(b"bc") in b"abc", b"bc" in bytearray(b"abc"))
print(97 in bytearray(b"abc"), b"x" not in b"abc")
print(1 in b"\x01")
`,
			want: "True True\n" +
				"True True True True\n" +
				"True True\n" +
				"True\n",
		},
		{
			name: "conversion builtins",
			source: `print(bytes(), bytearray(), bytes(3), bytearray(3), bytes(b"ab"), bytes(bytearray(b"ab")), bytearray(b"ab"), bytearray(bytearray(b"ab")))
print(bytes([1, 2, 255]), bytearray([0, 255]), bytes(range(3)), bytearray((1, 2)))
print(bytes("café", "utf-8"), bytes("abc", "ascii"), bytes("é", "latin-1"))
print(bytearray("ab", "ascii"), bytearray("é", "latin-1"))
`,
			want: "b'' bytearray(b'') b'\\x00\\x00\\x00' bytearray(b'\\x00\\x00\\x00') b'ab' b'ab' bytearray(b'ab') bytearray(b'ab')\n" +
				"b'\\x01\\x02\\xff' bytearray(b'\\x00\\xff') b'\\x00\\x01\\x02' bytearray(b'\\x01\\x02')\n" +
				"b'caf\\xc3\\xa9' b'abc' b'\\xe9'\n" +
				"bytearray(b'ab') bytearray(b'\\xe9')\n",
		},
		{
			name: "codecs",
			source: `print("abc".encode(), "abc".encode("utf-8"), "héllo".encode("utf-8"), "abc".encode("ascii"), "é".encode("latin-1"))
print(b"abc".decode(), b"h\xc3\xa9llo".decode(), b"\xe9".decode("latin-1"), b"abc".decode("ascii"))
print(b"\xe9".decode("latin-1").encode("utf-8"))
print("é".encode("ascii", "ignore"), "é".encode("ascii", "replace"), "é".encode("latin-1"))
print(b"\xffa".decode("ascii", "ignore"), b"\xffa".decode("ascii", "replace"))
print(b"\xffa".decode("utf-8", "ignore"), b"\xffa".decode("utf-8", "replace"))
print(bytearray(b"hi").decode())
print("é".encode("latin-1").decode("latin-1"))
print("abc".encode("UTF-8"), "é".encode("latin_1"))
print("中😀é".encode("utf-8").decode(), len("中😀é".encode("utf-8")), b"\xe4\xb8\xad".decode())
`,
			want: "b'abc' b'abc' b'h\\xc3\\xa9llo' b'abc' b'\\xe9'\n" +
				"abc héllo é abc\n" +
				"b'\\xc3\\xa9'\n" +
				"b'' b'?' b'\\xe9'\n" +
				"a \ufffda\n" +
				"a \ufffda\n" +
				"hi\n" +
				"é\n" +
				"b'abc' b'\\xe9'\n" +
				"中😀é 9 中\n",
		},
		{
			name: "bytes methods",
			source: `print(b"abc".count(b"b"), b"abc".count(97), b"abc".count(b""), b"".count(b""))
print(b"abcabc".find(b"bc"), b"abc".find(b"z"), b"abc".find(b""))
print(b"abc".startswith(b"ab"), b"abc".endswith(b"bc"), b"abc".startswith(b"x"))
print(b"abc".upper(), b"ABC".lower(), b"  hi \t".strip())
print(b"a-b-c".split(b"-"), b"a  b\tc".split())
print(b",".join([b"a", b"b", bytearray(b"c")]))
print(bytearray(b",").join([b"a", b"b"]))
print(b"abc".replace(b"b", b"XY"), b"aaa".replace(b"aa", b"X"), b"ab".replace(b"", b"-"))
print(b"abc".hex())
print(bytearray(b"abc").split(b"b"))
`,
			want: "1 1 4 1\n" +
				"1 -1 0\n" +
				"True True False\n" +
				"b'ABC' b'abc' b'hi'\n" +
				"[b'a', b'b', b'c'] [b'a', b'b', b'c']\n" +
				"b'a,b,c'\n" +
				"bytearray(b'a,b')\n" +
				"b'aXYc' b'Xa' b'-a-b-'\n" +
				"616263\n" +
				"[bytearray(b'a'), bytearray(b'c')]\n",
		},
		{
			name: "bytearray methods and mutation",
			source: `ba = bytearray(b"abc")
alias = ba
ba.append(100)
print(ba, alias)
ba.extend(b"ef")
ba.extend([103, 104])
ba.extend(bytearray(b"ij"))
ba.extend(range(107, 109))
print(ba, alias)
print(ba.pop(), ba.pop(0), ba)
ba.insert(0, 65)
ba.insert(-1, 90)
ba.insert(100, 33)
print(ba)
ba.remove(98)
print(ba)
ba.reverse()
print(ba)
cp = ba.copy()
cp.append(1)
print(ba, cp)
ba.clear()
print(ba, alias, len(ba))
ba2 = bytearray(b"abcdef")
ba2[1] = 66
ba2[-1] = 67
print(ba2)
ba2[1:3] = b"XYZW"
print(ba2)
ba2[::2] = b"1234"
print(ba2)
del ba2[1]
print(ba2)
del ba2[1:3]
print(ba2)
`,
			want: "bytearray(b'abcd') bytearray(b'abcd')\n" +
				"bytearray(b'abcdefghijkl') bytearray(b'abcdefghijkl')\n" +
				"108 97 bytearray(b'bcdefghijk')\n" +
				"bytearray(b'AbcdefghijZk!')\n" +
				"bytearray(b'AcdefghijZk!')\n" +
				"bytearray(b'!kZjihgfedcA')\n" +
				"bytearray(b'!kZjihgfedcA') bytearray(b'!kZjihgfedcA\\x01')\n" +
				"bytearray(b'') bytearray(b'') 0\n" +
				"bytearray(b'aBcdeC')\n" +
				"bytearray(b'aXYZWdeC')\n" +
				"bytearray(b'1X2Z3d4C')\n" +
				"bytearray(b'12Z3d4C')\n" +
				"bytearray(b'13d4C')\n",
		},
		{
			name: "type objects dict set",
			source: `print(type(b"") is bytes, type(bytearray()) is bytearray, isinstance(b"", bytes), isinstance(bytearray(), bytearray), isinstance(b"", (str, bytes)), bytes.__name__, bytearray.__name__)
print(issubclass(bytes, bytes))
d = {b"a": 1}
print(d[b"a"], b"b" in d)
d[b"b"] = 2
print(len(d), sorted(d.keys()))
s = {b"x", b"y", b"x"}
print(len(s), b"x" in s)
`,
			want: "True True True True True bytes bytearray\n" +
				"True\n" +
				"1 False\n" +
				"2 [b'a', b'b']\n" +
				"2 True\n",
		},
		{
			name: "nul and mutation edge cases",
			source: `b = b"a\x00b\x00c"
print(len(b), b[1], b[1:4], b[::-1])
print(b.find(b"\x00b"), b.find(b"\x00z"), b.count(b"\x00"), 0 in b)
print(b.split(b"\x00"))
print(b.replace(b"\x00", b"-"), b.replace(b"", b"."))
print(b.upper(), b.lower(), b.strip())
print(b.index(b"b"), b.index(98))
try:
    b.index(b"z")
except ValueError:
    print("missing")
s = bytearray(b"abcdef")
sl = s[1:4]
sl[0] = 90
print(s, sl)
s[1:1] = b"XX"
print(s)
s[1:3] = b""
print(s)
del s[0:2]
print(s)
s = bytearray(b"ab")
s.extend(s)
print(s)
s = bytearray(b"ab")
s += s
print(s)
s = bytearray(b"abc")
s[0] = True
print(s)
s = bytearray(b"abc")
print(s.pop(-1), s)
print(bytearray(b"abc").hex())
print(b",".join([]))
print(b"".split(), b"".split(b","))
print("abc".encode("utf-8", "ignore"), bytearray("é", "ascii", "replace"))
print(b"\xc3".decode("utf-8", "replace"))
try:
    b"\xc3".decode("utf-8")
except UnicodeDecodeError:
    print("bad-utf8")
print("hello".encode("latin-1", "replace"))
print(bytearray(b"abc").index(b"b"), bytearray(b"abc").index(99))
`,
			want: "5 0 b'\\x00b\\x00' b'c\\x00b\\x00a'\n" +
				"1 -1 2 True\n" +
				"[b'a', b'b', b'c']\n" +
				"b'a-b-c' b'.a.\\x00.b.\\x00.c.'\n" +
				"b'A\\x00B\\x00C' b'a\\x00b\\x00c' b'a\\x00b\\x00c'\n" +
				"2 2\n" +
				"missing\n" +
				"bytearray(b'abcdef') bytearray(b'Zcd')\n" +
				"bytearray(b'aXXbcdef')\n" +
				"bytearray(b'abcdef')\n" +
				"bytearray(b'cdef')\n" +
				"bytearray(b'abab')\n" +
				"bytearray(b'abab')\n" +
				"bytearray(b'\\x01bc')\n" +
				"99 bytearray(b'ab')\n" +
				"616263\n" +
				"b''\n" +
				"[] [b'']\n" +
				"b'abc' bytearray(b'?')\n" +
				"\ufffd\n" +
				"bad-utf8\n" +
				"b'hello'\n" +
				"1 2\n",
		},
		{
			name: "catchable errors",
			source: `cases = []
try:
    b"abc"[5]
except IndexError:
    cases.append("index")
try:
    b"abc"["a"]
except TypeError:
    cases.append("index-type")
try:
    b"a" + "b"
except TypeError:
    cases.append("concat-type")
try:
    b"a" * "b"
except TypeError:
    cases.append("repeat-type")
try:
    300 in b"abc"
except ValueError:
    cases.append("member-range")
try:
    "x" in b"abc"
except TypeError:
    cases.append("member-type")
try:
    bytes(-1)
except ValueError:
    cases.append("neg-count")
try:
    bytes("a")
except TypeError:
    cases.append("str-no-enc")
try:
    bytes(3, "utf-8")
except TypeError:
    cases.append("int-enc")
try:
    bytes([256])
except ValueError:
    cases.append("iter-range")
try:
    bytes(["a"])
except TypeError:
    cases.append("iter-type")
try:
    bytearray().append(256)
except ValueError:
    cases.append("append-range")
try:
    bytearray().append("a")
except TypeError:
    cases.append("append-type")
try:
    bytearray().pop()
except IndexError:
    cases.append("pop-empty")
try:
    bytearray(b"a").pop(3)
except IndexError:
    cases.append("pop-range")
try:
    b"a"[0] = 1
except TypeError:
    cases.append("bytes-assign")
try:
    b"a"[0:1] = b"x"
except TypeError:
    cases.append("bytes-slice-assign")
try:
    del b"a"[0]
except TypeError:
    cases.append("bytes-delete")
try:
    b"\xff".decode()
except UnicodeDecodeError:
    cases.append("utf8-decode")
try:
    "é".encode("ascii")
except UnicodeEncodeError:
    cases.append("ascii-encode")
try:
    b"a".decode("nope")
except LookupError:
    cases.append("unknown-enc")
try:
    b"a".decode("utf-8", "nope")
except LookupError:
    cases.append("unknown-err")
try:
    {bytearray(b"a"): 1}
except TypeError:
    cases.append("unhashable")
print(cases)
`,
			want: "['index', 'index-type', 'concat-type', 'repeat-type', 'member-range', 'member-type', 'neg-count', 'str-no-enc', 'int-enc', 'iter-range', 'iter-type', 'append-range', 'append-type', 'pop-empty', 'pop-range', 'bytes-assign', 'bytes-slice-assign', 'bytes-delete', 'utf8-decode', 'ascii-encode', 'unknown-enc', 'unknown-err', 'unhashable']\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status != 0 {
				t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, test.want)
			}
		})
	}
}

func TestNativeBytesUncaughtErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{name: "index out of range", source: "print(b\"abc\"[9])\n", message: "IndexError: bytes index out of range"},
		{name: "bytearray index out of range", source: "print(bytearray(b\"abc\")[9])\n", message: "IndexError: bytearray index out of range"},
		{name: "order incompatible", source: "print(b\"a\" < \"a\")\n", message: "TypeError: unorderable types"},
		{name: "split empty separator", source: "print(b\"a\".split(b\"\"))\n", message: "ValueError: empty separator"},
		{name: "join non-bytes", source: "print(b\",\".join([1]))\n", message: "TypeError: join() argument must be an iterable of bytes-like objects"},
		{name: "bytearray pop empty", source: "print(bytearray().pop())\n", message: "IndexError: pop from empty bytearray"},
		{name: "bytearray remove missing", source: "bytearray(b\"a\").remove(98)\n", message: "ValueError: bytearray.remove(x): x not found"},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status == 0 {
				t.Fatalf("program succeeded, stdout: %q", run.stdout)
			}
			if !strings.Contains(run.stderr, test.message) {
				t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
			}
		})
	}
}
