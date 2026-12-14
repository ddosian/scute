package native_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
)

// TestNativePureStdlibBatch3Modules checks that the P11.03 batch-3 modules
// are found as built-in modules without a local file and that their documented
// surface runs with CPython 3.12 results.
func TestNativePureStdlibBatch3Modules(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import bisect
import heapq
import string
import textwrap
import statistics

data = [1, 3, 3, 5, 8]
print(bisect.bisect_left(data, 3), bisect.bisect_right(data, 3))
print(bisect.bisect_left(data, 3, 2, 4), bisect.bisect_right(data, 3, 2, 4))
words = ["a", "bb", "bbb", "cccc"]
print(bisect.bisect_left(words, 3, key=lambda s: len(s)), bisect.bisect_right(words, 3, key=lambda s: len(s)))
a = [1, 2, 2, 4]
bisect.insort_left(a, 2)
bisect.insort(a, 2)
print(a)
a2 = ["a", "ccc"]
bisect.insort(a2, "bb", key=lambda s: len(s))
print(a2)

h = []
for x in [5, 1, 3, 2, 4, 1]:
    heapq.heappush(h, x)
print(h)
print([heapq.heappop(h) for _ in range(len(h))])
h = [3, 1, 4, 1, 5, 9, 2, 6]
heapq.heapify(h)
print(h)
print(heapq.heappushpop(h, 0), h)
print(heapq.heappushpop(h, 100), h)
print(heapq.heapreplace(h, 0), h)
print(heapq.nsmallest(3, [5, 1, 4, 2, 3]))
print(heapq.nlargest(3, [5, 1, 4, 2, 3]))
print(heapq.nsmallest(3, ["aa", "bb", "c", "dd"], key=lambda s: len(s)))
print(heapq.nlargest(3, ["aa", "bb", "c", "dd"], key=lambda s: len(s)))
print(list(heapq.merge([1, 3, 5], [2, 4, 6])))
print(list(heapq.merge([1, 3], [2, 4], reverse=True)))
print(list(heapq.merge(["aa", "ccc"], ["b"], key=lambda s: len(s))))

print(string.whitespace == " \t\n\r\x0b\x0c")
print(string.ascii_letters == string.ascii_lowercase + string.ascii_uppercase)
print(string.digits, string.octdigits, string.hexdigits)
print(string.punctuation == "!\"#$%&'()*+,-./:;<=>?@[\\]^_" + "\x60" + "{|}~")
print(string.printable == string.digits + string.ascii_letters + string.punctuation + string.whitespace)
print(string.capwords("hello  world"))
print(string.capwords(" aBc  dEf "))
print(string.capwords("a,b,c", ","))

print(textwrap.wrap("Hello there -- you goof-ball, use the -b option!", 12))
print(textwrap.fill("Hello there -- you goof-ball, use the -b option!", 13))
print(repr(textwrap.shorten("Hello  world!", width=12)))
print(repr(textwrap.shorten("Hello  world!", width=11)))
print(repr(textwrap.dedent("    a\n      b\n    \n    c\n")))
print(repr(textwrap.indent("a\n\n  b\n", "> ")))
print(repr(textwrap.wrap("Hello there", 10, initial_indent="> ", subsequent_indent="..")))
print(repr(textwrap.wrap("hello world again", 8, max_lines=2, placeholder=" ...")))

print(statistics.mean([1, 2, 3, 4]))
print(statistics.mean([1, 2, 3]))
print(statistics.mean([True, False]))
print(statistics.fmean([0.1, 0.2, 0.3]))
print(statistics.median([1, 2, 3, 4]), statistics.median([1, 3, 5]))
print(statistics.median_low([1, 2, 3, 4]), statistics.median_high([1, 2, 3, 4]))
print(statistics.mode([1, 2, 2, 3]), statistics.mode(["red", "blue", "blue", "red"]))
print(statistics.multimode([1, 1, 2, 2, 3]))
print(statistics.pvariance([1, 2, 3]))
print(statistics.variance([1, 2, 3, 4]))
print(statistics.pstdev([1, 2, 3]))
print(statistics.stdev([1, 2, 3, 4]))
print(statistics.variance([1e50, 1, -1e50]))
print(statistics.pstdev([2, 3, 5, 7, 11]))
`)
	want := strings.Join([]string{
		"1 3",
		"2 3",
		"2 3",
		"[1, 2, 2, 2, 2, 4]",
		"['a', 'bb', 'ccc']",
		"[1, 2, 1, 5, 4, 3]",
		"[1, 1, 2, 3, 4, 5]",
		"[1, 1, 2, 3, 5, 9, 4, 6]",
		"0 [1, 1, 2, 3, 5, 9, 4, 6]",
		"1 [1, 3, 2, 6, 5, 9, 4, 100]",
		"1 [0, 3, 2, 6, 5, 9, 4, 100]",
		"[1, 2, 3]",
		"[5, 4, 3]",
		"['c', 'aa', 'bb']",
		"['aa', 'bb', 'dd']",
		"[1, 2, 3, 4, 5, 6]",
		"[2, 4, 1, 3]",
		"['b', 'aa', 'ccc']",
		"True",
		"True",
		"0123456789 01234567 0123456789abcdefABCDEF",
		"True",
		"True",
		"Hello World",
		"Abc Def",
		"A,B,C",
		"['Hello there', '-- you goof-', 'ball, use', 'the -b', 'option!']",
		"Hello there",
		"-- you goof-",
		"ball, use the",
		"-b option!",
		"'Hello world!'",
		"'Hello [...]'",
		"'a\\n  b\\n\\nc\\n'",
		"'> a\\n\\n>   b\\n'",
		"['> Hello', '..there']",
		"['hello', '...']",
		"2.5",
		"2",
		"0.5",
		"0.19999999999999998",
		"2.5 3",
		"2 3",
		"2 red",
		"[1, 2]",
		"0.6666666666666666",
		"1.6666666666666667",
		"0.816496580927726",
		"1.2909944487358056",
		"1.0000000000000002e+100",
		"3.2",
		"",
	}, "\n")
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativePureStdlibBatch3TextwrapOptions pins TextWrapper options, dedent
// edge cases, indent predicates and explicit errors against CPython 3.12.
func TestNativePureStdlibBatch3TextwrapOptions(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import textwrap

print(repr(textwrap.wrap("Hello there -- you goof-ball, use the -b option!", 12, break_on_hyphens=False)))
print(repr(textwrap.wrap("Hello there -- you goof-ball, use the -b option!", 12, break_long_words=False)))
print(repr(textwrap.wrap("Hello there. Next one.", 20, fix_sentence_endings=True)))
print(repr(textwrap.wrap("one  two\tthree\nfour", 10, replace_whitespace=True, expand_tabs=True, tabsize=4)))
print(repr(textwrap.wrap("a\tb", 8, expand_tabs=False)))
print(repr(textwrap.wrap("a   b", 5, drop_whitespace=False)))
print(repr(textwrap.wrap("foo--bar ab-cd well-known-word", 8)))
print(repr(textwrap.wrap("abcdefgh", 3, break_long_words=False)))
print(repr(textwrap.wrap("hello world again", 8, max_lines=1, placeholder=" ...")))
print(repr(textwrap.fill("hello world again", 8, max_lines=2)))
print(repr(textwrap.dedent("\ta\n\tb")))
print(repr(textwrap.dedent("  a\n\tb")))
print(repr(textwrap.dedent("  a\r\n  b\r\n")))
print(repr(textwrap.dedent("  a\n    \n  b\n")))
print(repr(textwrap.indent("a\n  b\n\n", "> ", lambda line: len(line.strip()) > 1)))
w = textwrap.TextWrapper(width=10)
w.width = 6
print(w.fill("one two three"))
try:
    textwrap.wrap("hello", 0)
except ValueError as e:
    print("width error", str(e))
try:
    textwrap.wrap("hello world", 4, max_lines=1, placeholder=" [...]")
except ValueError as e:
    print("placeholder error", str(e))
`)
	want := strings.Join([]string{
		"['Hello there', '-- you', 'goof-ball,', 'use the -b', 'option!']",
		"['Hello there', '-- you goof-', 'ball, use', 'the -b', 'option!']",
		"['Hello there.  Next', 'one.']",
		"['one  two', 'three four']",
		"['a b']",
		"['a   b']",
		"['foo--bar', 'ab-cd', 'well-', 'known-', 'word']",
		"['abcdefgh']",
		"['...']",
		"'hello\\n[...]'",
		"'a\\nb'",
		"'  a\\n\\tb'",
		"'a\\r\\nb\\r\\n'",
		"'a\\n\\nb\\n'",
		"'a\\n  b\\n\\n'",
		"one",
		"two",
		"three",
		"width error invalid width 0 (must be > 0)",
		"placeholder error placeholder too large for max width",
		"",
	}, "\n")
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativePureStdlibBatch3Statistics pins exact-rational mean/variance
// results, generator inputs, centered variance and non-finite handling.
// Non-finite stdev/pstdev return IEEE NaN/infinity here; CPython 3.12 raises
// AttributeError for those two inputs (documented divergence).
func TestNativePureStdlibBatch3Statistics(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import statistics

print(repr(statistics.mean(x * x for x in [1, 2, 3])))
print(repr(statistics.median((4, 1, 3, 2))))
print(repr(statistics.mean([1e50, 1, -1e50])))
print(repr(statistics.fmean([True, False, True])))
print(repr(statistics.pvariance([1, 2, 3, 4], 2.5)))
print(repr(statistics.variance([1, 2, 3, 4], 2.5)))
print(repr(statistics.pstdev([1, 2, 3, 4], 2.5)))
print(repr(statistics.stdev([1, 2, 3, 4], 2.5)))
print(repr(statistics.pvariance([1e50, 1, -1e50], statistics.mean([1e50, 1, -1e50]))))
print(repr(statistics.mean([float("inf"), 1.0])))
print(repr(statistics.variance([float("inf"), float("-inf")])))
print(repr(statistics.stdev([1.0, float("nan")])))
print(repr(statistics.pstdev([1.0, float("inf")])))
try:
    statistics.mean([])
except statistics.StatisticsError as e:
    print("caught", isinstance(e, ValueError), str(e))
`)
	want := strings.Join([]string{
		"4.666666666666667",
		"2.5",
		"0.3333333333333333",
		"0.6666666666666666",
		"1.25",
		"1.6666666666666667",
		"1.118033988749895",
		"1.2909944487358056",
		"6.666666666666668e+99",
		"inf",
		"nan",
		"nan",
		"inf",
		"caught True mean requires at least one data point",
		"",
	}, "\n")
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativePureStdlibBatch3FromImportsAreCompiled checks that from-imports of
// every documented batch-3 name are validated against the compiled module
// globals and that all five modules enter the IR module graph.
func TestNativePureStdlibBatch3FromImportsAreCompiled(t *testing.T) {
	t.Parallel()

	res, err := compiler.New().Compile(context.Background(), compiler.Options{
		Filename: "stdlib_batch3_accept.py",
		Source: []byte(`from bisect import bisect_left, bisect_right, bisect, insort_left, insort_right, insort
from heapq import heappush, heappop, heapreplace, heappushpop, heapify, nlargest, nsmallest, merge
from string import whitespace, ascii_lowercase, ascii_uppercase, ascii_letters, digits, hexdigits, octdigits, punctuation, printable, capwords
from textwrap import TextWrapper, wrap, fill, dedent, indent, shorten
from statistics import StatisticsError, mean, fmean, median, median_low, median_high, mode, multimode, pvariance, variance, pstdev, stdev
`),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("compilation failed: %+v", res.Diagnostics)
	}
	names := make(map[string]bool)
	for _, module := range res.IR.Modules {
		names[module.Name] = true
	}
	for _, name := range []string{"bisect", "heapq", "string", "textwrap", "statistics"} {
		if !names[name] {
			t.Errorf("IR modules do not include compiled %q; modules = %v", name, names)
		}
	}
}

// TestNativePureStdlibBatch3CompileDiagnostics checks that unsupported names
// fail at compile time instead of falling back to the host interpreter.
func TestNativePureStdlibBatch3CompileDiagnostics(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "string Formatter is unavailable",
			source:  "from string import Formatter\n",
			message: `cannot import name "Formatter" from built-in module "string"`,
		},
		{
			name:    "string Template is unavailable",
			source:  "from string import Template\n",
			message: `cannot import name "Template" from built-in module "string"`,
		},
		{
			name:    "statistics NormalDist is unavailable",
			source:  "from statistics import NormalDist\n",
			message: `cannot import name "NormalDist" from built-in module "statistics"`,
		},
		{
			name:    "statistics quantiles is unavailable",
			source:  "from statistics import quantiles\n",
			message: `cannot import name "quantiles" from built-in module "statistics"`,
		},
		{
			name:    "heapq internal max helper is unavailable",
			source:  "from heapq import _heapify_max\n",
			message: `cannot import name "_heapify_max" from built-in module "heapq"`,
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			res, err := compiler.New().Compile(context.Background(), compiler.Options{
				Filename: "stdlib_batch3_reject.py",
				Source:   []byte(test.source),
			})
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			if !res.HasErrors() {
				t.Fatalf("compilation succeeded, want a diagnostic")
			}
			found := false
			for _, diag := range res.Diagnostics {
				if strings.Contains(diag.Message, test.message) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("diagnostics = %+v, want one containing %q", res.Diagnostics, test.message)
			}
		})
	}
}

// TestNativePureStdlibBatch3ExplicitErrors covers the documented rejection
// paths of the batch-3 modules.
func TestNativePureStdlibBatch3ExplicitErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import bisect
import heapq
import string
import textwrap
import statistics

def attempt(label, fn):
    try:
        fn()
        print(label, "no error")
    except Exception as e:
        print(label, type(e).__name__, str(e))

attempt("bisect lo", lambda: bisect.bisect_left([1], 1, -1))
attempt("heappop empty", lambda: heapq.heappop([]))
attempt("heapreplace empty", lambda: heapq.heapreplace([], 1))
attempt("heapify tuple", lambda: heapq.heapify((1, 2)))
attempt("capwords unicode", lambda: string.capwords("café"))
attempt("capwords sep", lambda: string.capwords("a-b", ""))
attempt("wrap width", lambda: textwrap.wrap("hello", 0))
attempt("wrap placeholder", lambda: textwrap.wrap("hello world", 4, max_lines=1, placeholder=" [...]"))
attempt("mean empty", lambda: statistics.mean([]))
attempt("fmean empty", lambda: statistics.fmean([]))
attempt("median empty", lambda: statistics.median([]))
attempt("mode empty", lambda: statistics.mode([]))
attempt("pvariance empty", lambda: statistics.pvariance([]))
attempt("variance one", lambda: statistics.variance([1]))
attempt("pstdev empty", lambda: statistics.pstdev([]))
attempt("stdev one", lambda: statistics.stdev([1]))
attempt("mean str", lambda: statistics.mean([1, "x"]))
attempt("fmean weights", lambda: statistics.fmean([1], weights=[1]))
try:
    statistics.mean([])
except statistics.StatisticsError as e:
    print("caught stat", isinstance(e, ValueError), str(e))
`)
	want := strings.Join([]string{
		"bisect lo ValueError lo must be non-negative",
		"heappop empty IndexError index out of range",
		"heapreplace empty IndexError index out of range",
		"heapify tuple TypeError heapify() argument must be list, not tuple",
		"capwords unicode NotImplementedError string.capwords supports only ASCII input",
		"capwords sep ValueError empty separator",
		"wrap width ValueError invalid width 0 (must be > 0)",
		"wrap placeholder ValueError placeholder too large for max width",
		"mean empty StatisticsError mean requires at least one data point",
		"fmean empty StatisticsError fmean requires at least one data point",
		"median empty StatisticsError no median for empty data",
		"mode empty StatisticsError no mode for empty data",
		"pvariance empty StatisticsError pvariance requires at least one data point",
		"variance one StatisticsError variance requires at least two data points",
		"pstdev empty StatisticsError pstdev requires at least one data point",
		"stdev one StatisticsError stdev requires at least two data points",
		"mean str TypeError can't convert type 'str' to numerator/denominator",
		"fmean weights TypeError fmean() weights= is not supported by the pinned statistics subset",
		"caught stat True mean requires at least one data point",
		"",
	}, "\n")
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}
