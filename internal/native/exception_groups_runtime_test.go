package native_test

import (
	"strings"
	"testing"
)

// P7.17: implicit exception chaining, exception groups, except* splitting and
// add_note. The programs run as native executables, so they live here with the
// other runtime tests; the conformance fixtures exceptions/groups.py,
// exceptions/chaining.py and exceptions/groups_more.py cover the same ground
// through the differential harness, while these tests pin behaviours that need
// stderr (uncaught chaining and notes) or that the harness cannot express.

// TestNativeExceptionImplicitChaining pins CPython's __context__, __cause__ and
// __suppress_context__ rules for handlers, finally suites and callees.
func TestNativeExceptionImplicitChaining(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "context in handler",
			source: `try:
    try:
        raise ValueError("inner")
    except ValueError:
        raise TypeError("outer")
except TypeError as exc:
    print(type(exc.__context__).__name__, exc.__context__)
    print(exc.__cause__, exc.__suppress_context__)
`,
			want: "ValueError inner\nNone False\n",
		},
		{
			name: "raise from none",
			source: `try:
    try:
        raise ValueError("inner")
    except ValueError:
        raise TypeError("outer") from None
except TypeError as exc:
    print(exc.__cause__, exc.__suppress_context__, type(exc.__context__).__name__)
`,
			want: "None True ValueError\n",
		},
		{
			name: "explicit cause also records context",
			source: `inner = ValueError("first")
try:
    try:
        raise inner
    except ValueError:
        raise RuntimeError("second") from inner
except RuntimeError as exc:
    print(exc.__cause__ is inner, exc.__suppress_context__, exc.__context__ is inner)
`,
			want: "True True True\n",
		},
		{
			name: "callee sees caller handled exception",
			source: `def callee():
    raise KeyError("deep")

try:
    try:
        raise ValueError("handled")
    except ValueError:
        callee()
except KeyError as exc:
    print(type(exc.__context__).__name__)
`,
			want: "ValueError\n",
		},
		{
			name: "no stale context after handler",
			source: `try:
    try:
        raise ValueError("handled")
    except ValueError:
        pass
    try:
        raise KeyError("later")
    except KeyError as exc:
        print(exc.__context__)
except KeyError:
    pass
`,
			want: "None\n",
		},
		{
			name: "nested handlers restore outer context",
			source: `def nested():
    try:
        raise ValueError("outer")
    except ValueError:
        try:
            raise TypeError("inner")
        except TypeError:
            pass
        raise KeyError("after")

try:
    nested()
except KeyError as exc:
    print(type(exc.__context__).__name__, exc.__context__)
`,
			want: "ValueError outer\n",
		},
		{
			name: "raise in finally chains",
			source: `try:
    try:
        raise ValueError("flight")
    finally:
        raise TypeError("from finally")
except TypeError as exc:
    print(type(exc.__context__).__name__)
`,
			want: "ValueError\n",
		},
		{
			name: "return from handler leaves clean state",
			source: `def returns():
    try:
        raise ValueError("v")
    except ValueError:
        return "returned"

print(returns())
try:
    raise TypeError("after")
except TypeError as exc:
    print(exc.__context__)
`,
			want: "returned\nNone\n",
		},
		{
			name: "with suppression leaves clean state",
			source: `class Manager:
    def __enter__(self):
        return self

    def __exit__(self, kind, value, traceback):
        return True

with Manager():
    raise ValueError("suppressed")
try:
    raise TypeError("after")
except TypeError as exc:
    print(exc.__context__)
`,
			want: "None\n",
		},
		{
			name: "same exception does not chain to itself",
			source: `exc = ValueError("v")
try:
    raise exc
except ValueError as caught:
    try:
        raise caught
    except ValueError as again:
        print(again.__context__)
`,
			want: "None\n",
		},
		{
			name: "suppress attribute is writable",
			source: `exc = ValueError("v")
print(exc.__suppress_context__)
exc.__suppress_context__ = True
print(exc.__suppress_context__)
exc.__suppress_context__ = 0
print(exc.__suppress_context__)
`,
			want: "False\nTrue\nFalse\n",
		},
		{
			name: "setting cause suppresses context",
			source: `inner = ValueError("i")
outer = TypeError("o")
outer.__cause__ = inner
print(outer.__cause__ is inner, outer.__suppress_context__)
outer.__cause__ = None
print(outer.__cause__, outer.__suppress_context__)
`,
			want: "True True\nNone True\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status != 0 {
				t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q", run.stdout, test.want)
			}
		})
	}
}

// TestNativeExceptionGroupValues pins construction, attributes, representation,
// isinstance relationships, promotion, identity equality and validation errors.
func TestNativeExceptionGroupValues(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `group = ExceptionGroup("g", [ValueError("a"), TypeError("b")])
print(isinstance(group, BaseExceptionGroup), isinstance(group, ExceptionGroup))
print(isinstance(group, Exception), type(group).__name__)
print(group.message, len(group.exceptions), type(group.exceptions).__name__)
print(str(group))
print(repr(group))
print(str(ExceptionGroup("one", [ValueError()])))
print(repr(ExceptionGroup("", [ValueError("x")])))
nested = ExceptionGroup("outer", [ExceptionGroup("inner", [ValueError("x")])])
print(str(nested))
print(repr(nested))
base = BaseExceptionGroup("base", [SystemExit(1), ValueError("v")])
print(type(base).__name__, str(base), isinstance(base, ExceptionGroup))
print(type(BaseExceptionGroup("promoted", [ValueError()])).__name__)
same = ValueError("a")
print(ExceptionGroup("g", [same]) == ExceptionGroup("g", [same]))
print(ExceptionGroup("g", [ValueError()]) == ExceptionGroup("g", [ValueError()]))
class MyGroup(ExceptionGroup):
    pass
mine = MyGroup("mine", [ValueError("x")])
print(type(mine).__name__, str(mine), isinstance(mine, ExceptionGroup))

def attempt(call):
    try:
        call()
    except BaseException as exc:
        print(type(exc).__name__, exc)

attempt(lambda: ExceptionGroup("g", []))
attempt(lambda: ExceptionGroup("g", [1]))
attempt(lambda: ExceptionGroup("g", [SystemExit(1)]))
attempt(lambda: ExceptionGroup(1, [ValueError()]))
attempt(lambda: ExceptionGroup("g", 5))
`)
	want := strings.Join([]string{
		"True True",
		"True ExceptionGroup",
		"g 2 tuple",
		"g (2 sub-exceptions)",
		"ExceptionGroup('g', [ValueError('a'), TypeError('b')])",
		"one (1 sub-exception)",
		"ExceptionGroup('', [ValueError('x')])",
		"outer (1 sub-exception)",
		"ExceptionGroup('outer', [ExceptionGroup('inner', [ValueError('x')])])",
		"BaseExceptionGroup base (2 sub-exceptions) False",
		"ExceptionGroup",
		"False",
		"False",
		"MyGroup mine (1 sub-exception) True",
		"ValueError second argument (exceptions) must be a non-empty sequence",
		"ValueError Item 0 of second argument (exceptions) is not an exception",
		"TypeError Cannot nest BaseExceptions in an ExceptionGroup",
		"TypeError BaseExceptionGroup.__new__() argument 1 must be str, not int",
		"TypeError second argument (exceptions) must be a sequence",
		"",
	}, "\n")
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
}

// TestNativeExceptStar pins except* matching, splitting, merging and residuals.
func TestNativeExceptStar(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "both clauses in order",
			source: `try:
    raise ExceptionGroup("g", [ValueError("a"), TypeError("b")])
except* ValueError as exc:
    print("value", len(exc.exceptions), type(exc.exceptions[0]).__name__)
except* TypeError as exc:
    print("type", len(exc.exceptions), type(exc.exceptions[0]).__name__)
`,
			want: "value 1 ValueError\ntype 1 TypeError\n",
		},
		{
			name: "residual group reaches outer handler",
			source: `try:
    try:
        raise ExceptionGroup("g", [ValueError("a"), TypeError("b"), KeyError("k")])
    except* ValueError as exc:
        print("handled", exc)
except ExceptionGroup as exc:
    print("rest", len(exc.exceptions), type(exc.exceptions[0]).__name__)
`,
			want: "handled g (1 sub-exception)\nrest 2 TypeError\n",
		},
		{
			name: "tuple target",
			source: `try:
    try:
        raise ExceptionGroup("g", [ValueError("a"), TypeError("b"), KeyError("k")])
    except* (ValueError, KeyError) as exc:
        print("tuple", exc)
except ExceptionGroup as exc:
    print("rest", type(exc.exceptions[0]).__name__)
`,
			want: "tuple g (2 sub-exceptions)\nrest TypeError\n",
		},
		{
			name: "nested split preserves structure",
			source: `try:
    try:
        raise ExceptionGroup("outer", [ExceptionGroup("inner", [ValueError("x"), TypeError("t")])])
    except* ValueError as exc:
        print("match", exc)
except ExceptionGroup as exc:
    print("rest", exc)
`,
			want: "match outer (1 sub-exception)\nrest outer (1 sub-exception)\n",
		},
		{
			name: "bare raise re-raises the whole group",
			source: `try:
    try:
        raise ExceptionGroup("g", [ValueError("a"), TypeError("b")])
    except* ValueError:
        raise
except ExceptionGroup as exc:
    print("reraised", len(exc.exceptions), exc)
`,
			want: "reraised 2 g (2 sub-exceptions)\n",
		},
		{
			name: "clause exception merges with the rest",
			source: `try:
    try:
        raise ExceptionGroup("g", [ValueError("a"), TypeError("b")])
    except* ValueError:
        raise RuntimeError("converted")
except BaseException as exc:
    print(type(exc).__name__, exc)
    print(type(exc.exceptions[0]).__name__, exc.exceptions[1])
`,
			want: "ExceptionGroup  (2 sub-exceptions)\nRuntimeError g (1 sub-exception)\n",
		},
		{
			name: "naked exception is wrapped",
			source: `try:
    raise ValueError("plain")
except* ValueError as exc:
    print(type(exc).__name__, exc)
`,
			want: "ExceptionGroup  (1 sub-exception)\n",
		},
		{
			name: "exception matching no clause propagates unchanged",
			source: `try:
    try:
        raise ValueError("plain")
    except* TypeError:
        print("wrong")
except ValueError as exc:
    print("unchanged", exc)
`,
			want: "unchanged plain\n",
		},
		{
			name: "BaseExceptionGroup splits BaseException members",
			source: `try:
    raise BaseExceptionGroup("b", [SystemExit(3), ValueError("v")])
except* ValueError as exc:
    print("value part", exc)
except* SystemExit as exc:
    print("exit part", exc)
`,
			want: "value part b (1 sub-exception)\nexit part b (1 sub-exception)\n",
		},
		{
			name: "group type is rejected as a target",
			source: `try:
    try:
        raise ExceptionGroup("g", [ValueError("a")])
    except* ExceptionGroup:
        print("wrong")
except TypeError as exc:
    print(exc)
`,
			want: "catching ExceptionGroup with except* is not allowed. Use except instead.\n",
		},
		{
			name: "except* runs a finally suite",
			source: `out = []
try:
    try:
        raise ExceptionGroup("g", [ValueError("a"), TypeError("b")])
    except* ValueError:
        out.append("value")
    finally:
        out.append("finally")
except ExceptionGroup as exc:
    out.append("rest " + str(exc))
print(out)
`,
			want: "['value', 'finally', 'rest g (1 sub-exception)']\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status != 0 {
				t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q", run.stdout, test.want)
			}
		})
	}
}

// TestNativeExceptionNotes pins add_note, __notes__, the error paths and the
// "Notes" lines the uncaught report appends.
func TestNativeExceptionNotes(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `exc = ValueError("boom")
exc.add_note("first")
exc.add_note("second")
print(exc.__notes__)
print(str(exc))
print(repr(exc))
print(getattr(ValueError("plain"), "__notes__", "missing"))
try:
    exc.add_note(7)
except TypeError as err:
    print(err)
try:
    exc.add_note()
except TypeError as err:
    print(err)
manual = ValueError("manual")
manual.__notes__ = ["seed"]
manual.add_note("grown")
print(manual.__notes__)
broken = ValueError("broken")
broken.__notes__ = 5
try:
    broken.add_note("n")
except TypeError as err:
    print(err)
`)
	want := strings.Join([]string{
		"['first', 'second']",
		"boom",
		"ValueError('boom')",
		"missing",
		"note must be a str, not 'int'",
		"BaseException.add_note() takes exactly one argument (0 given)",
		"['seed', 'grown']",
		"Cannot add note: __notes__ is not a list",
		"",
	}, "\n")
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}

	t.Run("uncaught notes", func(t *testing.T) {
		t.Parallel()
		run := runNativeNamed(t, "notes.py", `try:
    raise ValueError("boom")
except ValueError as exc:
    exc.add_note("first note")
    exc.add_note("second note")
    raise
`)
		if run.status != 1 {
			t.Fatalf("status = %d, want 1", run.status)
		}
		wantErr := "Traceback (most recent call last):\n" +
			"  File \"notes.py\", line 2, in <module>\n" +
			"ValueError: boom\n" +
			"first note\n" +
			"second note\n"
		if run.stderr != wantErr {
			t.Errorf("stderr = %q, want %q", run.stderr, wantErr)
		}
	})
}

// TestNativeUncaughtContextChain pins the "During handling of the above
// exception" report and that explicit chaining suppresses it.
func TestNativeUncaughtContextChain(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	t.Run("implicit context", func(t *testing.T) {
		t.Parallel()
		run := runNativeNamed(t, "chain.py", `try:
    try:
        raise ValueError("inner")
    except ValueError:
        raise TypeError("outer")
except TypeError:
    raise
`)
		if run.status != 1 {
			t.Fatalf("status = %d, want 1", run.status)
		}
		want := "Traceback (most recent call last):\n" +
			"  File \"chain.py\", line 3, in <module>\n" +
			"ValueError: inner\n\n" +
			"During handling of the above exception, another exception occurred:\n\n" +
			"Traceback (most recent call last):\n" +
			"  File \"chain.py\", line 5, in <module>\n" +
			"TypeError: outer\n"
		if run.stderr != want {
			t.Errorf("stderr = %q, want %q", run.stderr, want)
		}
	})

	t.Run("from none hides context", func(t *testing.T) {
		t.Parallel()
		run := runNativeNamed(t, "suppressed.py", `try:
    try:
        raise ValueError("inner")
    except ValueError:
        raise TypeError("outer") from None
except TypeError:
    raise
`)
		if run.status != 1 {
			t.Fatalf("status = %d, want 1", run.status)
		}
		want := "Traceback (most recent call last):\n" +
			"  File \"suppressed.py\", line 5, in <module>\n" +
			"TypeError: outer\n"
		if run.stderr != want {
			t.Errorf("stderr = %q, want %q", run.stderr, want)
		}
	})

	t.Run("uncaught residual group", func(t *testing.T) {
		t.Parallel()
		// Scute renders one line for the residual group instead of CPython's
		// nested sub-exception tree; this pins the documented simplified form.
		run := runNativeNamed(t, "residual.py", `try:
    raise ExceptionGroup("g", [ValueError("a"), TypeError("b")])
except* ValueError:
    pass
`)
		if run.status != 1 {
			t.Fatalf("status = %d, want 1", run.status)
		}
		if !strings.HasSuffix(run.stderr, "ExceptionGroup: g (1 sub-exception)\n") {
			t.Errorf("stderr = %q, want it to end with the residual group line", run.stderr)
		}
	})
}
